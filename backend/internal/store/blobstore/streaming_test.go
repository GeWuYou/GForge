// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package blobstore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestMaxBlobBytesAndDirStorePutReader(t *testing.T) {
	t.Setenv(EnvMaxBlobBytes, "")
	if got := MaxBlobBytes(); got != DefaultMaxBlobBytes {
		t.Fatalf("default MaxBlobBytes = %d, want %d", got, DefaultMaxBlobBytes)
	}
	t.Setenv(EnvMaxBlobBytes, "1048576")
	if got := MaxBlobBytes(); got != 1048576 {
		t.Fatalf("env MaxBlobBytes = %d, want 1048576", got)
	}

	dir := t.TempDir()
	st := &DirStore{uri: "dir://" + dir, rootDir: dir}
	payload := bytes.Repeat([]byte("stream-data-"), 4096)
	meta, err := st.PutReader(context.Background(), bytes.NewReader(payload), int64(len(payload)), "clip.bin", "application/octet-stream")
	if err != nil {
		t.Fatalf("DirStore.PutReader: %v", err)
	}
	if meta.ByteSize != int64(len(payload)) {
		t.Fatalf("size mismatch: got %d want %d", meta.ByteSize, len(payload))
	}
	rc, _, err := st.Open(context.Background(), meta.SHA256)
	if err != nil {
		t.Fatalf("DirStore.Open: %v", err)
	}
	got, _ := io.ReadAll(rc)
	_ = rc.Close()
	if !bytes.Equal(got, payload) {
		t.Fatal("DirStore streamed payload mismatch")
	}

	// Exceeding MaxBlobBytes is rejected cleanly.
	t.Setenv(EnvMaxBlobBytes, "1024")
	if _, err := st.PutReader(context.Background(), bytes.NewReader(make([]byte, 2048)), -1, "big.bin", ""); err == nil {
		t.Fatal("expected oversized PutReader to fail")
	}
}

func TestHTTPStoreStreamingPutReaderAndSpillOpen(t *testing.T) {
	// 5 MiB payload (> 4 MiB streamSpillThreshold) exercises temp-file spill on both PutReader and Open.
	payload := make([]byte, 5<<20)
	for i := range payload {
		payload[i] = byte((i * 31) & 0xFF)
	}
	sum := sha256.Sum256(payload)
	shaHex := hex.EncodeToString(sum[:])

	var mu sync.Mutex
	var uploaded []byte
	var patchCount int

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/uploads":
			uploaded = nil
			w.Header().Set("Location", "/uploads/stream-1")
			w.Header().Set("Upload-Offset", "0")
			w.WriteHeader(http.StatusCreated)
		case r.Method == http.MethodPatch && r.URL.Path == "/uploads/stream-1":
			patchCount++
			chunk, _ := io.ReadAll(r.Body)
			uploaded = append(uploaded, chunk...)
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/"+shaHex:
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(uploaded)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	st := &HTTPStore{
		uri:       srv.URL,
		client:    srv.Client(),
		chunkSize: 2 << 20, // 2 MiB chunks -> 3 PATCH calls
	}
	meta, err := st.PutReader(context.Background(), bytes.NewReader(payload), int64(len(payload)), "movie.mp4", "video/mp4")
	if err != nil {
		t.Fatalf("HTTPStore.PutReader: %v", err)
	}
	if meta.SHA256 != shaHex || patchCount != 3 {
		t.Fatalf("unexpected PutReader result: sha=%s patches=%d", meta.SHA256, patchCount)
	}

	rc, openMeta, err := st.Open(context.Background(), shaHex)
	if err != nil {
		t.Fatalf("HTTPStore.Open spilled: %v", err)
	}
	tmpRC, ok := rc.(*tempFileReadSeekCloser)
	if !ok {
		t.Fatalf("expected tempFileReadSeekCloser for >4 MiB payload, got %T", rc)
	}
	spillPath := tmpRC.path
	if openMeta.ByteSize != int64(len(payload)) {
		t.Fatalf("open byte size mismatch: %d", openMeta.ByteSize)
	}
	if _, err := rc.Seek(1024, io.SeekStart); err != nil {
		t.Fatalf("Seek on spilled reader: %v", err)
	}
	var sample [16]byte
	if _, err := io.ReadFull(rc, sample[:]); err != nil {
		t.Fatalf("ReadFull on spilled reader: %v", err)
	}
	if !bytes.Equal(sample[:], payload[1024:1040]) {
		t.Fatal("spilled reader seek/read content mismatch")
	}
	if err := rc.Close(); err != nil {
		t.Fatalf("Close spilled reader: %v", err)
	}
	if _, err := os.Stat(spillPath); !os.IsNotExist(err) {
		t.Fatalf("expected temp spill file %s to be deleted on Close, stat err=%v", spillPath, err)
	}
}

