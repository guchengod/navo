package handlers

import (
	"context"
	"errors"
	"net/http"
	"time"

	"flatnasgo-backend/storage"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func storageFail(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, gin.H{"error": message, "code": code})
}

func storageMapError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, storage.ErrNotFound):
		storageFail(c, http.StatusNotFound, "not_found", "资源不存在")
	case errors.Is(err, storage.ErrProfileInUse):
		storageFail(c, http.StatusConflict, "profile_in_use", err.Error())
	case errors.Is(err, storage.ErrInvalidProfile), errors.Is(err, storage.ErrInvalidMount):
		storageFail(c, http.StatusBadRequest, "invalid_storage", err.Error())
	default:
		storageFail(c, http.StatusInternalServerError, "internal", err.Error())
	}
}

type storageProfileRequest struct {
	Name      string `json:"name"`
	Type      string `json:"type"`
	Root      string `json:"root"`
	Endpoint  string `json:"endpoint"`
	Region    string `json:"region"`
	AccessKey string `json:"accessKey"`
	Secret    string `json:"secret"`
	PathStyle bool   `json:"pathStyle"`
	Note      string `json:"note"`
}

func (r storageProfileRequest) toProfile() storage.Profile {
	secVal := r.Secret
	p := storage.Profile{
		Name: r.Name, Type: r.Type, Root: r.Root, Endpoint: r.Endpoint,
		Region: r.Region, AccessKey: r.AccessKey, PathStyle: r.PathStyle, Note: r.Note,
	}
	p.Secret = secVal
	return p
}

type mountRef struct {
	ID        string `json:"id"`
	Component string `json:"component"`
	Name      string `json:"name"`
}

type profileView struct {
	storage.Profile
	RefCount int        `json:"refCount"`
	Refs     []mountRef `json:"refs"`
}

func toProfileView(p storage.Profile, cfg storage.Config) profileView {
	v := profileView{Profile: p.Sanitized(), Refs: []mountRef{}}
	for _, m := range cfg.Mounts {
		if m.ProfileID == p.ID {
			v.Refs = append(v.Refs, mountRef{ID: m.ID, Component: m.Component, Name: m.Name})
		}
	}
	v.RefCount = len(v.Refs)
	return v
}

// StorageProfilesList returns connections with their mount references.
func StorageProfilesList(c *gin.Context) {
	cfg, err := storage.Load()
	if err != nil {
		storageMapError(c, err)
		return
	}
	out := make([]profileView, 0, len(cfg.Profiles))
	for _, p := range cfg.Profiles {
		out = append(out, toProfileView(p, cfg))
	}
	c.JSON(http.StatusOK, gin.H{"profiles": out})
}

func StorageProfileCreate(c *gin.Context) {
	var req storageProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		storageFail(c, http.StatusBadRequest, "invalid_json", "参数不合法")
		return
	}
	p, err := storage.CreateProfile(req.toProfile())
	if err != nil {
		storageMapError(c, err)
		return
	}
	cfg, _ := storage.Load()
	c.JSON(http.StatusCreated, gin.H{"profile": toProfileView(p, cfg)})
}

func StorageProfileUpdate(c *gin.Context) {
	var req storageProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		storageFail(c, http.StatusBadRequest, "invalid_json", "参数不合法")
		return
	}
	p, err := storage.UpdateProfile(c.Param("id"), req.toProfile())
	if err != nil {
		storageMapError(c, err)
		return
	}
	cfg, _ := storage.Load()
	c.JSON(http.StatusOK, gin.H{"profile": toProfileView(p, cfg)})
}

