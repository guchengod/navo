package gallery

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
	cfgFileName = "gallery.json"
	maxSources  = 32
	maxTags     = 64
)

var (
	storeMu sync.RWMutex
	store   Config
	loaded  bool
)

func configPath() string {
	return filepath.Join(config.DataDir, cfgFileName)
}

// Load returns the working copy. Missing file means an empty gallery config.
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
	if err == nil {
		if err := json.Unmarshal(data, &c); err != nil {
			return Config{}, fmt.Errorf("gallery: parse config: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return Config{}, err
	}
	for i := range c.Sources {
		if c.Sources[i].SecretEnc != "" {
			plain, err := decryptSecret(c.Sources[i].SecretEnc)
			if err == nil {
				c.Sources[i].Secret = plain
			}
		}
	}
	applyStorageMounts(&c)
	store = c
	loaded = true
	return cloneConfig(store), nil
}

// Save persists and replaces the in-memory config.
func Save(next Config) error {
	if len(next.Sources) > maxSources {
		return fmt.Errorf("gallery: too many sources")
	}
	if len(next.Tags) > maxTags {
		return fmt.Errorf("gallery: too many tags")
	}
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
	defer storeMu.Unlock()
	if !loaded {
		storeMu.Unlock()
		_, err := Load()
		storeMu.Lock()
		if err != nil {
			return Config{}, err
		}
	}
	c := cloneConfig(store)
	if err := fn(&c); err != nil {
		return Config{}, err
	}
	for i := range c.Sources {
		if c.Sources[i].Secret != "" {
			enc, err := encryptSecret(c.Sources[i].Secret)
			if err != nil {
				return Config{}, err
			}
			c.Sources[i].SecretEnc = enc
		}
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return Config{}, err
	}
	tmp := configPath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return Config{}, err
	}
	if err := os.Rename(tmp, configPath()); err != nil {
		return Config{}, err
	}
	store = cloneConfig(c)
	loaded = true
	return cloneConfig(c), nil
}

func cloneConfig(c Config) Config {
	out := Config{
		Sources: append([]Source(nil), c.Sources...),
		Tags:    append([]Tag(nil), c.Tags...),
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
		return "", errors.New("gallery: unknown secret format")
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
		return "", errors.New("gallery: short secret")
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
		s.Endpoint, s.Region, s.Bucket, s.Prefix = "", "", "", ""
		s.AccessKey, s.Secret, s.SecretEnc = "", "", ""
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
		s.Root = ""
		s.Prefix = strings.Trim(strings.ReplaceAll(s.Prefix, "\\", "/"), "/")
	default:
		return errors.New("数据源类型无效")
	}
	return nil
}

// DriverFor builds the storage driver for a source and decrypts its secret.
func DriverFor(s Source) (Driver, error) {
	switch s.Type {
	case TypeLocal:
		return newLocalDriver(s)
	case TypeS3:
		secret := s.Secret
		if secret == "" && s.SecretEnc != "" {
			plain, err := decryptSecret(s.SecretEnc)
			if err != nil {
				return nil, err
			}
			secret = plain
		}
		return newS3Driver(s, secret)
	default:
		return nil, errors.New("gallery: unknown source type")
	}
}

func FindSource(c Config, id string) (Source, bool) {
	for _, s := range c.Sources {
		if s.ID == id {
			return s, true
		}
	}
	return Source{}, false
}

func FindTag(c Config, id string) (Tag, bool) {
	for _, t := range c.Tags {
		if t.ID == id {
			return t, true
		}
	}
	return Tag{}, false
}

func MatchTag(t Tag, key string) bool {
	switch t.Kind {
	case "prefix":
		return strings.HasPrefix(strings.TrimPrefix(key, "/"), strings.Trim(t.Value, "/"))
	case "ext":
		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(key)), ".")
		return ext == strings.TrimPrefix(strings.ToLower(t.Value), ".")
	default:
		return false
	}
}
