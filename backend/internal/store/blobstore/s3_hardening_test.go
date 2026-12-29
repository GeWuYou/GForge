// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package blobstore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/GeWuYou/GForge/internal/domain"
)

func TestParseS3URIHonorsExplicitPathStyleFalse(t *testing.T) {
	cases := []struct {
		uri       string
		wantStyle bool
		wantURL   string
	}{
		{
			uri:       "s3://assets-bkt?endpoint=https://s3.example.com&pathStyle=false",
			wantStyle: false,
			wantURL:   "https://assets-bkt.s3.example.com/ab/abcdef",
		},
		{
			uri:       "s3://assets-bkt?endpoint=https://s3.example.com&path_style=false",
			wantStyle: false,
			wantURL:   "https://assets-bkt.s3.example.com/ab/abcdef",
		},
		{
			uri:       "s3://assets-bkt?endpoint=https://s3.example.com",
			wantStyle: true,
			wantURL:   "https://s3.example.com/assets-bkt/ab/abcdef",
		},
		{
			uri:       "s3://assets-bkt?pathStyle=true&region=eu-west-1",
			wantStyle: true,
			wantURL:   "https://s3.eu-west-1.amazonaws.com/assets-bkt/ab/abcdef",
		},
		{
			uri:       "s3://assets-bkt?pathStyle=false&region=eu-west-1",
			wantStyle: false,
			wantURL:   "https://assets-bkt.s3.eu-west-1.amazonaws.com/ab/abcdef",
		},
	}
	for _, tc := range cases {
		cfg, err := ParseS3URI(tc.uri, nil)
		if err != nil {
			t.Fatalf("ParseS3URI(%q): %v", tc.uri, err)
		}
		if cfg.PathStyle != tc.wantStyle {
			t.Fatalf("ParseS3URI(%q) PathStyle=%v, want %v", tc.uri, cfg.PathStyle, tc.wantStyle)
		}
		st, err := NewS3Store(cfg)
		if err != nil {
			t.Fatalf("NewS3Store(%q): %v", tc.uri, err)
		}
		gotURL, err := st.objectURL("ab/abcdef")
		if err != nil || gotURL != tc.wantURL {
			t.Fatalf("objectURL(%q) = %q (err=%v), want %q", tc.uri, gotURL, err, tc.wantURL)
		}
	}
}

func TestS3StoreRetriesTransient429And5xxAndRespectsContext(t *testing.T) {
	payload := []byte("retry-safe-s3-payload")
	sum := sha256.Sum256(payload)
	shaHex := hex.EncodeToString(sum[:])

	var putAttempts, headAttempts, getAttempts, forbiddenAttempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPut:
			if n := putAttempts.Add(1); n <= 2 {
				if n == 1 {
					w.WriteHeader(http.StatusTooManyRequests)
				} else {
					w.WriteHeader(http.StatusServiceUnavailable)
				}
				return
			}
			w.WriteHeader(http.StatusOK)
		case http.MethodHead:
			if headAttempts.Add(1) == 1 {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			if r.URL.Path == "/bkt/ff/"+hex.EncodeToString(bytes.Repeat([]byte{0xff}, 32)) {
				forbiddenAttempts.Add(1)
				w.WriteHeader(http.StatusForbidden)
				return
			}
			if getAttempts.Add(1) == 1 {
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			_, _ = w.Write(payload)
		}
	}))
	defer srv.Close()

	st, err := NewS3Store(S3Config{
		Bucket:      "bkt",
		Endpoint:    srv.URL,
		PathStyle:   true,
		MaxRetries:  3,
		BaseBackoff: 5 * time.Millisecond,
		HTTPClient:  srv.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := st.Put(context.Background(), payload, "p.bin", "application/octet-stream"); err != nil {
		t.Fatalf("Put expected success after retries: %v", err)
	}
	if putAttempts.Load() != 3 {
		t.Fatalf("expected 3 PUT attempts, got %d", putAttempts.Load())
	}

	if _, ok, err := st.Stat(context.Background(), shaHex); err != nil || !ok {
		t.Fatalf("Stat expected success after retry: ok=%v err=%v", ok, err)
	}
	if headAttempts.Load() != 2 {
		t.Fatalf("expected 2 HEAD attempts, got %d", headAttempts.Load())
	}

	rc, _, err := st.Open(context.Background(), shaHex)
	if err != nil {
		t.Fatalf("Open expected success after retry: %v", err)
	}
	got, _ := io.ReadAll(rc)
	_ = rc.Close()
	if !bytes.Equal(got, payload) || getAttempts.Load() != 2 {
		t.Fatalf("unexpected Open result len=%d attempts=%d", len(got), getAttempts.Load())
	}

	// Non-retryable 403 must NOT retry.
	ffSHA := hex.EncodeToString(bytes.Repeat([]byte{0xff}, 32))
	if _, _, err := st.Open(context.Background(), ffSHA); err == nil {
		t.Fatal("expected 403 error")
	}
	if forbiddenAttempts.Load() != 1 {
		t.Fatalf("expected 403 not to retry, attempts=%d", forbiddenAttempts.Load())
	}

	// Context cancellation during backoff exits promptly.
	slowSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer slowSrv.Close()
	slowStore, err := NewS3Store(S3Config{
		Bucket:      "bkt",
		Endpoint:    slowSrv.URL,
		PathStyle:   true,
		MaxRetries:  3,
		BaseBackoff: 2 * time.Second,
		HTTPClient:  slowSrv.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := slowStore.Put(ctx, payload, "p.bin", ""); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded on canceled retry, got %v", err)
	}
	if time.Since(start) > 500*time.Millisecond {
		t.Fatalf("expected prompt cancellation, took %s", time.Since(start))
	}
}

func TestS3StoreOpenVerifiesSHA256Integrity(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("corrupted-payload"))
	}))
	defer srv.Close()

	st, err := NewS3Store(S3Config{
		Bucket:      "bkt",
		Endpoint:    srv.URL,
		PathStyle:   true,
		MaxRetries:  -1,
		BaseBackoff: time.Millisecond,
		HTTPClient:  srv.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	wantSum := sha256.Sum256([]byte("expected-clean-payload"))
	wantSHA := hex.EncodeToString(wantSum[:])
	_, _, err = st.Open(context.Background(), wantSHA)
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected domain.ErrConflict on corrupted S3 payload, got %v", err)
	}
}
