package storage

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"flatnasgo-backend/config"

	"github.com/google/uuid"
)

const (
	cfgFileName   = "storage.json"
	maxProfiles   = 64
	maxMounts     = 128
	maxIgnoreList = 64
)

var (
	storeMu    sync.RWMutex
	store      Config
	loaded     bool
	loadedPath string
)

func configPath() string {
	return filepath.Join(config.DataDir, cfgFileName)
}

// Load returns the working copy. The first load migrates legacy gallery and
// books sources plus the builtin music directory into profiles+mounts and
// persists storage.json; the legacy files are left untouched on disk.
func Load() (Config, error) {
	storeMu.RLock()
	if loaded && loadedPath == configPath() {
		c := cloneConfig(store)
		storeMu.RUnlock()
		return c, nil
	}
	storeMu.RUnlock()

	storeMu.Lock()
	defer storeMu.Unlock()
	if loaded && loadedPath == configPath() {
		return cloneConfig(store), nil
	}
	var c Config
	data, err := os.ReadFile(configPath())
	switch {
	case err == nil:
		if err := json.Unmarshal(data, &c); err != nil {
			return Config{}, fmt.Errorf("storage: parse config: %w", err)
		}
		for i := range c.Profiles {
			if len(c.Profiles[i].SecretEnc) > 0 {
				if plain, derr := decryptSecret(c.Profiles[i].SecretEnc); derr == nil {
					c.Profiles[i].Secret = plain
				}
			}
		}
	case os.IsNotExist(err):
		c, err = migrateLegacy()
		if err != nil {
			return Config{}, err
		}
		if err := persist(c); err != nil {
			return Config{}, err
		}
	default:
		return Config{}, err
	}
	if c.Profiles == nil {
		c.Profiles = []Profile{}
	}
	if c.Mounts == nil {
		c.Mounts = []Mount{}
	}
	store = cloneConfig(c)
	loaded = true
	loadedPath = configPath()
	return cloneConfig(store), nil
}

// IsMigrated reports whether Load() has folded legacy sources into mounts.
// Gallery/books use it to decide whether to derive sources from mounts.
func IsMigrated() (bool, error) {
	c, err := Load()
	if err != nil {
		return false, err
	}
	return c.Migrated, nil
}

// Save persists and replaces the in-memory config.
func Save(next Config) error {
	if len(next.Profiles) > maxProfiles {
		return fmt.Errorf("storage: too many profiles")
	}
	if len(next.Mounts) > maxMounts {
		return fmt.Errorf("storage: too many mounts")
	}
	if err := persist(next); err != nil {
		return err
	}
	storeMu.Lock()
	store = cloneConfig(next)
	loaded = true
	loadedPath = configPath()
	storeMu.Unlock()
	return nil
}

// Update mutates the config under the store lock and persists it.
func Update(fn func(*Config) error) (Config, error) {
	storeMu.Lock()
	defer storeMu.Unlock()
	if !loaded || loadedPath != configPath() {
		storeMu.Unlock()
		if _, err := Load(); err != nil {
			return Config{}, err
		}
		storeMu.Lock()
	}
	c := cloneConfig(store)
	if err := fn(&c); err != nil {
		return Config{}, err
	}
	if err := persist(c); err != nil {
		return Config{}, err
	}
	store = cloneConfig(c)
	loaded = true
	loadedPath = configPath()
	return cloneConfig(c), nil
}

func persist(c Config) error {
	c.Migrated = true
	for i := range c.Profiles {
		if len(c.Profiles[i].Secret) > 0 {
			enc, err := encryptSecret(c.Profiles[i].Secret)
			if err != nil {
				return err
			}
			c.Profiles[i].SecretEnc = enc
		}
	}
	if c.Profiles == nil {
		c.Profiles = []Profile{}
	}
	if c.Mounts == nil {
		c.Mounts = []Mount{}
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := configPath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, configPath())
}

func cloneConfig(c Config) Config {
	out := Config{
		Profiles: append([]Profile(nil), c.Profiles...),
		Mounts:   append([]Mount(nil), c.Mounts...),
		Migrated: c.Migrated,
	}
	for i := range out.Mounts {
		out.Mounts[i].Ignore = append([]string(nil), out.Mounts[i].Ignore...)
	}
	return out
}

func secretKey() []byte {
	sum := sha256.Sum256([]byte(config.GetSecretKeyString()))
	return sum[:]
}

