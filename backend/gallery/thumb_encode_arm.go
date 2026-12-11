//go:build arm

package gallery

import (
	"bytes"
	"image"
	"image/jpeg"
)

func thumbExt() string { return ".jpg" }

func thumbContentType() string { return "image/jpeg" }

func encodeThumb(img image.Image) ([]byte, error) {
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 82}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
