// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package handler

import (
	"bytes"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/store/blobstore"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// MakeBlobHandler serves content-addressed preview blobs and workspace-relative media files
// with ETag caching and HTTP Range support for audio/video scrubbing.
func MakeBlobHandler(application *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		slug := strings.TrimSpace(c.Param("slug"))
		ref := strings.TrimSpace(c.Param("ref"))
		storeURI := strings.TrimSpace(c.Query("store"))
		if slug == "" || ref == "" {
			c.JSON(http.StatusBadRequest, gin.H{"code": "invalid_input", "message": "workspace slug and blob ref are required"})
			return
		}
		if err := validateHTTPStoreURI(storeURI); err != nil {
			WriteAPIError(c, err)
			return
		}
		ctx := app.WithStrictSlugLookup(c.Request.Context())
		rc, meta, err := application.OpenWorkspaceBlob(ctx, slug, ref, storeURI)
		if err != nil {
			writeBlobError(c, err)
			return
		}
		defer func() { _ = rc.Close() }()

		if meta.MIMEType != "" {
			c.Header("Content-Type", meta.MIMEType)
		}
		setBlobSecurityHeaders(c, meta.MIMEType)
		if writeETagAndCheckNotModified(c, meta.SHA256) {
			return
		}
		if strings.HasPrefix(ref, "rel:") {
			c.Header("Cache-Control", "no-cache")
		} else {
			c.Header("Cache-Control", "public, max-age=31536000, immutable")
		}
		name := meta.Filename
		if name == "" {
			name = "blob"
		}
		modTime := meta.CreatedAt
		if modTime.IsZero() {
			modTime = time.Now().UTC()
		}
		http.ServeContent(c.Writer, c.Request, name, modTime, rc)
	}
}

func writeBlobError(c *gin.Context, err error) {
	WriteAPIError(c, err)
}

func writeETagAndCheckNotModified(c *gin.Context, sha string) bool {
	if sha == "" {
		return false
	}
	etag := fmt.Sprintf(`"%s"`, sha)
	c.Header("ETag", etag)
	if ifNoneMatchMatches(c.GetHeader("If-None-Match"), etag) {
		c.Status(http.StatusNotModified)
		return true
	}
	return false
}

func ifNoneMatchMatches(headerVal, etag string) bool {
	raw := strings.TrimSpace(headerVal)
	if raw == "" {
		return false
	}
	if raw == "*" {
		return true
	}
	target := strings.TrimPrefix(etag, "W/")
	for _, part := range strings.Split(raw, ",") {
		cand := strings.TrimSpace(part)
		cand = strings.TrimPrefix(cand, "W/")
		if cand == target {
			return true
		}
	}
	return false
}

// MakeGitHeadBlobHandler serves a workspace-relative asset from git HEAD for instant before/after comparison.
func MakeGitHeadBlobHandler(application *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		slug := strings.TrimSpace(c.Param("slug"))
		rawPath := strings.TrimPrefix(c.Param("relPath"), "/")
		if slug == "" || rawPath == "" {
			c.JSON(http.StatusBadRequest, gin.H{"code": "invalid_input", "message": "workspace slug and relative path are required"})
			return
		}
		ctx := app.WithStrictSlugLookup(c.Request.Context())
		ws, err := application.ResolveWorkspaceBySlug(ctx, slug)
		if err != nil {
			WriteAPIError(c, err)
			return
		}
		data, err := workspace.ReadGitHeadBlob(ctx, ws.Path, rawPath)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"code": "not_found", "message": "file not present in git HEAD"})
			return
		}
		mt := blobstore.DetectMIME(filepath.Base(rawPath), "", data)
		c.Header("Content-Type", mt)
		setBlobSecurityHeaders(c, mt)
		c.Header("Cache-Control", "no-cache")
		http.ServeContent(c.Writer, c.Request, filepath.Base(rawPath), time.Time{}, bytes.NewReader(data))
	}
}
