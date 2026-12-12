package books

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

func buildZip(t *testing.T, files map[string]string) *zip.Reader {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	return zr
}

func TestParseFileName(t *testing.T) {
	cases := []struct {
		in     string
		title  string
		author string
		series string
		volume int
	}{
		{"海岸线测绘 03 - 潮汐表.epub", "潮汐表", "", "海岸线测绘", 3},
		{"网格与秩序 - 顾青野.epub", "网格与秩序", "顾青野", "", 0},
		{"本地优先.epub", "本地优先", "", "", 0},
		{"  The Rack Rule - Ada Lin .pdf", "The Rack Rule", "Ada Lin", "", 0},
	}
	for _, c := range cases {
		got := parseFileName(c.in)
		if got.Title != c.title || got.Author != c.author || got.Series != c.series || got.Volume != c.volume {
			t.Errorf("parseFileName(%q) = %+v, want title=%q author=%q series=%q volume=%d",
				c.in, got, c.title, c.author, c.series, c.volume)
		}
	}
}

func TestFormatOf(t *testing.T) {
	cases := map[string]string{
		"a.EPUB": FormatEPUB,
		"b.pdf":  FormatPDF,
		"c.cbz":  FormatCBZ,
		"d.txt":  FormatTXT,
		"e.fb2":  FormatFB2,
		"f.mobi": FormatMOBI,
		"g.azw3": FormatMOBI,
		"h.cbr":  FormatOther,
		"i.jpg":  "",
	}
	for name, want := range cases {
		if got := FormatOf(name); got != want {
			t.Errorf("FormatOf(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestParseEPUB(t *testing.T) {
	zr := buildZip(t, map[string]string{
		"META-INF/container.xml": `<?xml version="1.0"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>`,
		"OEBPS/content.opf": `<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="uid">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:title>网格与秩序</dc:title>
    <dc:creator>顾青野</dc:creator>
    <dc:language>zh-CN</dc:language>
    <dc:identifier id="uid">urn:isbn:9780000000001</dc:identifier>
    <meta name="cover" content="cover-img"/>
  </metadata>
  <manifest>
    <item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>
    <item id="c1" href="ch1.xhtml" media-type="application/xhtml+xml"/>
    <item id="c2" href="ch2.xhtml" media-type="application/xhtml+xml"/>
    <item id="cover-img" href="images/cover.png" media-type="image/png"/>
  </manifest>
  <spine>
    <itemref idref="c1"/><itemref idref="c2"/>
  </spine>
</package>`,
		"OEBPS/nav.xhtml": `<?xml version="1.0"?><html xmlns="http://www.w3.org/1999/xhtml"><body><nav><ol>
  <li><a href="ch1.xhtml">第一章 网格的重量</a></li>
  <li><a href="ch2.xhtml">第二章 拖拽之后</a></li>
</ol></nav></body></html>`,
		"OEBPS/ch1.xhtml":        `<html><body><p>one</p></body></html>`,
		"OEBPS/ch2.xhtml":        `<html><body><p>two</p></body></html>`,
		"OEBPS/images/cover.png": "\x89PNG\r\n\x1a\nfake",
		"META-INF/rights.xml":    `<rights/>`,
	})
	meta, err := parseEPUB(zr)
	if err != nil {
		t.Fatalf("parseEPUB: %v", err)
	}
	if meta.Title != "网格与秩序" {
		t.Errorf("title = %q", meta.Title)
	}
	if meta.Author != "顾青野" {
		t.Errorf("author = %q", meta.Author)
	}
	if len(meta.Chapters) != 2 {
		t.Fatalf("chapters = %d, want 2", len(meta.Chapters))
	}
	if meta.Chapters[0].Href != "OEBPS/ch1.xhtml" {
		t.Errorf("chapter href = %q", meta.Chapters[0].Href)
	}
	if meta.Chapters[0].Title != "第一章 网格的重量" {
		t.Errorf("chapter title = %q", meta.Chapters[0].Title)
	}
	if len(meta.CoverData) == 0 {
		t.Error("cover not extracted")
	}
	if !meta.Encrypted {
		t.Error("rights.xml should mark the book as encrypted")
	}
}

func TestParseCBZ(t *testing.T) {
	zr := buildZip(t, map[string]string{
		"ComicInfo.xml":  `<ComicInfo><Title>潮汐表</Title><Series>海岸线测绘</Series><Number>3</Number><Writer>周执</Writer></ComicInfo>`,
		"p10.jpg":        "ten",
		"p2.jpg":         "two",
		"p1.jpg":         "one",
		"__MACOSX/x.jpg": "junk",
	})
	meta := parseCBZ(zr)
	if meta.Title != "潮汐表" || meta.Series != "海岸线测绘" || meta.Volume != 3 || meta.Writer != "周执" {
		t.Fatalf("comic info not parsed: %+v", meta)
	}
	if len(meta.Pages) != 3 {
		t.Fatalf("pages = %d, want 3 (%v)", len(meta.Pages), meta.Pages)
	}
	want := []string{"p1.jpg", "p2.jpg", "p10.jpg"}
	for i, w := range want {
		if meta.Pages[i] != w {
			t.Errorf("page %d = %q, want %q", i, meta.Pages[i], w)
		}
	}
	if len(meta.CoverData) == 0 {
		t.Error("cover not extracted from first page")
	}
}

func TestNaturalLess(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"p1.jpg", "p2.jpg", true},
		{"p2.jpg", "p10.jpg", true},
		{"p10.jpg", "p2.jpg", false},
		{"a.jpg", "b.jpg", true},
	}
	for _, c := range cases {
		if got := naturalLess(c.a, c.b); got != c.want {
			t.Errorf("naturalLess(%q,%q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestRewriteCSS(t *testing.T) {
	css := []byte(`body{background:url("../img/bg.png");} @font-face{src:url(fonts/a.woff2);} a{background:url(data:image/png;base64,xx);}`)
	got := string(RewriteCSS("OEBPS/css/style.css", css, func(k string) string { return "/signed?k=" + k }))
	if !strings.Contains(got, `/signed?k=res/OEBPS/img/bg.png`) {
		t.Errorf("relative image not rewritten: %s", got)
	}
	if !strings.Contains(got, `/signed?k=res/OEBPS/css/fonts/a.woff2`) {
		t.Errorf("relative font not rewritten: %s", got)
	}
	if !strings.Contains(got, "data:image/png") {
		t.Errorf("data URL should be left alone: %s", got)
	}
}

func TestBookIDStable(t *testing.T) {
	a := BookID("src-1", "技术/网格与秩序.epub")
	b := BookID("src-1", "技术/网格与秩序.epub")
	c := BookID("src-2", "技术/网格与秩序.epub")
	if a != b {
		t.Error("BookID is not stable for the same source and key")
	}
	if a == c {
		t.Error("BookID ignores the source id")
	}
	if len(a) != 16 {
		t.Errorf("BookID length = %d, want 16", len(a))
	}
}
