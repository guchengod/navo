package gallery

import (
	"context"
	"errors"
	"io"
	"time"
)

// Source types.
const (
	TypeLocal = "local"
	TypeS3    = "s3"
)

// Item kinds.
const (
	KindPhoto       = "photo"
	KindVideo       = "video"
	KindUnsupported = "unsupported"
)

var (
	ErrNotFound     = errors.New("gallery: not found")
	ErrReadOnly     = errors.New("gallery: source is read-only")
	ErrInvalidPath  = errors.New("gallery: invalid path")
	ErrTooLarge     = errors.New("gallery: file too large")
	ErrUnsupported  = errors.New("gallery: unsupported file")
	ErrBadSignature = errors.New("gallery: bad media signature")
)

// Source is a configured photo location. Secrets are never serialized to the
// API; Secret stays in memory and SecretEnc is what lands on disk.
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
	Recursive bool     `json:"recursive,omitempty"`
	Ignore    []string `json:"ignore,omitempty"`
	ProfileID string   `json:"profileId,omitempty"`
	IsDefault bool     `json:"isDefault,omitempty"`
	HasSecret bool     `json:"hasSecret,omitempty"`
}

// Tag maps a path prefix or extension to a human label. Carousel limits the
// slideshow to tagged items.
type Tag struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"` // "prefix" | "ext"
	Value    string `json:"value"`
	Carousel bool   `json:"carousel"`
}

type Config struct {
	Sources []Source `json:"sources"`
	Tags    []Tag    `json:"tags"`
}

// Item is one media file. Width and Height are best-effort: local sources read
// the header; remote sources may leave them zero and the UI falls back.
type Item struct {
	Key     string    `json:"key"`
	Name    string    `json:"name"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"mtime"`
	Kind    string    `json:"kind"`
	Width   int       `json:"w,omitempty"`
	Height  int       `json:"h,omitempty"`
	ETag    string    `json:"etag,omitempty"`
}

// Driver is the storage boundary. Keys always use forward slashes and are
// relative to the source (local root or bucket prefix).
type Driver interface {
	List(ctx context.Context, prefix string, limit int) ([]Item, error)
	Stat(ctx context.Context, key string) (Item, error)
	Open(ctx context.Context, key string) (io.ReadCloser, int64, error)
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error
	Test(ctx context.Context) error
}

// Sanitized returns a copy safe to send to the browser.
func (s Source) Sanitized() Source {
	s.HasSecret = s.SecretEnc != "" || s.Secret != ""
	s.Secret = ""
	s.SecretEnc = ""
	return s
}