func StorageProfileDelete(c *gin.Context) {
	id := c.Param("id")
	refs, err := storage.References(id)
	if err != nil {
		storageMapError(c, err)
		return
	}
	if len(refs) > 0 {
		view := make([]mountRef, 0, len(refs))
		for _, m := range refs {
			view = append(view, mountRef{ID: m.ID, Component: m.Component, Name: m.Name})
		}
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{
			"error": "该连接仍被挂载引用，请先解除引用",
			"code":  "profile_in_use",
			"refs":  view,
		})
		return
	}
	if err := storage.DeleteProfile(id); err != nil {
		storageMapError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func StorageProfileTest(c *gin.Context) {
	cfg, err := storage.Load()
	if err != nil {
		storageMapError(c, err)
		return
	}
	p, ok := storage.FindProfile(cfg, c.Param("id"))
	if !ok {
		storageFail(c, http.StatusNotFound, "profile_not_found", "存储连接不存在")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 12*time.Second)
	defer cancel()
	start := time.Now()
	if err := storage.TestProfile(ctx, p); err != nil {
		storageFail(c, http.StatusBadGateway, "profile_unreachable", err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "latencyMs": time.Since(start).Milliseconds()})
}

type storageMountRequest struct {
	ProfileID string   `json:"profileId"`
	Component string   `json:"component"`
	Name      string   `json:"name"`
	SubPath   string   `json:"subPath"`
	Bucket    string   `json:"bucket"`
	Prefix    string   `json:"prefix"`
	Writeable bool     `json:"writeable"`
	Recursive bool     `json:"recursive"`
	Ignore    []string `json:"ignore"`
	IsDefault bool     `json:"isDefault"`
}

func (r storageMountRequest) toMount() storage.Mount {
	return storage.Mount{
		ProfileID: r.ProfileID, Component: r.Component, Name: r.Name,
		SubPath: r.SubPath, Bucket: r.Bucket, Prefix: r.Prefix,
		Writeable: r.Writeable, Recursive: r.Recursive, Ignore: r.Ignore, IsDefault: r.IsDefault,
	}
}

type mountView struct {
	storage.Mount
	ProfileName string `json:"profileName"`
	ProfileType string `json:"profileType"`
	// ProfileRoot is set for local profiles, ProfileEndpoint for S3 ones.
	ProfileRoot     string `json:"profileRoot,omitempty"`
	ProfileEndpoint string `json:"profileEndpoint,omitempty"`
}

func toMountView(m storage.Mount, cfg storage.Config) mountView {
	v := mountView{Mount: m}
	if p, ok := storage.FindProfile(cfg, m.ProfileID); ok {
		v.ProfileName = p.Name
		v.ProfileType = p.Type
		v.ProfileRoot = p.Root
		v.ProfileEndpoint = p.Endpoint
	}
	return v
}

func StorageMountsList(c *gin.Context) {
	cfg, err := storage.Load()
	if err != nil {
		storageMapError(c, err)
		return
	}
	component := c.Query("component")
	out := []mountView{}
	for _, m := range cfg.Mounts {
		if component == "" || m.Component == component {
			out = append(out, toMountView(m, cfg))
		}
	}
	c.JSON(http.StatusOK, gin.H{"mounts": out})
}

func StorageMountCreate(c *gin.Context) {
	var req storageMountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		storageFail(c, http.StatusBadRequest, "invalid_json", "参数不合法")
		return
	}
	m, err := storage.CreateMount(req.toMount())
	if err != nil {
		storageMapError(c, err)
		return
	}
	cfg, _ := storage.Load()
	c.JSON(http.StatusCreated, gin.H{"mount": toMountView(m, cfg)})
}

func StorageMountUpdate(c *gin.Context) {
	var req storageMountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		storageFail(c, http.StatusBadRequest, "invalid_json", "参数不合法")
		return
	}
	m, err := storage.UpdateMount(c.Param("id"), req.toMount())
	if err != nil {
		storageMapError(c, err)
		return
	}
	cfg, _ := storage.Load()
	c.JSON(http.StatusOK, gin.H{"mount": toMountView(m, cfg)})
}

func StorageMountDelete(c *gin.Context) {
	if err := storage.DeleteMount(c.Param("id")); err != nil {
		storageMapError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func StorageMountTest(c *gin.Context) {
	resolved, _, _, ok, err := storage.ResolveMountByID(c.Param("id"))
	if err != nil {
		storageMapError(c, err)
		return
	}
	if !ok {
		storageFail(c, http.StatusNotFound, "mount_not_found", "挂载不存在")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 12*time.Second)
	defer cancel()
	start := time.Now()
	if err := storage.TestMount(ctx, resolved); err != nil {
		storageFail(c, http.StatusBadGateway, "mount_unreachable", err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "latencyMs": time.Since(start).Milliseconds(), "mount": resolved.Name})
}

// EnsureStorageMountForLegacy converts a legacy full-source save (gallery or
// books) into a mount on a shared profile, preserving the source ID so
// indexes, signed URLs and widget settings keep resolving.
func EnsureStorageMountForLegacy(component string, r storage.Resolved) (storage.Resolved, error) {
	secVal := r.Secret
	encVal := r.SecretEnc
	params := storage.Profile{
		Name: r.Name, Type: r.Type, Root: r.Root, Endpoint: r.Endpoint,
		Region: r.Region, AccessKey: r.AccessKey, PathStyle: r.PathStyle,
	}
	params.Secret = secVal
	params.SecretEnc = encVal
	prof, err := storage.EnsureProfile(params)
	if err != nil {
		return storage.Resolved{}, err
	}
	mount := storage.Mount{
		ID: r.ID, ProfileID: prof.ID, Component: component, Name: r.Name,
		SubPath: r.SubPath, Bucket: r.Bucket, Prefix: r.Prefix,
		Writeable: r.Writeable, Recursive: r.Recursive, Ignore: r.Ignore, IsDefault: r.IsDefault,
	}
	if mount.ID == "" {
		mount.ID = uuid.NewString()
	}
	if _, _, _, exists, rerr := storage.ResolveMountByID(mount.ID); rerr == nil && exists {
		if _, uerr := storage.UpdateMount(mount.ID, mount); uerr != nil {
			return storage.Resolved{}, uerr
		}
	} else if _, cerr := storage.CreateMount(mount); cerr != nil {
		return storage.Resolved{}, cerr
	}
	resolved, _, _, ok, err := storage.ResolveMountByID(mount.ID)
	if err != nil || !ok {
		return storage.Resolved{}, err
	}
	return resolved, nil
}
