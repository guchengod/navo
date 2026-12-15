// Package books implements the book library component. Book files stay where
// the user put them: on a local disk or in an S3-compatible bucket. The index
// only records where each file is and what can be read out of it.
package books

import (
	"errors"
	"time"
)

// Source types.
const (
	TypeLocal = "local"
	TypeS3    = "s3"
)

// Formats the index knows about. FormatOther still appears in the library so
// the file can be downloaded, it just cannot be opened in the browser.
const (
	FormatEPUB  = "epub"
	FormatPDF   = "pdf"
	FormatCBZ   = "cbz"
	FormatTXT   = "txt"
	FormatFB2   = "fb2"
	FormatMOBI  = "mobi"
	FormatOther = "other"
)

var (
	ErrNotFound    = errors.New("books: not found")
	ErrInvalidPath = errors.New("books: invalid path")
	ErrUnsupported = errors.New("books: unsupported format")
	ErrReadOnly    = errors.New("books: source is read-only")
	ErrTooLarge    = errors.New("books: file too large")
	ErrNoSource    = errors.New("books: no writable source")
)

// Source is one configured storage location. Secrets never leave the server:
// SecretEnc is what lands on disk and Secret stays in memory.
type Source struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Type      string   `json:"type"`
	Root      string   `json:"root,omitempty"`
	Endpoint  string   `json:"endpoint,omitempty"`
	Region    string   `json:"region,omitempty"`
	Bucket    string   `json:"bucket,omitempty"`
	Prefix    string   `json:"prefix,omitempty"`
	AccessKey string   `json:"accessKey,omitempty"`
	SecretEnc string   `json:"secretEnc,omitempty"`
	Secret    string   `json:"-"`
	PathStyle bool     `json:"pathStyle,omitempty"`
	Writeable bool     `json:"writeable,omitempty"`
	Ignore    []string `json:"ignore,omitempty"`
	ProfileID string   `json:"profileId,omitempty"`
	IsDefault bool     `json:"isDefault,omitempty"`
	HasSecret bool     `json:"hasSecret,omitempty"`
}

// Sanitized returns a copy that is safe to serialize to the browser.
func (s Source) Sanitized() Source {
	s.HasSecret = s.SecretEnc != "" || s.Secret != ""
	s.Secret = ""
	s.SecretEnc = ""
	return s
}

// Settings holds the reader and ingest defaults. Only options that are wired
// to real behaviour live here; nothing decorative.
type Settings struct {
	MaxUploadMB    int      `json:"maxUploadMB"`
	ReadableExts   []string `json:"readableExts,omitempty"`
	FontSize       int      `json:"fontSize"`
	LineHeight     float64  `json:"lineHeight"`
	ResumeProgress bool     `json:"resumeProgress"`
	AllowedUpload  bool     `json:"allowedUpload"`
}

// DefaultSettings mirrors what the design prototype showed as defaults.
func DefaultSettings() Settings {
	return Settings{
		MaxUploadMB:    512,
		FontSize:       17,
		LineHeight:     1.9,
		ResumeProgress: true,
		AllowedUpload:  true,
	}
}

// Config is the whole persisted configuration.
type Config struct {
	Sources  []Source `json:"sources"`
	Settings Settings `json:"settings"`
}

// Chapter is one readable section of an EPUB.
type Chapter struct {
	Title string `json:"title"`
	Level int    `json:"level"`
	Href  string `json:"href"`
	Index int    `json:"index"`
}

// Book is one indexed file.
type Book struct {
	ID         string    `json:"id"`
	SourceID   string    `json:"sourceId"`
	SourceName string    `json:"sourceName"`
	Key        string    `json:"key"`
	Name       string    `json:"name"`
	Format     string    `json:"format"`
	Title      string    `json:"title"`
	Author     string    `json:"author,omitempty"`
	Series     string    `json:"series,omitempty"`
	Volume     int       `json:"volume,omitempty"`
	Language   string    `json:"language,omitempty"`
	Size       int64     `json:"size"`
	ModTime    time.Time `json:"mtime"`
	Cover      bool      `json:"cover,omitempty"`
	CoverV     int       `json:"coverV,omitempty"`
	Chapters   []Chapter `json:"chapters,omitempty"`
	PageCount  int       `json:"pageCount,omitempty"`
	Encrypted  bool      `json:"encrypted,omitempty"`
	Readable   bool      `json:"readable"`
	Note       string    `json:"note,omitempty"`
}

// Progress is where a reader stopped in one book.
type Progress struct {
	BookID  string  `json:"bookId"`
	Chapter int     `json:"chapter"`
	Percent float64 `json:"percent"`
	// Offset is the fraction read inside the current chapter (0..1) for
	// scrollable formats; Percent already folds it into the whole book.
	Offset    float64   `json:"offset,omitempty"`
	Locator   string    `json:"locator,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// ScanStats summarises the last scan.
type ScanStats struct {
	Running  bool      `json:"running"`
	Scanned  int       `json:"scanned"`
	Added    int       `json:"added"`
	Updated  int       `json:"updated"`
	Removed  int       `json:"removed"`
	Errors   []string  `json:"errors"`
	Started  time.Time `json:"started,omitempty"`
	Finished time.Time `json:"finished,omitempty"`
}

// Stats is the small summary the widget header shows.
type Stats struct {
	Total     int            `json:"total"`
	SizeBytes int64          `json:"sizeBytes"`
	ByFormat  map[string]int `json:"byFormat"`
	Reading   int            `json:"reading"`
	Finished  int            `json:"finished"`
	Unread    int            `json:"unread"`
}
