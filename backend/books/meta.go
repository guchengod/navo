package books

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var imageExts = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true, ".bmp": true,
}

var bookExts = map[string]string{
	".epub": FormatEPUB,
	".pdf":  FormatPDF,
	".cbz":  FormatCBZ,
	".txt":  FormatTXT,
	".fb2":  FormatFB2,
	".mobi": FormatMOBI,
	".azw3": FormatMOBI,
	".djvu": FormatOther,
	".cbr":  FormatOther,
	".cb7":  FormatOther,
}

// FormatOf maps a file name to the format the library understands.
func FormatOf(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	if f, ok := bookExts[ext]; ok {
		return f
	}
	return ""
}

// namePattern parses "Series 03 - Title.epub". Both halves are optional so a
// plain "Title - Author.epub" survives as well.
var (
	seriesPattern = regexp.MustCompile(`^\s*(.+?)\s+(\d{1,4})\s*[-–—]\s*(.+?)\s*$`)
	dashPattern   = regexp.MustCompile(`^\s*(.+?)\s+[-–—]\s+(.+?)\s*$`)
)

// parsedName is what can be read out of a file name alone.
type parsedName struct {
	Title  string
	Author string
	Series string
	Volume int
}

func parseFileName(name string) parsedName {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	base = strings.TrimSpace(base)
	out := parsedName{Title: base}
	if m := seriesPattern.FindStringSubmatch(base); m != nil {
		vol, _ := strconv.Atoi(m[2])
		out.Series = strings.TrimSpace(m[1])
		out.Volume = vol
		out.Title = strings.TrimSpace(m[3])
		return out
	}
	if m := dashPattern.FindStringSubmatch(base); m != nil {
		out.Title = strings.TrimSpace(m[1])
		out.Author = strings.TrimSpace(m[2])
	}
	return out
}

// ── EPUB ─────────────────────────────────────────────────────────────────

type epubMeta struct {
	Title      string
	Author     string
	Language   string
	Identifier string
	Chapters   []Chapter
	CoverData  []byte
	CoverType  string
	Encrypted  bool
}

type opfManifestItem struct {
	ID         string `xml:"id,attr"`
	Href       string `xml:"href,attr"`
	MediaType  string `xml:"media-type,attr"`
	Properties string `xml:"properties,attr"`
}

type opfPackage struct {
	Metadata struct {
		Title      string   `xml:"title"`
		Creator    []string `xml:"creator"`
		Language   string   `xml:"language"`
		Identifier []string `xml:"identifier"`
		Meta       []struct {
			Name     string `xml:"name,attr"`
			Content  string `xml:"content,attr"`
			Property string `xml:"property,attr"`
		} `xml:"meta"`
	} `xml:"metadata"`
	Manifest struct {
		Items []opfManifestItem `xml:"item"`
	} `xml:"manifest"`
	Spine struct {
		Toc  string `xml:"toc,attr"`
		Refs []struct {
			IDRef string `xml:"idref,attr"`
		} `xml:"itemref"`
	} `xml:"spine"`
}

type opfContainer struct {
	Rootfiles []struct {
		FullPath  string `xml:"full-path,attr"`
		MediaType string `xml:"media-type,attr"`
	} `xml:"rootfiles>rootfile"`
}

func readZipEntry(zr *zip.Reader, name string) ([]byte, error) {
	f, err := zr.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, 8<<20))
}

func zipHas(zr *zip.Reader, name string) bool {
	for _, f := range zr.File {
		if strings.EqualFold(f.Name, name) {
			return true
		}
	}
	return false
}

