//go:build !arm

package gallery

import (
	"bytes"
	"image"

	"github.com/deepteams/webp"
)

func thumbExt() string { return ".webp" }

func thumbContentType() string { return "image/webp" }

func encodeThumb(img image.Image) ([]byte, error) {
	var out bytes.Buffer
	if err := webp.Encode(&out, img, &webp.Options{Quality: 78}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
