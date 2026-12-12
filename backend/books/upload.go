package books

import (
	"context"
	"io"
	"path"
	"regexp"
	"strings"
)

// TestSource checks that a source is reachable without walking every file.
func TestSource(ctx context.Context, src Source) error {
	drv, err := newDriver(src)
	if err != nil {
		return err
	}
	return drv.Test(ctx)
}

// SaveUpload writes one uploaded file into the source under name.
func SaveUpload(ctx context.Context, src Source, name string, r io.Reader, size int64) error {
	if !src.Writeable {
		return ErrReadOnly
	}
	format := FormatOf(name)
	if format == "" {
		return ErrUnsupported
	}
	if size > maxParseBytes {
		return ErrTooLarge
	}
	drv, err := newDriver(src)
	if err != nil {
		return err
	}
	key := strings.TrimPrefix(path.Clean(name), "/")
	contentType := ContentTypeOfName(name)
	return drv.Put(ctx, key, io.LimitReader(r, size), size, contentType)
}

// ContentTypeOfName is the browser-facing type for a stored file.
func ContentTypeOfName(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".epub":
		return "application/epub+zip"
	case ".pdf":
		return "application/pdf"
	case ".cbz":
		return "application/vnd.comicbook+zip"
	case ".txt":
		return "text/plain; charset=utf-8"
	case ".fb2":
		return "application/x-fictionbook+xml"
	case ".mobi", ".azw3":
		return "application/octet-stream"
	default:
		return "application/octet-stream"
	}
}

var cssURLPattern = regexp.MustCompile(`url\(\s*(['"]?)([^'")]+)(['"]?)\s*\)`)

// RewriteCSS points every url() inside a stylesheet at a signed resource URL,
// resolved relative to the stylesheet's own location inside the book.
func RewriteCSS(cssPath string, data []byte, sign func(key string) string) []byte {
	base := path.Dir(cssPath)
	return cssURLPattern.ReplaceAllFunc(data, func(match []byte) []byte {
		sub := cssURLPattern.FindSubmatch(match)
		if len(sub) < 3 {
			return match
		}
		ref := strings.TrimSpace(string(sub[2]))
		if ref == "" || strings.HasPrefix(ref, "data:") || strings.Contains(ref, "://") {
			return match
		}
		full := joinZipPath(base, ref)
		return []byte("url(\"" + sign("res/"+full) + "\")")
	})
}