// encryptSecret and decryptSecret use the same "v1:" format as the gallery
// and books stores, so a migrated SecretEnc stays readable by every package.
func encryptSecret(plain string) (string, error) {
	block, err := aes.NewCipher(secretKey())
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return "v1:" + base64.RawStdEncoding.EncodeToString(sealed), nil
}

func decryptSecret(encoded string) (string, error) {
	if !strings.HasPrefix(encoded, "v1:") {
		return "", errors.New("storage: unknown secret format")
	}
	raw, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(encoded, "v1:"))
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(secretKey())
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("storage: short secret")
	}
	plain, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// --- validation -----------------------------------------------------------

// ValidateProfile checks user input at the trust boundary. When fresh is
// true an S3 profile must carry a secret (new connections only; edits may
// leave the secret blank to keep the stored one).
func ValidateProfile(p *Profile, fresh bool) error {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" || len(p.Name) > 80 {
		return fmt.Errorf("%w: 连接名称长度需在 1 到 80 之间", ErrInvalidProfile)
	}
	p.Note = strings.TrimSpace(p.Note)
	if len(p.Note) > 200 {
		return fmt.Errorf("%w: 备注过长", ErrInvalidProfile)
	}
	switch p.Type {
	case TypeLocal:
		if p.Root == "" || !filepath.IsAbs(p.Root) {
			return fmt.Errorf("%w: 本地路径必须是绝对路径", ErrInvalidProfile)
		}
		p.Root = filepath.Clean(p.Root)
		p.Endpoint, p.Region, p.AccessKey = "", "", ""
		p.Secret, p.SecretEnc = "", ""
		p.PathStyle = false
	case TypeS3:
		u, err := url.Parse(strings.TrimSpace(p.Endpoint))
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return fmt.Errorf("%w: Endpoint 必须是 http 或 https 地址", ErrInvalidProfile)
		}
		p.Endpoint = strings.TrimRight(strings.TrimSpace(p.Endpoint), "/")
		p.Region = strings.TrimSpace(p.Region)
		if p.Region == "" {
			p.Region = "auto"
		}
		p.AccessKey = strings.TrimSpace(p.AccessKey)
		if p.AccessKey == "" {
			return fmt.Errorf("%w: Access Key 不能为空", ErrInvalidProfile)
		}
		if fresh && len(p.Secret) == 0 && len(p.SecretEnc) == 0 {
			return fmt.Errorf("%w: Secret Key 不能为空", ErrInvalidProfile)
		}
		p.Root = ""
	default:
		return fmt.Errorf("%w: 连接类型无效", ErrInvalidProfile)
	}
	return nil
}

func cleanSlashPath(v string) (string, error) {
	v = strings.ReplaceAll(strings.TrimSpace(v), "\\", "/")
	v = strings.Trim(v, "/")
	if v == "" || v == "." {
		return "", nil
	}
	for _, seg := range strings.Split(v, "/") {
		if seg == ".." {
			return "", fmt.Errorf("路径不能包含 ..")
		}
	}
	return v, nil
}

// ValidateMount checks mount input against its profile's type.
func ValidateMount(m *Mount, profile Profile) error {
	m.Name = strings.TrimSpace(m.Name)
	if m.Name == "" || len(m.Name) > 80 {
		return fmt.Errorf("%w: 挂载名称长度需在 1 到 80 之间", ErrInvalidMount)
	}
	switch m.Component {
	case ComponentGallery, ComponentBooks, ComponentMusic, ComponentTransfer:
	default:
		return fmt.Errorf("%w: 组件类型无效", ErrInvalidMount)
	}
	if len(m.Ignore) > maxIgnoreList {
		return fmt.Errorf("%w: 忽略规则过多", ErrInvalidMount)
	}
	ignore := m.Ignore[:0]
	for _, v := range m.Ignore {
		v = strings.TrimSpace(v)
		if v != "" {
			ignore = append(ignore, v)
		}
	}
	m.Ignore = ignore
	switch profile.Type {
	case TypeLocal:
		sub, err := cleanSlashPath(m.SubPath)
		if err != nil {
			return fmt.Errorf("%w: 子目录不合法", ErrInvalidMount)
		}
		m.SubPath = sub
		m.Bucket, m.Prefix = "", ""
	case TypeS3:
		m.Bucket = strings.TrimSpace(m.Bucket)
		if m.Bucket == "" {
			return fmt.Errorf("%w: 桶不能为空", ErrInvalidMount)
		}
		if strings.Contains(m.Bucket, "/") {
			return fmt.Errorf("%w: 桶不能包含斜杠", ErrInvalidMount)
		}
		prefix, err := cleanSlashPath(m.Prefix)
		if err != nil {
			return fmt.Errorf("%w: 前缀不合法", ErrInvalidMount)
		}
		m.Prefix = prefix
		m.SubPath = ""
	default:
		return fmt.Errorf("%w: 连接类型无效", ErrInvalidMount)
	}
	return nil
}

