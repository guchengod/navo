package handlers

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"flatnasgo-backend/config"
	"flatnasgo-backend/storage"

	"github.com/gin-gonic/gin"
)

func isSupportedMusicFile(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".mp3" || ext == ".flac" || ext == ".wav" || ext == ".m4a" || ext == ".ogg"
}

// UploadMusic handles music file uploads
func UploadMusic(c *gin.Context) {
	form, err := c.MultipartForm()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Bad Request"})
		return
	}

	files := form.File["files"]
	var count int
	var errors []string
	var savedKeys []string
	username := c.GetString("username")
	if username == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	var targetMount storage.Resolved
	var hasTarget bool
	if mountID := c.PostForm("mountId"); mountID != "" {
		r, m, _, ok, rerr := storage.ResolveMountByID(mountID)
		if rerr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "Failed to load storage mounts"})
			return
		}
		if !ok || m.Component != storage.ComponentMusic || !r.Writeable {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "选择的音乐数据源不可用或未设为可写"})
			return
		}
		targetMount = r
		hasTarget = true
	} else {
		var targetErr error
		targetMount, hasTarget, targetErr = musicUploadTarget()
		if targetErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load storage mounts"})
			return
		}
	}
	if !hasTarget {
		c.JSON(http.StatusForbidden, gin.H{"success": false, "error": "没有可写的音乐挂载，请先到存储中心的音乐挂载中设置可写"})
		return
	}

	assetMetaMu.Lock()
	store, metaErr := loadAssetMetaStoreUnlocked()
	if metaErr != nil {
		assetMetaMu.Unlock()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load metadata"})
		return
	}

	for _, file := range files {
		filename := filepath.Base(file.Filename)

		// Simple validation
		if !isSupportedMusicFile(filename) {
			errors = append(errors, fmt.Sprintf("%s: unsupported format", filename))
			continue
		}

		key := musicMountKey(targetMount, filename)
		if targetMount.Type == storage.TypeS3 {
			f, oerr := file.Open()
			if oerr != nil {
				errors = append(errors, fmt.Sprintf("%s: %v", filename, oerr))
				continue
			}
			perr := putMusicObject(c.Request.Context(), targetMount, filename, f, file.Size)
			f.Close()
			if perr != nil {
				errors = append(errors, fmt.Sprintf("%s: %v", filename, perr))
				continue
			}
		} else {
			dir := targetMount.Root
			if dir == "" {
				dir = config.MusicDir
			}
			if err := os.MkdirAll(dir, 0o755); err != nil {
				errors = append(errors, fmt.Sprintf("%s: %v", filename, err))
				continue
			}
			if err := c.SaveUploadedFile(file, filepath.Join(dir, filename)); err != nil {
				errors = append(errors, fmt.Sprintf("%s: %v", filename, err))
				continue
			}
		}
		owner := username
		store.Music[key] = assetMetaEntry{Owner: &owner}
		count++
		savedKeys = append(savedKeys, key)
	}

	if count > 0 {
		if err := saveAssetMetaStoreUnlocked(store); err != nil {
			assetMetaMu.Unlock()
			c.JSON(http.StatusInternalServerError, gin.H{
				"success": false,
				"error":   "Failed to save metadata",
			})
			return
		}
	}
	assetMetaMu.Unlock()

	// Best-effort completion (embedded tags first, then online sources) for
	// each newly uploaded file; failures surface later via the batch job.
	for _, key := range savedKeys {
		go func(k string) { _, _ = completeOneMusicFile(k) }(key)
	}

	if count == 0 && len(errors) > 0 {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"error":   strings.Join(errors, "; "),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"count":   count,
		"errors":  errors,
	})
}

type deleteMusicRequest struct {
	Path    string `json:"path"`
	MountID string `json:"mountId"`
}

// DeleteMusic handles deletion of a music file
func DeleteMusic(c *gin.Context) {
	var req deleteMusicRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}

	if req.Path == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Path is required"})
		return
	}
	username := c.GetString("username")
	if username == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	normalizedPath := normalizeAssetKey(req.Path)
	var resolved storage.Resolved
	fromKey := false
	if req.MountID == "" {
		if _, splitRel, splitResolved, qualified := splitMusicMountKey(req.Path); qualified {
			resolved = splitResolved
			normalizedPath = normalizeAssetKey(splitRel)
			fromKey = true
		}
	}
	if req.MountID != "" {
		r, m, _, ok, rerr := storage.ResolveMountByID(req.MountID)
		if rerr != nil || !ok || m.Component != storage.ComponentMusic {
			c.JSON(http.StatusNotFound, gin.H{"error": "Mount not found"})
			return
		}
		resolved = r
	} else if !fromKey {
		if bm, ok := builtinMountResolved(); ok {
			resolved = bm
		} else {
			resolved = builtinMusicResolvedFallback()
		}
	}
	key := musicMountKey(resolved, normalizedPath)
	var absPath string
	if resolved.Type == storage.TypeLocal {
		absRoot, aerr := filepath.Abs(resolved.Root)
		if aerr != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid path"})
			return
		}
		absPath = filepath.Join(absRoot, filepath.FromSlash(normalizedPath))
		relCheck, rerr := filepath.Rel(absRoot, absPath)
		if rerr != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) {
			c.JSON(http.StatusForbidden, gin.H{"error": "Permission denied"})
			return
		}
		if _, serr := os.Stat(absPath); os.IsNotExist(serr) {
			c.JSON(http.StatusNotFound, gin.H{"error": "File not found"})
			return
		}
	}

	assetMetaMu.Lock()
	store, metaErr := loadAssetMetaStoreUnlocked()
	if metaErr != nil {
		assetMetaMu.Unlock()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load metadata"})
		return
	}
	if store.Music == nil {
		store.Music = map[string]assetMetaEntry{}
	}
	if _, ok := store.Music[key]; !ok && isSupportedMusicFile(normalizedPath) {
		store.Music[key] = assetMetaEntry{Owner: nil}
	}
	entry := store.Music[key]
	if username != "admin" {
		if entry.Owner == nil || strings.TrimSpace(*entry.Owner) == "" || strings.TrimSpace(*entry.Owner) != username {
			assetMetaMu.Unlock()
			c.JSON(http.StatusForbidden, gin.H{"error": "Permission denied"})
			return
		}
	}
	var delErr error
	if resolved.Type == storage.TypeS3 {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
		delErr = deleteMusicObject(ctx, resolved, normalizedPath)
		cancel()
	} else {
		delErr = os.Remove(absPath)
	}
	if delErr != nil {
		assetMetaMu.Unlock()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete file"})
		return
	}
	delete(store.Music, key)
	if resolved.Type == storage.TypeLocal {
		_ = os.Remove(lrcSidecarPath(absPath))
	} else if resolved.Type == storage.TypeS3 {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
		_ = deleteMusicObject(ctx, resolved, musicLrcRel(normalizedPath))
		cancel()
	}
	if metaStore, metaErr := loadMusicMetaUnlocked(); metaErr == nil {
		if _, exists := metaStore[key]; exists {
			delete(metaStore, key)
			_ = saveMusicMetaUnlocked(metaStore)
		}
	}
	musicMetaMu.Unlock()
	if err := saveAssetMetaStoreUnlocked(store); err != nil {
		assetMetaMu.Unlock()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save metadata"})
		return
	}
	assetMetaMu.Unlock()

	c.JSON(http.StatusOK, gin.H{"success": true})
}
