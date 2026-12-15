package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"flatnasgo-backend/books"
	"flatnasgo-backend/gallery"
	"flatnasgo-backend/storage"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	booksMediaTTL     = 12 * time.Hour
	booksListLimitMax = 200
)

type booksSourceRequest struct {
	Name      string   `json:"name"`
	Type      string   `json:"type"`
	Root      string   `json:"root"`
	Endpoint  string   `json:"endpoint"`
	Region    string   `json:"region"`
	Bucket    string   `json:"bucket"`
	Prefix    string   `json:"prefix"`
	AccessKey string   `json:"accessKey"`
	Secret    string   `json:"secret"`
	PathStyle bool     `json:"pathStyle"`
	Writeable bool     `json:"writeable"`
	Ignore    []string `json:"ignore"`
}

func (r booksSourceRequest) apply(s *books.Source) {
	s.Name = r.Name
	s.Type = r.Type
	s.Root = r.Root
	s.Endpoint = r.Endpoint
	s.Region = r.Region
	s.Bucket = r.Bucket
	s.Prefix = r.Prefix
	s.PathStyle = r.PathStyle
	s.Writeable = r.Writeable
	s.Ignore = r.Ignore
	if r.AccessKey != "" {
		s.AccessKey = r.AccessKey
	}
	if r.Secret != "" {
		s.Secret = r.Secret
	}
}

func booksFail(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, gin.H{"error": message, "code": code})
}

func booksMapError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, books.ErrNotFound):
		booksFail(c, http.StatusNotFound, "not_found", "资源不存在")
	case errors.Is(err, books.ErrInvalidPath):
		booksFail(c, http.StatusBadRequest, "invalid_path", "路径不合法")
	case errors.Is(err, books.ErrUnsupported):
		booksFail(c, http.StatusUnsupportedMediaType, "unsupported", "这个格式无法在浏览器里打开")
	case errors.Is(err, books.ErrReadOnly):
		booksFail(c, http.StatusForbidden, "source_readonly", "数据源是只读的")
	case errors.Is(err, books.ErrTooLarge):
		booksFail(c, http.StatusRequestEntityTooLarge, "too_large", "文件过大")
	case errors.Is(err, books.ErrNoSource):
		booksFail(c, http.StatusBadRequest, "no_source", "还没有可用的数据源")
	default:
		booksFail(c, http.StatusInternalServerError, "internal", err.Error())
	}
}

// booksMediaURL signs one artefact of one book. Images and iframes cannot send
// an Authorization header, so access rides on the signature instead.
func booksMediaURL(bookID, key string) string {
	exp, sig := gallery.SignMedia(bookID, key, booksMediaTTL)
	q := url.Values{}
	q.Set("book", bookID)
	q.Set("key", key)
	q.Set("exp", strconv.FormatInt(exp, 10))
	q.Set("sig", sig)
	return "/api/books/media?" + q.Encode()
}

// BooksLinks are the ready-to-use URLs the frontend places in src attributes.
type BooksLinks struct {
	Cover    string   `json:"cover,omitempty"`
	File     string   `json:"file"`
	Text     string   `json:"text,omitempty"`
	Chapters []string `json:"chapters,omitempty"`
	Pages    []string `json:"pages,omitempty"`
}

func linksFor(b books.Book) BooksLinks {
	out := BooksLinks{File: booksMediaURL(b.ID, "file")}
	if b.Cover {
		out.Cover = booksMediaURL(b.ID, "cover") + "&v=" + strconv.Itoa(b.CoverV)
	}
	switch b.Format {
	case books.FormatEPUB:
		if len(b.Chapters) > 0 {
			out.Chapters = make([]string, 0, len(b.Chapters))
			for i := range b.Chapters {
				out.Chapters = append(out.Chapters, booksMediaURL(b.ID, "chapter/"+strconv.Itoa(i)))
			}
		}
	case books.FormatCBZ:
		if b.PageCount > 0 {
			out.Pages = make([]string, 0, b.PageCount)
			for i := 0; i < b.PageCount; i++ {
				out.Pages = append(out.Pages, booksMediaURL(b.ID, "page/"+strconv.Itoa(i)))
			}
		}
	case books.FormatTXT:
		out.Text = booksMediaURL(b.ID, "text")
	}
	return out
}

