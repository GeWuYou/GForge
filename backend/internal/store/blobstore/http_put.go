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
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const defaultHTTPChunkSize = 4 << 20 // 4 MiB chunks for resumable uploads.

// Put uploads data to the remote HTTP blob store using resumable chunked uploads
// (`POST /uploads` session + `PATCH` with `Content-Range` + `Upload-Offset` resume),
// falling back automatically to single `PUT /<sha256>` when `/uploads` is unavailable.
func (s *HTTPStore) Put(ctx context.Context, data []byte, filename, mimeType string) (BlobMeta, error) {
	sum := sha256.Sum256(data)
	shaHex := hex.EncodeToString(sum[:])
	mt := DetectMIME(filename, mimeType, data)
	chunkSize := s.chunkSize
	if chunkSize <= 0 {
		chunkSize = defaultHTTPChunkSize
	}

	sessionURL, offset, supported, err := s.initResumableUpload(ctx, shaHex, filename, mt, len(data))
	if err != nil {
		return BlobMeta{}, err
	}
	if !supported {
		if err := s.putSingle(ctx, shaHex, data, filename, mt); err != nil {
			return BlobMeta{}, err
		}
	} else {
		if err := s.uploadChunks(ctx, sessionURL, shaHex, data, offset, chunkSize, mt); err != nil {
			return BlobMeta{}, err
		}
	}

	return BlobMeta{
		SHA256:    shaHex,
		ByteSize:  int64(len(data)),
		MIMEType:  mt,
		Filename:  filepath.Base(filename),
		Mode:      "copy",
		StoreURI:  s.uri,
		CreatedAt: time.Now().UTC(),
	}, nil
}

func (s *HTTPStore) initResumableUpload(ctx context.Context, shaHex, filename, mimeType string, total int) (string, int64, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.uri+"/uploads", nil)
	if err != nil {
		return "", 0, false, err
	}
	s.applyAuth(req)
	req.Header.Set("X-Blob-SHA256", shaHex)
	req.Header.Set("X-Blob-Filename", filepath.Base(filename))
	req.Header.Set("Upload-Length", strconv.Itoa(total))
	req.Header.Set("Content-Type", mimeType)

	resp, err := s.httpClient().Do(req)
	if err != nil {
		return "", 0, false, err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))

	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
		return "", 0, false, nil
	}
	if resp.StatusCode >= 400 {
		return "", 0, false, fmt.Errorf("remote blob upload init failed (%d)", resp.StatusCode)
	}

	loc := strings.TrimSpace(resp.Header.Get("Location"))
	if loc == "" {
		sessID := strings.TrimSpace(resp.Header.Get("Upload-Session"))
		if sessID != "" {
			loc = s.uri + "/uploads/" + sessID
		} else {
			loc = s.uri + "/uploads/" + shaHex
		}
	} else {
		resolvedLoc, locErr := s.resolveSameOriginLocation(loc)
		if locErr != nil {
			return "", 0, false, locErr
		}
		loc = resolvedLoc
	}

	var offset int64
	if rawOff := strings.TrimSpace(resp.Header.Get("Upload-Offset")); rawOff != "" {
		if parsed, pErr := strconv.ParseInt(rawOff, 10, 64); pErr == nil && parsed >= 0 {
			offset = parsed
		}
	}
	return loc, offset, true, nil
}

func (s *HTTPStore) uploadChunks(ctx context.Context, sessionURL, shaHex string, data []byte, startOffset int64, chunkSize int, mimeType string) error {
	total := int64(len(data))
	if total == 0 {
		return s.patchChunk(ctx, sessionURL, shaHex, nil, 0, 0, 0, mimeType)
	}
	offset := startOffset
	if offset > total {
		offset = 0
	}
	for offset < total {
		end := min(offset+int64(chunkSize), total)
		chunk := data[offset:end]
		if err := s.patchChunk(ctx, sessionURL, shaHex, chunk, offset, end-1, total, mimeType); err != nil {
			return err
		}
		offset = end
	}
	return nil
}

