// Package storage is the shared storage centre for the gallery, books and
// music components. A Profile is a connection (a local root directory, or an
// S3-compatible endpoint with credentials) configured once in Settings. A
// Mount is one component's use of a profile: which bucket/prefix or local
// sub-path, and whether it is writable. Profiles carry secrets; mounts never
// do. Secrets are never serialized to the API: SecretEnc is what lands on
// disk and Secret stays in memory.
package storage

import "errors"

// Profile types.
const (
	TypeLocal = "local"
	TypeS3    = "s3"
)

// Component identifiers a mount can belong to.
const (
	ComponentGallery  = "gallery"
	ComponentBooks    = "books"
	ComponentMusic    = "music"
	ComponentTransfer = "transfer"
)

var (
	ErrNotFound       = errors.New("storage: not found")
	ErrProfileInUse   = errors.New("storage: profile is still referenced by mounts")
	ErrInvalidProfile = errors.New("storage: invalid profile")
	ErrInvalidMount   = errors.New("storage: invalid mount")
)

// Profile is one storage connection, configured once in the storage centre.
type Profile struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	Root      string `json:"root,omitempty"`
	Endpoint  string `json:"endpoint,omitempty"`
	Region    string `json:"region,omitempty"`
	AccessKey string `json:"accessKey,omitempty"`
	SecretEnc string `json:"secretEnc,omitempty"`
	Secret    string `json:"-"`
	PathStyle bool   `json:"pathStyle,omitempty"`
	HasSecret bool   `json:"hasSecret,omitempty"`
	Note      string `json:"note,omitempty"`
}

// Sanitized returns a copy that is safe to send to the browser.
func (p Profile) Sanitized() Profile {
	p.HasSecret = len(p.SecretEnc) > 0 || len(p.Secret) > 0
	p.Secret = ""
	p.SecretEnc = ""
	return p
}

// Mount is one component's attachment to a profile.
type Mount struct {
	ID        string   `json:"id"`
	ProfileID string   `json:"profileId"`
	Component string   `json:"component"`
	Name      string   `json:"name"`
	SubPath   string   `json:"subPath,omitempty"`
	Bucket    string   `json:"bucket,omitempty"`
	Prefix    string   `json:"prefix,omitempty"`
	Writeable bool     `json:"writeable,omitempty"`
	Recursive bool     `json:"recursive,omitempty"`
	Ignore    []string `json:"ignore,omitempty"`
	// IsDefault means: gallery default source; books and music upload target.
	IsDefault bool `json:"isDefault,omitempty"`
}

// Config is the whole persisted storage-centre configuration.
type Config struct {
	Profiles []Profile `json:"profiles"`
	Mounts   []Mount   `json:"mounts"`
	// Migrated records that legacy gallery/books sources and the builtin
	// music directory have been folded into profiles+mounts. Once true,
	// gallery/books Load() derives its sources from mounts instead of the
	// legacy files.
	Migrated bool `json:"migrated"`
}

// Resolved is a mount flattened with its profile: the shape the gallery and
// books drivers already consume. ID is the mount ID, which migration keeps
// equal to the legacy source ID so indexes and widget settings keep working.
type Resolved struct {
	ID        string
	ProfileID string
	Component string
	Name      string
	Type      string
	Root      string
	Endpoint  string
	Region    string
	Bucket    string
	Prefix    string
	SubPath   string
	AccessKey string
	SecretEnc string
	Secret    string
	PathStyle bool
	Writeable bool
	Recursive bool
	Ignore    []string
	IsDefault bool
	HasSecret bool
}
