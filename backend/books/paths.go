package books

// LocalPath lets the index read a local file without copying it.
func (d *localDriver) LocalPath(key string) (string, bool) {
	full, err := d.resolve(key)
	if err != nil {
		return "", false
	}
	return full, true
}

// LocalPath is always false for object storage; callers fall back to a cached copy.
func (d *s3Driver) LocalPath(string) (string, bool) { return "", false }