func (s *HTTPStore) patchChunk(ctx context.Context, sessionURL, shaHex string, chunk []byte, start, end, total int64, mimeType string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPatch, sessionURL, bytes.NewReader(chunk))
	if err != nil {
		return err
	}
	s.applyAuth(req)
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("X-Blob-SHA256", shaHex)
	req.Header.Set("X-Blob-Mime-Type", mimeType)
	req.Header.Set("Upload-Offset", strconv.FormatInt(start, 10))
	if total > 0 {
		req.Header.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, total))
	} else {
		req.Header.Set("Content-Range", "bytes */0")
	}

	resp, err := s.httpClient().Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("remote blob chunk PATCH %d-%d/%d failed (%d): %s", start, end, total, resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return nil
}

func (s *HTTPStore) putSingle(ctx context.Context, shaHex string, data []byte, filename, mimeType string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, s.uri+"/"+shaHex, bytes.NewReader(data))
	if err != nil {
		return err
	}
	s.applyAuth(req)
	req.Header.Set("Content-Type", mimeType)
	req.Header.Set("X-Blob-SHA256", shaHex)
	req.Header.Set("X-Blob-Filename", filepath.Base(filename))

	resp, err := s.httpClient().Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("remote blob PUT %s failed (%d): %s", shaHex, resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return nil
}

func (s *HTTPStore) applyAuth(req *http.Request) {
	if s.token != "" {
		req.Header.Set("Authorization", "Bearer "+s.token)
	}
}

func (s *HTTPStore) resolveSameOriginLocation(rawLocation string) (string, error) {
	baseURL, err := url.Parse(s.uri)
	if err != nil || baseURL.Scheme == "" || baseURL.Host == "" {
		return "", fmt.Errorf("invalid remote blob store base URL %q", s.uri)
	}
	targetURL, err := baseURL.Parse(rawLocation)
	if err != nil {
		return "", fmt.Errorf("invalid remote blob upload Location %q: %w", rawLocation, err)
	}
	if targetURL.User != nil {
		return "", fmt.Errorf("remote blob upload Location %q must not contain userinfo", rawLocation)
	}
	if !sameURLOrigin(baseURL, targetURL) {
		return "", fmt.Errorf("remote blob upload Location %q does not match store origin %s://%s", rawLocation, baseURL.Scheme, baseURL.Host)
	}
	return targetURL.String(), nil
}

func (s *HTTPStore) httpClient() *http.Client {
	return wrapHTTPClientForRedirects(s.client)
}

func wrapHTTPClientForRedirects(base *http.Client) *http.Client {
	var clone http.Client
	if base != nil {
		clone = *base
	} else {
		clone = http.Client{Timeout: 30 * time.Second}
	}
	prevCheck := clone.CheckRedirect
	clone.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		if len(via) > 0 && !sameURLOrigin(via[0].URL, req.URL) {
			req.Header.Del("Authorization")
		}
		if prevCheck != nil {
			return prevCheck(req, via)
		}
		return nil
	}
	return &clone
}

func sameURLOrigin(a, b *url.URL) bool {
	if a == nil || b == nil {
		return false
	}
	return strings.EqualFold(a.Scheme, b.Scheme) && strings.EqualFold(a.Host, b.Host)
}