func bookWithLinks(b books.Book) gin.H {
	return gin.H{"book": b, "links": linksFor(b)}
}

const booksShelfLimit = 6

// shelfBooks picks the books shown on the dashboard shelf: the most recently
// read books first, then the newest library additions, up to six in total.
func shelfBooks(reading, recent []books.Book) []books.Book {
	shelf := make([]books.Book, 0, booksShelfLimit)
	seen := make(map[string]struct{}, booksShelfLimit)
	for _, list := range [][]books.Book{reading, recent} {
		for _, b := range list {
			if len(shelf) >= booksShelfLimit {
				return shelf
			}
			if _, dup := seen[b.ID]; dup {
				continue
			}
			seen[b.ID] = struct{}{}
			shelf = append(shelf, b)
		}
	}
	return shelf
}

// BooksSummary feeds the dashboard widget: continue reading, counts, recent.
func BooksSummary(c *gin.Context) {
	cfg, err := books.Load()
	if err != nil {
		booksMapError(c, err)
		return
	}
	list, err := books.ListBooks()
	if err != nil {
		booksMapError(c, err)
		return
	}
	stats := books.StatsOf(list)
	progress := books.AllProgress()

	reading := make([]books.Book, 0, 1)
	for id := range progress {
		if b, err := books.GetBook(id); err == nil {
			reading = append(reading, b)
		}
	}
	sort.SliceStable(reading, func(i, j int) bool {
		return progress[reading[i].ID].UpdatedAt.After(progress[reading[j].ID].UpdatedAt)
	})
	stats.Reading = len(reading)

	recent := append([]books.Book(nil), list...)
	sort.SliceStable(recent, func(i, j int) bool { return recent[i].ModTime.After(recent[j].ModTime) })
	if len(recent) > 8 {
		recent = recent[:8]
	}

	sources := make([]books.Source, 0, len(cfg.Sources))
	for _, s := range cfg.Sources {
		sources = append(sources, s.Sanitized())
	}

	current := gin.H{}
	if len(reading) > 0 {
		b := reading[0]
		current = gin.H{
			"book":     b,
			"links":    linksFor(b),
			"progress": progress[b.ID],
		}
	}

	shelf := make([]gin.H, 0, booksShelfLimit)
	for _, b := range shelfBooks(reading, recent) {
		entry := gin.H{"book": b, "links": linksFor(b)}
		if p, ok := progress[b.ID]; ok {
			entry["progress"] = p
		}
		shelf = append(shelf, entry)
	}

	c.JSON(http.StatusOK, gin.H{
		"stats":   stats,
		"current": current,
		"shelf":   shelf,
		"recent":  recent,
		"sources": sources,
		"scan":    books.ScanStatus(),
		"config":  cfg.Settings,
	})
}

// BooksList returns the filtered library for the panel.
func BooksList(c *gin.Context) {
	list, err := books.ListBooks()
	if err != nil {
		booksMapError(c, err)
		return
	}
	progress := books.AllProgress()
	query := strings.ToLower(strings.TrimSpace(c.Query("query")))
	filter := strings.TrimSpace(c.Query("filter"))
	format := strings.ToLower(strings.TrimSpace(c.Query("format")))
	sourceID := strings.TrimSpace(c.Query("source"))

	filtered := make([]books.Book, 0, len(list))
	for _, b := range list {
		if format != "" && b.Format != format {
			continue
		}
		if sourceID != "" && b.SourceID != sourceID {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(b.Title+" "+b.Author+" "+b.Series+" "+b.Name), query) {
			continue
		}
		switch filter {
		case "reading":
			if _, ok := progress[b.ID]; !ok {
				continue
			}
		case "unread":
			if _, ok := progress[b.ID]; ok {
				continue
			}
		case "readable":
			if !b.Readable {
				continue
			}
		}
		filtered = append(filtered, b)
	}

	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "60"))
	if limit <= 0 || limit > booksListLimitMax {
		limit = booksListLimitMax
	}
	if offset < 0 {
		offset = 0
	}
	total := len(filtered)
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	page := make([]gin.H, 0, end-offset)
	for _, b := range filtered[offset:end] {
		entry := bookWithLinks(b)
		if p, ok := progress[b.ID]; ok {
			entry["progress"] = p
		}
		page = append(page, entry)
	}

	c.JSON(http.StatusOK, gin.H{
		"items":  page,
		"total":  total,
		"offset": offset,
		"next":   end,
		"stats":  books.StatsOf(list),
	})
}

