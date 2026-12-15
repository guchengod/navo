package handlers

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"flatnasgo-backend/config"
	"flatnasgo-backend/storage"

	"github.com/gin-gonic/gin"
	"github.com/minio/minio-go/v7"
)

// --- mount helpers ---------------------------------------------------------

// builtinMusicMountResolved returns the resolved local mount whose root is
// the historical config.MusicDir, or a synthetic equivalent when the user
// has removed every music mount. Tracks on it keep their legacy relative
// paths, asset-meta keys and /music static URLs.
func builtinMusicResolvedFallback() storage.Resolved {
	return storage.Resolved{Type: storage.TypeLocal, Root: config.MusicDir, Recursive: true, Writeable: true}
}

func musicResolvedMounts() ([]storage.Resolved, error) {
	mounts, err := storage.SourcesForComponent(storage.ComponentMusic)
	if err != nil {
		return nil, err
	}
	if len(mounts) == 0 {
		return []storage.Resolved{builtinMusicResolvedFallback()}, nil
	}
	return mounts, nil
}

func isBuiltinMusicMount(r storage.Resolved) bool {
	if r.Type != storage.TypeLocal {
		return false
	}
	rootAbs, err1 := filepath.Abs(r.Root)
	dirAbs, err2 := filepath.Abs(config.MusicDir)
	return err1 == nil && err2 == nil && filepath.Clean(rootAbs) == filepath.Clean(dirAbs)
}

// musicMountKey is the asset-meta / music-meta store key for a file on a
// mount. Builtin files keep the bare relative path for compatibility.
func musicMountKey(r storage.Resolved, rel string) string {
	if r.ID == "" || isBuiltinMusicMount(r) {
		return rel
	}
	return r.ID + ":" + rel
}

func splitMusicMountKey(raw string) (mountID, rel string, resolved storage.Resolved, qualified bool) {
	idx := strings.Index(raw, ":")
	if idx <= 0 {
		return "", raw, storage.Resolved{}, false
	}
	cand := raw[:idx]
	res, m, _, ok, err := storage.ResolveMountByID(cand)
	if err != nil || !ok || m.Component != storage.ComponentMusic || (res.Type != storage.TypeLocal && res.Type != storage.TypeS3) {
		return "", raw, storage.Resolved{}, false
	}
	return cand, raw[idx+1:], res, true
}

// musicUploadTarget picks where uploads land: the mount flagged default
// (else first writable), or the builtin directory when no mount is writable
// and no mounts exist at all.
func musicUploadTarget() (storage.Resolved, bool, error) {
	target, ok, err := storage.DefaultMountFor(storage.ComponentMusic)
	if err != nil {
		return storage.Resolved{}, false, err
	}
	if ok && target.Writeable {
		return target, true, nil
	}
	mounts, err := storage.SourcesForComponent(storage.ComponentMusic)
	if err != nil {
		return storage.Resolved{}, false, err
	}
	if len(mounts) == 0 {
		return builtinMusicResolvedFallback(), true, nil
	}
	return storage.Resolved{}, false, nil
}

// --- listing ---------------------------------------------------------------

func listMountMusicFiles(ctx context.Context, r storage.Resolved) ([]string, error) {
	switch r.Type {
	case storage.TypeLocal:
		return listLocalMusicFiles(ctx, r)
	case storage.TypeS3:
		return listS3MusicFiles(ctx, r)
	default:
		return nil, fmt.Errorf("music: unknown mount type %q", r.Type)
	}
}

