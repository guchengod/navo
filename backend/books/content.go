package books

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"html"
	"io"
	"os"
	"path"
	"strings"
	"time"

	xhtml "golang.org/x/net/html"
)

// ReaderOptions carries what the reader needs to turn a chapter into a
// self-contained document. Sign issues absolute URLs for in-book resources.
type ReaderOptions struct {
	Origin     string
	Sign       func(key string) string
	FontSize   int
	LineHeight float64
	Theme      string
}

// openZip delivers a zip reader for the book, plus a cleanup function.
func openZip(ctx context.Context, b Book) (*zip.Reader, func(), error) {
	cfg, err := Load()
	if err != nil {
		return nil, func() {}, err
	}
	src, ok := FindSource(cfg, b.SourceID)
	if !ok {
		return nil, func() {}, ErrNoSource
	}
	drv, err := newDriver(src)
	if err != nil {
		return nil, func() {}, err
	}
	local, cleanupLocal, err := localCopy(ctx, drv, fileInfo{Key: b.Key, Size: b.Size, ModTime: b.ModTime})
	if err != nil {
		return nil, func() {}, err
	}
	file, err := os.Open(local)
	if err != nil {
		cleanupLocal()
		return nil, func() {}, err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		cleanupLocal()
		return nil, func() {}, err
	}
	zr, err := zip.NewReader(file, info.Size())
	if err != nil {
		file.Close()
		cleanupLocal()
		return nil, func() {}, err
	}
	return zr, func() { file.Close(); cleanupLocal() }, nil
}

func zipEntry(zr *zip.Reader, name string) *zip.File {
	name = strings.TrimPrefix(name, "/")
	for _, f := range zr.File {
		if f.Name == name {
			return f
		}
	}
	return nil
}

// ResourceBytes reads one in-book resource (image, stylesheet, font).
func ResourceBytes(ctx context.Context, b Book, resPath string) ([]byte, string, error) {
	zr, cleanup, err := openZip(ctx, b)
	if err != nil {
		return nil, "", err
	}
	defer cleanup()
	f := zipEntry(zr, cleanRelPath(resPath))
	if f == nil {
		return nil, "", ErrNotFound
	}
	rc, err := f.Open()
	if err != nil {
		return nil, "", err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, 32<<20))
	if err != nil {
		return nil, "", err
	}
	return data, contentTypeOf(f.Name), nil
}

func contentTypeOf(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".png":
		return "image/png"
	case ".gif":
		return "image/gif"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml"
	case ".css":
		return "text/css; charset=utf-8"
	case ".otf":
		return "font/otf"
	case ".ttf":
		return "font/ttf"
	case ".woff":
		return "font/woff"
	case ".woff2":
		return "font/woff2"
	case ".xhtml", ".html", ".htm":
		return "application/xhtml+xml; charset=utf-8"
	case ".txt":
		return "text/plain; charset=utf-8"
	default:
		return "application/octet-stream"
	}
}

// PageNames lists the image entries of a comic in reading order.
func PageNames(ctx context.Context, b Book) ([]string, error) {
	zr, cleanup, err := openZip(ctx, b)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	return parseCBZ(zr).Pages, nil
}

// PageBytes returns one comic page image.
func PageBytes(ctx context.Context, b Book, page int) ([]byte, string, error) {
	zr, cleanup, err := openZip(ctx, b)
	if err != nil {
		return nil, "", err
	}
	defer cleanup()
	pages := parseCBZ(zr).Pages
	if page < 0 || page >= len(pages) {
		return nil, "", ErrNotFound
	}
	f := zipEntry(zr, pages[page])
	if f == nil {
		return nil, "", ErrNotFound
	}
	rc, err := f.Open()
	if err != nil {
		return nil, "", err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, 32<<20))
	if err != nil {
		return nil, "", err
	}
	return data, contentTypeOf(f.Name), nil
}

// TextContent returns the whole text file for plain-text books.
func TextContent(ctx context.Context, b Book) (string, error) {
	cfg, err := Load()
	if err != nil {
		return "", err
	}
	src, ok := FindSource(cfg, b.SourceID)
	if !ok {
		return "", ErrNoSource
	}
	drv, err := newDriver(src)
	if err != nil {
		return "", err
	}
	rc, err := drv.Open(ctx, b.Key)
	if err != nil {
		return "", err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, 2<<20))
	if err != nil {
		return "", err
	}
	text := strings.TrimPrefix(string(data), "\ufeff")
	return strings.ToValidUTF8(text, ""), nil
}

// BookSize reports the stored size, used for Range handling.
func BookSize(ctx context.Context, b Book) (int64, time.Time, error) {
	cfg, err := Load()
	if err != nil {
		return 0, time.Time{}, err
	}
	src, ok := FindSource(cfg, b.SourceID)
	if !ok {
		return 0, time.Time{}, ErrNoSource
	}
	drv, err := newDriver(src)
	if err != nil {
		return 0, time.Time{}, err
	}
	info, err := drv.Stat(ctx, b.Key)
	if err != nil {
		return 0, time.Time{}, err
	}
	return info.Size, info.ModTime, nil
}