// --- legacy migration -----------------------------------------------------

type legacySource struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Type      string   `json:"type"`
	Root      string   `json:"root"`
	Endpoint  string   `json:"endpoint"`
	Region    string   `json:"region"`
	Bucket    string   `json:"bucket"`
	Prefix    string   `json:"prefix"`
	AccessKey string   `json:"accessKey"`
	SecretEnc string   `json:"secretEnc"`
	PathStyle bool     `json:"pathStyle"`
	Writeable bool     `json:"writeable"`
	Recursive bool     `json:"recursive"`
	Ignore    []string `json:"ignore"`
}

func readLegacySources(file string) ([]legacySource, error) {
	data, err := os.ReadFile(filepath.Join(config.DataDir, file))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var wrap struct {
		Sources []legacySource `json:"sources"`
	}
	if err := json.Unmarshal(data, &wrap); err != nil {
		return nil, fmt.Errorf("storage: parse legacy %s: %w", file, err)
	}
	return wrap.Sources, nil
}

func legacySecret(s legacySource) string {
	if len(s.SecretEnc) == 0 {
		return ""
	}
	plain, err := decryptSecret(s.SecretEnc)
	if err != nil {
		return ""
	}
	return plain
}

func profileKey(pType, root, endpoint, region, accessKey string, pathStyle bool, secret string) string {
	switch pType {
	case TypeLocal:
		return "local\x00" + filepath.Clean(root)
	case TypeS3:
		sum := sha256.Sum256([]byte(secret))
		return strings.Join([]string{"s3", endpoint, region, accessKey,
			fmt.Sprint(pathStyle), hex.EncodeToString(sum[:])}, "\x00")
	default:
		return "unknown\x00" + endpoint + root
	}
}

func migrateLegacy() (Config, error) {
	cfg := Config{Migrated: true}
	byKey := map[string]int{} // profile key -> index in cfg.Profiles
	usedMountIDs := map[string]bool{}
	defaultSet := map[string]bool{}

	addSource := func(s legacySource, component string) {
		plain := ""
		var prof Profile
		switch s.Type {
		case TypeLocal:
			prof = Profile{ID: uuid.NewString(), Name: s.Name, Type: TypeLocal, Root: filepath.Clean(s.Root)}
		case TypeS3:
			plain = legacySecret(s)
			prof = Profile{
				ID: uuid.NewString(), Name: s.Name, Type: TypeS3,
				Endpoint: strings.TrimRight(strings.TrimSpace(s.Endpoint), "/"),
				Region:   s.Region, AccessKey: s.AccessKey,
				Secret: plain, SecretEnc: s.SecretEnc, PathStyle: s.PathStyle,
			}
			if prof.Region == "" {
				prof.Region = "auto"
			}
		default:
			return
		}
		key := profileKey(prof.Type, prof.Root, prof.Endpoint, prof.Region, prof.AccessKey, prof.PathStyle, plain)
		idx, ok := byKey[key]
		if !ok {
			cfg.Profiles = append(cfg.Profiles, prof)
			idx = len(cfg.Profiles) - 1
			byKey[key] = idx
		}
		mountID := s.ID
		if mountID == "" || usedMountIDs[mountID] {
			mountID = uuid.NewString()
		}
		usedMountIDs[mountID] = true
		m := Mount{
			ID: mountID, ProfileID: cfg.Profiles[idx].ID, Component: component,
			Name: s.Name, Writeable: s.Writeable, Ignore: append([]string(nil), s.Ignore...),
		}
		if component == ComponentGallery {
			m.Recursive = s.Recursive
		} else {
			m.Recursive = true // books drivers always scan recursively
		}
		if prof.Type == TypeS3 {
			m.Bucket = s.Bucket
			m.Prefix = strings.Trim(strings.ReplaceAll(s.Prefix, "\\", "/"), "/")
		}
		if s.Writeable && !defaultSet[component] {
			m.IsDefault = true
			defaultSet[component] = true
		}
		cfg.Mounts = append(cfg.Mounts, m)
	}

	gallerySources, err := readLegacySources("gallery.json")
	if err != nil {
		return Config{}, err
	}
	for _, s := range gallerySources {
		addSource(s, ComponentGallery)
	}
	booksSources, err := readLegacySources("books.json")
	if err != nil {
		return Config{}, err
	}
	for _, s := range booksSources {
		addSource(s, ComponentBooks)
	}

	// Builtin music directory becomes a local profile + default mount so the
	// music component migrates from its fixed directory to mounts without
	// moving any files.
	musicProfile := Profile{ID: uuid.NewString(), Name: "内置音乐目录", Type: TypeLocal, Root: filepath.Clean(config.MusicDir)}
	cfg.Profiles = append(cfg.Profiles, musicProfile)
	cfg.Mounts = append(cfg.Mounts, Mount{
		ID: uuid.NewString(), ProfileID: musicProfile.ID, Component: ComponentMusic,
		Name: "内置音乐目录", Writeable: true, Recursive: true, IsDefault: true,
	})
	return cfg, nil
}

