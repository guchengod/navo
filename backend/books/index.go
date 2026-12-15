package books

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"flatnasgo-backend/config"
)

const (
	indexFileName    = "index.json"
	progressFileName = "progress.json"
	maxParseBytes    = 256 << 20
)

func dataRoot() string     { return filepath.Join(config.DataDir, "books") }
func coversDir() string    { return filepath.Join(dataRoot(), "covers") }
func cacheDir() string     { return filepath.Join(dataRoot(), "cache") }
func indexPath() string    { return filepath.Join(dataRoot(), indexFileName) }
func progressPath() string { return filepath.Join(dataRoot(), progressFileName) }

// BookID is derived from where the file lives, so it survives rescans and
// renames of the display title.
func BookID(sourceID, key string) string {
	sum := sha256.Sum256([]byte(sourceID + "\n" + key))
	return hex.EncodeToString(sum[:8])
}

var (
	idxMu     sync.RWMutex
	idx       map[string]Book
	idxLoaded bool
)

func ensureDataDirs() error {
	for _, dir := range []string{dataRoot(), coversDir(), cacheDir()} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return nil
}

// LoadIndex reads index.json once and keeps it in memory.
func LoadIndex() (map[string]Book, error) {
	idxMu.RLock()
	if idxLoaded {
		out := make(map[string]Book, len(idx))
		for k, v := range idx {
			out[k] = v
		}
		idxMu.RUnlock()
		return out, nil
	}
	idxMu.RUnlock()

	idxMu.Lock()
	defer idxMu.Unlock()
	if idxLoaded {
		out := make(map[string]Book, len(idx))
		for k, v := range idx {
			out[k] = v
		}
		return out, nil
	}
	raw := map[string]Book{}
	data, err := os.ReadFile(indexPath())
	switch {
	case err == nil:
		if err := json.Unmarshal(data, &raw); err != nil {
			return nil, fmt.Errorf("books: parse index: %w", err)
		}
	case !os.IsNotExist(err):
		return nil, err
	}
	idx = raw
	idxLoaded = true
	return cloneIndex(raw), nil
}

func cloneIndex(in map[string]Book) map[string]Book {
	out := make(map[string]Book, len(in))
	for k, v := range in {
		if v.Chapters != nil {
			v.Chapters = append([]Chapter(nil), v.Chapters...)
		}
		out[k] = v
	}
	return out
}

func saveIndex(next map[string]Book) error {
	if err := ensureDataDirs(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	tmp := indexPath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, indexPath()); err != nil {
		return err
	}
	idxMu.Lock()
	idx = cloneIndex(next)
	idxLoaded = true
	idxMu.Unlock()
	return nil
}

// ListBooks returns the library sorted by title.
func ListBooks() ([]Book, error) {
	m, err := LoadIndex()
	if err != nil {
		return nil, err
	}
	out := make([]Book, 0, len(m))
	for _, b := range m {
		out = append(out, b)
	}
	sort.SliceStable(out, func(i, j int) bool {
		ti, tj := strings.ToLower(out[i].Title), strings.ToLower(out[j].Title)
		if ti == tj {
			return out[i].Key < out[j].Key
		}
		return ti < tj
	})
	return out, nil
}

// GetBook returns one indexed book.
func GetBook(id string) (Book, error) {
	m, err := LoadIndex()
	if err != nil {
		return Book{}, err
	}
	b, ok := m[id]
	if !ok {
		return Book{}, ErrNotFound
	}
	return b, nil
}

// StatsOf summarises the library for the widget header.
func StatsOf(list []Book) Stats {
	out := Stats{ByFormat: map[string]int{}}
	for _, b := range list {
		out.Total++
		out.SizeBytes += b.Size
		out.ByFormat[b.Format]++
		out.Unread++
	}
	return out
}

// ── progress ─────────────────────────────────────────────────────────────

