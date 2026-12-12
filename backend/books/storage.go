package books

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// fileInfo is the minimum a driver has to report about one stored file.
type fileInfo struct {
	Key     string
	Size    int64
	ModTime time.Time
}

// driver is the storage boundary. Keys always use forward slashes and are
// relative to the source (local root or bucket prefix).
type driver interface {
	List(ctx context.Context) ([]fileInfo, error)
	Stat(ctx context.Context, key string) (fileInfo, error)
	Open(ctx context.Context, key string) (io.ReadCloser, error)
	OpenRange(ctx context.Context, key string, off, length int64) (io.ReadCloser, error)
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error
	Test(ctx context.Context) error
}

func newDriver(s Source) (driver, error) {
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
		return nil, fmt.Errorf("books: unknown source type %q", s.Type)
	}
}

// ── local ────────────────────────────────────────────────────────────────

type localDriver struct {
	root   string
	ignore map[string]bool
}

func newLocalDriver(s Source) (driver, error) {
	root, err := filepath.Abs(s.Root)
	if err != nil {
		return nil, err
	}
	ignore := make(map[string]bool, len(s.Ignore))
	for _, name := range s.Ignore {
		name = strings.TrimSpace(name)
		if name != "" {
			ignore[name] = true
		}
	}
	// Defaults every NAS user expects to be skipped.
	for _, name := range []string{".DS_Store", "@eaDir", "#recycle", ".thumbnails"} {
		ignore[name] = true
	}
	return &localDriver{root: filepath.Clean(root), ignore: ignore}, nil
}

func (d *localDriver) resolve(key string) (string, error) {
	key = strings.TrimPrefix(strings.ReplaceAll(key, "\\", "/"), "/")
	if key == "" || strings.ContainsRune(key, 0) {
		return "", ErrInvalidPath
	}
	clean := path.Clean(key)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", ErrInvalidPath
	}
	full := filepath.Join(d.root, filepath.FromSlash(clean))
	rel, err := filepath.Rel(d.root, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", ErrInvalidPath
	}
	return full, nil
}