// OpenBookRange streams a byte range straight from the source.
func OpenBookRange(ctx context.Context, b Book, off, length int64) (io.ReadCloser, error) {
	cfg, err := Load()
	if err != nil {
		return nil, err
	}
	src, ok := FindSource(cfg, b.SourceID)
	if !ok {
		return nil, ErrNoSource
	}
	drv, err := newDriver(src)
	if err != nil {
		return nil, err
	}
	return drv.OpenRange(ctx, b.Key, off, length)
}

// ChapterHTML renders one EPUB chapter as a sandboxed document: scripts are
// stripped, every in-book link is rewritten to a signed URL, and a CSP meta
// blocks anything the sanitizer missed.
func ChapterHTML(ctx context.Context, b Book, chapter int, opt ReaderOptions) (string, error) {
	if len(b.Chapters) == 0 {
		return "", ErrUnsupported
	}
	if chapter < 0 || chapter >= len(b.Chapters) {
		return "", ErrNotFound
	}
	href := b.Chapters[chapter].Href
	zr, cleanup, err := openZip(ctx, b)
	if err != nil {
		return "", err
	}
	defer cleanup()
	f := zipEntry(zr, href)
	if f == nil {
		return "", ErrNotFound
	}
	rc, err := f.Open()
	if err != nil {
		return "", err
	}
	defer rc.Close()
	raw, err := io.ReadAll(io.LimitReader(rc, 8<<20))
	if err != nil {
		return "", err
	}
	baseDir := path.Dir(href)
	rewrite := func(kind, ref string) string {
		ref = strings.TrimSpace(html.UnescapeString(ref))
		if ref == "" || strings.HasPrefix(ref, "#") || strings.Contains(ref, "://") ||
			strings.HasPrefix(ref, "data:") || strings.HasPrefix(ref, "mailto:") {
			return ref
		}
		frag := ""
		if i := strings.IndexByte(ref, '#'); i >= 0 {
			frag = ref[i:]
			ref = ref[:i]
		}
		if ref == "" {
			return frag
		}
		full := joinZipPath(baseDir, ref)
		if kind == "link" {
			return opt.Sign("res/"+full) + frag
		}
		if zipEntry(zr, full) == nil && zipEntry(zr, ref) != nil {
			full = cleanRelPath(ref)
		}
		return opt.Sign("res/"+full) + frag
	}

	body, head := sanitizeXHTML(raw, rewrite)
	return wrapChapterDocument(opt, head, body), nil
}

func wrapChapterDocument(opt ReaderOptions, head, body string) string {
	fontSize := opt.FontSize
	if fontSize <= 0 {
		fontSize = 17
	}
	lineHeight := opt.LineHeight
	if lineHeight <= 0 {
		lineHeight = 1.9
	}
	ink, bg := "#374151", "#ffffff"
	if opt.Theme == "dark" {
		ink, bg = "#c7cfda", "#1f2937"
	}
	// 'self' follows the browser-facing origin, which also works behind the dev
	// proxy where the API host and the page host differ.
	csp := "default-src 'none'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; font-src 'self' data:; media-src 'self'"
	var b strings.Builder
	b.WriteString("<!doctype html><html><head><meta charset=\"utf-8\">")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">")
	b.WriteString("<meta http-equiv=\"Content-Security-Policy\" content=\"" + csp + "\">")
	b.WriteString("<style>")
	fmt.Fprintf(&b, `html{background:%s;color:%s;}body{margin:0;padding:8px 4px 24px;font-size:%dpx;line-height:%.2f;word-wrap:break-word;}`, bg, ink, fontSize, lineHeight)
	b.WriteString(`img{max-width:100%;height:auto;}a{color:inherit;text-decoration:underline;text-underline-offset:2px;}`)
	b.WriteString(`body{font-family:Inter,-apple-system,BlinkMacSystemFont,"Segoe UI","Noto Sans SC","PingFang SC",sans-serif;}`)
	b.WriteString(`h1,h2,h3,h4{line-height:1.35;}p{margin:0 0 .85em;}blockquote{margin:1em 0;padding-left:1em;border-left:1px solid currentColor;opacity:.8;}`)
	b.WriteString(`pre,code{font-family:ui-monospace,SFMono-Regular,Consolas,monospace;font-size:.9em;}pre{overflow-x:auto;}`)
	b.WriteString(`table{max-width:100%;border-collapse:collapse;}td,th{padding:.25em .5em;}`)
	b.WriteString(`ruby rt{font-size:.6em;}`)
	b.WriteString("</style>")
	b.WriteString(head)
	b.WriteString("</head><body>")
	b.WriteString(body)
	b.WriteString("</body></html>")
	return b.String()
}