func listLocalMusicFiles(ctx context.Context, r storage.Resolved) ([]string, error) {
	ignore := map[string]bool{}
	for _, name := range r.Ignore {
		if name = strings.TrimSpace(name); name != "" {
			ignore[name] = true
		}
	}
	var out []string
	err := filepath.WalkDir(r.Root, func(p string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if entry.IsDir() {
			if p != r.Root && (ignore[entry.Name()] || strings.HasPrefix(entry.Name(), ".")) {
				return filepath.SkipDir
			}
			if p != r.Root && !r.Recursive {
				return filepath.SkipDir
			}
			return nil
		}
		name := entry.Name()
		if ignore[name] || strings.HasPrefix(name, ".") || !isSupportedMusicFile(name) {
			return nil
		}
		rel, rerr := filepath.Rel(r.Root, p)
		if rerr != nil {
			return nil
		}
		out = append(out, normalizeAssetKey(rel))
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func s3MusicFullKey(r storage.Resolved, rel string) string {
	rel = strings.TrimPrefix(rel, "/")
	if r.Prefix == "" {
		return rel
	}
	return strings.Trim(r.Prefix, "/") + "/" + rel
}

func listS3MusicFiles(ctx context.Context, r storage.Resolved) ([]string, error) {
	client, err := storage.S3ClientForResolved(r)
	if err != nil {
		return nil, err
	}
	var out []string
	for obj := range client.ListObjects(ctx, r.Bucket, minio.ListObjectsOptions{
		Prefix:    r.Prefix,
		Recursive: r.Recursive,
	}) {
		if obj.Err != nil {
			return nil, obj.Err
		}
		if strings.HasSuffix(obj.Key, "/") {
			continue
		}
		key := strings.TrimPrefix(obj.Key, strings.Trim(r.Prefix, "/"))
		key = strings.TrimPrefix(key, "/")
		if key == "" || !isSupportedMusicFile(key) {
			continue
		}
		out = append(out, key)
	}
	return out, nil
}

func putMusicObject(ctx context.Context, r storage.Resolved, filename string, reader io.Reader, size int64) error {
	client, err := storage.S3ClientForResolved(r)
	if err != nil {
		return err
	}
	ct := mime.TypeByExtension(strings.ToLower(path.Ext(filename)))
	_, err = client.PutObject(ctx, r.Bucket, s3MusicFullKey(r, filename), reader, size, minio.PutObjectOptions{ContentType: ct})
	return err
}

func deleteMusicObject(ctx context.Context, r storage.Resolved, rel string) error {
	client, err := storage.S3ClientForResolved(r)
	if err != nil {
		return err
	}
	return client.RemoveObject(ctx, r.Bucket, s3MusicFullKey(r, rel), minio.RemoveObjectOptions{})
}

// --- merged music list -----------------------------------------------------

type musicListEntry struct {
	Path      string `json:"path"`
	MountID   string `json:"mountId,omitempty"`
	MountName string `json:"mountName,omitempty"`
	Builtin   bool   `json:"builtin,omitempty"`
	StreamURL string `json:"streamUrl,omitempty"`
}

func getMusicListMerged(c *gin.Context) {
	username := c.GetString("username")
	mounts, err := musicResolvedMounts()
	if err != nil {
		c.JSON(http.StatusInternalServerError, []musicListEntry{})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()

	assetMetaMu.Lock()
	store, metaErr := loadAssetMetaStoreUnlocked()
	if metaErr != nil {
		assetMetaMu.Unlock()
		c.JSON(http.StatusInternalServerError, []musicListEntry{})
		return
	}
	if store.Music == nil {
		store.Music = map[string]assetMetaEntry{}
	}
	entries := []musicListEntry{}
	seen := map[string]bool{}
	for _, m := range mounts {
		files, lerr := listMountMusicFiles(ctx, m)
		if lerr != nil {
			continue // a dead mount must not hide the healthy ones
		}
		builtin := isBuiltinMusicMount(m)
		for _, rel := range files {
			if seen[rel] {
				continue
			}
			if builtin {
				if _, ok := store.Music[rel]; !ok {
					store.Music[rel] = assetMetaEntry{Owner: nil}
				}
				if !canAccessOwnedAsset(store.Music[rel].Owner, username) {
					continue
				}
				entries = append(entries, musicListEntry{Path: rel, Builtin: true})
			} else {
				entries = append(entries, musicListEntry{
					Path:      rel,
					MountID:   m.ID,
					MountName: m.Name,
					StreamURL: "/api/music/file?mount=" + url.QueryEscape(m.ID) + "&path=" + url.QueryEscape(rel),
				})
			}
			seen[rel] = true
		}
	}
	saveErr := saveAssetMetaStoreUnlocked(store)
	assetMetaMu.Unlock()
	if saveErr != nil {
		c.JSON(http.StatusInternalServerError, []musicListEntry{})
		return
	}
	c.JSON(http.StatusOK, entries)
}

// --- file streaming --------------------------------------------------------

func parseSingleRange(header string, size int64) (start, end int64, partial, ok bool) {
	start, end = 0, size-1
	if header == "" {
		return start, end, false, true
	}
	if size <= 0 || !strings.HasPrefix(header, "bytes=") {
		return 0, 0, false, false
	}
	spec := strings.TrimSpace(strings.TrimPrefix(header, "bytes="))
	if i := strings.Index(spec, ","); i >= 0 {
		spec = spec[:i]
	}
	if strings.HasPrefix(spec, "-") {
		n, err := strconv.ParseInt(strings.TrimSpace(spec[1:]), 10, 64)
		if err != nil || n <= 0 {
			return 0, 0, false, false
		}
		if n > size {
			n = size
		}
		return size - n, size - 1, true, true
	}
	parts := strings.SplitN(spec, "-", 2)
	if len(parts) != 2 {
		return 0, 0, false, false
	}
	s, err := strconv.ParseInt(strings.TrimSpace(parts[0]), 10, 64)
	if err != nil || s < 0 || s >= size {
		return 0, 0, false, false
	}
	e := size - 1
	if strings.TrimSpace(parts[1]) != "" {
		e, err = strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 64)
		if err != nil || e < s {
			return 0, 0, false, false
		}
		if e > size-1 {
			e = size - 1
		}
	}
	return s, e, true, true
}

func cleanMusicRel(raw string) (string, bool) {
	rel := normalizeAssetKey(raw)
	if rel == "" || !isSupportedMusicFile(rel) {
		return "", false
	}
	clean := path.Clean(rel)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", false
	}
	return clean, true
}

// MusicFile streams one file from a non-builtin music mount (local or S3),
// with single-range support for seeking. Mount qualification and path are
// validated here; the builtin mount keeps using the /music static route.
func MusicFile(c *gin.Context) {
	resolved, m, _, ok, err := storage.ResolveMountByID(c.Query("mount"))
	if err != nil || !ok || m.Component != storage.ComponentMusic {
		c.JSON(http.StatusNotFound, gin.H{"error": "mount not found"})
		return
	}
	rel, valid := cleanMusicRel(c.Query("path"))
	if !valid {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid path"})
		return
	}
	contentType := mime.TypeByExtension(strings.ToLower(path.Ext(rel)))
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	switch resolved.Type {
	case storage.TypeLocal:
		absRoot, err := filepath.Abs(resolved.Root)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "invalid mount root"})
			return
		}
		absPath := filepath.Join(absRoot, filepath.FromSlash(rel))
		relCheck, rerr := filepath.Rel(absRoot, absPath)
		if rerr != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) {
			c.JSON(http.StatusForbidden, gin.H{"error": "invalid path"})
			return
		}
		info, serr := os.Stat(absPath)
		if serr != nil || info.IsDir() {
			c.JSON(http.StatusNotFound, gin.H{"error": "file not found"})
			return
		}
		f, oerr := os.Open(absPath)
		if oerr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to open file"})
			return
		}
		defer f.Close()
		c.Header("Accept-Ranges", "bytes")
		http.ServeContent(c.Writer, c.Request, filepath.Base(absPath), info.ModTime(), f)
	case storage.TypeS3:
		client, cerr := storage.S3ClientForResolved(resolved)
		if cerr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "storage unavailable"})
			return
		}
		ctx := c.Request.Context()
		info, serr := client.StatObject(ctx, resolved.Bucket, s3MusicFullKey(resolved, rel), minio.StatObjectOptions{})
		if serr != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "file not found"})
			return
		}
		start, end, partial, rok := parseSingleRange(c.GetHeader("Range"), info.Size)
		if !rok {
			c.Header("Content-Range", fmt.Sprintf("bytes */%d", info.Size))
			c.JSON(http.StatusRequestedRangeNotSatisfiable, gin.H{"error": "invalid range"})
			return
		}
		opts := minio.GetObjectOptions{}
		if partial {
			if err := opts.SetRange(start, end); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "invalid range"})
				return
			}
		}
		obj, gerr := client.GetObject(ctx, resolved.Bucket, s3MusicFullKey(resolved, rel), opts)
		if gerr != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": "failed to read object"})
			return
		}
		defer obj.Close()
		if _, serr := obj.Stat(); serr != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": "failed to read object"})
			return
		}
		c.Header("Content-Type", contentType)
		c.Header("Accept-Ranges", "bytes")
		c.Header("Content-Length", strconv.FormatInt(end-start+1, 10))
		if partial {
			c.Header("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, info.Size))
			c.Status(http.StatusPartialContent)
		}
		_, _ = io.Copy(c.Writer, obj)
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported mount type"})
	}
}