// BooksGet returns one book with its signed links.
func BooksGet(c *gin.Context) {
	b, err := books.GetBook(c.Param("id"))
	if err != nil {
		booksMapError(c, err)
		return
	}
	out := bookWithLinks(b)
	if p, ok := books.ProgressOf(b.ID); ok {
		out["progress"] = p
	}
	c.JSON(http.StatusOK, out)
}

type booksProgressRequest struct {
	Chapter int     `json:"chapter"`
	Percent float64 `json:"percent"`
	Offset  float64 `json:"offset"`
	Locator string  `json:"locator"`
}

// BooksSaveProgress stores where a reader stopped.
func BooksSaveProgress(c *gin.Context) {
	id := c.Param("id")
	if _, err := books.GetBook(id); err != nil {
		booksMapError(c, err)
		return
	}
	var req booksProgressRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		booksFail(c, http.StatusBadRequest, "invalid_json", "参数不合法")
		return
	}
	p := books.Progress{
		BookID:  id,
		Chapter: req.Chapter,
		Percent: req.Percent,
		Offset:  req.Offset,
		Locator: req.Locator,
	}
	if err := books.SaveProgress(p); err != nil {
		booksMapError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"progress": p})
}

// BooksScanStart kicks off a background scan.
func BooksScanStart(c *gin.Context) {
	started := books.StartScan()
	c.JSON(http.StatusAccepted, gin.H{"started": started, "scan": books.ScanStatus()})
}

// BooksScanStatus reports scan progress.
func BooksScanStatus(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"scan": books.ScanStatus()})
}

// BooksSourcesList returns sources without secrets.
func BooksSourcesList(c *gin.Context) {
	cfg, err := books.Load()
	if err != nil {
		booksMapError(c, err)
		return
	}
	out := make([]books.Source, 0, len(cfg.Sources))
	for _, s := range cfg.Sources {
		out = append(out, s.Sanitized())
	}
	c.JSON(http.StatusOK, gin.H{"sources": out, "settings": cfg.Settings})
}

// BooksSourceCreate adds one storage location.
func BooksSourceCreate(c *gin.Context) {
	var req booksSourceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		booksFail(c, http.StatusBadRequest, "invalid_json", "参数不合法")
		return
	}
	src := books.Source{ID: uuid.NewString()}
	req.apply(&src)
	if err := books.ValidateSource(&src); err != nil {
		booksFail(c, http.StatusBadRequest, "invalid_source", err.Error())
		return
	}
	// Legacy save path: fold the full source into a shared profile + books
	// mount. New UI saves mounts directly via /api/storage/mounts.
	resolved, err := EnsureStorageMountForLegacy(storage.ComponentBooks, books.ResolvedFromSource(src))
	if err != nil {
		booksFail(c, http.StatusBadRequest, "invalid_source", err.Error())
		return
	}
	c.JSON(http.StatusCreated, gin.H{"source": books.SourceFromResolved(resolved).Sanitized()})
}

// BooksSourceUpdate edits one storage location.
func BooksSourceUpdate(c *gin.Context) {
	id := c.Param("id")
	var req booksSourceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		booksFail(c, http.StatusBadRequest, "invalid_json", "参数不合法")
		return
	}
	cfg, err := books.Load()
	if err != nil {
		booksMapError(c, err)
		return
	}
	src, ok := books.FindSource(cfg, id)
	if !ok {
		booksFail(c, http.StatusNotFound, "source_not_found", "数据源不存在")
		return
	}
	req.apply(&src)
	if err := books.ValidateSource(&src); err != nil {
		booksFail(c, http.StatusBadRequest, "invalid_source", err.Error())
		return
	}
	resolved, err := EnsureStorageMountForLegacy(storage.ComponentBooks, books.ResolvedFromSource(src))
	if err != nil {
		booksFail(c, http.StatusBadRequest, "invalid_source", err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"source": books.SourceFromResolved(resolved).Sanitized()})
}