func parseEPUB(zr *zip.Reader) (epubMeta, error) {
	meta := epubMeta{}
	meta.Encrypted = zipHas(zr, "META-INF/rights.xml")

	containerData, err := readZipEntry(zr, "META-INF/container.xml")
	if err != nil {
		return meta, err
	}
	var container opfContainer
	if err := xml.Unmarshal(containerData, &container); err != nil {
		return meta, err
	}
	if len(container.Rootfiles) == 0 {
		return meta, ErrUnsupported
	}
	opfPath := container.Rootfiles[0].FullPath
	opfData, err := readZipEntry(zr, opfPath)
	if err != nil {
		return meta, err
	}
	var pkg opfPackage
	if err := xml.Unmarshal(opfData, &pkg); err != nil {
		return meta, err
	}

	meta.Title = strings.TrimSpace(pkg.Metadata.Title)
	if len(pkg.Metadata.Creator) > 0 {
		meta.Author = strings.TrimSpace(pkg.Metadata.Creator[0])
	}
	meta.Language = strings.TrimSpace(pkg.Metadata.Language)
	if len(pkg.Metadata.Identifier) > 0 {
		meta.Identifier = strings.TrimSpace(pkg.Metadata.Identifier[0])
	}

	opfDir := path.Dir(opfPath)
	if opfDir == "." {
		opfDir = ""
	}
	byID := make(map[string]opfManifestItem, len(pkg.Manifest.Items))
	for _, item := range pkg.Manifest.Items {
		byID[item.ID] = item
	}

	// Chapters follow the spine order; only XHTML documents are readable.
	navHref := ""
	for _, item := range pkg.Manifest.Items {
		if strings.Contains(item.Properties, "nav") {
			navHref = item.Href
			break
		}
	}
	if navHref == "" && pkg.Spine.Toc != "" {
		if item, ok := byID[pkg.Spine.Toc]; ok {
			navHref = item.Href
		}
	}
	titles := map[string]string{}
	if navHref != "" {
		titles = readNavTitles(zr, joinZipPath(opfDir, navHref))
	}

	seen := map[string]bool{}
	for _, ref := range pkg.Spine.Refs {
		item, ok := byID[ref.IDRef]
		if !ok {
			continue
		}
		mt := strings.ToLower(item.MediaType)
		if mt != "application/xhtml+xml" && mt != "text/html" {
			continue
		}
		full := joinZipPath(opfDir, item.Href)
		if seen[full] {
			continue
		}
		seen[full] = true
		title := titles[full]
		if title == "" {
			title = titles[cleanRelPath(item.Href)]
		}
		if title == "" {
			title = "第 " + strconv.Itoa(len(meta.Chapters)+1) + " 节"
		}
		meta.Chapters = append(meta.Chapters, Chapter{
			Title: title,
			Href:  full,
			Index: len(meta.Chapters),
			Level: 1,
		})
	}

	// Cover: the declared cover-image wins, then the EPUB 2 meta, then the
	// first image in the manifest.
	coverItem := opfManifestItem{}
	found := false
	for _, item := range pkg.Manifest.Items {
		if strings.Contains(item.Properties, "cover-image") {
			coverItem, found = item, true
			break
		}
	}
	if !found {
		for _, m := range pkg.Metadata.Meta {
			if strings.EqualFold(m.Name, "cover") && m.Content != "" {
				if item, ok := byID[m.Content]; ok {
					coverItem, found = item, true
					break
				}
			}
		}
	}
	if !found {
		for _, item := range pkg.Manifest.Items {
			if strings.HasPrefix(strings.ToLower(item.MediaType), "image/") {
				coverItem, found = item, true
				break
			}
		}
	}
	if found {
		full := joinZipPath(opfDir, coverItem.Href)
		if data, err := readZipEntry(zr, full); err == nil && len(data) > 0 {
			meta.CoverData = data
			meta.CoverType = coverContentType(full, coverItem.MediaType)
		}
	}
	return meta, nil
}

