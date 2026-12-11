package gallery

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"

	"flatnasgo-backend/config"
	"flatnasgo-backend/utils"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	maxThumbSourceBytes = 60 << 20
	maxThumbPixels      = 60_000_000
)

// Thumbnail returns a resized preview and its cache validator. The cache lives
// under the FlatNas data dir, never inside the user's photo root.
func Thumbnail(ctx context.Context, source Source, driver Driver, key string, width int) ([]byte, string, string, error) {
	switch width {
	case 160, 320, 440, 720, 960:
	default:
		width = 440
	}
	item, err := driver.Stat(ctx, key)
	if err != nil {
		return nil, "", "", err
	}
	if item.Kind != KindPhoto {
		return nil, "", "", ErrUnsupported
	}
	sum := sha1.Sum([]byte(key))
	hash := hex.EncodeToString(sum[:])
	dir := filepath.Join(config.DataDir, "gallery-thumbs", source.ID)
	cachePath := filepath.Join(dir, fmt.Sprintf("%s-%d-%d-%d%s", hash, item.Size, item.ModTime.Unix(), width, thumbExt()))
	etag := fmt.Sprintf(`"%s-%d-%d-%d"`, hash, item.Size, item.ModTime.Unix(), width)

	if data, readErr := os.ReadFile(cachePath); readErr == nil {
		return data, thumbContentType(), etag, nil
	}

	var data []byte
	_, err = utils.Do(cachePath, func() error {
		if cached, readErr := os.ReadFile(cachePath); readErr == nil {
			data = cached
			return nil
		}
		rc, size, openErr := driver.Open(ctx, key)
		if openErr != nil {
			return openErr
		}
		defer rc.Close()
		if size > maxThumbSourceBytes {
			return ErrTooLarge
		}
		raw, readErr := io.ReadAll(io.LimitReader(rc, maxThumbSourceBytes))
		if readErr != nil {
			return readErr
		}
		cfg, _, decodeErr := image.DecodeConfig(bytes.NewReader(raw))
		if decodeErr != nil {
			return ErrUnsupported
		}
		if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxThumbPixels {
			return ErrTooLarge
		}
		src, _, decodeErr := image.Decode(bytes.NewReader(raw))
		if decodeErr != nil {
			return ErrUnsupported
		}
		height := width * cfg.Height / cfg.Width
		if height < 1 {
			height = 1
		}
		dst := image.NewRGBA(image.Rect(0, 0, width, height))
		draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
		out, encodeErr := encodeThumb(dst)
		if encodeErr != nil {
			return encodeErr
		}
		if mkErr := os.MkdirAll(dir, 0o755); mkErr != nil {
			return mkErr
		}
		tmp := cachePath + ".tmp"
		if writeErr := os.WriteFile(tmp, out, 0o600); writeErr != nil {
			return writeErr
		}
		if renameErr := os.Rename(tmp, cachePath); renameErr != nil {
			return renameErr
		}
		data = out
		return nil
	})
	if err != nil {
		return nil, "", "", err
	}
	return data, thumbContentType(), etag, nil
}