// BooksSourceDelete drops a source and its indexed books.
func BooksSourceDelete(c *gin.Context) {
	id := c.Param("id")
	if err := storage.DeleteMount(id); err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			booksFail(c, http.StatusNotFound, "not_found", "资源不存在")
			return
		}
		booksMapError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// BooksSourceTest checks reachability without scanning.
func BooksSourceTest(c *gin.Context) {
	cfg, err := books.Load()
	if err != nil {
		booksMapError(c, err)
		return
	}
	src, ok := books.FindSource(cfg, c.Param("id"))
	if !ok {
		booksFail(c, http.StatusNotFound, "source_not_found", "数据源不存在")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 12*time.Second)
	defer cancel()
	start := time.Now()
	if err := books.TestSource(ctx, src); err != nil {
		booksFail(c, http.StatusBadGateway, "source_unreachable", err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "latencyMs": time.Since(start).Milliseconds()})
}

type booksSettingsRequest struct {
	MaxUploadMB    *int     `json:"maxUploadMB"`
	FontSize       *int     `json:"fontSize"`
	LineHeight     *float64 `json:"lineHeight"`
	ResumeProgress *bool    `json:"resumeProgress"`
	AllowedUpload  *bool    `json:"allowedUpload"`
}

// BooksUpdateSettings writes reader and ingest defaults.
func BooksUpdateSettings(c *gin.Context) {
	var req booksSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		booksFail(c, http.StatusBadRequest, "invalid_json", "参数不合法")
		return
	}
	cfg, err := books.Update(func(cfg *books.Config) error {
		if req.MaxUploadMB != nil {
			cfg.Settings.MaxUploadMB = *req.MaxUploadMB
		}
		if req.FontSize != nil {
			cfg.Settings.FontSize = *req.FontSize
		}
		if req.LineHeight != nil {
			cfg.Settings.LineHeight = *req.LineHeight
		}
		if req.ResumeProgress != nil {
			cfg.Settings.ResumeProgress = *req.ResumeProgress
		}
		if req.AllowedUpload != nil {
			cfg.Settings.AllowedUpload = *req.AllowedUpload
		}
		return nil
	})
	if err != nil {
		booksMapError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"settings": cfg.Settings})
}

// BooksClearIndex forgets the index; book files stay on disk.
func BooksClearIndex(c *gin.Context) {
	if err := books.ClearIndex(); err != nil {
		booksMapError(c, err)
		return
	}
	if err := books.ResetProgress(); err != nil {
		booksMapError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// BooksUpload stores one file into the first writable source.
func BooksUpload(c *gin.Context) {
	cfg, err := books.Load()
	if err != nil {
		booksMapError(c, err)
		return
	}
	if !cfg.Settings.AllowedUpload {
		booksFail(c, http.StatusForbidden, "upload_disabled", "上传已关闭")
		return
	}
	var target *books.Source
	for i := range cfg.Sources {
		if cfg.Sources[i].IsDefault && cfg.Sources[i].Writeable {
			target = &cfg.Sources[i]
			break
		}
	}
	if target == nil {
		for i := range cfg.Sources {
			if cfg.Sources[i].Writeable {
				target = &cfg.Sources[i]
				break
			}
		}
	}
	if target == nil {
		booksMapError(c, books.ErrNoSource)
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, int64(cfg.Settings.MaxUploadMB)<<20)
	header, err := c.FormFile("file")
	if err != nil {
		booksFail(c, http.StatusBadRequest, "invalid_upload", "没有收到文件")
		return
	}
	if books.FormatOf(header.Filename) == "" {
		booksFail(c, http.StatusUnsupportedMediaType, "unsupported", "不支持的格式")
		return
	}
	name := sanitizeUploadName(header.Filename)
	file, openErr := header.Open()
	if openErr != nil {
		booksFail(c, http.StatusBadRequest, "invalid_upload", "无法读取上传内容")
		return
	}
	defer file.Close()
	if err := books.SaveUpload(c.Request.Context(), *target, name, file, header.Size); err != nil {
		switch {
		case errors.Is(err, books.ErrTooLarge):
			booksMapError(c, err)
		default:
			booksMapError(c, err)
		}
		return
	}
	books.StartScan()
	c.JSON(http.StatusCreated, gin.H{"name": name})
}

func sanitizeUploadName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	cleaned := strings.Map(func(r rune) rune {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|', 0:
			return '-'
		}
		return r
	}, name)
	cleaned = strings.TrimSpace(cleaned)
	if cleaned == "" || cleaned == "." || cleaned == ".." {
		cleaned = "book.epub"
	}
	return cleaned
}

