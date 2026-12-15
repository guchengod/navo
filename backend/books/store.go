package books

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"flatnasgo-backend/config"
)

const (
	cfgFileName = "books.json"
	maxSources  = 16
)

var (
	storeMu sync.RWMutex
	store   Config
	loaded  bool
)

func configPath() string {
	return filepath.Join(config.DataDir, cfgFileName)
}

// Load returns a working copy of the config. A missing file is an empty library.
func Load() (Config, error) {
	storeMu.RLock()
	if loaded {
		c := cloneConfig(store)
		storeMu.RUnlock()
		applyStorageMounts(&c)
		return c, nil
	}
	storeMu.RUnlock()

	storeMu.Lock()
	defer storeMu.Unlock()
	if loaded {
		c := cloneConfig(store)
		applyStorageMounts(&c)
		return c, nil
	}
	var c Config
	data, err := os.ReadFile(configPath())
	fresh := false
	switch {
	case err == nil:
		if err := json.Unmarshal(data, &c); err != nil {
			return Config{}, fmt.Errorf("books: parse config: %w", err)
		}
	case os.IsNotExist(err):
		fresh = true
	default:
		return Config{}, err
	}
	for i := range c.Sources {
		if c.Sources[i].SecretEnc != "" {
			if plain, err := decryptSecret(c.Sources[i].SecretEnc); err == nil {
				c.Sources[i].Secret = plain
			}
		}
	}
	if fresh || (c.Settings.MaxUploadMB == 0 && c.Settings.FontSize == 0 && c.Settings.LineHeight == 0) {
		// Missing file or a config written before settings existed: start from
		// the shipped defaults instead of zero values.
		c.Settings = DefaultSettings()
	} else {
		c.Settings = normalizeSettings(c.Settings)
	}
	applyStorageMounts(&c)
	store = c
	loaded = true
	return cloneConfig(store), nil
}

// Save persists the config and replaces the in-memory copy.
func Save(next Config) error {
	if len(next.Sources) > maxSources {
		return errors.New("books: too many sources")
	}
	next.Settings = normalizeSettings(next.Settings)
	for i := range next.Sources {
		s := &next.Sources[i]
		if s.Secret != "" {
			enc, err := encryptSecret(s.Secret)
			if err != nil {
				return err
			}
			s.SecretEnc = enc
		}
	}
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	tmp := configPath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, configPath()); err != nil {
		return err
	}
	storeMu.Lock()
	store = cloneConfig(next)
	loaded = true
	storeMu.Unlock()
	return nil
}

// Update mutates the config under the store lock and persists it.
func Update(fn func(*Config) error) (Config, error) {
	storeMu.Lock()
	if !loaded {
		storeMu.Unlock()
		if _, err := Load(); err != nil {
			return Config{}, err
		}
		storeMu.Lock()
	}
	c := cloneConfig(store)
	if err := fn(&c); err != nil {
		storeMu.Unlock()
		return Config{}, err
	}
	storeMu.Unlock()
	if err := Save(c); err != nil {
		return Config{}, err
	}
	return c, nil
}

func normalizeSettings(s Settings) Settings {
	def := DefaultSettings()
	if s.MaxUploadMB <= 0 || s.MaxUploadMB > 8192 {
		s.MaxUploadMB = def.MaxUploadMB
	}
	if s.FontSize < 12 || s.FontSize > 28 {
		s.FontSize = def.FontSize
	}
	if s.LineHeight < 1.2 || s.LineHeight > 2.6 {
		s.LineHeight = def.LineHeight
	}
	return s
}

func cloneConfig(c Config) Config {
	out := Config{
		Sources:  append([]Source(nil), c.Sources...),
		Settings: c.Settings,
	}
	if out.Sources == nil {
		out.Sources = []Source{}
	}
	for i := range out.Sources {
		out.Sources[i].Ignore = append([]string(nil), out.Sources[i].Ignore...)
	}
	return out
}

func secretKey() []byte {
	sum := sha256.Sum256([]byte(config.GetSecretKeyString()))
	return sum[:]
}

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
		return "", errors.New("books: unknown secret format")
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
		return "", errors.New("books: short secret")
	}
	plain, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// ValidateSource checks user input at the trust boundary.
func ValidateSource(s *Source) error {
	s.Name = strings.TrimSpace(s.Name)
	if s.Name == "" || len(s.Name) > 80 {
		return errors.New("名称长度需在 1 到 80 之间")
	}
	switch s.Type {
	case TypeLocal:
		if s.Root == "" || !filepath.IsAbs(s.Root) {
			return errors.New("本地路径必须是绝对路径")
		}
		s.Root = filepath.Clean(s.Root)
		info, err := os.Stat(s.Root)
		if err != nil {
			return fmt.Errorf("本地路径不可访问: %w", err)
		}
		if !info.IsDir() {
			return errors.New("本地路径必须是目录")
		}
		s.Endpoint, s.Region, s.Bucket, s.Prefix = "", "", "", ""
		s.AccessKey, s.Secret, s.SecretEnc = "", "", ""
		s.PathStyle = false
	case TypeS3:
		u, err := url.Parse(strings.TrimSpace(s.Endpoint))
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return errors.New("Endpoint 必须是 http 或 https 地址")
		}
		if strings.TrimSpace(s.Bucket) == "" {
			return errors.New("Bucket 不能为空")
		}
		if strings.Contains(s.Bucket, "/") {
			return errors.New("Bucket 不能包含斜杠")
		}
		if strings.TrimSpace(s.AccessKey) == "" {
			return errors.New("Access Key 不能为空")
		}
		s.Root = ""
		s.Prefix = strings.Trim(strings.ReplaceAll(s.Prefix, "\\", "/"), "/")
	default:
		return errors.New("数据源类型无效")
	}
	return nil
}

// FindSource returns one source by id.
func FindSource(c Config, id string) (Source, bool) {
	for _, s := range c.Sources {
		if s.ID == id {
			return s, true
		}
	}
	return Source{}, false
}