// --- CRUD -----------------------------------------------------------------

func FindProfile(c Config, id string) (Profile, bool) {
	for _, p := range c.Profiles {
		if p.ID == id {
			return p, true
		}
	}
	return Profile{}, false
}

func FindMount(c Config, id string) (Mount, bool) {
	for _, m := range c.Mounts {
		if m.ID == id {
			return m, true
		}
	}
	return Mount{}, false
}

// References returns every mount using a profile.
func References(profileID string) ([]Mount, error) {
	c, err := Load()
	if err != nil {
		return nil, err
	}
	var out []Mount
	for _, m := range c.Mounts {
		if m.ProfileID == profileID {
			out = append(out, m)
		}
	}
	return out, nil
}

// CreateProfile adds a connection. An S3 profile must include its secret.
func CreateProfile(p Profile) (Profile, error) {
	if p.ID == "" {
		p.ID = uuid.NewString()
	}
	if err := ValidateProfile(&p, true); err != nil {
		return Profile{}, err
	}
	_, err := Update(func(c *Config) error {
		if len(c.Profiles) >= maxProfiles {
			return fmt.Errorf("storage: too many profiles")
		}
		c.Profiles = append(c.Profiles, p)
		return nil
	})
	if err != nil {
		return Profile{}, err
	}
	return p, nil
}

// UpdateProfile edits a connection in place. Type is immutable and every
// mount referencing the profile picks the change up immediately. A blank
// secret keeps the stored one.
func UpdateProfile(id string, patch Profile) (Profile, error) {
	var out Profile
	_, err := Update(func(c *Config) error {
		for i := range c.Profiles {
			if c.Profiles[i].ID != id {
				continue
			}
			old := c.Profiles[i]
			if patch.Type != "" && patch.Type != old.Type {
				return fmt.Errorf("%w: 连接类型不可更改，请新建连接", ErrInvalidProfile)
			}
			merged := old
			merged.Name = patch.Name
			merged.Note = patch.Note
			merged.Root = patch.Root
			merged.Endpoint = patch.Endpoint
			merged.Region = patch.Region
			merged.AccessKey = patch.AccessKey
			merged.PathStyle = patch.PathStyle
			if len(patch.Secret) > 0 {
				merged.Secret = patch.Secret
				merged.SecretEnc = ""
			}
			if err := ValidateProfile(&merged, false); err != nil {
				return err
			}
			// ValidateProfile clears the other type's fields (and the
			// secret for local profiles); restore a kept secret.
			if merged.Type == TypeS3 && len(patch.Secret) == 0 {
				merged.Secret = old.Secret
				merged.SecretEnc = old.SecretEnc
			}
			c.Profiles[i] = merged
			out = merged
			return nil
		}
		return ErrNotFound
	})
	if err != nil {
		return Profile{}, err
	}
	return out, nil
}

// DeleteProfile removes a connection only when no mount references it.
// Files in the storage itself are never touched.
func DeleteProfile(id string) error {
	_, err := Update(func(c *Config) error {
		refs := 0
		for _, m := range c.Mounts {
			if m.ProfileID == id {
				refs++
			}
		}
		if refs > 0 {
			return fmt.Errorf("%w: 仍有 %d 处引用", ErrProfileInUse, refs)
		}
		for i := range c.Profiles {
			if c.Profiles[i].ID == id {
				c.Profiles = append(c.Profiles[:i], c.Profiles[i+1:]...)
				return nil
			}
		}
		return ErrNotFound
	})
	return err
}

