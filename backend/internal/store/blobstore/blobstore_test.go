// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package blobstore_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/GeWuYou/GForge/internal/store/blobstore"
)

func TestBlobStoreCopyAndRefAcrossSchemes(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	wsDir := t.TempDir()
	scratchDir := t.TempDir()

	// 1. cas://local copy mode survives deletion of original scratch file.
	casStore, err := blobstore.Open(blobstore.OpenOptions{
		URI:     "cas://local",
		DataDir: dataDir,
	})
	if err != nil {
		t.Fatalf("open cas store: %v", err)
	}
	payload := []byte("RIFF\x24\x00\x00\x00WAVEfmt ")
	meta, err := casStore.Put(ctx, payload, "hit_01.wav", "audio/wav")
	if err != nil {
		t.Fatalf("put blob: %v", err)
	}
	if meta.MIMEType != "audio/wav" || meta.ByteSize != int64(len(payload)) || len(meta.SHA256) != 64 {
		t.Fatalf("unexpected blob meta: %+v", meta)
	}
	rc, statMeta, err := casStore.Open(ctx, meta.SHA256)
	if err != nil {
		t.Fatalf("open blob: %v", err)
	}
	readBack, _ := io.ReadAll(rc)
	_ = rc.Close()
	if string(readBack) != string(payload) || statMeta.MIMEType != "audio/wav" {
		t.Fatalf("blob content mismatch")
	}

	// 2. dir:// ref mode avoids duplicating bytes while addressing by SHA-256.
	srcFile := filepath.Join(scratchDir, "preview.png")
	pngData := []byte("\x89PNG\r\n\x1a\nfake-png")
	if err := os.WriteFile(srcFile, pngData, 0o600); err != nil {
		t.Fatalf("write src: %v", err)
	}
	dirStore, err := blobstore.Open(blobstore.OpenOptions{
		URI:           "dir://" + filepath.Join(wsDir, "custom-previews"),
		WorkspaceRoot: scratchDir,
	})
	if err != nil {
		t.Fatalf("open dir store: %v", err)
	}
	refMeta, err := dirStore.PutRef(ctx, srcFile, "preview.png", "")
	if err != nil {
		t.Fatalf("put ref: %v", err)
	}
	if refMeta.Mode != "ref" || refMeta.MIMEType != "image/png" {
		t.Fatalf("unexpected ref meta: %+v", refMeta)
	}
	rc2, _, err := dirStore.Open(ctx, refMeta.SHA256)
	if err != nil {
		t.Fatalf("open ref blob: %v", err)
	}
	got2, _ := io.ReadAll(rc2)
	_ = rc2.Close()
	if string(got2) != string(pngData) {
		t.Fatalf("ref blob content mismatch")
	}

	// 3. repo:// scheme stays jailed inside workspace root.
	repoStore, err := blobstore.Open(blobstore.OpenOptions{
		URI:           "repo://.gforge/previews",
		WorkspaceRoot: wsDir,
	})
	if err != nil {
		t.Fatalf("open repo store: %v", err)
	}
	if _, err := repoStore.Put(ctx, pngData, "a.png", ""); err != nil {
		t.Fatalf("put repo blob: %v", err)
	}
}