var (
	progMu      sync.Mutex
	prog        map[string]Progress
	progLoaded  bool
	progWriteMu sync.Mutex
)

func loadProgress() map[string]Progress {
	progMu.Lock()
	defer progMu.Unlock()
	if progLoaded {
		return prog
	}
	prog = map[string]Progress{}
	if data, err := os.ReadFile(progressPath()); err == nil {
		_ = json.Unmarshal(data, &prog)
	}
	progLoaded = true
	return prog
}

// ProgressOf returns the stored position for one book.
func ProgressOf(id string) (Progress, bool) {
	p := loadProgress()
	progMu.Lock()
	defer progMu.Unlock()
	v, ok := p[id]
	return v, ok
}

// AllProgress returns a copy of every stored position.
func AllProgress() map[string]Progress {
	p := loadProgress()
	progMu.Lock()
	defer progMu.Unlock()
	out := make(map[string]Progress, len(p))
	for k, v := range p {
		out[k] = v
	}
	return out
}

// SaveProgress records where a reader stopped.
func SaveProgress(in Progress) error {
	if in.BookID == "" {
		return errors.New("books: progress without book")
	}
	if in.Percent < 0 {
		in.Percent = 0
	}
	if in.Percent > 100 {
		in.Percent = 100
	}
	if in.Offset < 0 {
		in.Offset = 0
	}
	if in.Offset > 1 {
		in.Offset = 1
	}
	if in.Chapter < 0 {
		in.Chapter = 0
	}
	in.UpdatedAt = time.Now()
	p := loadProgress()
	progMu.Lock()
	p[in.BookID] = in
	snapshot := make(map[string]Progress, len(p))
	for k, v := range p {
		snapshot[k] = v
	}
	progMu.Unlock()

	progWriteMu.Lock()
	defer progWriteMu.Unlock()
	if err := ensureDataDirs(); err != nil {
		return fmt.Errorf("books: save progress: %w", err)
	}
	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return fmt.Errorf("books: save progress: %w", err)
	}
	tmpFile, err := os.CreateTemp(dataRoot(), "progress-*.tmp")
	if err != nil {
		return fmt.Errorf("books: save progress: %w", err)
	}
	tmp := tmpFile.Name()
	defer os.Remove(tmp)
	if _, err := tmpFile.Write(data); err != nil {
		tmpFile.Close()
		return fmt.Errorf("books: save progress: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("books: save progress: %w", err)
	}
	if err := os.Rename(tmp, progressPath()); err != nil {
		return fmt.Errorf("books: save progress: %w", err)
	}
	return nil
}

