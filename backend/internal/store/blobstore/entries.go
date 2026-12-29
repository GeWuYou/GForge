// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package blobstore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// EntryStore is an optional extension implemented by BlobStore backends that can
// store and retrieve keyed build cache entry manifests alongside content blobs.
type EntryStore interface {
	PutEntry(ctx context.Context, cacheKey string, data []byte) error
	GetEntry(ctx context.Context, cacheKey string) ([]byte, bool, error)
}

var (
	_ EntryStore = (*DirStore)(nil)
	_ EntryStore = (*S3Store)(nil)
	_ EntryStore = (*HTTPStore)(nil)
)

// PutEntry atomically stores a build cache entry manifest under <rootDir>/entries/<cacheKey>.json.
func (s *DirStore) PutEntry(_ context.Context, cacheKey string, data []byte) error {
	clean, ok := normalizeSHA(cacheKey)
	if !ok {
		return domain.InvalidInputError("invalid cache entry key", nil)
	}
	entryPath := filepath.Join(s.rootDir, "entries", clean+".json")
	return workspace.AtomicWriteFile(entryPath, data, 0o600)
}

// GetEntry retrieves a build cache entry manifest from <rootDir>/entries/<cacheKey>.json.
func (s *DirStore) GetEntry(_ context.Context, cacheKey string) ([]byte, bool, error) {
	clean, ok := normalizeSHA(cacheKey)
	if !ok {
		return nil, false, nil
	}
	entryPath := filepath.Join(s.rootDir, "entries", clean+".json")
	// #nosec G304 -- clean is a validated 64-hex sha256 key under fixed entries dir.
	raw, err := os.ReadFile(entryPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return raw, true, nil
}

func (s *S3Store) entryObjectKey(cacheKey string) string {
	rel := path.Join("entries", cacheKey+".json")
	if s.cfg.Prefix == "" {
		return rel
	}
	return path.Join(s.cfg.Prefix, rel)
}

// PutEntry uploads a build cache entry manifest to S3 under <prefix>/entries/<cacheKey>.json.
func (s *S3Store) PutEntry(ctx context.Context, cacheKey string, data []byte) error {
	clean, ok := normalizeSHA(cacheKey)
	if !ok {
		return domain.InvalidInputError("invalid cache entry key", nil)
	}
	sum := sha256.Sum256(data)
	payloadSHA := hex.EncodeToString(sum[:])
	resp, err := s.doSignedRequestWithRetry(ctx, http.MethodPut, s.entryObjectKey(clean), data, payloadSHA, "application/json")
	if err != nil {
		return fmt.Errorf("s3 PUT entry %s: %w", clean, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("s3 PUT entry %s failed (%d): %s", clean, resp.StatusCode, string(msg))
	}
	return nil
}

// GetEntry downloads a build cache entry manifest from S3 under <prefix>/entries/<cacheKey>.json.
func (s *S3Store) GetEntry(ctx context.Context, cacheKey string) ([]byte, bool, error) {
	clean, ok := normalizeSHA(cacheKey)
	if !ok {
		return nil, false, nil
	}
	resp, err := s.doSignedRequestWithRetry(ctx, http.MethodGet, s.entryObjectKey(clean), nil, emptySHA256Hex, "")
	if err != nil {
		return nil, false, fmt.Errorf("s3 GET entry %s: %w", clean, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		return nil, false, nil
	}
	if resp.StatusCode >= 400 {
		return nil, false, fmt.Errorf("s3 GET entry %s failed (%d)", clean, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, false, err
	}
	return data, true, nil
}

// PutEntry uploads a build cache entry manifest to an HTTP blob store via PUT /entries/<cacheKey>.json.
func (s *HTTPStore) PutEntry(ctx context.Context, cacheKey string, data []byte) error {
	clean, ok := normalizeSHA(cacheKey)
	if !ok {
		return domain.InvalidInputError("invalid cache entry key", nil)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, s.uri+"/entries/"+clean+".json", bytes.NewReader(data))
	if err != nil {
		return err
	}
	s.applyAuth(req)
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.httpClient().Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode >= 400 {
		return fmt.Errorf("remote blob entry PUT %d", resp.StatusCode)
	}
	return nil
}

// GetEntry downloads a build cache entry manifest from an HTTP blob store via GET /entries/<cacheKey>.json.
func (s *HTTPStore) GetEntry(ctx context.Context, cacheKey string) ([]byte, bool, error) {
	clean, ok := normalizeSHA(cacheKey)
	if !ok {
		return nil, false, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.uri+"/entries/"+clean+".json", nil)
	if err != nil {
		return nil, false, err
	}
	s.applyAuth(req)
	resp, err := s.httpClient().Do(req)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		return nil, false, nil
	}
	if resp.StatusCode >= 400 {
		return nil, false, fmt.Errorf("remote blob entry GET %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, false, err
	}
	return data, true, nil
}
