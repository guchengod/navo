package handlers

import (
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"flatnasgo-backend/config"
	"flatnasgo-backend/gallery"
	"flatnasgo-backend/storage"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	_ "golang.org/x/image/webp"
)

const (
	galleryUploadMaxBytes = 20 << 20
	gallerySourceListCap  = 1000
	galleryMediaTTL       = 12 * time.Hour
)

type gallerySourceRequest struct {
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
	Recursive bool     `json:"recursive"`
	Ignore    []string `json:"ignore"`
}

func (r gallerySourceRequest) apply(s *gallery.Source) {
	s.Name = r.Name
	s.Type = r.Type
	s.Root = r.Root
	s.Endpoint = r.Endpoint
	s.Region = r.Region
	s.Bucket = r.Bucket
	s.Prefix = r.Prefix
	if r.AccessKey != "" {
		s.AccessKey = r.AccessKey
	}
	s.PathStyle = r.PathStyle
	s.Writeable = r.Writeable
	s.Recursive = r.Recursive
	s.Ignore = r.Ignore
	if r.Secret != "" {
		s.Secret = r.Secret
	}
}

func galleryFail(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, gin.H{"error": message, "code": code})
}

func galleryMapError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, gallery.ErrNotFound):
		galleryFail(c, http.StatusNotFound, "not_found", "资源不存在")
	case errors.Is(err, gallery.ErrInvalidPath):
		galleryFail(c, http.StatusBadRequest, "invalid_path", "路径不合法")
	case errors.Is(err, gallery.ErrReadOnly):
		galleryFail(c, http.StatusForbidden, "source_readonly", "数据源是只读的")
	case errors.Is(err, gallery.ErrTooLarge):
		galleryFail(c, http.StatusRequestEntityTooLarge, "file_too_large", "文件过大")
	case errors.Is(err, gallery.ErrUnsupported):
		galleryFail(c, http.StatusUnsupportedMediaType, "unsupported_type", "不支持的格式")
	case errors.Is(err, gallery.ErrBadSignature):
		galleryFail(c, http.StatusForbidden, "bad_signature", "媒体链接已失效")
	default:
		galleryFail(c, http.StatusInternalServerError, "internal", err.Error())
	}
}

func galleryMediaURL(kind, sourceID, key string, width int) string {
	exp, sig := gallery.SignMedia(sourceID, key, galleryMediaTTL)
	q := url.Values{}
	q.Set("source", sourceID)
	q.Set("key", key)
	q.Set("exp", strconv.FormatInt(exp, 10))
	q.Set("sig", sig)
	if width > 0 {
		q.Set("w", strconv.Itoa(width))
	}
	return "/api/gallery/" + kind + "?" + q.Encode()
}

// galleryOrEmpty 把 nil 切片变成空切片，保证 JSON 里是 [] 而不是 null，
// 前端可直接当数组用（避免 tags.length 之类在 null 上崩溃）。
func galleryOrEmpty[T any](in []T) []T {
	if in == nil {
		return []T{}
	}
	return in
}

// GallerySourcesList returns sources without secrets.
func GallerySourcesList(c *gin.Context) {
	cfg, err := gallery.Load()
	if err != nil {
		galleryMapError(c, err)
		return
	}
	out := make([]gallery.Source, 0, len(cfg.Sources))
	for _, s := range cfg.Sources {
		out = append(out, s.Sanitized())
	}
	c.JSON(http.StatusOK, gin.H{"sources": out, "tags": galleryOrEmpty(cfg.Tags)})
}