func (d *localDriver) List(ctx context.Context) ([]fileInfo, error) {
	var out []fileInfo
	err := filepath.WalkDir(d.root, func(p string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil // unreachable subtree, keep scanning
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if entry.IsDir() {
			if p != d.root && d.ignore[entry.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if d.ignore[entry.Name()] || strings.HasPrefix(entry.Name(), ".") {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(d.root, p)
		if err != nil {
			return nil
		}
		out = append(out, fileInfo{
			Key:     filepath.ToSlash(rel),
			Size:    info.Size(),
			ModTime: info.ModTime(),
		})
		return nil
	})
	return out, err
}

func (d *localDriver) Stat(_ context.Context, key string) (fileInfo, error) {
	full, err := d.resolve(key)
	if err != nil {
		return fileInfo{}, err
	}
	info, err := os.Stat(full)
	if err != nil {
		if os.IsNotExist(err) {
			return fileInfo{}, ErrNotFound
		}
		return fileInfo{}, err
	}
	if info.IsDir() {
		return fileInfo{}, ErrInvalidPath
	}
	return fileInfo{Key: key, Size: info.Size(), ModTime: info.ModTime()}, nil
}

func (d *localDriver) Open(_ context.Context, key string) (io.ReadCloser, error) {
	full, err := d.resolve(key)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(full)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return f, nil
}

func (d *localDriver) OpenRange(_ context.Context, key string, off, length int64) (io.ReadCloser, error) {
	full, err := d.resolve(key)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(full)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if _, err := f.Seek(off, io.SeekStart); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func (d *localDriver) Put(_ context.Context, key string, r io.Reader, _ int64, _ string) error {
	full, err := d.resolve(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(full), ".books-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := io.Copy(tmp, r); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	return os.Rename(name, full)
}

func (d *localDriver) Test(_ context.Context) error {
	info, err := os.Stat(d.root)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return ErrInvalidPath
	}
	probe, err := os.CreateTemp(d.root, ".books-probe-*")
	if err != nil {
		return nil // readable but not writable: still a usable read-only source
	}
	name := probe.Name()
	probe.Close()
	os.Remove(name)
	return nil
}

// ── s3 ───────────────────────────────────────────────────────────────────

type s3Driver struct {
	client *minio.Client
	bucket string
	prefix string
}

func newS3Driver(s Source, secret string) (driver, error) {
	u, err := url.Parse(strings.TrimSpace(s.Endpoint))
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("books: invalid S3 endpoint")
	}
	lookup := minio.BucketLookupAuto
	if s.PathStyle {
		lookup = minio.BucketLookupPath
	}
	client, err := minio.New(u.Host, &minio.Options{
		Creds:        credentials.NewStaticV4(s.AccessKey, secret, ""),
		Secure:       u.Scheme == "https",
		Region:       s.Region,
		BucketLookup: lookup,
	})
	if err != nil {
		return nil, err
	}
	return &s3Driver{
		client: client,
		bucket: s.Bucket,
		prefix: strings.Trim(s.Prefix, "/"),
	}, nil
}

func (d *s3Driver) fullKey(key string) string {
	key = strings.TrimPrefix(key, "/")
	if d.prefix == "" {
		return key
	}
	return d.prefix + "/" + key
}

func mapS3Error(err error) error {
	if err == nil {
		return nil
	}
	resp := minio.ToErrorResponse(err)
	switch resp.Code {
	case "NoSuchKey", "NoSuchBucket", "NotFound":
		return ErrNotFound
	case "AccessDenied", "InvalidAccessKeyId", "SignatureDoesNotMatch":
		return fmt.Errorf("访问被拒绝（%s）", resp.Code)
	}
	return err
}

func (d *s3Driver) List(ctx context.Context) ([]fileInfo, error) {
	out := make([]fileInfo, 0, 256)
	for obj := range d.client.ListObjects(ctx, d.bucket, minio.ListObjectsOptions{
		Prefix:    d.prefix,
		Recursive: true,
	}) {
		if obj.Err != nil {
			return nil, mapS3Error(obj.Err)
		}
		if strings.HasSuffix(obj.Key, "/") {
			continue
		}
		key := strings.TrimPrefix(obj.Key, d.prefix)
		key = strings.TrimPrefix(key, "/")
		if key == "" {
			continue
		}
		out = append(out, fileInfo{Key: key, Size: obj.Size, ModTime: obj.LastModified})
	}
	return out, nil
}

func (d *s3Driver) Stat(ctx context.Context, key string) (fileInfo, error) {
	info, err := d.client.StatObject(ctx, d.bucket, d.fullKey(key), minio.StatObjectOptions{})
	if err != nil {
		return fileInfo{}, mapS3Error(err)
	}
	return fileInfo{Key: key, Size: info.Size, ModTime: info.LastModified}, nil
}

func (d *s3Driver) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	obj, err := d.client.GetObject(ctx, d.bucket, d.fullKey(key), minio.GetObjectOptions{})
	if err != nil {
		return nil, mapS3Error(err)
	}
	if _, err := obj.Stat(); err != nil {
		obj.Close()
		return nil, mapS3Error(err)
	}
	return obj, nil
}

func (d *s3Driver) OpenRange(ctx context.Context, key string, off, length int64) (io.ReadCloser, error) {
	opts := minio.GetObjectOptions{}
	if err := opts.SetRange(off, off+length-1); err != nil {
		return nil, err
	}
	obj, err := d.client.GetObject(ctx, d.bucket, d.fullKey(key), opts)
	if err != nil {
		return nil, mapS3Error(err)
	}
	return obj, nil
}

func (d *s3Driver) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error {
	_, err := d.client.PutObject(ctx, d.bucket, d.fullKey(key), r, size, minio.PutObjectOptions{ContentType: contentType})
	return mapS3Error(err)
}

func (d *s3Driver) Test(ctx context.Context) error {
	ok, err := d.client.BucketExists(ctx, d.bucket)
	if err != nil {
		return mapS3Error(err)
	}
	if !ok {
		return fmt.Errorf("桶 %s 不存在", d.bucket)
	}
	return nil
}
