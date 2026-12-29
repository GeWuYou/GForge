// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package handler

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/api/generated"
	"github.com/GeWuYou/GForge/internal/domain"
)

const maxUploadedPackBytes int64 = 64 << 20

type uploadedPackPayload struct {
	filename string
	strategy string
	data     []byte
}

// UploadImportReviewPack handles POST /api/v1/workspaces/{slug}/packs/import/upload.
func (s *Server) UploadImportReviewPack(
	ctx context.Context,
	req generated.UploadImportReviewPackRequestObject,
) (generated.UploadImportReviewPackResponseObject, error) {
	if req.Body == nil {
		return generated.UploadImportReviewPack400JSONResponse{
			BadRequestJSONResponse: badReq(domain.InvalidInputError("multipart form body with file part is required", nil)),
		}, nil
	}
	payload, err := readUploadedPackMultipart(req.Body, maxUploadedPackBytes)
	if err != nil {
		return generated.UploadImportReviewPack400JSONResponse{
			BadRequestJSONResponse: badReq(err),
		}, nil
	}
	res, err := s.app.ImportReviewPackBytes(requestContext(ctx), req.Slug, payload.filename, payload.data)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.UploadImportReviewPack404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.UploadImportReviewPack400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[generated.MergeReviewPackResponse](res)
	if err != nil {
		return nil, err
	}
	return generated.UploadImportReviewPack200JSONResponse(mapped), nil
}

// UploadMergeReviewPack handles POST /api/v1/workspaces/{slug}/packs/merge/upload.
func (s *Server) UploadMergeReviewPack(
	ctx context.Context,
	req generated.UploadMergeReviewPackRequestObject,
) (generated.UploadMergeReviewPackResponseObject, error) {
	if req.Body == nil {
		return generated.UploadMergeReviewPack400JSONResponse{
			BadRequestJSONResponse: badReq(domain.InvalidInputError("multipart form body with file part is required", nil)),
		}, nil
	}
	payload, err := readUploadedPackMultipart(req.Body, maxUploadedPackBytes)
	if err != nil {
		return generated.UploadMergeReviewPack400JSONResponse{
			BadRequestJSONResponse: badReq(err),
		}, nil
	}
	res, err := s.app.MergeReviewPackBytes(requestContext(ctx), req.Slug, payload.filename, payload.data, payload.strategy)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.UploadMergeReviewPack404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.UploadMergeReviewPack400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[generated.MergeReviewPackResponse](res)
	if err != nil {
		return nil, err
	}
	return generated.UploadMergeReviewPack200JSONResponse(mapped), nil
}

func readUploadedPackMultipart(mr *multipart.Reader, maxBytes int64) (uploadedPackPayload, error) {
	var out uploadedPackPayload
	var gotFile bool
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return uploadedPackPayload{}, domain.InvalidInputError(fmt.Sprintf("read multipart form: %v", err), nil)
		}
		name := strings.TrimSpace(part.FormName())
		switch name {
		case "strategy":
			raw, rErr := io.ReadAll(io.LimitReader(part, 128))
			_ = part.Close()
			if rErr != nil {
				return uploadedPackPayload{}, domain.InvalidInputError(fmt.Sprintf("read strategy field: %v", rErr), nil)
			}
			out.strategy = strings.TrimSpace(string(raw))
		case "file":
			if gotFile {
				_ = part.Close()
				return uploadedPackPayload{}, domain.InvalidInputError("multiple file parts are not permitted", nil)
			}
			data, rErr := spoolMultipartFileBounded(part, maxBytes)
			_ = part.Close()
			if rErr != nil {
				return uploadedPackPayload{}, rErr
			}
			out.filename = filepath.Base(strings.TrimSpace(part.FileName()))
			out.data = data
			gotFile = true
		default:
			_, _ = io.Copy(io.Discard, io.LimitReader(part, 4096))
			_ = part.Close()
		}
	}
	if !gotFile || len(out.data) == 0 {
		return uploadedPackPayload{}, domain.InvalidInputError("multipart field 'file' with a non-empty .gforge-pack.zip archive is required", nil)
	}
	return out, nil
}

func spoolMultipartFileBounded(r io.Reader, maxBytes int64) ([]byte, error) {
	tmp, err := os.CreateTemp("", "gforge-pack-upload-*.zip")
	if err != nil {
		return nil, fmt.Errorf("create temp upload file: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}()

	n, err := io.Copy(tmp, io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, domain.InvalidInputError(fmt.Sprintf("read uploaded archive: %v", err), nil)
	}
	if n == 0 {
		return nil, domain.InvalidInputError("uploaded review pack file is empty", nil)
	}
	if n > maxBytes {
		return nil, domain.InvalidInputError(fmt.Sprintf("uploaded review pack exceeds %d byte limit", maxBytes), nil)
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return nil, fmt.Errorf("rewind temp upload file: %w", err)
	}
	data, err := io.ReadAll(tmp)
	if err != nil {
		return nil, fmt.Errorf("read spooled upload file: %w", err)
	}
	return data, nil
}
