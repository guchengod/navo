package gallery

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type s3Driver struct {
	client    *minio.Client
	bucket    string
	prefix    string
	recursive bool
}

func newS3Driver(s Source, secret string) (Driver, error) {
	u, err := url.Parse(strings.TrimSpace(s.Endpoint))
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("gallery: invalid S3 endpoint")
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
	return &s3Driver{client: client, bucket: s.Bucket, prefix: strings.Trim(s.Prefix, "/"), recursive: s.Recursive}, nil
}

func (d *s3Driver) fullPrefix(prefix string) string {
	base := strings.Trim(d.prefix, "/")
	prefix = strings.Trim(strings.ReplaceAll(prefix, "\\", "/"), "/")
	switch {
	case base == "" && prefix == "":
		return ""
	case base == "":
		return prefix + "/"
	case prefix == "":
		return base + "/"
	default:
		return base + "/" + prefix + "/"
	}
}

func mapS3Error(err error) error {
	if err == nil {
		return nil
	}
	resp := minio.ToErrorResponse(err)
	switch resp.Code {
	case "NoSuchKey", "NoSuchObject":
		return ErrNotFound
	case "NoSuchBucket":
		return fmt.Errorf("gallery: bucket not found")
	case "AccessDenied", "InvalidAccessKeyId", "SignatureDoesNotMatch":
		return fmt.Errorf("gallery: access denied")
	}
	return err
}

func (d *s3Driver) List(ctx context.Context, prefix string, limit int) ([]Item, error) {
	if limit <= 0 || limit > 2000 {
		limit = 2000
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	items := make([]Item, 0, 32)
	for obj := range d.client.ListObjects(ctx, d.bucket, minio.ListObjectsOptions{
		Prefix:    d.fullPrefix(prefix),
		Recursive: d.recursive,
	}) {
		if obj.Err != nil {
			return nil, mapS3Error(obj.Err)
		}
		if strings.HasSuffix(obj.Key, "/") {
			continue
		}
		kind, ok := KindForExt(path.Ext(obj.Key))
		if !ok {
			continue
		}
		items = append(items, Item{
			Key:     obj.Key,
			Name:    path.Base(obj.Key),
			Size:    obj.Size,
			ModTime: obj.LastModified,
			Kind:    kind,
			ETag:    strings.Trim(obj.ETag, `"`),
		})
		if len(items) >= limit {
			break
		}
	}
	return items, ctx.Err()
}

func (d *s3Driver) Stat(ctx context.Context, key string) (Item, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	info, err := d.client.StatObject(ctx, d.bucket, key, minio.StatObjectOptions{})
	if err != nil {
		return Item{}, mapS3Error(err)
	}
	kind, ok := KindForExt(path.Ext(key))
	if !ok {
		return Item{}, ErrUnsupported
	}
	return Item{
		Key:     key,
		Name:    path.Base(key),
		Size:    info.Size,
		ModTime: info.LastModified,
		Kind:    kind,
		ETag:    strings.Trim(info.ETag, `"`),
	}, nil
}

func (d *s3Driver) Open(ctx context.Context, key string) (io.ReadCloser, int64, error) {
	obj, err := d.client.GetObject(ctx, d.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, 0, mapS3Error(err)
	}
	info, err := obj.Stat()
	if err != nil {
		obj.Close()
		return nil, 0, mapS3Error(err)
	}
	return obj, info.Size, nil
}

func (d *s3Driver) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	_, err := d.client.PutObject(ctx, d.bucket, key, r, size, minio.PutObjectOptions{ContentType: contentType})
	return mapS3Error(err)
}

func (d *s3Driver) Test(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	ok, err := d.client.BucketExists(ctx, d.bucket)
	if err != nil {
		return mapS3Error(err)
	}
	if !ok {
		return fmt.Errorf("gallery: bucket not found")
	}
	return nil
}