// readNavTitles maps an in-zip document path to its navigation label.
func readNavTitles(zr *zip.Reader, navPath string) map[string]string {
	out := map[string]string{}
	data, err := readZipEntry(zr, navPath)
	if err != nil {
		return out
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	navDir := path.Dir(navPath)
	if navDir == "." {
		navDir = ""
	}
	inAnchor := false
	var href, text strings.Builder
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch strings.ToLower(t.Name.Local) {
			case "a":
				inAnchor = true
				href.Reset()
				text.Reset()
				for _, attr := range t.Attr {
					if strings.EqualFold(attr.Name.Local, "href") {
						href.WriteString(attr.Value)
					}
				}
			case "br":
				text.WriteString(" ")
			}
		case xml.CharData:
			if inAnchor {
				text.Write(t)
			}
		case xml.EndElement:
			if strings.EqualFold(t.Name.Local, "a") && inAnchor {
				inAnchor = false
				h := strings.TrimSpace(href.String())
				if i := strings.IndexAny(h, "#?"); i >= 0 {
					h = h[:i]
				}
				if h == "" || strings.Contains(h, "://") {
					break
				}
				key := joinZipPath(navDir, h)
				label := strings.Join(strings.Fields(text.String()), " ")
				if label != "" {
					if _, exists := out[key]; !exists {
						out[key] = label
					}
					if _, exists := out[cleanRelPath(h)]; !exists {
						out[cleanRelPath(h)] = label
					}
				}
			}
		}
	}
	return out
}

func coverContentType(name, declared string) string {
	if declared != "" && strings.HasPrefix(strings.ToLower(declared), "image/") {
		return declared
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png":
		return "image/png"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml"
	default:
		return "image/jpeg"
	}
}

func joinZipPath(dir, href string) string {
	href = strings.TrimPrefix(strings.ReplaceAll(href, "\\", "/"), "/")
	if dir == "" {
		return cleanRelPath(href)
	}
	return cleanRelPath(dir + "/" + href)
}

func cleanRelPath(p string) string {
	c := path.Clean(strings.TrimPrefix(strings.ReplaceAll(p, "\\", "/"), "/"))
	if c == "." {
		return ""
	}
	return c
}

// ── CBZ ──────────────────────────────────────────────────────────────────

type cbzMeta struct {
	Title     string
	Series    string
	Writer    string
	Volume    int
	Pages     []string
	CoverData []byte
	CoverType string
}

type comicInfoXML struct {
	Title  string `xml:"Title"`
	Series string `xml:"Series"`
	Number string `xml:"Number"`
	Writer string `xml:"Writer"`
}

func parseCBZ(zr *zip.Reader) cbzMeta {
	out := cbzMeta{}
	for _, f := range zr.File {
		if strings.EqualFold(path.Base(f.Name), "ComicInfo.xml") {
			if data, err := readZipEntry(zr, f.Name); err == nil {
				var ci comicInfoXML
				if xml.Unmarshal(data, &ci) == nil {
					out.Title = strings.TrimSpace(ci.Title)
					out.Series = strings.TrimSpace(ci.Series)
					out.Writer = strings.TrimSpace(ci.Writer)
					out.Volume, _ = strconv.Atoi(strings.TrimSpace(ci.Number))
				}
			}
			break
		}
	}
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		base := path.Base(f.Name)
		if strings.HasPrefix(base, ".") || strings.HasPrefix(f.Name, "__MACOSX/") {
			continue
		}
		if !imageExts[strings.ToLower(path.Ext(base))] {
			continue
		}
		out.Pages = append(out.Pages, f.Name)
	}
	sort.SliceStable(out.Pages, func(i, j int) bool {
		return naturalLess(out.Pages[i], out.Pages[j])
	})
	if len(out.Pages) > 0 {
		if data, err := readZipEntry(zr, out.Pages[0]); err == nil {
			out.CoverData = data
			out.CoverType = coverContentType(out.Pages[0], "")
		}
	}
	return out
}

// naturalLess compares names so page 2 sorts before page 10.
func naturalLess(a, b string) bool {
	ai, aj := 0, 0
	for ai < len(a) && aj < len(b) {
		ca, cb := a[ai], b[aj]
		if isDigit(ca) && isDigit(cb) {
			si, sj := ai, aj
			for ai < len(a) && isDigit(a[ai]) {
				ai++
			}
			for aj < len(b) && isDigit(b[aj]) {
				aj++
			}
			na, _ := strconv.Atoi(a[si:ai])
			nb, _ := strconv.Atoi(b[sj:aj])
			if na != nb {
				return na < nb
			}
			continue
		}
		if ca != cb {
			return ca < cb
		}
		ai++
		aj++
	}
	return len(a) < len(b)
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