// ResetProgress forgets every reading position.
func ResetProgress() error {
	progMu.Lock()
	prog = map[string]Progress{}
	progLoaded = true
	progMu.Unlock()
	err := os.Remove(progressPath())
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// ClearIndex drops the index and every cached cover. Book files are untouched.
func ClearIndex() error {
	idxMu.Lock()
	idx = map[string]Book{}
	idxLoaded = true
	idxMu.Unlock()
	if err := os.Remove(indexPath()); err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.RemoveAll(coversDir())
}

// ── scan ─────────────────────────────────────────────────────────────────

var (
	scanMu    sync.Mutex
	scanStats = ScanStats{}
)

// ScanStatus reports the current or last scan.
func ScanStatus() ScanStats {
	scanMu.Lock()
	defer scanMu.Unlock()
	out := scanStats
	out.Errors = append([]string(nil), scanStats.Errors...)
	return out
}

// StartScan runs a scan in the background. A second call while one is running
// is a no-op.
func StartScan() bool {
	scanMu.Lock()
	if scanStats.Running {
		scanMu.Unlock()
		return false
	}
	scanStats = ScanStats{Running: true, Started: time.Now()}
	scanMu.Unlock()
	go func() {
		_, _ = ScanNow(context.Background())
	}()
	return true
}

// ScanNow walks every source and rebuilds the index.
func ScanNow(ctx context.Context) (ScanStats, error) {
	cfg, err := Load()
	if err != nil {
		return ScanStats{}, err
	}
	old, err := LoadIndex()
	if err != nil {
		return ScanStats{}, err
	}
	if err := ensureDataDirs(); err != nil {
		return ScanStats{}, err
	}

	stats := ScanStats{Running: true, Started: time.Now()}
	next := make(map[string]Book, len(old))
	fails := make([]string, 0, 4)

	for _, src := range cfg.Sources {
		if ctx.Err() != nil {
			break
		}
		drv, err := newDriver(src)
		if err != nil {
			fails = append(fails, fmt.Sprintf("%s: %v", src.Name, err))
			continue
		}
		files, err := drv.List(ctx)
		if err != nil {
			fails = append(fails, fmt.Sprintf("%s: %v", src.Name, err))
			continue
		}
		for _, f := range files {
			if ctx.Err() != nil {
				break
			}
			format := FormatOf(f.Key)
			if format == "" {
				continue
			}
			stats.Scanned++
			id := BookID(src.ID, f.Key)
			book, existed := old[id]
			unchanged := existed && book.Size == f.Size && book.ModTime.Equal(f.ModTime)
			if unchanged {
				next[id] = book
				continue
			}
			parsed, err := buildBook(ctx, drv, src, f, format, id)
			parsed.ID = id
			parsed.SourceName = src.Name
			parsed.CoverV = book.CoverV
			if err != nil {
				parsed.Note = err.Error()
				fails = append(fails, fmt.Sprintf("%s: %v", f.Key, err))
			}
			if parsed.Cover {
				parsed.CoverV++
			}
			next[id] = parsed
			if existed {
				stats.Updated++
			} else {
				stats.Added++
			}
		}
	}

	for id := range old {
		if _, ok := next[id]; !ok {
			stats.Removed++
			removeCoverFiles(id)
		}
	}

	if err := saveIndex(next); err != nil {
		return stats, err
	}
	stats.Running = false
	stats.Finished = time.Now()
	if len(fails) > 6 {
		fails = fails[:6]
	}
	stats.Errors = fails

	scanMu.Lock()
	scanStats = stats
	scanMu.Unlock()
	return stats, nil
}

// buildBook opens one file and reads what the library needs from it.
func buildBook(ctx context.Context, drv driver, src Source, f fileInfo, format, id string) (Book, error) {
	parsed := parseFileName(path.Base(f.Key))
	b := Book{
		ID:       id,
		SourceID: src.ID,
		Key:      f.Key,
		Name:     path.Base(f.Key),
		Format:   format,
		Title:    parsed.Title,
		Author:   parsed.Author,
		Series:   parsed.Series,
		Volume:   parsed.Volume,
		Size:     f.Size,
		ModTime:  f.ModTime,
		Readable: format == FormatEPUB || format == FormatPDF || format == FormatCBZ || format == FormatTXT,
	}
	if format == FormatMOBI || format == FormatOther {
		b.Note = "浏览器无法直接渲染，只提供下载"
	}

	if format != FormatEPUB && format != FormatCBZ {
		return b, nil
	}
	if f.Size > maxParseBytes {
		b.Note = "文件过大，跳过元数据解析"
		return b, nil
	}

	local, cleanup, err := localCopy(ctx, drv, f)
	if err != nil {
		return b, err
	}
	defer cleanup()

	file, err := os.Open(local)
	if err != nil {
		return b, err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return b, err
	}
	zr, err := zip.NewReader(file, info.Size())
	if err != nil {
		file.Close()
		return b, fmt.Errorf("压缩包无法读取: %w", err)
	}
	defer file.Close()

	if format == FormatEPUB {
		meta, err := parseEPUB(zr)
		if err != nil {
			return b, fmt.Errorf("EPUB 解析失败: %w", err)
		}
		if meta.Title != "" {
			b.Title = meta.Title
		}
		b.Author = meta.Author
		b.Language = meta.Language
		b.Chapters = meta.Chapters
		b.Encrypted = meta.Encrypted
		if meta.Encrypted {
			b.Readable = false
			b.Note = "加密 EPUB，只提供下载"
		}
		if len(meta.CoverData) > 0 {
			if err := writeCover(b.ID, meta.CoverData, meta.CoverType); err == nil {
				b.Cover = true
			}
		}
		return b, nil
	}

	meta := parseCBZ(zr)
	if meta.Title != "" {
		b.Title = meta.Title
	}
	if meta.Series != "" {
		b.Series = meta.Series
	}
	if meta.Writer != "" {
		b.Author = meta.Writer
	}
	if meta.Volume > 0 {
		b.Volume = meta.Volume
	}
	b.PageCount = len(meta.Pages)
	if len(meta.Pages) == 0 {
		b.Readable = false
		b.Note = "压缩包里没有图片"
	}
	if len(meta.CoverData) > 0 {
		if err := writeCover(b.ID, meta.CoverData, meta.CoverType); err == nil {
			b.Cover = true
		}
	}
	return b, nil
}

// localCopy returns a path usable for random access. S3 objects are cached
// under the data directory, keyed by book id.
func localCopy(ctx context.Context, drv driver, f fileInfo) (string, func(), error) {
	if lp, ok := drv.(interface{ LocalPath(string) (string, bool) }); ok {
		if p, ok := lp.LocalPath(f.Key); ok {
			return p, func() {}, nil
		}
	}
	if err := ensureDataDirs(); err != nil {
		return "", func() {}, err
	}
	name := BookID("cache", f.Key) + filepath.Ext(f.Key)
	dest := filepath.Join(cacheDir(), name)
	info, err := os.Stat(dest)
	if err == nil && info.Size() == f.Size {
		return dest, func() {}, nil
	}
	rc, err := drv.Open(ctx, f.Key)
	if err != nil {
		return "", func() {}, err
	}
	defer rc.Close()
	tmp, err := os.CreateTemp(cacheDir(), ".fetch-*")
	if err != nil {
		return "", func() {}, err
	}
	tmpName := tmp.Name()
	if _, err := io.Copy(tmp, io.LimitReader(rc, maxParseBytes)); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return "", func() {}, err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return "", func() {}, err
	}
	if err := os.Rename(tmpName, dest); err != nil {
		os.Remove(tmpName)
		return "", func() {}, err
	}
	return dest, func() {}, nil
}

