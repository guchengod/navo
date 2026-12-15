package books

import "flatnasgo-backend/storage"

// SourceFromResolved flattens a resolved storage mount back into the Source
// shape the books drivers, scanner and handlers already consume. ID is the
// mount ID (kept equal to the legacy source ID by migration, so the book
// index keeps pointing at the same sources).
func SourceFromResolved(r storage.Resolved) Source {
	s := Source{
		ID: r.ID, Name: r.Name, Type: r.Type, Root: r.Root,
		Endpoint: r.Endpoint, Region: r.Region, Bucket: r.Bucket, Prefix: r.Prefix,
		AccessKey: r.AccessKey, PathStyle: r.PathStyle,
		Writeable: r.Writeable,
		Ignore:    append([]string(nil), r.Ignore...),
		ProfileID: r.ProfileID, IsDefault: r.IsDefault,
	}
	plain := r.Secret
	s.Secret = plain
	enc := r.SecretEnc
	s.SecretEnc = enc
	return s
}

// ResolvedFromSource converts a legacy full source (as accepted by the
// books source APIs) into resolved-mount parameters for the storage
// centre. Root for local sources is the full directory; it becomes the
// profile root with an empty sub-path.
func ResolvedFromSource(s Source) storage.Resolved {
	r := storage.Resolved{
		ID: s.ID, Name: s.Name, Type: s.Type, Root: s.Root,
		Endpoint: s.Endpoint, Region: s.Region, Bucket: s.Bucket, Prefix: s.Prefix,
		AccessKey: s.AccessKey, PathStyle: s.PathStyle,
		Writeable: s.Writeable, Recursive: true,
		Ignore:    append([]string(nil), s.Ignore...),
		ProfileID: s.ProfileID, IsDefault: s.IsDefault,
	}
	plain := s.Secret
	r.Secret = plain
	enc := s.SecretEnc
	r.SecretEnc = enc
	return r
}

// applyStorageMounts replaces the config's sources with the storage
// centre's resolved books mounts once migration has happened. It runs on
// every Load (including cache hits) so profile and mount edits made in
// Settings take effect without a restart. On any storage error the sources
// already in the clone are kept.
func applyStorageMounts(c *Config) {
	migrated, merr := storage.IsMigrated()
	if merr != nil || !migrated {
		return
	}
	resolved, serr := storage.SourcesForComponent(storage.ComponentBooks)
	if serr != nil {
		return
	}
	c.Sources = make([]Source, 0, len(resolved))
	for _, r := range resolved {
		c.Sources = append(c.Sources, SourceFromResolved(r))
	}
}