// --- local file resolution for metadata features ---------------------------

// localMusicAbsPath maps a cleaned relative path to an absolute path under a
// local mount root, rejecting traversals outside the root.
func localMusicAbsPath(r storage.Resolved, rel string) (string, bool) {
	absDir, err := filepath.Abs(r.Root)
	if err != nil {
		return "", false
	}
	absPath, err := filepath.Abs(filepath.Join(absDir, filepath.FromSlash(rel)))
	if err != nil {
		return "", false
	}
	relCheck, err := filepath.Rel(absDir, absPath)
	if err != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) {
		return "", false
	}
	return absPath, true
}

// resolveMusicMountFile validates a client-supplied music path (bare relative
// path for the builtin mount, or "<mountId>:<rel>" for any other music mount,
// local or S3) and returns its canonical store key, resolved mount and cleaned
// relative path. The file must exist on the mount.
func resolveMusicMountFile(ctx context.Context, raw string) (string, storage.Resolved, string, bool) {
	_, relRaw, resolved, qualified := splitMusicMountKey(raw)
	if !qualified {
		if bm, bmOK := builtinMountResolved(); bmOK {
			resolved = bm
		} else {
			resolved = builtinMusicResolvedFallback()
		}
	}
	rel, valid := cleanMusicRel(relRaw)
	if !valid {
		return "", storage.Resolved{}, "", false
	}
	switch resolved.Type {
	case storage.TypeLocal:
		absPath, aok := localMusicAbsPath(resolved, rel)
		if !aok {
			return "", storage.Resolved{}, "", false
		}
		info, err := os.Stat(absPath)
		if err != nil || info.IsDir() {
			return "", storage.Resolved{}, "", false
		}
	case storage.TypeS3:
		client, cerr := storage.S3ClientForResolved(resolved)
		if cerr != nil {
			return "", storage.Resolved{}, "", false
		}
		if _, serr := client.StatObject(ctx, resolved.Bucket, s3MusicFullKey(resolved, rel), minio.StatObjectOptions{}); serr != nil {
			return "", storage.Resolved{}, "", false
		}
	default:
		return "", storage.Resolved{}, "", false
	}
	return musicMountKey(resolved, rel), resolved, rel, true
}