// BooksMedia serves signed artefacts: covers, chapter documents, comic pages,
// in-book resources and the raw file with Range support.
func BooksMedia(c *gin.Context) {
	bookID := c.Query("book")
	key := c.Query("key")
	exp, err := strconv.ParseInt(c.Query("exp"), 10, 64)
	if err != nil || bookID == "" || key == "" || !gallery.VerifyMedia(bookID, key, exp, c.Query("sig")) {
		booksFail(c, http.StatusForbidden, "bad_signature", "链接已失效")
		return
	}
	b, err := books.GetBook(bookID)
	if err != nil {
		booksMapError(c, err)
		return
	}

	switch {
	case key == "cover":
		file, contentType, ok := books.CoverPath(bookID)
		if !ok {
			booksMapError(c, books.ErrNotFound)
			return
		}
		c.Header("Cache-Control", "private, max-age=86400, immutable")
		c.File(file)
		_ = contentType
	case key == "file":
		serveBookFile(c, b, true)
	case key == "text":
		text, err := books.TextContent(c.Request.Context(), b)
		if err != nil {
			booksMapError(c, err)
			return
		}
		c.Data(http.StatusOK, "text/plain; charset=utf-8", []byte(text))
	case strings.HasPrefix(key, "chapter/"):
		idx, convErr := strconv.Atoi(strings.TrimPrefix(key, "chapter/"))
		if convErr != nil {
			booksFail(c, http.StatusBadRequest, "invalid_chapter", "章节参数不合法")
			return
		}
		cfg, cfgErr := books.Load()
		if cfgErr != nil {
			booksMapError(c, cfgErr)
			return
		}
		origin := requestOrigin(c)
		doc, err := books.ChapterHTML(c.Request.Context(), b, idx, books.ReaderOptions{
			Origin:     origin,
			Sign:       func(k string) string { return booksMediaURL(bookID, k) },
			FontSize:   cfg.Settings.FontSize,
			LineHeight: cfg.Settings.LineHeight,
			Theme:      c.DefaultQuery("theme", "light"),
		})
		if err != nil {
			booksMapError(c, err)
			return
		}
		// Serve as HTML: the browser's forgiving parser accepts the sanitized markup,
		// while the iframe sandbox and the document's own meta CSP keep scripts out.
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(doc))
	case strings.HasPrefix(key, "page/"):
		idx, convErr := strconv.Atoi(strings.TrimPrefix(key, "page/"))
		if convErr != nil {
			booksFail(c, http.StatusBadRequest, "invalid_page", "页码不合法")
			return
		}
		data, contentType, err := books.PageBytes(c.Request.Context(), b, idx)
		if err != nil {
			booksMapError(c, err)
			return
		}
		c.Header("Cache-Control", "private, max-age=86400, immutable")
		c.Data(http.StatusOK, contentType, data)
	case strings.HasPrefix(key, "res/"):
		resPath := strings.TrimPrefix(key, "res/")
		data, contentType, err := books.ResourceBytes(c.Request.Context(), b, resPath)
		if err != nil {
			booksMapError(c, err)
			return
		}
		if strings.HasPrefix(contentType, "text/css") {
			data = books.RewriteCSS(resPath, data, func(k string) string { return booksMediaURL(bookID, k) })
		}
		c.Header("Cache-Control", "private, max-age=86400, immutable")
		c.Data(http.StatusOK, contentType, data)
	default:
		booksFail(c, http.StatusNotFound, "unknown_key", "未知资源")
	}
}

func requestOrigin(c *gin.Context) string {
	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	if proto := c.GetHeader("X-Forwarded-Proto"); proto != "" {
		scheme = proto
	}
	return scheme + "://" + c.Request.Host
}

