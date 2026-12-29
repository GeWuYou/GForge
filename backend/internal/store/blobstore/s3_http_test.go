// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package blobstore

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestS3StoreSigV4RoundTrip(t *testing.T) {
	var mu sync.Mutex
	objects := make(map[string][]byte)
	contentTypes := make(map[string]string)
	var authHeaders []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		authHeaders = append(authHeaders, r.Header.Get("Authorization"))
		if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 ") {
			http.Error(w, "missing sigv4", http.StatusForbidden)
			return
		}
		if r.Header.Get("X-Amz-Date") == "" || r.Header.Get("X-Amz-Content-Sha256") == "" {
			http.Error(w, "missing amz headers", http.StatusBadRequest)
			return
		}
		key := strings.TrimPrefix(r.URL.Path, "/")
		switch r.Method {
		case http.MethodPut:
			body, _ := io.ReadAll(r.Body)
			objects[key] = body
			contentTypes[key] = r.Header.Get("Content-Type")
			w.WriteHeader(http.StatusOK)
		case http.MethodHead:
			data, ok := objects[key]
			if !ok {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", contentTypes[key])
			w.Header().Set("Content-Length", strconv.Itoa(len(data)))
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			data, ok := objects[key]
			if !ok {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", contentTypes[key])
			_, _ = w.Write(data)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()

	st, err := NewS3Store(S3Config{
		URI:             "s3://assets-bucket/previews",
		Bucket:          "assets-bucket",
		Prefix:          "previews",
		Region:          "us-west-2",
		Endpoint:        srv.URL,
		AccessKeyID:     "AKIAEXAMPLE",
		SecretAccessKey: "secret-example-key",
		PathStyle:       true,
		HTTPClient:      srv.Client(),
		NowFunc:         func() time.Time { return time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatalf("NewS3Store: %v", err)
	}

	payload := []byte("hello s3 blob payload")
	meta, err := st.Put(context.Background(), payload, "sample.txt", "text/plain")
	if err != nil {
		t.Fatalf("S3 Put: %v", err)
	}
	if meta.ByteSize != int64(len(payload)) || len(meta.SHA256) != 64 {
		t.Fatalf("unexpected meta: %+v", meta)
	}

	statMeta, exists, err := st.Stat(context.Background(), meta.SHA256)
	if err != nil || !exists || statMeta.ByteSize != int64(len(payload)) {
		t.Fatalf("S3 Stat failed: exists=%v meta=%+v err=%v", exists, statMeta, err)
	}

	rc, openMeta, err := st.Open(context.Background(), meta.SHA256)
	if err != nil {
		t.Fatalf("S3 Open: %v", err)
	}
	got, _ := io.ReadAll(rc)
	_ = rc.Close()
	if !bytes.Equal(got, payload) || openMeta.MIMEType != "text/plain" {
		t.Fatalf("unexpected S3 Open payload=%q meta=%+v", string(got), openMeta)
	}

	if _, exists, err := st.Stat(context.Background(), strings.Repeat("0", 64)); err != nil || exists {
		t.Fatalf("expected missing object for zero sha, got exists=%v err=%v", exists, err)
	}

	if len(authHeaders) < 4 {
		t.Fatalf("expected signed requests, got %d", len(authHeaders))
	}
}

func TestHTTPStoreResumableChunkedPut(t *testing.T) {
	var mu sync.Mutex
	var ranges []string
	var buf []byte
	initialResumeOffset := 5
	fullPayload := []byte("0123456789abcdefghij")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/uploads":
			if len(buf) == 0 {
				// Pretend the first 5 bytes were already received in an interrupted session.
				buf = append([]byte(nil), fullPayload[:initialResumeOffset]...)
			}
			w.Header().Set("Location", "/uploads/sess-1")
			w.Header().Set("Upload-Offset", strconv.Itoa(len(buf)))
			w.WriteHeader(http.StatusCreated)
		case r.Method == http.MethodPatch && r.URL.Path == "/uploads/sess-1":
			ranges = append(ranges, r.Header.Get("Content-Range"))
			chunk, _ := io.ReadAll(r.Body)
			buf = append(buf, chunk...)
			w.Header().Set("Upload-Offset", strconv.Itoa(len(buf)))
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	st := &HTTPStore{
		uri:       srv.URL,
		token:     "tok-123",
		client:    srv.Client(),
		chunkSize: 6,
	}

	meta, err := st.Put(context.Background(), fullPayload, "clip.bin", "application/octet-stream")
	if err != nil {
		t.Fatalf("HTTPStore.Put chunked: %v", err)
	}
	if !bytes.Equal(buf, fullPayload) {
		t.Fatalf("assembled payload mismatch: got %q want %q", string(buf), string(fullPayload))
	}
	if len(ranges) != 3 {
		t.Fatalf("expected 3 resumed chunks after offset 5, got %v", ranges)
	}
	if ranges[0] != "bytes 5-10/20" || ranges[1] != "bytes 11-16/20" || ranges[2] != "bytes 17-19/20" {
		t.Fatalf("unexpected Content-Range sequence: %v", ranges)
	}
	if meta.ByteSize != int64(len(fullPayload)) {
		t.Fatalf("unexpected meta: %+v", meta)
	}
}