// resolveLocalMusicFile validates a client-supplied music path on a local
// mount and returns its store key plus absolute path. S3 files have no local
// path; use resolveMusicMountFile + materializeMusicFile for those.
func resolveLocalMusicFile(raw string) (string, string, bool) {
	key, resolved, rel, ok := resolveMusicMountFile(context.Background(), raw)
	if !ok || resolved.Type != storage.TypeLocal {
		return "", "", false
	}
	absPath, aok := localMusicAbsPath(resolved, rel)
	if !aok {
		return "", "", false
	}
	return key, absPath, true
}

// materializeMusicFile returns a readable local path for a music file on any
// mount. Local mounts resolve in place; S3 objects are downloaded to a temp
// file (removed by the returned cleanup) so tag/cover parsers can read them.
func materializeMusicFile(ctx context.Context, resolved storage.Resolved, rel string) (string, func(), bool) {
	switch resolved.Type {
	case storage.TypeLocal:
		absPath, aok := localMusicAbsPath(resolved, rel)
		if !aok {
			return "", nil, false
		}
		info, err := os.Stat(absPath)
		if err != nil || info.IsDir() {
			return "", nil, false
		}
		return absPath, func() {}, true
	case storage.TypeS3:
		client, cerr := storage.S3ClientForResolved(resolved)
		if cerr != nil {
			return "", nil, false
		}
		obj, gerr := client.GetObject(ctx, resolved.Bucket, s3MusicFullKey(resolved, rel), minio.GetObjectOptions{})
		if gerr != nil {
			return "", nil, false
		}
		defer obj.Close()
		if _, serr := obj.Stat(); serr != nil {
			return "", nil, false
		}
		tmp, terr := os.CreateTemp("", "flatnas-music-*"+path.Ext(rel))
		if terr != nil {
			return "", nil, false
		}
		if _, cerr := io.Copy(tmp, obj); cerr != nil {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
			return "", nil, false
		}
		if cerr := tmp.Close(); cerr != nil {
			_ = os.Remove(tmp.Name())
			return "", nil, false
		}
		return tmp.Name(), func() { _ = os.Remove(tmp.Name()) }, true
	default:
		return "", nil, false
	}
}