var allowedTags = map[string]bool{
	"p": true, "div": true, "span": true, "br": true, "hr": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
	"em": true, "strong": true, "i": true, "b": true, "u": true, "s": true, "small": true,
	"blockquote": true, "ul": true, "ol": true, "li": true, "dl": true, "dt": true, "dd": true,
	"a": true, "img": true, "figure": true, "figcaption": true, "caption": true,
	"table": true, "thead": true, "tbody": true, "tfoot": true, "tr": true, "td": true, "th": true,
	"colgroup": true, "col": true, "pre": true, "code": true, "sub": true, "sup": true,
	"section": true, "article": true, "aside": true, "header": true, "footer": true, "nav": true,
	"ruby": true, "rt": true, "rp": true, "mark": true, "cite": true, "q": true, "abbr": true,
	"link": true, "title": true, "meta": true, "style": true, "body": true, "html": true, "head": true,
}

var allowedAttrs = map[string]bool{
	"class": true, "id": true, "href": true, "src": true, "alt": true, "title": true,
	"width": true, "height": true, "colspan": true, "rowspan": true, "rel": true,
	"type": true, "lang": true, "dir": true, "name": true, "content": true, "charset": true,
	"http-equiv": true, "media": true,
}

// sanitizeXHTML keeps the reading structure and drops everything executable.
// It returns the head and body streams separately so the wrapper can re-inject
// the reader stylesheet first.
func sanitizeXHTML(src []byte, rewrite func(kind, ref string) string) (body, head string) {
	z := xhtml.NewTokenizer(bytes.NewReader(src))
	var bodyBuf, headBuf strings.Builder
	inHead := false
	for {
		tt := z.Next()
		if tt == xhtml.ErrorToken {
			break
		}
		tok := z.Token()
		switch tt {
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
			name := strings.ToLower(tok.Data)
			if name == "script" || name == "iframe" || name == "object" || name == "embed" || name == "form" {
				if tt == xhtml.StartTagToken {
					// Skip the whole element including its text.
					depth := 1
					for depth > 0 {
						t := z.Next()
						if t == xhtml.ErrorToken {
							break
						}
						switch t {
						case xhtml.StartTagToken:
							if strings.EqualFold(z.Token().Data, name) {
								depth++
							}
						case xhtml.EndTagToken:
							if strings.EqualFold(z.Token().Data, name) {
								depth--
							}
						}
					}
				}
				continue
			}
			if !allowedTags[name] {
				continue
			}
			if name == "head" && tt == xhtml.StartTagToken {
				// A self-closing <head/> (common in converted EPUBs) never gets an
				// end tag, so latching inHead here would swallow the whole body:
				// every chapter would render as empty tags with no text.
				inHead = true
			}
			if name == "body" {
				inHead = false
			}
			attrs := filterAttrs(name, tok.Attr, rewrite)
			var sb *strings.Builder = &bodyBuf
			if inHead {
				sb = &headBuf
			}
			sb.WriteString("<" + name)
			for _, a := range attrs {
				sb.WriteString(" " + a.Key + "=\"" + html.EscapeString(a.Val) + "\"")
			}
			if tt == xhtml.SelfClosingTagToken {
				sb.WriteString(" />")
			} else {
				sb.WriteString(">")
			}
		case xhtml.EndTagToken:
			name := strings.ToLower(tok.Data)
			if name == "head" {
				inHead = false
				continue
			}
			if !allowedTags[name] {
				continue
			}
			sb := &bodyBuf
			if inHead {
				sb = &headBuf
			}
			sb.WriteString("</" + name + ">")
		case xhtml.TextToken:
			sb := &bodyBuf
			if inHead {
				sb = &headBuf
			}
			if inHead {
				continue // drop stray head text
			}
			sb.WriteString(html.EscapeString(tok.Data))
		}
	}
	return bodyBuf.String(), headBuf.String()
}

func filterAttrs(tag string, attrs []xhtml.Attribute, rewrite func(kind, ref string) string) []xhtml.Attribute {
	out := make([]xhtml.Attribute, 0, len(attrs))
	for _, a := range attrs {
		key := strings.ToLower(a.Key)
		if strings.Contains(key, ":") {
			continue // namespace junk such as epub:type
		}
		if !allowedAttrs[key] {
			continue
		}
		val := a.Val
		switch key {
		case "href":
			if strings.HasPrefix(strings.ToLower(strings.TrimSpace(val)), "javascript:") {
				continue
			}
			if tag == "link" {
				val = rewrite("link", val)
			}
		case "src":
			val = rewrite("img", val)
		case "content":
			continue // drop meta content, CSP meta is ours
		case "http-equiv":
			continue
		}
		if key == "href" && tag == "link" {
			out = append(out, xhtml.Attribute{Key: key, Val: val})
			continue
		}
		if key == "href" && tag != "a" {
			continue
		}
		out = append(out, xhtml.Attribute{Key: key, Val: val})
	}
	if tag == "link" {
		// Only stylesheets survive; media queries are kept.
		hasRel := false
		for _, a := range out {
			if strings.EqualFold(a.Key, "rel") && strings.EqualFold(strings.TrimSpace(a.Val), "stylesheet") {
				hasRel = true
			}
		}
		if !hasRel {
			return []xhtml.Attribute{{Key: "rel", Val: "stylesheet"}, {Key: "href", Val: ""}}
		}
	}
	return out
}