// PutReader streams an upload to HTTPStore in 4 MiB resumable chunks (spilling payloads > 4 MiB
// to a temporary file rather than holding the full object in RAM).
func (s *HTTPStore) PutReader(ctx context.Context, r io.Reader, size int64, filename, mimeType string) (BlobMeta, error) {
	staged, err := stageUploadReader(r, size, filename, mimeType, streamSpillThreshold, MaxBlobBytes())
	if err != nil {
		return BlobMeta{}, err
	}
	defer staged.cleanup()

	if staged.tmpFile == nil {
		return s.Put(ctx, staged.mem, filename, staged.mimeType)
	}

	chunkSize := s.chunkSize
	if chunkSize <= 0 {
		chunkSize = defaultHTTPChunkSize
	}
	sessionURL, offset, supported, err := s.initResumableUploadInt64(ctx, staged.shaHex, filename, staged.mimeType, staged.size)
	if err != nil {
		return BlobMeta{}, err
	}
	if !supported {
		if err := s.putSingleFile(ctx, staged.shaHex, staged.tmpFile, staged.size, filename, staged.mimeType); err != nil {
			return BlobMeta{}, err
		}
	} else {
		if err := s.uploadFileChunks(ctx, sessionURL, staged.shaHex, staged.tmpFile, staged.size, offset, chunkSize, staged.mimeType); err != nil {
			return BlobMeta{}, err
		}
	}

	return BlobMeta{
		SHA256:    staged.shaHex,
		ByteSize:  staged.size,
		MIMEType:  staged.mimeType,
		Filename:  filepath.Base(filename),
		Mode:      "copy",
		StoreURI:  s.uri,
		CreatedAt: time.Now().UTC(),
	}, nil
}

func (s *HTTPStore) initResumableUploadInt64(ctx context.Context, shaHex, filename, mimeType string, total int64) (string, int64, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.uri+"/uploads", nil)
	if err != nil {
		return "", 0, false, err
	}
	s.applyAuth(req)
	req.Header.Set("X-Blob-SHA256", shaHex)
	req.Header.Set("X-Blob-Filename", filepath.Base(filename))
	req.Header.Set("Upload-Length", strconv.FormatInt(total, 10))
	req.Header.Set("Content-Type", mimeType)

	resp, err := s.httpClient().Do(req)
	if err != nil {
		return "", 0, false, err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))

	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
		return "", 0, false, nil
	}
	if resp.StatusCode >= 400 {
		return "", 0, false, fmt.Errorf("remote blob upload init failed (%d)", resp.StatusCode)
	}

	loc := strings.TrimSpace(resp.Header.Get("Location"))
	if loc == "" {
		if sessID := strings.TrimSpace(resp.Header.Get("Upload-Session")); sessID != "" {
			loc = s.uri + "/uploads/" + sessID
		} else {
			loc = s.uri + "/uploads/" + shaHex
		}
	} else {
		resolvedLoc, locErr := s.resolveSameOriginLocation(loc)
		if locErr != nil {
			return "", 0, false, locErr
		}
		loc = resolvedLoc
	}
	var offset int64
	if rawOff := strings.TrimSpace(resp.Header.Get("Upload-Offset")); rawOff != "" {
		if parsed, pErr := strconv.ParseInt(rawOff, 10, 64); pErr == nil && parsed >= 0 {
			offset = parsed
		}
	}
	return loc, offset, true, nil
}

func (s *HTTPStore) uploadFileChunks(
	ctx context.Context,
	sessionURL, shaHex string,
	f *os.File,
	total, startOffset int64,
	chunkSize int,
	mimeType string,
) error {
	offset := startOffset
	if offset > total {
		offset = 0
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return err
	}
	buf := make([]byte, chunkSize)
	for offset < total {
		want := int(min(int64(chunkSize), total-offset))
		n, err := io.ReadFull(f, buf[:want])
		if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
			return err
		}
		end := offset + int64(n)
		if pErr := s.patchChunk(ctx, sessionURL, shaHex, buf[:n], offset, end-1, total, mimeType); pErr != nil {
			return pErr
		}
		offset = end
	}
	return nil
}

func (s *HTTPStore) putSingleFile(ctx context.Context, shaHex string, f *os.File, total int64, filename, mimeType string) error {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, s.uri+"/"+shaHex, f)
	if err != nil {
		return err
	}
	req.ContentLength = total
	s.applyAuth(req)
	req.Header.Set("Content-Type", mimeType)
	req.Header.Set("X-Blob-SHA256", shaHex)
	req.Header.Set("X-Blob-Filename", filepath.Base(filename))

	resp, err := s.httpClient().Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("remote blob PUT %s failed (%d): %s", shaHex, resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return nil
}