// serveBookFile streams the original file with HTTP Range support so the
// browser's PDF viewer can seek without downloading everything.
func serveBookFile(c *gin.Context, b books.Book, inline bool) {
	ctx := c.Request.Context()
	size, modTime, err := books.BookSize(ctx, b)
	if err != nil {
		booksMapError(c, err)
		return
	}
	contentType := books.ContentTypeOfName(b.Name)
	if inline && b.Format == books.FormatPDF {
		contentType = "application/pdf"
	}
	disposition := "attachment"
	if inline {
		disposition = "inline"
	}
	c.Header("Content-Type", contentType)
	c.Header("Accept-Ranges", "bytes")
	c.Header("Content-Disposition", fmt.Sprintf(`%s; filename="%s"`, disposition, url.PathEscape(b.Name)))
	c.Header("ETag", fmt.Sprintf(`"%x-%x"`, size, modTime.UnixNano()))
	c.Header("Last-Modified", modTime.UTC().Format(http.TimeFormat))

	if c.Request.Method == http.MethodHead {
		c.Header("Content-Length", strconv.FormatInt(size, 10))
		c.Status(http.StatusOK)
		return
	}

	start, length := int64(0), size
	status := http.StatusOK
	if rangeHeader := c.GetHeader("Range"); rangeHeader != "" {
		s, e, ok := parseByteRange(rangeHeader, size)
		if !ok {
			c.Header("Content-Range", fmt.Sprintf("bytes */%d", size))
			c.Status(http.StatusRequestedRangeNotSatisfiable)
			return
		}
		start, length = s, e-s+1
		status = http.StatusPartialContent
		c.Header("Content-Range", fmt.Sprintf("bytes %d-%d/%d", s, e, size))
	}
	rc, err := books.OpenBookRange(ctx, b, start, length)
	if err != nil {
		booksMapError(c, err)
		return
	}
	defer rc.Close()
	c.Header("Content-Length", strconv.FormatInt(length, 10))
	c.Status(status)
	if _, err := copyN(c.Writer, rc, length); err != nil {
		return
	}
}

func copyN(w http.ResponseWriter, r interface{ Read([]byte) (int, error) }, n int64) (int64, error) {
	buf := make([]byte, 32<<10)
	var written int64
	for written < n {
		chunk := int64(len(buf))
		if remaining := n - written; remaining < chunk {
			chunk = remaining
		}
		read, err := r.Read(buf[:chunk])
		if read > 0 {
			if _, werr := w.Write(buf[:read]); werr != nil {
				return written, werr
			}
			written += int64(read)
		}
		if err != nil {
			if written >= n {
				return written, nil
			}
			return written, err
		}
	}
	return written, nil
}

// parseByteRange understands a single "bytes=start-end" range. Multi-range
// requests are answered with the first range, which browsers do not use for
// PDFs anyway.
func parseByteRange(header string, size int64) (int64, int64, bool) {
	if !strings.HasPrefix(header, "bytes=") || size <= 0 {
		return 0, 0, false
	}
	spec := strings.TrimSpace(strings.TrimPrefix(header, "bytes="))
	if i := strings.IndexByte(spec, ','); i >= 0 {
		spec = strings.TrimSpace(spec[:i])
	}
	dash := strings.IndexByte(spec, '-')
	if dash < 0 {
		return 0, 0, false
	}
	startPart := strings.TrimSpace(spec[:dash])
	endPart := strings.TrimSpace(spec[dash+1:])
	var start, end int64
	switch {
	case startPart == "" && endPart != "":
		n, err := strconv.ParseInt(endPart, 10, 64)
		if err != nil || n <= 0 {
			return 0, 0, false
		}
		if n > size {
			n = size
		}
		return size - n, size - 1, true
	case startPart != "":
		n, err := strconv.ParseInt(startPart, 10, 64)
		if err != nil || n < 0 || n >= size {
			return 0, 0, false
		}
		start = n
		if endPart == "" {
			end = size - 1
		} else {
			m, err := strconv.ParseInt(endPart, 10, 64)
			if err != nil || m < start {
				return 0, 0, false
			}
			end = m
			if end >= size {
				end = size - 1
			}
		}
		return start, end, true
	}
	return 0, 0, false
}
