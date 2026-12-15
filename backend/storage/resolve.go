package storage

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

func secretPlain(p Profile) string {
	if len(p.Secret) > 0 {
		return p.Secret
	}
	if len(p.SecretEnc) > 0 {
		if plain, err := decryptSecret(p.SecretEnc); err == nil {
			return plain
		}
	}
	return ""
}

// ResolveMount flattens a mount with its profile into the shape the
// component drivers consume.
func ResolveMount(m Mount, p Profile) Resolved {
	r := Resolved{
		ID:        m.ID,
		ProfileID: p.ID,
		Component: m.Component,
		Name:      m.Name,
		Type:      p.Type,
		Endpoint:  p.Endpoint,
		Region:    p.Region,
		Bucket:    m.Bucket,
		Prefix:    m.Prefix,
		SubPath:   m.SubPath,
		AccessKey: p.AccessKey,
		SecretEnc: p.SecretEnc,
		PathStyle: p.PathStyle,
		Writeable: m.Writeable,
		Recursive: m.Recursive,
		Ignore:    append([]string(nil), m.Ignore...),
		IsDefault: m.IsDefault,
	}
	encVal := p.SecretEnc
	r.HasSecret = len(encVal) > 0 || len(p.Secret) > 0
	plainVal := secretPlain(p)
	r.Secret = plainVal
	if p.Type == TypeLocal {
		root := p.Root
		if m.SubPath != "" {
			root = filepath.Join(root, filepath.FromSlash(m.SubPath))
		}
		r.Root = filepath.Clean(root)
	}
	return r
}

// SourcesForComponent resolves every mount of one component, in config order.
func SourcesForComponent(component string) ([]Resolved, error) {
	c, err := Load()
	if err != nil {
		return nil, err
	}
	var out []Resolved
	for _, m := range c.Mounts {
		if m.Component != component {
			continue
		}
		prof, ok := FindProfile(c, m.ProfileID)
		if !ok {
			continue
		}
		out = append(out, ResolveMount(m, prof))
	}
	return out, nil
}

// MountsForComponent returns the mounts of one component (profiles joined).
func MountsForComponent(component string) ([]Mount, error) {
	c, err := Load()
	if err != nil {
		return nil, err
	}
	var out []Mount
	for _, m := range c.Mounts {
		if component == "" || m.Component == component {
			out = append(out, m)
		}
	}
	return out, nil
}

// ResolveMountByID resolves one mount together with its profile.
func ResolveMountByID(id string) (Resolved, Mount, Profile, bool, error) {
	c, err := Load()
	if err != nil {
		return Resolved{}, Mount{}, Profile{}, false, err
	}
	m, ok := FindMount(c, id)
	if !ok {
		return Resolved{}, Mount{}, Profile{}, false, nil
	}
	prof, ok := FindProfile(c, m.ProfileID)
	if !ok {
		return Resolved{}, Mount{}, Profile{}, false, nil
	}
	return ResolveMount(m, prof), m, prof, true, nil
}

// DefaultMountFor picks the component's default mount: the one flagged
// IsDefault, else the first writable, else the first.
func DefaultMountFor(component string) (Resolved, bool, error) {
	sources, err := SourcesForComponent(component)
	if err != nil {
		return Resolved{}, false, err
	}
	for _, s := range sources {
		if s.IsDefault {
			return s, true, nil
		}
	}
	for _, s := range sources {
		if s.Writeable {
			return s, true, nil
		}
	}
	if len(sources) > 0 {
		return sources[0], true, nil
	}
	return Resolved{}, false, nil
}

func s3ClientFor(p Profile) (*minio.Client, error) {
	u, err := url.Parse(strings.TrimSpace(p.Endpoint))
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("storage: invalid S3 endpoint")
	}
	lookup := minio.BucketLookupAuto
	if p.PathStyle {
		lookup = minio.BucketLookupPath
	}
	return minio.New(u.Host, &minio.Options{
		Creds:        credentials.NewStaticV4(p.AccessKey, secretPlain(p), ""),
		Secure:       u.Scheme == "https",
		Region:       p.Region,
		BucketLookup: lookup,
	})
}

func mapS3TestError(err error) error {
	if err == nil {
		return nil
	}
	resp := minio.ToErrorResponse(err)
	switch resp.Code {
	case "AccessDenied", "InvalidAccessKeyId", "SignatureDoesNotMatch":
		return fmt.Errorf("访问被拒绝（%s）", resp.Code)
	case "NoSuchBucket", "NotFound":
		return fmt.Errorf("桶不存在")
	default:
		return err
	}
}

// TestProfile checks a connection on its own: local root reachable, or S3
// endpoint answering with the configured credentials (bucket listing).
func TestProfile(ctx context.Context, p Profile) error {
	switch p.Type {
	case TypeLocal:
		info, err := os.Stat(p.Root)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("根目录不是文件夹")
		}
		return nil
	case TypeS3:
		client, err := s3ClientFor(p)
		if err != nil {
			return err
		}
		_, err = client.ListBuckets(ctx)
		return mapS3TestError(err)
	default:
		return fmt.Errorf("storage: unknown profile type %q", p.Type)
	}
}

// TestMount checks one mount end to end: the resolved local directory
// exists, or the S3 bucket exists.
func TestMount(ctx context.Context, r Resolved) error {
	switch r.Type {
	case TypeLocal:
		info, err := os.Stat(r.Root)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("挂载目录不是文件夹")
		}
		return nil
	case TypeS3:
		p := Profile{
			Type: TypeS3, Endpoint: r.Endpoint, Region: r.Region,
			AccessKey: r.AccessKey, Secret: r.Secret, SecretEnc: r.SecretEnc,
			PathStyle: r.PathStyle,
		}
		client, err := s3ClientFor(p)
		if err != nil {
			return err
		}
		ok, err := client.BucketExists(ctx, r.Bucket)
		if err != nil {
			return mapS3TestError(err)
		}
		if !ok {
			return fmt.Errorf("桶 %s 不存在", r.Bucket)
		}
		return nil
	default:
		return fmt.Errorf("storage: unknown mount type %q", r.Type)
	}
}

// S3ClientForResolved exposes a minio client for a resolved S3 mount so the
// music streamer can proxy object reads without duplicating client setup.
func S3ClientForResolved(r Resolved) (*minio.Client, error) {
	p := Profile{
		Type: TypeS3, Endpoint: r.Endpoint, Region: r.Region,
		AccessKey: r.AccessKey, Secret: r.Secret, SecretEnc: r.SecretEnc,
		PathStyle: r.PathStyle,
	}
	return s3ClientFor(p)
}
