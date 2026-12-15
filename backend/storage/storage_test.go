package storage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"flatnasgo-backend/config"
)

func useTempData(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	oldData, oldMusic := config.DataDir, config.MusicDir
	config.DataDir = dir
	config.MusicDir = filepath.Join(dir, "music")
	storeMu.Lock()
	store = Config{}
	loaded = false
	storeMu.Unlock()
	t.Cleanup(func() {
		config.DataDir = oldData
		config.MusicDir = oldMusic
		storeMu.Lock()
		store = Config{}
		loaded = false
		storeMu.Unlock()
	})
	return dir
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLegacyMigrationDedupesProfilesAndPreservesIDs(t *testing.T) {
	dir := useTempData(t)
	writeFile(t, dir, "gallery.json", `{"sources":[
		{"id":"g1","name":"照片库","type":"local","root":"/vol/media","writeable":true,"recursive":true,"ignore":["@eaDir"]},
		{"id":"g2","name":"云端相册","type":"s3","endpoint":"https://minio.example:9000","region":"auto","bucket":"media","prefix":"photos/","accessKey":"ak","pathStyle":true}
	],"tags":[]}`)
	writeFile(t, dir, "books.json", `{"sources":[
		{"id":"b1","name":"家庭书房","type":"local","root":"/vol/media","writeable":true},
		{"id":"b2","name":"云书","type":"s3","endpoint":"https://minio.example:9000","region":"auto","bucket":"books","prefix":"library/","accessKey":"ak","pathStyle":true,"writeable":true}
	],"settings":{}}`)

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Migrated {
		t.Fatal("expected Migrated=true after legacy migration")
	}
	// local shared + s3 shared + builtin music = 3 profiles; 4 legacy mounts
	// + builtin music mount = 5 mounts.
	if len(cfg.Profiles) != 3 {
		t.Fatalf("profiles = %d, want 3: %+v", len(cfg.Profiles), cfg.Profiles)
	}
	if len(cfg.Mounts) != 5 {
		t.Fatalf("mounts = %d, want 5: %+v", len(cfg.Mounts), cfg.Mounts)
	}
	g1, ok := FindMount(cfg, "g1")
	if !ok {
		t.Fatal("mount g1 missing (legacy ID not preserved)")
	}
	b1, _ := FindMount(cfg, "b1")
	g2, _ := FindMount(cfg, "g2")
	b2, _ := FindMount(cfg, "b2")
	if g1.ProfileID != b1.ProfileID {
		t.Errorf("local gallery/books mounts should share profile: %q vs %q", g1.ProfileID, b1.ProfileID)
	}
	if g2.ProfileID != b2.ProfileID {
		t.Errorf("s3 gallery/books mounts should share profile: %q vs %q", g2.ProfileID, b2.ProfileID)
	}
	if !g1.IsDefault || !b1.IsDefault {
		t.Errorf("first writable mounts should be default: g1=%v b1=%v", g1.IsDefault, b1.IsDefault)
	}
	res, _, _, ok, err := ResolveMountByID("g2")
	if err != nil || !ok {
		t.Fatalf("resolve g2: ok=%v err=%v", ok, err)
	}
	if res.Bucket != "media" || res.Prefix != "photos" || res.Type != TypeS3 {
		t.Errorf("resolved g2 = %+v", res)
	}
	refs, err := References(g1.ProfileID)
	if err != nil || len(refs) != 2 {
		t.Errorf("references of shared local profile = %v, %v", refs, err)
	}
	if err := DeleteProfile(g1.ProfileID); !errors.Is(err, ErrProfileInUse) {
		t.Errorf("delete referenced profile err = %v, want ErrProfileInUse", err)
	}
	// Music builtin mount exists and is the upload target.
	musicDefaults, foundMusic, err := DefaultMountFor(ComponentMusic)
	if err != nil || !foundMusic || !musicDefaults.IsDefault || musicDefaults.Type != TypeLocal {
		t.Errorf("music default = %+v err=%v", musicDefaults, err)
	}
	if filepath.Clean(musicDefaults.Root) != filepath.Clean(config.MusicDir) {
		t.Errorf("music default root = %q, want %q", musicDefaults.Root, config.MusicDir)
	}
	// New mount with a sub-path resolves under the profile root.
	m, err := CreateMount(Mount{ProfileID: g1.ProfileID, Component: ComponentGallery, Name: "子集", SubPath: "photos/2024"})
	if err != nil {
		t.Fatal(err)
	}
	res2, _, _, ok, err := ResolveMountByID(m.ID)
	if err != nil || !ok {
		t.Fatalf("resolve sub mount: ok=%v err=%v", ok, err)
	}
	wantRoot := filepath.Join("/vol/media", "photos", "2024")
	if res2.Root != wantRoot {
		t.Errorf("subpath root = %q, want %q", res2.Root, wantRoot)
	}
	// Path traversal in a mount sub-path is rejected.
	if _, err := CreateMount(Mount{ProfileID: g1.ProfileID, Component: ComponentGallery, Name: "逃逸", SubPath: "../etc"}); err == nil {
		t.Error("mount with ../ subpath should be rejected")
	}
	// storage.json was persisted by migration.
	if _, err := os.Stat(filepath.Join(dir, "storage.json")); err != nil {
		t.Errorf("storage.json not persisted: %v", err)
	}
}

func TestValidateProfileFreshS3RequiresSecret(t *testing.T) {
	useTempData(t)
	p := Profile{Name: "x", Type: TypeS3, Endpoint: "https://minio.example:9000", AccessKey: "ak"}
	if err := ValidateProfile(&p, true); err == nil {
		t.Error("fresh s3 profile without secret should fail validation")
	}
	p.Secret = "s3cr3t-value"
	if err := ValidateProfile(&p, true); err != nil {
		t.Errorf("s3 profile with secret should validate: %v", err)
	}
	local := Profile{Name: "y", Type: TypeLocal, Root: "relative/path"}
	if err := ValidateProfile(&local, true); err == nil {
		t.Error("local profile with relative root should fail validation")
	}
}
