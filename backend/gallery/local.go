package gallery

import (
	"context"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

type localDriver struct {
	root      string
	realRoot  string
	recursive bool
	ignore    map[string]bool
}

func newLocalDriver(s Source) (Driver, error) {
	root, err := filepath.Abs(s.Root)
	if err != nil {
		return nil, err
	}
	root = filepath.Clean(root)
	realRoot := root
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		realRoot = resolved
	}
	ignore := make(map[string]bool, len(s.Ignore))
	for _, name := range s.Ignore {
		name = strings.TrimSpace(name)
		if name != "" {
			ignore[name] = true
		}
	}
	return &localDriver{root: root, realRoot: realRoot, recursive: s.Recursive, ignore: ignore}, nil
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

func (d *localDriver) resolveExisting(key string) (string, error) {
	full, err := d.resolve(key)
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(full)
	if err != nil {
		if os.IsNotExist(err) {
			return "", ErrNotFound
		}
		return "", err
	}
	rel, err := filepath.Rel(d.realRoot, real)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", ErrInvalidPath
	}
	return real, nil
}

func (d *localDriver) List(ctx context.Context, prefix string, limit int) ([]Item, error) {
	if limit <= 0 || limit > 2000 {
		limit = 2000
	}
	base := d.root
	if prefix != "" {
		resolved, err := d.resolveExisting(prefix)
		if err != nil {
			return nil, err
		}
		base = resolved
	}
	info, err := os.Stat(base)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("gallery: not a directory")
	}

	items := make([]Item, 0, 32)
	add := func(full string, fi os.FileInfo) bool {
		if fi.Mode()&os.ModeSymlink != 0 {
			return true
		}
		name := fi.Name()
		if d.ignore[name] || strings.HasPrefix(name, ".") {
			return true
		}
		kind, ok := KindForExt(filepath.Ext(name))
		if !ok {
			return true
		}
		rel, err := filepath.Rel(d.root, full)
		if err != nil {
			return true
		}
		items = append(items, Item{
			Key:     filepath.ToSlash(rel),
			Name:    name,
			Size:    fi.Size(),
			ModTime: fi.ModTime(),
			Kind:    kind,
			ETag:    fmt.Sprintf("%d-%d", fi.Size(), fi.ModTime().UnixNano()),
		})
		return len(items) < limit
	}

	if d.recursive {
		err = filepath.WalkDir(base, func(p string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return nil
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if entry.IsDir() {
				name := entry.Name()
				if p != base && (d.ignore[name] || strings.HasPrefix(name, ".")) {
					return filepath.SkipDir
				}
				return nil
			}
			fi, statErr := entry.Info()
			if statErr != nil {
				return nil
			}
			if !add(p, fi) {
				return filepath.SkipAll
			}
			return nil
		})
		if err != nil && err != filepath.SkipAll {
			return nil, err
		}
	} else {
		entries, readErr := os.ReadDir(base)
		if readErr != nil {
			return nil, readErr
		}
		for _, entry := range entries {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if entry.IsDir() {
				continue
			}
			fi, statErr := entry.Info()
			if statErr != nil {
				continue
			}
			if !add(filepath.Join(base, entry.Name()), fi) {
				break
			}
		}
	}
	return items, nil
}

func (d *localDriver) Stat(ctx context.Context, key string) (Item, error) {
	full, err := d.resolveExisting(key)
	if err != nil {
		return Item{}, err
	}
	fi, err := os.Stat(full)
	if err != nil {
		if os.IsNotExist(err) {
			return Item{}, ErrNotFound
		}
		return Item{}, err
	}
	if fi.IsDir() {
		return Item{}, ErrNotFound
	}
	kind, ok := KindForExt(filepath.Ext(key))
	if !ok {
		return Item{}, ErrUnsupported
	}
	return Item{
		Key:     filepath.ToSlash(path.Clean(key)),
		Name:    fi.Name(),
		Size:    fi.Size(),
		ModTime: fi.ModTime(),
		Kind:    kind,
		ETag:    fmt.Sprintf("%d-%d", fi.Size(), fi.ModTime().UnixNano()),
	}, nil
}

func (d *localDriver) Open(ctx context.Context, key string) (io.ReadCloser, int64, error) {
	full, err := d.resolveExisting(key)
	if err != nil {
		return nil, 0, err
	}
	fi, err := os.Stat(full)
	if err != nil {
		return nil, 0, err
	}
	if fi.IsDir() {
		return nil, 0, ErrNotFound
	}
	f, err := os.Open(full)
	if err != nil {
		return nil, 0, err
	}
	return f, fi.Size(), nil
}

func (d *localDriver) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error {
	full, err := d.resolve(key)
	if err != nil {
		return err
	}
	dir := filepath.Dir(full)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(d.realRoot, realDir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ErrInvalidPath
	}
	tmp, err := os.CreateTemp(dir, ".gallery-upload-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := io.Copy(tmp, r); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return err
	}
	return os.Rename(tmpName, full)
}

func (d *localDriver) Test(ctx context.Context) error {
	info, err := os.Stat(d.root)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("gallery: path is not a directory")
	}
	_, err = os.ReadDir(d.root)
	return err
}