func GallerySourceCreate(c *gin.Context) {
	var req gallerySourceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		galleryFail(c, http.StatusBadRequest, "invalid_json", "参数不合法")
		return
	}
	src := gallery.Source{ID: uuid.NewString()}
	req.apply(&src)
	if err := gallery.ValidateSource(&src); err != nil {
		galleryFail(c, http.StatusBadRequest, "invalid_source", err.Error())
		return
	}
	// Legacy save path: fold the full source into a shared profile + gallery
	// mount. New UI saves mounts directly via /api/storage/mounts.
	resolved, err := EnsureStorageMountForLegacy(storage.ComponentGallery, gallery.ResolvedFromSource(src))
	if err != nil {
		galleryFail(c, http.StatusBadRequest, "invalid_source", err.Error())
		return
	}
	c.JSON(http.StatusCreated, gin.H{"source": gallery.SourceFromResolved(resolved).Sanitized()})
}

func GallerySourceUpdate(c *gin.Context) {
	id := c.Param("id")
	var req gallerySourceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		galleryFail(c, http.StatusBadRequest, "invalid_json", "参数不合法")
		return
	}
	cfg, err := gallery.Load()
	if err != nil {
		galleryMapError(c, err)
		return
	}
	src, ok := gallery.FindSource(cfg, id)
	if !ok {
		galleryFail(c, http.StatusNotFound, "source_not_found", "数据源不存在")
		return
	}
	req.apply(&src)
	if err := gallery.ValidateSource(&src); err != nil {
		galleryFail(c, http.StatusBadRequest, "invalid_source", err.Error())
		return
	}
	resolved, err := EnsureStorageMountForLegacy(storage.ComponentGallery, gallery.ResolvedFromSource(src))
	if err != nil {
		galleryFail(c, http.StatusBadRequest, "invalid_source", err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"source": gallery.SourceFromResolved(resolved).Sanitized()})
}

func GallerySourceDelete(c *gin.Context) {
	id := c.Param("id")
	if err := storage.DeleteMount(id); err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			galleryFail(c, http.StatusNotFound, "not_found", "资源不存在")
			return
		}
		galleryMapError(c, err)
		return
	}
	_ = os.RemoveAll(filepath.Join(config.DataDir, "gallery-thumbs", id))
	c.Status(http.StatusNoContent)
}

func GallerySourceTest(c *gin.Context) {
	cfg, err := gallery.Load()
	if err != nil {
		galleryMapError(c, err)
		return
	}
	src, ok := gallery.FindSource(cfg, c.Param("id"))
	if !ok {
		galleryFail(c, http.StatusNotFound, "source_not_found", "数据源不存在")
		return
	}
	driver, err := gallery.DriverFor(src)
	if err != nil {
		galleryFail(c, http.StatusBadRequest, "driver_error", err.Error())
		return
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(c.Request.Context(), 12*time.Second)
	defer cancel()
	if err := driver.Test(ctx); err != nil {
		galleryFail(c, http.StatusBadGateway, "source_unreachable", err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "latencyMs": time.Since(start).Milliseconds()})
}

func GalleryTagsList(c *gin.Context) {
	cfg, err := gallery.Load()
	if err != nil {
		galleryMapError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"tags": galleryOrEmpty(cfg.Tags)})
}

type galleryTagRequest struct {
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Value    string `json:"value"`
	Carousel bool   `json:"carousel"`
}

func validateTag(t *gallery.Tag) error {
	t.Name = strings.TrimSpace(t.Name)
	t.Value = strings.TrimSpace(t.Value)
	if t.Name == "" || len(t.Name) > 40 {
		return errors.New("标签名长度需在 1 到 40 之间")
	}
	if t.Kind != "prefix" && t.Kind != "ext" {
		return errors.New("规则类型无效")
	}
	if t.Value == "" || len(t.Value) > 200 {
		return errors.New("规则值不能为空")
	}
	return nil
}

func GalleryTagCreate(c *gin.Context) {
	var req galleryTagRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		galleryFail(c, http.StatusBadRequest, "invalid_json", "参数不合法")
		return
	}
	tag := gallery.Tag{ID: uuid.NewString(), Name: req.Name, Kind: req.Kind, Value: req.Value, Carousel: req.Carousel}
	if err := validateTag(&tag); err != nil {
		galleryFail(c, http.StatusBadRequest, "invalid_tag", err.Error())
		return
	}
	if _, err := gallery.Update(func(cfg *gallery.Config) error {
		cfg.Tags = append(cfg.Tags, tag)
		return nil
	}); err != nil {
		galleryMapError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"tag": tag})
}

