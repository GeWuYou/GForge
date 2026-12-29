// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package blobstore_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/store/blobstore"
)

func TestRefModeDetectsTamperedSourceFile(t *testing.T) {
	ctx := context.Background()
	wsDir := t.TempDir()
	srcFile := filepath.Join(t.TempDir(), "sprite.png")
	if err := os.WriteFile(srcFile, []byte("original-bytes"), 0o600); err != nil {
		t.Fatalf("write src: %v", err)
	}

	dirStore, err := blobstore.Open(blobstore.OpenOptions{
		URI: "dir://" + filepath.Join(wsDir, "previews"),
	})
	if err != nil {
		t.Fatalf("open dir store: %v", err)
	}
	meta, err := dirStore.PutRef(ctx, srcFile, "sprite.png", "image/png")
	if err != nil {
		t.Fatalf("PutRef: %v", err)
	}

	// Modify referenced file on disk -> Open must reject hash/size mismatch.
	if err := os.WriteFile(srcFile, []byte("tampered-bytes-different-size"), 0o600); err != nil {
		t.Fatalf("tamper src: %v", err)
	}
	if _, _, err := dirStore.Open(ctx, meta.SHA256); err == nil {
		t.Fatalf("expected ref-mode Open to fail when referenced file changed")
	}
}

func TestHTTPStoreOpenRejectsOversizedBlob(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		chunk := make([]byte, 1<<20)
		// Stream 65 MiB (> 64 MiB cap).
		for i := 0; i < 65; i++ {
			if _, err := w.Write(chunk); err != nil {
				return
			}
		}
	}))
	defer srv.Close()

	st, err := blobstore.Open(blobstore.OpenOptions{URI: srv.URL})
	if err != nil {
		t.Fatalf("open http store: %v", err)
	}
	_, _, err = st.Open(context.Background(), strings.Repeat("a", 64))
	if err == nil {
		t.Fatalf("expected HTTPStore.Open to fail for >64 MiB response")
	}
}

func TestHTTPStoreCrossOriginLocationRedirectAuthAndSHA256Integrity(t *testing.T) {
	// 1. Cross-origin Location on resumable upload init MUST be rejected without leaking auth.
	var evilHit atomic.Bool
	evilSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		evilHit.Store(true)
		if r.Header.Get("Authorization") != "" {
			t.Errorf("Authorization leaked to cross-origin server: %q", r.Header.Get("Authorization"))
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer evilSrv.Close()

	origSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/uploads" {
			w.Header().Set("Location", evilSrv.URL+"/steal")
			w.WriteHeader(http.StatusCreated)
			return
		}
		http.NotFound(w, r)
	}))
	defer origSrv.Close()

	st, err := blobstore.Open(blobstore.OpenOptions{
		URI:         origSrv.URL,
		BearerToken: "secret-blob-token",
		HTTPClient:  origSrv.Client(),
	})
	if err != nil {
		t.Fatalf("open http store: %v", err)
	}
	if _, err := st.Put(context.Background(), []byte("payload"), "a.bin", "application/octet-stream"); err == nil {
		t.Fatal("expected cross-origin Location header to be rejected")
	}
	if evilHit.Load() {
		t.Fatal("cross-origin Location host must never be contacted")
	}

	// 2. Cross-host redirect on Open MUST strip Authorization header AND Open verifies SHA-256.
	goodPayload := []byte("verified-remote-blob-bytes")
	sum := sha256.Sum256(goodPayload)
	goodSHA := hex.EncodeToString(sum[:])

	var redirectAuthSeen atomic.Value
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirectAuthSeen.Store(r.Header.Get("Authorization"))
		if strings.HasSuffix(r.URL.Path, "/tampered") {
			_, _ = w.Write([]byte("corrupted-bytes"))
			return
		}
		_, _ = w.Write(goodPayload)
	}))
	defer targetSrv.Close()

	redirSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/"+goodSHA {
			http.Redirect(w, r, targetSrv.URL+"/good", http.StatusFound)
			return
		}
		http.Redirect(w, r, targetSrv.URL+"/tampered", http.StatusFound)
	}))
	defer redirSrv.Close()

	stRedir, err := blobstore.Open(blobstore.OpenOptions{
		URI:         redirSrv.URL,
		BearerToken: "secret-redirect-token",
		HTTPClient:  redirSrv.Client(),
	})
	if err != nil {
		t.Fatalf("open redir store: %v", err)
	}
	rc, _, err := stRedir.Open(context.Background(), goodSHA)
	if err != nil {
		t.Fatalf("expected valid sha256 blob over redirect to succeed: %v", err)
	}
	gotBytes, _ := io.ReadAll(rc)
	_ = rc.Close()
	if string(gotBytes) != string(goodPayload) {
		t.Fatalf("unexpected payload %q", string(gotBytes))
	}
	if gotAuth, _ := redirectAuthSeen.Load().(string); gotAuth != "" {
		t.Fatalf("expected Authorization to be stripped on cross-host redirect, got %q", gotAuth)
	}

	// Tampered payload whose SHA-256 does not match requested digest MUST fail.
	_, _, err = stRedir.Open(context.Background(), strings.Repeat("b", 64))
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected domain.ErrConflict on sha256 mismatch, got %v", err)
	}
}
