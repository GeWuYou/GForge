// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package blobstore_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