func clearDefaults(c *Config, component, keepID string) {
	for i := range c.Mounts {
		if c.Mounts[i].Component == component && c.Mounts[i].ID != keepID {
			c.Mounts[i].IsDefault = false
		}
	}
}

// CreateMount attaches a profile to a component.
func CreateMount(m Mount) (Mount, error) {
	if m.ID == "" {
		m.ID = uuid.NewString()
	}
	_, err := Update(func(c *Config) error {
		if len(c.Mounts) >= maxMounts {
			return fmt.Errorf("storage: too many mounts")
		}
		prof, ok := FindProfile(*c, m.ProfileID)
		if !ok {
			return fmt.Errorf("%w: 存储连接不存在", ErrInvalidMount)
		}
		if _, dup := FindMount(*c, m.ID); dup {
			return fmt.Errorf("%w: 挂载 ID 重复", ErrInvalidMount)
		}
		if err := ValidateMount(&m, prof); err != nil {
			return err
		}
		if m.IsDefault {
			clearDefaults(c, m.Component, m.ID)
		}
		c.Mounts = append(c.Mounts, m)
		return nil
	})
	if err != nil {
		return Mount{}, err
	}
	return m, nil
}

// UpdateMount edits a mount, optionally moving it to another profile.
func UpdateMount(id string, patch Mount) (Mount, error) {
	var out Mount
	_, err := Update(func(c *Config) error {
		for i := range c.Mounts {
			if c.Mounts[i].ID != id {
				continue
			}
			old := c.Mounts[i]
			if patch.Component != "" && patch.Component != old.Component {
				return fmt.Errorf("%w: 挂载所属组件不可更改", ErrInvalidMount)
			}
			merged := old
			merged.ProfileID = patch.ProfileID
			merged.Name = patch.Name
			merged.SubPath = patch.SubPath
			merged.Bucket = patch.Bucket
			merged.Prefix = patch.Prefix
			merged.Writeable = patch.Writeable
			merged.Recursive = patch.Recursive
			merged.Ignore = patch.Ignore
			merged.IsDefault = patch.IsDefault
			prof, ok := FindProfile(*c, merged.ProfileID)
			if !ok {
				return fmt.Errorf("%w: 存储连接不存在", ErrInvalidMount)
			}
			if err := ValidateMount(&merged, prof); err != nil {
				return err
			}
			if merged.IsDefault {
				clearDefaults(c, merged.Component, merged.ID)
			}
			c.Mounts[i] = merged
			out = merged
			return nil
		}
		return ErrNotFound
	})
	if err != nil {
		return Mount{}, err
	}
	return out, nil
}

// DeleteMount removes one mount. The profile and stored files stay put.
func DeleteMount(id string) error {
	_, err := Update(func(c *Config) error {
		for i := range c.Mounts {
			if c.Mounts[i].ID == id {
				c.Mounts = append(c.Mounts[:i], c.Mounts[i+1:]...)
				return nil
			}
		}
		return ErrNotFound
	})
	return err
}

// EnsureProfile returns the existing profile matching params (same local
// root, or same S3 endpoint/region/access key/path-style/secret), creating
// one when none matches. The legacy gallery/books source APIs use it to
// keep working: saving a full legacy source attaches its mount to a shared
// profile instead of editing a profile other components may reference.
func EnsureProfile(params Profile) (Profile, error) {
	c, err := Load()
	if err != nil {
		return Profile{}, err
	}
	secret := params.Secret
	if len(secret) == 0 && len(params.SecretEnc) > 0 {
		if plain, derr := decryptSecret(params.SecretEnc); derr == nil {
			secret = plain
		}
	}
	key := profileKey(params.Type, params.Root, params.Endpoint, params.Region, params.AccessKey, params.PathStyle, secret)
	for _, p := range c.Profiles {
		pSecret := p.Secret
		if len(pSecret) == 0 && len(p.SecretEnc) > 0 {
			if plain, derr := decryptSecret(p.SecretEnc); derr == nil {
				pSecret = plain
			}
		}
		if profileKey(p.Type, p.Root, p.Endpoint, p.Region, p.AccessKey, p.PathStyle, pSecret) == key {
			return p, nil
		}
	}
	params.Secret = secret
	if len(params.SecretEnc) > 0 && len(secret) > 0 {
		params.SecretEnc = ""
	}
	return CreateProfile(params)
}
