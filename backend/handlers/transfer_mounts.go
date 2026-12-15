package handlers

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/minio/minio-go/v7"

	"flatnasgo-backend/models"
	"flatnasgo-backend/storage"
)

// Transfer storage mounts: the file-transfer assistant stores completed
// files on storage-centre mounts (local directory or S3). Chunk staging and
// the item index stay local under DocDir/transfer exactly as before; only
// the finished files move to the mount. With no transfer mount configured
// everything falls back to the legacy uploads directory.

func legacyTransferResolved() storage.Resolved {
	return storage.Resolved{
		Name:      "内置文件传输目录",
		Type:      storage.TypeLocal,
		Root:      getUploadsDir(),
		Writeable: true,
		Recursive: true,
	}
}

func isLegacyTransferMount(r storage.Resolved) bool {
	if r.ID == "" {
		return true
	}
	if r.Type != storage.TypeLocal {
		return false
	}
	rootAbs, err1 := filepath.Abs(r.Root)
	dirAbs, err2 := filepath.Abs(getUploadsDir())
	return err1 == nil && err2 == nil && filepath.Clean(rootAbs) == filepath.Clean(dirAbs)
}

func transferMounts() ([]storage.Resolved, error) {
	mounts, err := storage.SourcesForComponent(storage.ComponentTransfer)
	if err != nil {
		return nil, err
	}
	if len(mounts) == 0 {
		return []storage.Resolved{legacyTransferResolved()}, nil
	}
	return mounts, nil
}

// transferThumbKeyByID is the thumbnail cache key for a file: legacy files
// keep the bare filename, mounted files are prefixed with the mount ID so
// same-named files on different mounts do not collide.
func transferThumbKeyByID(mountID, filename string) string {
	if mountID == "" {
		return filename
	}
	return mountID + "__" + filename
}

func transferThumbKeyForMount(r storage.Resolved, filename string) string {
	if isLegacyTransferMount(r) {
		return filename
	}
	return r.ID + "__" + filename
}

func splitTransferThumbKey(key string) (mountID, filename string) {
	idx := strings.Index(key, "__")
	if idx <= 0 {
		return "", key
	}
	cand := key[:idx]
	if _, m, _, ok, err := storage.ResolveMountByID(cand); err == nil && ok && m.Component == storage.ComponentTransfer {
		return cand, key[idx+2:]
	}
	return "", key
}

func transferMountURLSuffix(r storage.Resolved) string {
	if isLegacyTransferMount(r) {
		return ""
	}
	return "?mount=" + r.ID
}

func transferFileURL(r storage.Resolved, filename string) string {
	return "/api/transfer/file/" + filename + transferMountURLSuffix(r)
}

func transferMountIDOfItem(file *models.TransferFile) string {
	if file == nil {
		return ""
	}
	if file.MountID != "" {
		return file.MountID
	}
	if u, err := url.Parse(file.Url); err == nil {
		return u.Query().Get("mount")
	}
	return ""
}

func transferFilenameOfItem(file *models.TransferFile) string {
	if file == nil {
		return ""
	}
	if u, err := url.Parse(file.Url); err == nil && u.Path != "" {
		return path.Base(u.Path)
	}
	return filepath.Base(file.Url)
}

func resolveTransferMountByID(mountID string) (storage.Resolved, bool, error) {
	resolved, m, _, ok, err := storage.ResolveMountByID(mountID)
	if err != nil || !ok || m.Component != storage.ComponentTransfer {
		return storage.Resolved{}, false, err
	}
	return resolved, true, nil
}

func resolveTransferMountForItem(file *models.TransferFile) storage.Resolved {
	mountID := transferMountIDOfItem(file)
	if mountID != "" {
		if r, ok, err := resolveTransferMountByID(mountID); err == nil && ok {
			return r
		}
	}
	if bm, ok := builtinTransferMountResolved(); ok {
		return bm
	}
	return legacyTransferResolved()
}

func builtinTransferMountResolved() (storage.Resolved, bool) {
	mounts, err := storage.SourcesForComponent(storage.ComponentTransfer)
	if err != nil {
		return storage.Resolved{}, false
	}
	for _, m := range mounts {
		if isLegacyTransferMount(m) && m.ID != "" {
			return m, true
		}
	}
	return storage.Resolved{}, false
}

// transferUploadTarget resolves where a new upload lands: an explicitly
// chosen mount, else the default writable mount, else the legacy directory
// when no transfer mount is configured at all.
func transferUploadTarget(mountID string) (storage.Resolved, bool, error) {
	if mountID != "" {
		r, ok, err := resolveTransferMountByID(mountID)
		if err != nil || !ok || !r.Writeable {
			return storage.Resolved{}, false, err
		}
		return r, true, nil
	}
	target, ok, err := storage.DefaultMountFor(storage.ComponentTransfer)
	if err != nil {
		return storage.Resolved{}, false, err
	}
	if ok && target.Writeable {
		return target, true, nil
	}
	mounts, err := storage.SourcesForComponent(storage.ComponentTransfer)
	if err != nil {
		return storage.Resolved{}, false, err
	}
	if len(mounts) == 0 {
		return legacyTransferResolved(), true, nil
	}
	return storage.Resolved{}, false, nil
}

