// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package blobstore

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
)

// HTTPStore is a remote proxy seam for cloud/remote blob storage.
type HTTPStore struct {
	uri       string
	token     string
	client    *http.Client
	chunkSize int
}

var _ BlobStore = (*HTTPStore)(nil)

// URI returns the remote blob store base URL.
func (s *HTTPStore) URI() string { return s.uri }

// PutRef is unsupported on remote HTTP blob stores.
func (s *HTTPStore) PutRef(_ context.Context, _, _, _ string) (BlobMeta, error) {
	return BlobMeta{}, domain.InvalidInputError("ref mode is unsupported on remote http(s) blob stores", nil)
}

// Stat probes a remote blob via HEAD.
func (s *HTTPStore) Stat(ctx context.Context, shaHex string) (BlobMeta, bool, error) {
	clean, ok := normalizeSHA(shaHex)
	if !ok {
		return BlobMeta{}, false, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, s.uri+"/"+clean, nil)
	if err != nil {
		return BlobMeta{}, false, err
	}
	if s.token != "" {
		req.Header.Set("Authorization", "Bearer "+s.token)
	}
	resp, err := s.httpClient().Do(req)
	if err != nil {
		return BlobMeta{}, false, err
	}
	_ = resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return BlobMeta{}, false, nil
	}
	if resp.StatusCode >= 400 {
		return BlobMeta{}, false, fmt.Errorf("remote blob HEAD %d", resp.StatusCode)
	}
	return BlobMeta{
		SHA256:   clean,
		ByteSize: resp.ContentLength,
		MIMEType: resp.Header.Get("Content-Type"),
		StoreURI: s.uri,
	}, true, nil
}

// Open downloads a remote blob into a seekable reader, spilling payloads > 4 MiB to a
// self-cleaning temporary file while verifying SHA-256 against the requested digest.
func (s *HTTPStore) Open(ctx context.Context, shaHex string) (io.ReadSeekCloser, BlobMeta, error) {
	clean, ok := normalizeSHA(shaHex)
	if !ok {
		return nil, BlobMeta{}, domain.NotFoundError("blob not found", nil)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.uri+"/"+clean, nil)
	if err != nil {
		return nil, BlobMeta{}, err
	}
	if s.token != "" {
		req.Header.Set("Authorization", "Bearer "+s.token)
	}
	resp, err := s.httpClient().Do(req)
	if err != nil {
		return nil, BlobMeta{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		return nil, BlobMeta{}, domain.NotFoundError("blob not found: "+clean, nil)
	}
	if resp.StatusCode >= 400 {
		return nil, BlobMeta{}, fmt.Errorf("remote blob GET %d", resp.StatusCode)
	}
	rc, total, mt, err := readVerifiedStream(resp.Body, clean, MaxBlobBytes(), resp.Header.Get("Content-Type"))
	if err != nil {
		return nil, BlobMeta{}, err
	}
	return rc, BlobMeta{
		SHA256:   clean,
		ByteSize: total,
		MIMEType: mt,
		StoreURI: s.uri,
	}, nil
}

type bytesReadSeekCloser struct{ *bytes.Reader }

func (b *bytesReadSeekCloser) Close() error { return nil }

// DetectMIME infers a reliable MIME type from explicit input, filename extension, or sniffed bytes.
func DetectMIME(filename, explicit string, sniff []byte) string {
	if mt := strings.TrimSpace(explicit); mt != "" {
		return mt
	}
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".svg":
		return "image/svg+xml"
	case ".wav":
		return "audio/wav"
	case ".ogg":
		return "audio/ogg"
	case ".mp3":
		return "audio/mpeg"
	case ".flac":
		return "audio/flac"
	case ".mp4":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	case ".json":
		return "application/json"
	}
	if ext := filepath.Ext(filename); ext != "" {
		if byExt := mime.TypeByExtension(ext); byExt != "" {
			return byExt
		}
	}
	if len(sniff) > 0 {
		return http.DetectContentType(sniff)
	}
	return "application/octet-stream"
}

func normalizeSHA(raw string) (string, bool) {
	clean := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(raw)), "sha256:")
	if len(clean) != 64 {
		return "", false
	}
	for _, r := range clean {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return "", false
		}
	}
	return clean, true
}
