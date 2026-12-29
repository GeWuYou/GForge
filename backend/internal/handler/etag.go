// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package handler

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/GeWuYou/GForge/internal/domain"
)

// computeSpecETag returns a strong quoted SHA-256 ETag of canonical JSON for spec.
func computeSpecETag(spec any) string {
	raw, err := json.Marshal(spec)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return fmt.Sprintf(`"%s"`, hex.EncodeToString(sum[:]))
}

// setSpecETagHeader writes the ETag response header when ctx wraps a Gin HTTP context.
func setSpecETagHeader(ctx context.Context, spec any) {
	gc, ok := ctx.(*gin.Context)
	if !ok || gc == nil {
		return
	}
	if etag := computeSpecETag(spec); etag != "" {
		gc.Header("ETag", etag)
	}
}

// extractIfMatch reads If-Match from the typed OpenAPI param or falls back to the raw HTTP header.
func extractIfMatch(ctx context.Context, paramVal *string) string {
	if paramVal != nil && strings.TrimSpace(*paramVal) != "" {
		return strings.TrimSpace(*paramVal)
	}
	if gc, ok := ctx.(*gin.Context); ok && gc != nil && gc.Request != nil {
		return strings.TrimSpace(gc.GetHeader("If-Match"))
	}
	return ""
}

// etagMatches checks RFC 9110 If-Match membership (supporting *, comma lists, and optional W/ prefixes).
func etagMatches(ifMatch, currentETag string) bool {
	trimmed := strings.TrimSpace(ifMatch)
	if trimmed == "" {
		return true
	}
	if trimmed == "*" {
		return currentETag != ""
	}
	curNorm := normalizeETagValue(currentETag)
	if curNorm == "" {
		return false
	}
	for _, part := range strings.Split(trimmed, ",") {
		cand := strings.TrimSpace(part)
		if cand == "*" {
			return true
		}
		if normalizeETagValue(cand) == curNorm {
			return true
		}
	}
	return false
}

func normalizeETagValue(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "W/")
	s = strings.TrimPrefix(s, "w/")
	s = strings.Trim(s, `"`)
	return strings.TrimSpace(s)
}

// checkSpecPrecondition validates an optional If-Match header against the current persisted spec.
// When If-Match is omitted, returns nil for 100% backward compatibility.
func checkSpecPrecondition(ctx context.Context, ifMatchParam *string, loadCurrent func() (any, error)) error {
	ifMatch := extractIfMatch(ctx, ifMatchParam)
	if ifMatch == "" {
		return nil
	}
	currentSpec, err := loadCurrent()
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.PreconditionFailedError("resource does not exist for If-Match precondition", map[string]string{
				"ifMatch": ifMatch,
			})
		}
		return err
	}
	currentETag := computeSpecETag(currentSpec)
	if !etagMatches(ifMatch, currentETag) {
		return domain.PreconditionFailedError(
			fmt.Sprintf("stale write rejected: If-Match %s does not match current ETag %s", ifMatch, currentETag),
			map[string]string{"ifMatch": ifMatch, "etag": currentETag},
		)
	}
	return nil
}
