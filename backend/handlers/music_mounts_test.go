package handlers

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"flatnasgo-backend/config"
	"flatnasgo-backend/storage"
)

const testMountUUID = "002a0409-778d-4779-a28e-65aeca799f03"

func TestStripMusicMountPrefix(t *testing.T) {
	cases := []struct{ in, want string }{
		{testMountUUID + ":驼铃.wav", "驼铃.wav"},
		{testMountUUID + ":sub/驼铃.wav", "sub/驼铃.wav"},
		{"驼铃.wav", "驼铃.wav"},
		{"sub/驼铃.wav", "sub/驼铃.wav"},
		// Legitimate colons in bare filenames must survive.
		{"Live: At Wembley.mp3", "Live: At Wembley.mp3"},
		{"12:30 Song.mp3", "12:30 Song.mp3"},
	}
	for _, tc := range cases {
		if got := stripMusicMountPrefix(tc.in); got != tc.want {
			t.Errorf("stripMusicMountPrefix(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestParseMusicFilenameStripsMountPrefix(t *testing.T) {
	artist, title := parseMusicFilename(testMountUUID + ":周杰伦 - 稻香.mp3")
	if artist != "周杰伦" || title != "稻香" {
		t.Fatalf("parseMusicFilename(prefixed) = (%q, %q), want (周杰伦, 稻香)", artist, title)
	}
	artist, title = parseMusicFilename("sub/周杰伦 - 稻香.mp3")
	if artist != "周杰伦" || title != "稻香" {
		t.Fatalf("parseMusicFilename(nested) = (%q, %q), want (周杰伦, 稻香)", artist, title)
	}
	artist, title = parseMusicFilename("驼铃.wav")
	if artist != "" || title != "驼铃" {
		t.Fatalf("parseMusicFilename(bare) = (%q, %q), want (\"\", 驼铃)", artist, title)
	}
}

func TestResolveMusicMountFileBuiltinLocal(t *testing.T) {
	_, _ = setupMusicMetaTest(t) // second return is the mock upstream URL, not the music dir
	musicDir := config.MusicDir
	if err := os.WriteFile(filepath.Join(musicDir, "驼铃.wav"), []byte("fake"), 0644); err != nil {
		t.Fatal(err)
	}

	key, resolved, rel, ok := resolveMusicMountFile(context.Background(), "驼铃.wav")
	if !ok {
		t.Fatal("resolveMusicMountFile(builtin existing) = not ok")
	}
	if key != "驼铃.wav" || rel != "驼铃.wav" || resolved.Type != storage.TypeLocal {
		t.Fatalf("resolveMusicMountFile = key %q rel %q type %q", key, rel, resolved.Type)
	}

	// A mount-qualified key whose mount no longer resolves must not be
	// mistaken for a builtin file.
	if _, _, _, ok := resolveMusicMountFile(context.Background(), testMountUUID+":驼铃.wav"); ok {
		t.Fatal("resolveMusicMountFile(unknown mount prefix) = ok, want not ok")
	}
	if _, _, _, ok := resolveMusicMountFile(context.Background(), "不存在.wav"); ok {
		t.Fatal("resolveMusicMountFile(missing builtin) = ok, want not ok")
	}
}

func TestMusicLyricsSidecarLocalRoundtrip(t *testing.T) {
	_, _ = setupMusicMetaTest(t) // second return is the mock upstream URL, not the music dir
	musicDir := config.MusicDir
	if err := os.WriteFile(filepath.Join(musicDir, "驼铃.wav"), []byte("fake"), 0644); err != nil {
		t.Fatal(err)
	}
	_, resolved, rel, ok := resolveMusicMountFile(context.Background(), "驼铃.wav")
	if !ok {
		t.Fatal("resolveMusicMountFile(builtin existing) = not ok")
	}

	ctx := context.Background()
	if musicLyricsSidecarExists(ctx, resolved, rel) {
		t.Fatal("sidecar exists before write")
	}
	if err := writeMusicLyricsSidecar(ctx, resolved, rel, "[00:01.00]驼铃声\n"); err != nil {
		t.Fatalf("writeMusicLyricsSidecar: %v", err)
	}
	if !musicLyricsSidecarExists(ctx, resolved, rel) {
		t.Fatal("sidecar missing after write")
	}
	data, exists := readMusicLyricsSidecar(ctx, resolved, rel)
	if !exists || string(data) != "[00:01.00]驼铃声\n" {
		t.Fatalf("readMusicLyricsSidecar = (%q, %v)", string(data), exists)
	}
	if _, err := os.Stat(filepath.Join(musicDir, "驼铃.lrc")); err != nil {
		t.Fatalf("expected 驼铃.lrc on disk: %v", err)
	}
}