// musicLrcRel is the .lrc sidecar relative path for an audio relative path.
func musicLrcRel(rel string) string {
	return strings.TrimSuffix(rel, path.Ext(rel)) + ".lrc"
}

func musicLyricsSidecarExists(ctx context.Context, resolved storage.Resolved, rel string) bool {
	switch resolved.Type {
	case storage.TypeLocal:
		absPath, aok := localMusicAbsPath(resolved, rel)
		if !aok {
			return false
		}
		_, err := os.Stat(lrcSidecarPath(absPath))
		return err == nil
	case storage.TypeS3:
		client, cerr := storage.S3ClientForResolved(resolved)
		if cerr != nil {
			return false
		}
		_, serr := client.StatObject(ctx, resolved.Bucket, s3MusicFullKey(resolved, musicLrcRel(rel)), minio.StatObjectOptions{})
		return serr == nil
	default:
		return false
	}
}

func readMusicLyricsSidecar(ctx context.Context, resolved storage.Resolved, rel string) ([]byte, bool) {
	switch resolved.Type {
	case storage.TypeLocal:
		absPath, aok := localMusicAbsPath(resolved, rel)
		if !aok {
			return nil, false
		}
		data, err := os.ReadFile(lrcSidecarPath(absPath))
		if err != nil {
			return nil, false
		}
		return data, true
	case storage.TypeS3:
		client, cerr := storage.S3ClientForResolved(resolved)
		if cerr != nil {
			return nil, false
		}
		obj, gerr := client.GetObject(ctx, resolved.Bucket, s3MusicFullKey(resolved, musicLrcRel(rel)), minio.GetObjectOptions{})
		if gerr != nil {
			return nil, false
		}
		defer obj.Close()
		if _, serr := obj.Stat(); serr != nil {
			return nil, false
		}
		data, rerr := io.ReadAll(obj)
		if rerr != nil {
			return nil, false
		}
		return data, true
	default:
		return nil, false
	}
}

func writeMusicLyricsSidecar(ctx context.Context, resolved storage.Resolved, rel, text string) error {
	switch resolved.Type {
	case storage.TypeLocal:
		absPath, aok := localMusicAbsPath(resolved, rel)
		if !aok {
			return fmt.Errorf("music: invalid local path %q", rel)
		}
		return os.WriteFile(lrcSidecarPath(absPath), []byte(text), 0644)
	case storage.TypeS3:
		client, cerr := storage.S3ClientForResolved(resolved)
		if cerr != nil {
			return cerr
		}
		_, perr := client.PutObject(ctx, resolved.Bucket, s3MusicFullKey(resolved, musicLrcRel(rel)), strings.NewReader(text), int64(len(text)), minio.PutObjectOptions{ContentType: "text/plain; charset=utf-8"})
		return perr
	default:
		return fmt.Errorf("music: unsupported mount type %q", resolved.Type)
	}
}

func builtinMountResolved() (storage.Resolved, bool) {
	mounts, err := storage.SourcesForComponent(storage.ComponentMusic)
	if err != nil {
		return storage.Resolved{}, false
	}
	for _, m := range mounts {
		if isBuiltinMusicMount(m) {
			return m, true
		}
	}
	return storage.Resolved{}, false
}
