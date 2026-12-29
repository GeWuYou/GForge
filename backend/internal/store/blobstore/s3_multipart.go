// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package blobstore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
)

const (
	defaultS3MultipartThreshold = int64(8 << 20) // 8 MiB single PUT ceiling
	defaultS3MultipartPartSize  = int64(5 << 20) // 5 MiB minimum S3 part size
)

type initiateMultipartResult struct {
	UploadID string `xml:"UploadId"`
}

type completeMultipartUpload struct {
	XMLName xml.Name        `xml:"CompleteMultipartUpload"`
	Parts   []completedPart `xml:"Part"`
}

type completedPart struct {
	PartNumber int    `xml:"PartNumber"`
	ETag       string `xml:"ETag"`
}

// PutReader uploads a content-addressed blob to S3 from r: payloads <= 8 MiB use a single
// SigV4 PUT, while payloads > 8 MiB use pure-Go SigV4 S3 Multipart Upload with automatic
// AbortMultipartUpload cleanup on any failure.
func (s *S3Store) PutReader(ctx context.Context, r io.Reader, size int64, filename, mimeType string) (BlobMeta, error) {
	threshold := s.multipartThreshold
	if threshold <= 0 {
		threshold = defaultS3MultipartThreshold
	}
	staged, err := stageUploadReader(r, size, filename, mimeType, threshold, MaxBlobBytes())
	if err != nil {
		return BlobMeta{}, err
	}
	defer staged.cleanup()

	if staged.tmpFile == nil && staged.size <= threshold {
		return s.Put(ctx, staged.mem, filename, staged.mimeType)
	}

	key := s.objectKey(staged.shaHex)
	if err := s.uploadMultipart(ctx, key, staged); err != nil {
		return BlobMeta{}, fmt.Errorf("s3 multipart upload %s: %w", staged.shaHex, err)
	}
	return BlobMeta{
		SHA256:    staged.shaHex,
		ByteSize:  staged.size,
		MIMEType:  staged.mimeType,
		Filename:  path.Base(strings.ReplaceAll(filename, "\\", "/")),
		Mode:      "copy",
		StoreURI:  s.cfg.URI,
		CreatedAt: s.nowFn().UTC(),
	}, nil
}

func (s *S3Store) uploadMultipart(ctx context.Context, key string, staged *stagedUpload) error {
	uploadID, err := s.initiateMultipartUpload(ctx, key, staged.mimeType)
	if err != nil {
		return err
	}
	parts, err := s.uploadMultipartParts(ctx, key, uploadID, staged)
	if err != nil {
		s.abortMultipartUpload(key, uploadID)
		return err
	}
	if err := s.completeMultipartUpload(ctx, key, uploadID, parts); err != nil {
		s.abortMultipartUpload(key, uploadID)
		return err
	}
	return nil
}

func (s *S3Store) initiateMultipartUpload(ctx context.Context, key, contentType string) (string, error) {
	q := url.Values{"uploads": {""}}
	resp, err := s.doSignedQueryRequestWithRetry(ctx, http.MethodPost, key, q, nil, emptySHA256Hex, contentType)
	if err != nil {
		return "", fmt.Errorf("initiate multipart: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, rErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if rErr != nil {
		return "", rErr
	}
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("initiate multipart failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var res initiateMultipartResult
	if err := xml.Unmarshal(body, &res); err != nil {
		return "", fmt.Errorf("parse initiate multipart xml: %w", err)
	}
	uploadID := strings.TrimSpace(res.UploadID)
	if uploadID == "" {
		return "", errors.New("initiate multipart returned empty UploadId")
	}
	return uploadID, nil
}

func (s *S3Store) uploadMultipartParts(ctx context.Context, key, uploadID string, staged *stagedUpload) ([]completedPart, error) {
	partSize := s.multipartPartSize
	if partSize <= 0 {
		partSize = defaultS3MultipartPartSize
	}

	var src io.Reader
	if staged.tmpFile != nil {
		if _, err := staged.tmpFile.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
		src = staged.tmpFile
	} else {
		src = bytes.NewReader(staged.mem)
	}

	buf := make([]byte, partSize)
	var parts []completedPart
	partNum := 1
	for {
		n, err := io.ReadFull(src, buf)
		if err == io.EOF {
			break
		}
		if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, err
		}
		chunk := buf[:n]
		etag, uErr := s.uploadSinglePart(ctx, key, uploadID, partNum, chunk)
		if uErr != nil {
			return nil, uErr
		}
		parts = append(parts, completedPart{PartNumber: partNum, ETag: etag})
		partNum++
		if errors.Is(err, io.ErrUnexpectedEOF) {
			break
		}
	}
	return parts, nil
}

func (s *S3Store) uploadSinglePart(ctx context.Context, key, uploadID string, partNum int, data []byte) (string, error) {
	sum := sha256.Sum256(data)
	shaHex := hex.EncodeToString(sum[:])
	q := url.Values{
		"partNumber": {strconv.Itoa(partNum)},
		"uploadId":   {uploadID},
	}
	resp, err := s.doSignedQueryRequestWithRetry(ctx, http.MethodPut, key, q, data, shaHex, "application/octet-stream")
	if err != nil {
		return "", fmt.Errorf("upload part %d: %w", partNum, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return "", fmt.Errorf("upload part %d failed (%d): %s", partNum, resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	etag := strings.TrimSpace(resp.Header.Get("ETag"))
	if etag == "" {
		etag = fmt.Sprintf("%q", shaHex[:32])
	}
	return etag, nil
}

func (s *S3Store) completeMultipartUpload(ctx context.Context, key, uploadID string, parts []completedPart) error {
	payload, err := xml.Marshal(completeMultipartUpload{Parts: parts})
	if err != nil {
		return err
	}
	sum := sha256.Sum256(payload)
	shaHex := hex.EncodeToString(sum[:])
	q := url.Values{"uploadId": {uploadID}}
	resp, err := s.doSignedQueryRequestWithRetry(ctx, http.MethodPost, key, q, payload, shaHex, "application/xml")
	if err != nil {
		return fmt.Errorf("complete multipart: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("complete multipart failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return nil
}

func (s *S3Store) abortMultipartUpload(key, uploadID string) {
	abortCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	q := url.Values{"uploadId": {uploadID}}
	req, err := s.newSignedQueryRequest(abortCtx, http.MethodDelete, key, q, nil, emptySHA256Hex, "")
	if err != nil {
		return
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()
}
