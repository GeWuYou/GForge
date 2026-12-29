// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package webui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestNewHandlerCachingAndStaticAsset404(t *testing.T) {
	htmlDoc := `<!doctype html><html><head><title>GForge Studio</title></head><body><div id="root"></div><script type="module" src="/assets/index-xyz789.js"></script></body></html>`
	fsMap := fstest.MapFS{
		"index.html":             {Data: []byte(htmlDoc)},
		"assets/index-xyz789.js": {Data: []byte("console.log('ok')")},
		"favicons/light.svg":     {Data: []byte("<svg/>")},
	}
	h := newHandler(fsMap)

	// 1. Root index.html serves no-cache + strong ETag and honors If-None-Match 304.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", rec.Code)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Fatalf("GET / Cache-Control = %q, want no-cache", cc)
	}
	etag := rec.Header().Get("ETag")
	if etag == "" {
		t.Fatal("GET / missing ETag header")
	}

	rec304 := httptest.NewRecorder()
	req304 := httptest.NewRequest(http.MethodGet, "/w/my.workspace/overview", nil)
	req304.Header.Set("If-None-Match", etag)
	h.ServeHTTP(rec304, req304)
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("GET SPA route with matching ETag status = %d, want 304", rec304.Code)
	}

	// 2. SPA routes (including dotted workspace slugs) fallback cleanly to index.html.
	for _, route := range []string{"/doctor", "/w/my.workspace/reviews"} {
		r := httptest.NewRecorder()
		h.ServeHTTP(r, httptest.NewRequest(http.MethodGet, route, nil))
		if r.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", route, r.Code)
		}
		if ct := r.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
			t.Fatalf("GET %s Content-Type = %q, want text/html", route, ct)
		}
		if cc := r.Header().Get("Cache-Control"); cc != "no-cache" {
			t.Fatalf("GET %s Cache-Control = %q, want no-cache", route, cc)
		}
	}

	// 3. Existing assets receive immutable cache; favicons receive 1-day cache.
	assetRec := httptest.NewRecorder()
	h.ServeHTTP(assetRec, httptest.NewRequest(http.MethodGet, "/assets/index-xyz789.js", nil))
	if assetRec.Code != http.StatusOK || assetRec.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" {
		t.Fatalf("GET asset status=%d cc=%q", assetRec.Code, assetRec.Header().Get("Cache-Control"))
	}

	favRec := httptest.NewRecorder()
	h.ServeHTTP(favRec, httptest.NewRequest(http.MethodGet, "/favicons/light.svg", nil))
	if favRec.Code != http.StatusOK || favRec.Header().Get("Cache-Control") != "public, max-age=86400" {
		t.Fatalf("GET favicon status=%d cc=%q", favRec.Code, favRec.Header().Get("Cache-Control"))
	}

	// 4. Missing static assets MUST return 404 with no-store (never 200 text/html).
	for _, missing := range []string{"/assets/ReviewInbox-old.js", "/assets/index-old.css", "/favicons/missing.svg", "/stale.js", "/assets"} {
		mr := httptest.NewRecorder()
		h.ServeHTTP(mr, httptest.NewRequest(http.MethodGet, missing, nil))
		if mr.Code != http.StatusNotFound {
			t.Fatalf("GET %s status = %d, want 404", missing, mr.Code)
		}
		if cc := mr.Header().Get("Cache-Control"); cc != "no-store" {
			t.Fatalf("GET %s Cache-Control = %q, want no-store", missing, cc)
		}
	}
}
