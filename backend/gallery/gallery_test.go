package gallery

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"flatnasgo-backend/config"
)

func withTempConfig(t *testing.T) {
	t.Helper()
	oldData, oldKey := config.DataDir, config.SecretKey
	config.DataDir = t.TempDir()
	config.SecretKey = []byte("test-secret")
	t.Cleanup(func() {
		config.DataDir, config.SecretKey = oldData, oldKey
		storeMu.Lock()
		store = Config{}
		loaded = false
		storeMu.Unlock()
	})
}

func writePNG(t *testing.T, path string, w, h int) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 20), G: uint8(y * 20), B: 120, A: 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestLocalDriverListStatOpenAndConfine(t *testing.T) {
	withTempConfig(t)
	root := t.TempDir()
	writePNG(t, filepath.Join(root, "a.png"), 8, 6)
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	writePNG(t, filepath.Join(root, "sub", "b.png"), 8, 6)
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	writePNG(t, filepath.Join(outside, "secret.png"), 4, 4)
	_ = os.Symlink(filepath.Join(outside, "secret.png"), filepath.Join(root, "link.png"))

	d, err := newLocalDriver(Source{ID: "s1", Type: TypeLocal, Root: root, Recursive: true})
	if err != nil {
		t.Fatal(err)
	}
	items, err := d.List(context.Background(), "", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("want 2 media items, got %d: %+v", len(items), items)
	}
	if _, err := d.Stat(context.Background(), "a.png"); err != nil {
		t.Fatal(err)
	}
	rc, size, err := d.Open(context.Background(), "a.png")
	if err != nil {
		t.Fatal(err)
	}
	rc.Close()
	if size <= 0 {
		t.Fatalf("want positive size, got %d", size)
	}
	if _, err := d.Stat(context.Background(), "../etc/passwd"); err != ErrInvalidPath {
		t.Fatalf("want ErrInvalidPath, got %v", err)
	}
	if _, err := d.Stat(context.Background(), "link.png"); err == nil {
		t.Fatal("symlink escaping the root must be rejected")
	}
	payload := bytes.Repeat([]byte("png"), 10)
	if err := d.Put(context.Background(), "upload/new.png", bytes.NewReader(payload), int64(len(payload)), "image/png"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(root, "upload", "new.png"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatal("uploaded bytes differ")
	}
	if err := d.Put(context.Background(), "../evil.png", bytes.NewReader(payload), int64(len(payload)), "image/png"); err != ErrInvalidPath {
		t.Fatalf("want ErrInvalidPath, got %v", err)
	}
}

func TestThumbnailCachesWebP(t *testing.T) {
	withTempConfig(t)
	root := t.TempDir()
	writePNG(t, filepath.Join(root, "a.png"), 64, 48)
	d, err := newLocalDriver(Source{ID: "src-1", Type: TypeLocal, Root: root, Recursive: true})
	if err != nil {
		t.Fatal(err)
	}
	data, contentType, etag, err := Thumbnail(context.Background(), Source{ID: "src-1"}, d, "a.png", 160)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) == 0 || contentType == "" || etag == "" {
		t.Fatalf("bad thumb result: %d %q %q", len(data), contentType, etag)
	}
	cached, err := filepath.Glob(filepath.Join(config.DataDir, "gallery-thumbs", "src-1", "*"))
	if err != nil || len(cached) != 1 {
		t.Fatalf("want one cache file, got %v (%v)", cached, err)
	}
}

func TestSecretRoundTrip(t *testing.T) {
	withTempConfig(t)
	enc, err := encryptSecret("hunter2")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains([]byte(enc), []byte("hunter2")) {
		t.Fatal("ciphertext leaks plaintext")
	}
	plain, err := decryptSecret(enc)
	if err != nil || plain != "hunter2" {
		t.Fatalf("decrypt: %q %v", plain, err)
	}
	config.SecretKey = []byte("other")
	if _, err := decryptSecret(enc); err == nil {
		t.Fatal("wrong key must fail")
	}
}

func TestMediaToken(t *testing.T) {
	withTempConfig(t)
	exp, sig := SignMedia("s1", "a.png", time.Minute)
	if !VerifyMedia("s1", "a.png", exp, sig) {
		t.Fatal("valid token rejected")
	}
	if VerifyMedia("s1", "b.png", exp, sig) {
		t.Fatal("token accepted for another key")
	}
	if VerifyMedia("s1", "a.png", time.Now().Add(-time.Hour).Unix(), sig) {
		t.Fatal("expired token accepted")
	}
}

func TestMatchTag(t *testing.T) {
	if !MatchTag(Tag{Kind: "prefix", Value: "/2024/06/"}, "2024/06/a.jpg") {
		t.Fatal("prefix tag should match")
	}
	if MatchTag(Tag{Kind: "prefix", Value: "2024/07"}, "2024/06/a.jpg") {
		t.Fatal("prefix tag should not match")
	}
	if !MatchTag(Tag{Kind: "ext", Value: "JPG"}, "a.jpg") {
		t.Fatal("ext tag should be case-insensitive")
	}
}

func TestSourceValidationAndSecretSanitize(t *testing.T) {
	withTempConfig(t)
	src := Source{Name: "Photos", Type: TypeLocal, Root: "relative"}
	if err := ValidateSource(&src); err == nil {
		t.Fatal("relative root must be rejected")
	}
	src = Source{Name: "Photos", Type: TypeLocal, Root: "/mnt/photos", Secret: "x", SecretEnc: "v1:abc"}
	sanitized := src.Sanitized()
	if sanitized.Secret != "" || sanitized.SecretEnc != "" || !sanitized.HasSecret {
		t.Fatalf("secret leaked or flag lost: %+v", sanitized)
	}
}