func localTransferPath(r storage.Resolved, filename string) (string, error) {
	filename = path.Base(strings.ReplaceAll(filename, "\\", "/"))
	if filename == "" || filename == "." || filename == "/" {
		return "", fmt.Errorf("transfer: invalid filename")
	}
	absRoot, err := filepath.Abs(r.Root)
	if err != nil {
		return "", err
	}
	absPath := filepath.Join(absRoot, filename)
	rel, err := filepath.Rel(absRoot, absPath)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("transfer: invalid filename")
	}
	return absPath, nil
}

func s3TransferFullKey(r storage.Resolved, filename string) string {
	filename = path.Base(strings.ReplaceAll(filename, "\\", "/"))
	if r.Prefix == "" {
		return filename
	}
	return strings.Trim(r.Prefix, "/") + "/" + filename
}

func transferFileExists(ctx context.Context, r storage.Resolved, filename string) bool {
	switch r.Type {
	case storage.TypeLocal:
		p, err := localTransferPath(r, filename)
		if err != nil {
			return false
		}
		info, err := os.Stat(p)
		return err == nil && !info.IsDir()
	case storage.TypeS3:
		client, err := storage.S3ClientForResolved(r)
		if err != nil {
			return false
		}
		_, err = client.StatObject(ctx, r.Bucket, s3TransferFullKey(r, filename), minio.StatObjectOptions{})
		return err == nil
	default:
		return false
	}
}

func findTransferMountForFile(ctx context.Context, filename string) (storage.Resolved, bool) {
	mounts, err := transferMounts()
	if err != nil {
		return storage.Resolved{}, false
	}
	for _, m := range mounts {
		if transferFileExists(ctx, m, filename) {
			return m, true
		}
	}
	return storage.Resolved{}, false
}

func moveTransferFile(src, dst string) error {
	ensureDir(filepath.Dir(dst))
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(dst)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(dst)
		return err
	}
	return os.Remove(src)
}

func putTransferFile(ctx context.Context, r storage.Resolved, filename, assembledPath string, size int64) error {
	switch r.Type {
	case storage.TypeLocal:
		dst, err := localTransferPath(r, filename)
		if err != nil {
			return err
		}
		return moveTransferFile(assembledPath, dst)
	case storage.TypeS3:
		client, err := storage.S3ClientForResolved(r)
		if err != nil {
			return err
		}
		f, err := os.Open(assembledPath)
		if err != nil {
			return err
		}
		defer f.Close()
		ct := mime.TypeByExtension(strings.ToLower(path.Ext(filename)))
		_, err = client.PutObject(ctx, r.Bucket, s3TransferFullKey(r, filename), f, size, minio.PutObjectOptions{ContentType: ct})
		return err
	default:
		return fmt.Errorf("transfer: unknown mount type %q", r.Type)
	}
}

func deleteTransferFile(ctx context.Context, r storage.Resolved, filename string) error {
	switch r.Type {
	case storage.TypeLocal:
		p, err := localTransferPath(r, filename)
		if err != nil {
			return err
		}
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	case storage.TypeS3:
		client, err := storage.S3ClientForResolved(r)
		if err != nil {
			return err
		}
		return client.RemoveObject(ctx, r.Bucket, s3TransferFullKey(r, filename), minio.RemoveObjectOptions{})
	default:
		return fmt.Errorf("transfer: unknown mount type %q", r.Type)
	}
}

// materializeTransferFile returns a local path usable by the thumbnail
// generator; for S3 mounts the object is downloaded to a temp file that the
// returned cleanup removes.
func materializeTransferFile(ctx context.Context, r storage.Resolved, filename string) (string, func(), error) {
	noop := func() {}
	switch r.Type {
	case storage.TypeLocal:
		p, err := localTransferPath(r, filename)
		if err != nil {
			return "", noop, err
		}
		return p, noop, nil
	case storage.TypeS3:
		client, err := storage.S3ClientForResolved(r)
		if err != nil {
			return "", noop, err
		}
		obj, err := client.GetObject(ctx, r.Bucket, s3TransferFullKey(r, filename), minio.GetObjectOptions{})
		if err != nil {
			return "", noop, err
		}
		defer obj.Close()
		tmp, err := os.CreateTemp("", "navo-transfer-*")
		if err != nil {
			return "", noop, err
		}
		cleanup := func() { os.Remove(tmp.Name()) }
		if _, err := io.Copy(tmp, obj); err != nil {
			tmp.Close()
			cleanup()
			return "", noop, err
		}
		if err := tmp.Close(); err != nil {
			cleanup()
			return "", noop, err
		}
		return tmp.Name(), cleanup, nil
	default:
		return "", noop, fmt.Errorf("transfer: unknown mount type %q", r.Type)
	}
}

func ensureTransferThumbs(ctx context.Context, r storage.Resolved, filename string, sizes []int) (map[string]string, error) {
	srcPath, cleanup, err := materializeTransferFile(ctx, r, filename)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	return generateTransferThumbs(srcPath, transferThumbKeyForMount(r, filename), transferMountURLSuffix(r), sizes)
}
