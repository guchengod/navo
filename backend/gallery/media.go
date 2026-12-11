package gallery

import (
	"path"
	"strings"
	"unicode"
)

var (
	photoExt = map[string]bool{
		".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".gif": true, ".avif": true,
	}
	videoExt = map[string]bool{
		".mp4": true, ".webm": true, ".mov": true, ".m4v": true,
	}
	unsupportedExt = map[string]bool{
		".heic": true, ".heif": true, ".dng": true, ".cr2": true, ".nef": true, ".arw": true, ".raf": true,
	}
	uploadExt = map[string]bool{
		".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".gif": true,
	}
)

// KindForExt classifies a file by extension. Unknown files are skipped so a
// photo root with documents does not flood the grid.
func KindForExt(ext string) (string, bool) {
	ext = strings.ToLower(ext)
	switch {
	case photoExt[ext]:
		return KindPhoto, true
	case videoExt[ext]:
		return KindVideo, true
	case unsupportedExt[ext]:
		return KindUnsupported, true
	default:
		return "", false
	}
}

// SanitizeName keeps a display/file name safe for both local paths and S3 keys.
func SanitizeName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.ReplaceAll(name, "\\", "_")
	name = strings.ReplaceAll(name, "/", "_")
	name = strings.Trim(name, "._ ")
	var b strings.Builder
	for _, r := range name {
		if r == 0 || unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
	}
	out := b.String()
	if len(out) > 160 {
		out = out[:160]
	}
	return out
}

// JoinKey appends a file name to a prefix using forward slashes.
func JoinKey(prefix, name string) string {
	prefix = strings.Trim(strings.ReplaceAll(prefix, "\\", "/"), "/")
	name = strings.TrimPrefix(strings.ReplaceAll(name, "\\", "/"), "/")
	if prefix == "" {
		return name
	}
	return prefix + "/" + name
}

// ValidKey rejects traversal and malformed object keys.
func ValidKey(key string) bool {
	if key == "" || strings.ContainsRune(key, 0) {
		return false
	}
	if strings.HasPrefix(key, "/") || strings.Contains(key, "\\") {
		return false
	}
	clean := path.Clean(key)
	return clean != "." && clean != ".." && !strings.HasPrefix(clean, "../")
}

// IsUploadExt reports whether the file may be written by the upload endpoint.
func IsUploadExt(ext string) bool {
	return uploadExt[strings.ToLower(ext)]
}