func writeCover(id string, data []byte, contentType string) error {
	if err := ensureDataDirs(); err != nil {
		return err
	}
	ext := ".jpg"
	switch contentType {
	case "image/png":
		ext = ".png"
	case "image/gif":
		ext = ".gif"
	case "image/webp":
		ext = ".webp"
	case "image/svg+xml":
		ext = ".svg"
	}
	removeCoverFiles(id)
	dest := filepath.Join(coversDir(), id+ext)
	if err := os.WriteFile(dest, data, 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(coversDir(), id+".type"), []byte(contentType), 0o644)
}

func removeCoverFiles(id string) {
	matches, err := filepath.Glob(filepath.Join(coversDir(), id+".*"))
	if err != nil {
		return
	}
	for _, m := range matches {
		os.Remove(m)
	}
}

// CoverPath returns the cached cover file and its content type.
func CoverPath(id string) (string, string, bool) {
	typeData, err := os.ReadFile(filepath.Join(coversDir(), id+".type"))
	if err != nil {
		return "", "", false
	}
	contentType := strings.TrimSpace(string(typeData))
	matches, err := filepath.Glob(filepath.Join(coversDir(), id+".*"))
	if err != nil {
		return "", "", false
	}
	for _, m := range matches {
		if strings.HasSuffix(m, ".type") {
			continue
		}
		return m, contentType, true
	}
	return "", "", false
}