func TestS3StoreMultipartUploadAndAbortOnFailure(t *testing.T) {
	var mu sync.Mutex
	parts := make(map[int][]byte)
	var completed []byte
	var aborted atomic.Bool
	var failPart2 atomic.Bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 ") {
			http.Error(w, "missing sigv4", http.StatusForbidden)
			return
		}
		q := r.URL.Query()
		switch {
		case r.Method == http.MethodPost && q.Has("uploads"):
			_, _ = w.Write([]byte(`<InitiateMultipartUploadResult><UploadId>up-123</UploadId></InitiateMultipartUploadResult>`))
		case r.Method == http.MethodPut && q.Get("uploadId") == "up-123":
			pn, _ := strconv.Atoi(q.Get("partNumber"))
			if pn == 2 && failPart2.Load() {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			body, _ := io.ReadAll(r.Body)
			parts[pn] = body
			w.Header().Set("ETag", `"etag-`+strconv.Itoa(pn)+`"`)
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && q.Get("uploadId") == "up-123":
			body, _ := io.ReadAll(r.Body)
			var req completeMultipartUpload
			if err := xml.Unmarshal(body, &req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			completed = nil
			for _, p := range req.Parts {
				completed = append(completed, parts[p.PartNumber]...)
			}
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodDelete && q.Get("uploadId") == "up-123":
			aborted.Store(true)
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet:
			_, _ = w.Write(completed)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	st, err := NewS3Store(S3Config{
		URI:             "s3://team-cache/blobs",
		Bucket:          "team-cache",
		Prefix:          "blobs",
		Region:          "us-east-1",
		Endpoint:        srv.URL,
		AccessKeyID:     "AKIA",
		SecretAccessKey: "SECRET",
		PathStyle:       true,
		MaxRetries:      -1,
		HTTPClient:      srv.Client(),
		NowFunc:         func() time.Time { return time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatal(err)
	}
	// Lower threshold/part size for fast deterministic multipart testing.
	st.multipartThreshold = 1024
	st.multipartPartSize = 4096

	payload := bytes.Repeat([]byte("multipart-s3-data-"), 600) // ~10.8 KiB -> 3 parts
	meta, err := st.PutReader(context.Background(), bytes.NewReader(payload), int64(len(payload)), "big.bin", "application/octet-stream")
	if err != nil {
		t.Fatalf("S3 PutReader multipart: %v", err)
	}
	if !bytes.Equal(completed, payload) {
		t.Fatalf("multipart reassembled payload mismatch: got %d want %d", len(completed), len(payload))
	}
	rc, _, err := st.Open(context.Background(), meta.SHA256)
	if err != nil {
		t.Fatalf("S3 Open after multipart: %v", err)
	}
	got, _ := io.ReadAll(rc)
	_ = rc.Close()
	if !bytes.Equal(got, payload) {
		t.Fatal("S3 Open payload mismatch after multipart upload")
	}

	// Failure on part 2 MUST trigger AbortMultipartUpload.
	failPart2.Store(true)
	if _, err := st.PutReader(context.Background(), bytes.NewReader(payload), int64(len(payload)), "fail.bin", ""); err == nil {
		t.Fatal("expected multipart upload failure when part 2 fails")
	}
	if !aborted.Load() {
		t.Fatal("expected AbortMultipartUpload DELETE on failed part upload")
	}
}
