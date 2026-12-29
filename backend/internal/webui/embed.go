// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package webui serves the embedded React single-page application.
package webui

import (
	"crypto/sha256"
	"embed"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed all:dist
var distFS embed.FS

var staticAssetExtensions = map[string]struct{}{
	".js":          {},
	".mjs":         {},
	".cjs":         {},
	".css":         {},
	".map":         {},
	".wasm":        {},
	".svg":         {},
	".png":         {},
	".jpg":         {},
	".jpeg":        {},
	".gif":         {},
	".webp":        {},
	".avif":        {},
	".ico":         {},
	".woff":        {},
	".woff2":       {},
	".ttf":         {},
	".otf":         {},
	".json":        {},
	".txt":         {},
	".xml":         {},
	".webmanifest": {},
}

// NewHandler returns an http.Handler serving the embedded React SPA with index.html fallback.
func NewHandler() http.Handler {
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		return http.NotFoundHandler()
	}
	return newHandler(sub)
}

func newHandler(sub fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(sub))
	indexRaw, indexErr := fs.ReadFile(sub, "index.html")
	var indexETag string
	if indexErr == nil {
		sum := sha256.Sum256(indexRaw)
		indexETag = fmt.Sprintf(`"%x"`, sum[:16])
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		clean := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if clean == "" {
			clean = "index.html"
		}
		if clean == "index.html" {
			serveIndexHTML(w, r, indexRaw, indexErr, indexETag)
			return
		}
		if f, openErr := sub.Open(clean); openErr == nil {
			stat, statErr := f.Stat()
			_ = f.Close()
			if statErr == nil && !stat.IsDir() {
				switch {
				case strings.HasPrefix(clean, "assets/"):
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				case strings.HasPrefix(clean, "favicons/"):
					w.Header().Set("Cache-Control", "public, max-age=86400")
				}
				fileServer.ServeHTTP(w, r)
				return
			}
		}
		// Never serve index.html (200 text/html) for missing static assets or hashed chunks.
		if isStaticAssetPath(clean) {
			w.Header().Set("Cache-Control", "no-store")
			http.NotFound(w, r)
			return
		}
		serveIndexHTML(w, r, indexRaw, indexErr, indexETag)
	})
}

func serveIndexHTML(w http.ResponseWriter, r *http.Request, raw []byte, readErr error, etag string) {
	if readErr != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	if etag != "" {
		w.Header().Set("ETag", etag)
		if etagMatches(r.Header.Get("If-None-Match"), etag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(raw)
}

func etagMatches(headerValue, etag string) bool {
	if headerValue == "" || etag == "" {
		return false
	}
	for _, part := range strings.Split(headerValue, ",") {
		candidate := strings.TrimSpace(part)
		if candidate == "*" || candidate == etag || strings.TrimPrefix(candidate, "W/") == etag {
			return true
		}
	}
	return false
}

func isStaticAssetPath(clean string) bool {
	if clean == "assets" || strings.HasPrefix(clean, "assets/") ||
		clean == "favicons" || strings.HasPrefix(clean, "favicons/") {
		return true
	}
	ext := strings.ToLower(path.Ext(clean))
	if ext == "" {
		return false
	}
	_, ok := staticAssetExtensions[ext]
	return ok
}