func GalleryTagUpdate(c *gin.Context) {
	id := c.Param("id")
	var req galleryTagRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		galleryFail(c, http.StatusBadRequest, "invalid_json", "参数不合法")
		return
	}
	var updated gallery.Tag
	_, err := gallery.Update(func(cfg *gallery.Config) error {
		for i := range cfg.Tags {
			if cfg.Tags[i].ID != id {
				continue
			}
			tag := gallery.Tag{ID: id, Name: req.Name, Kind: req.Kind, Value: req.Value, Carousel: req.Carousel}
			if err := validateTag(&tag); err != nil {
				return err
			}
			cfg.Tags[i] = tag
			updated = tag
			return nil
		}
		return gallery.ErrNotFound
	})
	if err != nil {
		if errors.Is(err, gallery.ErrNotFound) {
			galleryMapError(c, err)
			return
		}
		galleryFail(c, http.StatusBadRequest, "invalid_tag", err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"tag": updated})
}

func GalleryTagDelete(c *gin.Context) {
	id := c.Param("id")
	_, err := gallery.Update(func(cfg *gallery.Config) error {
		next := cfg.Tags[:0]
		found := false
		for _, t := range cfg.Tags {
			if t.ID == id {
				found = true
				continue
			}
			next = append(next, t)
		}
		if !found {
			return gallery.ErrNotFound
		}
		cfg.Tags = next
		return nil
	})
	if err != nil {
		galleryMapError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func galleryProbeDimensions(ctx context.Context, driver gallery.Driver, items []gallery.Item, max int) {
	n := 0
	for i := range items {
		if items[i].Kind != gallery.KindPhoto || items[i].Width > 0 {
			continue
		}
		if n >= max {
			return
		}
		n++
		rc, _, err := driver.Open(ctx, items[i].Key)
		if err != nil {
			continue
		}
		cfg, _, err := image.DecodeConfig(rc)
		rc.Close()
		if err == nil && cfg.Width > 0 && cfg.Height > 0 {
			items[i].Width = cfg.Width
			items[i].Height = cfg.Height
		}
	}
}

// GalleryList returns a page of media with signed thumbnail and file URLs.
// Without a source (or source=all) every configured source is merged into
// one aggregated, globally sorted list; each item carries its sourceId.
func GalleryList(c *gin.Context) {
	cfg, err := gallery.Load()
	if err != nil {
		galleryMapError(c, err)
		return
	}
	sourceID := c.Query("source")
	aggregate := sourceID == "" || sourceID == "all"
	var sources []gallery.Source
	if aggregate {
		sources = cfg.Sources
	} else {
		src, ok := gallery.FindSource(cfg, sourceID)
		if !ok {
			galleryFail(c, http.StatusNotFound, "source_not_found", "数据源不存在")
			return
		}
		sources = []gallery.Source{src}
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "24"))
	if limit < 1 || limit > 200 {
		limit = 24
	}
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if offset < 0 {
		offset = 0
	}
	var tagObj gallery.Tag
	hasTag := false
	if tagID := c.Query("tag"); tagID != "" {
		t, ok := gallery.FindTag(cfg, tagID)
		if !ok {
			galleryFail(c, http.StatusNotFound, "tag_not_found", "标签不存在")
			return
		}
		tagObj = t
		hasTag = true
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()
	type enrichedItem struct {
		item gallery.Item
		src  gallery.Source
	}
	var merged []enrichedItem
	drivers := map[string]gallery.Driver{}
	var firstErr error
	for _, src := range sources {
		driver, derr := gallery.DriverFor(src)
		if derr != nil {
			if !aggregate {
				galleryFail(c, http.StatusBadRequest, "driver_error", derr.Error())
				return
			}
			if firstErr == nil {
				firstErr = derr
			}
			continue
		}
		drivers[src.ID] = driver
		list, lerr := driver.List(ctx, "", gallerySourceListCap)
		if lerr != nil {
			if !aggregate {
				galleryMapError(c, lerr)
				return
			}
			if firstErr == nil {
				firstErr = lerr
			}
			continue
		}
		for _, it := range list {
			if hasTag && !gallery.MatchTag(tagObj, it.Key) {
				continue
			}
			merged = append(merged, enrichedItem{item: it, src: src})
		}
	}
	if len(merged) == 0 && firstErr != nil {
		galleryMapError(c, firstErr)
		return
	}
	switch c.Query("sort") {
	case "name":
		sort.Slice(merged, func(i, j int) bool {
			return strings.ToLower(merged[i].item.Name) < strings.ToLower(merged[j].item.Name)
		})
	case "mtime-asc":
		sort.Slice(merged, func(i, j int) bool { return merged[i].item.ModTime.Before(merged[j].item.ModTime) })
	default:
		sort.Slice(merged, func(i, j int) bool { return merged[i].item.ModTime.After(merged[j].item.ModTime) })
	}
	total := len(merged)
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	page := append([]enrichedItem(nil), merged[offset:end]...)
	// Probe dimensions for local sources in this page (shared budget).
	probeBudget := 48
	for _, src := range sources {
		if probeBudget <= 0 {
			break
		}
		if src.Type != gallery.TypeLocal {
			continue
		}
		driver := drivers[src.ID]
		if driver == nil {
			continue
		}
		var idxs []int
		sub := []gallery.Item{}
		for i, e := range page {
			if e.src.ID == src.ID {
				idxs = append(idxs, i)
				sub = append(sub, e.item)
			}
		}
		if len(sub) == 0 {
			continue
		}
		galleryProbeDimensions(ctx, driver, sub, probeBudget)
		probeBudget -= len(sub)
		for k, idx := range idxs {
			page[idx].item.Width = sub[k].Width
			page[idx].item.Height = sub[k].Height
		}
	}
	type listItem struct {
		Key        string    `json:"key"`
		Name       string    `json:"name"`
		Size       int64     `json:"size"`
		Mtime      time.Time `json:"mtime"`
		Kind       string    `json:"kind"`
		W          int       `json:"w,omitempty"`
		H          int       `json:"h,omitempty"`
		Thumb      string    `json:"thumb"`
		File       string    `json:"file"`
		SourceID   string    `json:"sourceId"`
		SourceName string    `json:"sourceName"`
	}
	out := make([]listItem, 0, len(page))
	for _, e := range page {
		it := e.item
		li := listItem{
			Key: it.Key, Name: it.Name, Size: it.Size, Mtime: it.ModTime,
			Kind: it.Kind, W: it.Width, H: it.Height,
			File:     galleryMediaURL("file", e.src.ID, it.Key, 0),
			SourceID: e.src.ID, SourceName: e.src.Name,
		}
		if it.Kind == gallery.KindPhoto {
			li.Thumb = galleryMediaURL("thumb", e.src.ID, it.Key, 440)
		}
		out = append(out, li)
	}
	firstSrc := gallery.Source{}
	if len(sources) > 0 {
		firstSrc = sources[0]
	}
	c.JSON(http.StatusOK, gin.H{
		"source":     firstSrc.Sanitized(),
		"items":      out,
		"total":      total,
		"offset":     offset,
		"nextOffset": end,
	})
}

func galleryVerifyQuery(c *gin.Context, sourceID, key string) bool {
	exp, err := strconv.ParseInt(c.Query("exp"), 10, 64)
	if err != nil || !gallery.VerifyMedia(sourceID, key, exp, c.Query("sig")) {
		galleryFail(c, http.StatusForbidden, "bad_signature", "媒体链接已失效")
		return false
	}
	return true
}

func GalleryThumb(c *gin.Context) {
	sourceID := c.Query("source")
	key := c.Query("key")
	if sourceID == "" || !gallery.ValidKey(key) || !galleryVerifyQuery(c, sourceID, key) {
		return
	}
	cfg, err := gallery.Load()
	if err != nil {
		galleryMapError(c, err)
		return
	}
	src, ok := gallery.FindSource(cfg, sourceID)
	if !ok {
		galleryFail(c, http.StatusNotFound, "source_not_found", "数据源不存在")
		return
	}
	driver, err := gallery.DriverFor(src)
	if err != nil {
		galleryMapError(c, err)
		return
	}
	width, _ := strconv.Atoi(c.DefaultQuery("w", "440"))
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()
	data, contentType, etag, err := gallery.Thumbnail(ctx, src, driver, key, width)
	if err != nil {
		galleryMapError(c, err)
		return
	}
	if c.GetHeader("If-None-Match") == etag {
		c.Status(http.StatusNotModified)
		return
	}
	c.Header("ETag", etag)
	c.Header("Cache-Control", "private, max-age=604800")
	c.Data(http.StatusOK, contentType, data)
}

func GalleryFile(c *gin.Context) {
	sourceID := c.Query("source")
	key := c.Query("key")
	if sourceID == "" || !gallery.ValidKey(key) || !galleryVerifyQuery(c, sourceID, key) {
		return
	}
	cfg, err := gallery.Load()
	if err != nil {
		galleryMapError(c, err)
		return
	}
	src, ok := gallery.FindSource(cfg, sourceID)
	if !ok {
		galleryFail(c, http.StatusNotFound, "source_not_found", "数据源不存在")
		return
	}
	driver, err := gallery.DriverFor(src)
	if err != nil {
		galleryMapError(c, err)
		return
	}
	item, err := driver.Stat(c.Request.Context(), key)
	if err != nil {
		galleryMapError(c, err)
		return
	}
	rc, size, err := driver.Open(c.Request.Context(), key)
	if err != nil {
		galleryMapError(c, err)
		return
	}
	defer rc.Close()
	contentType := mime.TypeByExtension(strings.ToLower(path.Ext(key)))
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	c.Header("Content-Type", contentType)
	c.Header("Content-Length", strconv.FormatInt(size, 10))
	c.Header("Content-Disposition", "inline; filename*=UTF-8''"+url.PathEscape(item.Name))
	c.Header("Cache-Control", "private, max-age=3600")
	c.Status(http.StatusOK)
	_, _ = io.Copy(c.Writer, rc)
}

func galleryUniqueKey(ctx context.Context, driver gallery.Driver, key string) (string, error) {
	if _, err := driver.Stat(ctx, key); errors.Is(err, gallery.ErrNotFound) {
		return key, nil
	} else if err != nil && !errors.Is(err, gallery.ErrUnsupported) {
		return "", err
	}
	ext := path.Ext(key)
	base := strings.TrimSuffix(key, ext)
	for i := 1; i <= 50; i++ {
		candidate := fmt.Sprintf("%s-%d%s", base, i, ext)
		_, err := driver.Stat(ctx, candidate)
		if errors.Is(err, gallery.ErrNotFound) {
			return candidate, nil
		}
		if err != nil && !errors.Is(err, gallery.ErrUnsupported) {
			return "", err
		}
	}
	return "", fmt.Errorf("gallery: too many files with the same name")
}

func galleryExtMatches(ext, contentType string) bool {
	switch ext {
	case ".jpg", ".jpeg":
		return contentType == "image/jpeg"
	case ".png":
		return contentType == "image/png"
	case ".gif":
		return contentType == "image/gif"
	case ".webp":
		return contentType == "image/webp"
	default:
		return false
	}
}

func gallerySniff(head []byte) string {
	if len(head) >= 12 && string(head[0:4]) == "RIFF" && string(head[8:12]) == "WEBP" {
		return "image/webp"
	}
	ct := http.DetectContentType(head)
	if i := strings.IndexByte(ct, ';'); i >= 0 {
		ct = ct[:i]
	}
	return ct
}

// GalleryUpload streams one image into a writeable source.
func GalleryUpload(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, galleryUploadMaxBytes+1<<20)
	if err := c.Request.ParseMultipartForm(8 << 20); err != nil {
		galleryFail(c, http.StatusBadRequest, "invalid_upload", "上传数据不合法或超过 20 MB")
		return
	}
	fileHeader, err := c.FormFile("file")
	if err != nil {
		galleryFail(c, http.StatusBadRequest, "missing_file", "缺少文件")
		return
	}
	if fileHeader.Size <= 0 || fileHeader.Size > galleryUploadMaxBytes {
		galleryFail(c, http.StatusRequestEntityTooLarge, "file_too_large", "单张不能超过 20 MB")
		return
	}
	cfg, err := gallery.Load()
	if err != nil {
		galleryMapError(c, err)
		return
	}
	src, ok := gallery.FindSource(cfg, c.PostForm("source"))
	if !ok {
		galleryFail(c, http.StatusNotFound, "source_not_found", "数据源不存在")
		return
	}
	if !src.Writeable {
		galleryFail(c, http.StatusForbidden, "source_readonly", "数据源是只读的")
		return
	}
	name := gallery.SanitizeName(fileHeader.Filename)
	ext := strings.ToLower(path.Ext(name))
	if ext == "" || !gallery.IsUploadExt(ext) {
		galleryFail(c, http.StatusUnsupportedMediaType, "unsupported_type", "只支持 JPG、PNG、WebP、GIF")
		return
	}
	f, err := fileHeader.Open()
	if err != nil {
		galleryFail(c, http.StatusBadRequest, "invalid_upload", "无法读取文件")
		return
	}
	defer f.Close()
	head := make([]byte, 512)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	contentType := gallerySniff(head)
	switch contentType {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
	default:
		galleryFail(c, http.StatusUnsupportedMediaType, "unsupported_type", "只支持 JPG、PNG、WebP、GIF")
		return
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		galleryFail(c, http.StatusBadRequest, "invalid_upload", "无法读取文件")
		return
	}
	prefix := strings.TrimSpace(c.PostForm("prefix"))
	if len(prefix) > 300 {
		galleryFail(c, http.StatusBadRequest, "invalid_prefix", "目标目录过长")
		return
	}
	if prefix != "" {
		cleaned := path.Clean(strings.ReplaceAll(prefix, "\\", "/"))
		if cleaned == "." {
			prefix = ""
		} else if cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
			galleryFail(c, http.StatusBadRequest, "invalid_prefix", "目标目录不合法")
			return
		} else {
			prefix = cleaned
		}
	}
	if !galleryExtMatches(ext, contentType) {
		galleryFail(c, http.StatusUnsupportedMediaType, "unsupported_type", "文件内容与扩展名不一致")
		return
	}
	key := gallery.JoinKey(prefix, name)
	if src.Type == gallery.TypeS3 {
		key = gallery.JoinKey(src.Prefix, key)
	}
	driver, err := gallery.DriverFor(src)
	if err != nil {
		galleryMapError(c, err)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Minute)
	defer cancel()
	key, err = galleryUniqueKey(ctx, driver, key)
	if err != nil {
		galleryMapError(c, err)
		return
	}
	if err := driver.Put(ctx, key, f, fileHeader.Size, contentType); err != nil {
		galleryMapError(c, err)
		return
	}
	item, err := driver.Stat(ctx, key)
	if err != nil {
		galleryMapError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{
		"item": gin.H{
			"key": item.Key, "name": item.Name, "size": item.Size, "mtime": item.ModTime,
			"kind": item.Kind, "thumb": galleryMediaURL("thumb", src.ID, item.Key, 440),
			"file": galleryMediaURL("file", src.ID, item.Key, 0),
		},
	})
}
