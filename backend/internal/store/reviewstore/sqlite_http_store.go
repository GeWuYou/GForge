// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package reviewstore

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// OpenOptions provides runtime context needed to open a ReviewStore from a URI.
type OpenOptions struct {
	URI           string
	ProjectID     string
	WorkspaceRoot string
	DataDir       string
	SQLiteStore   store.Store
	BearerToken   string
	HTTPClient    *http.Client
}

// Open instantiates the appropriate ReviewStore driver for opts.URI.
// Supported URI forms:
//   - "local://project" (default): <DataDir>/projects/<ProjectID>/reviews.json
//   - "repo://<relpath>": jailed path inside WorkspaceRoot (appends reviews.json if directory-like)
//   - "file://<path>": explicit local JSON file path
//   - "dir://<path>": explicit directory storing <ProjectID>-reviews.json
//   - "sqlite://": legacy daemon SQLite asset_feedback table
//   - "http(s)://<host>": remote GForge server HTTP seam
func Open(opts OpenOptions) (ReviewStore, error) {
	rawURI := strings.TrimSpace(opts.URI)
	if rawURI == "" || rawURI == "local" || rawURI == DefaultURI {
		pid := safeFileSegment(opts.ProjectID, "default")
		if strings.TrimSpace(opts.DataDir) == "" {
			return nil, domain.InvalidInputError("dataDir is required for local://project review store", nil)
		}
		target := filepath.Join(opts.DataDir, "projects", pid, "reviews.json")
		return NewFileStore(DefaultURI, target)
	}

	switch {
	case strings.HasPrefix(rawURI, "repo://"):
		rel := strings.TrimSpace(strings.TrimPrefix(rawURI, "repo://"))
		if rel == "" {
			rel = ".gforge/reviews/reviews.json"
		}
		if !strings.HasSuffix(strings.ToLower(rel), ".json") {
			rel = filepath.Join(rel, "reviews.json")
		}
		if strings.TrimSpace(opts.WorkspaceRoot) == "" {
			return nil, domain.InvalidInputError("workspaceRoot is required for repo:// review store", nil)
		}
		resolved, err := workspace.ResolveSafePath(opts.WorkspaceRoot, rel)
		if err != nil {
			return nil, err
		}
		return NewFileStore(rawURI, resolved)

	case strings.HasPrefix(rawURI, "file://"):
		p := strings.TrimSpace(strings.TrimPrefix(rawURI, "file://"))
		if p == "" {
			return nil, domain.InvalidInputError("file:// review store requires a path", nil)
		}
		return NewFileStore(rawURI, p)

	case strings.HasPrefix(rawURI, "dir://"):
		dir := strings.TrimSpace(strings.TrimPrefix(rawURI, "dir://"))
		if dir == "" {
			return nil, domain.InvalidInputError("dir:// review store requires a directory path", nil)
		}
		pid := safeFileSegment(opts.ProjectID, "default")
		return NewFileStore(rawURI, filepath.Join(dir, pid+"-reviews.json"))

	case rawURI == "sqlite" || strings.HasPrefix(rawURI, "sqlite://"):
		if opts.SQLiteStore == nil {
			return nil, domain.InvalidInputError("sqlite store is unavailable for sqlite:// review store", nil)
		}
		return &SQLiteBridgeStore{uri: "sqlite://", st: opts.SQLiteStore}, nil

	case strings.HasPrefix(rawURI, "http://") || strings.HasPrefix(rawURI, "https://"):
		client := opts.HTTPClient
		if client == nil {
			client = &http.Client{Timeout: 15 * time.Second}
		}
		return &HTTPStore{
			uri:     strings.TrimRight(rawURI, "/"),
			token:   strings.TrimSpace(opts.BearerToken),
			client:  client,
			project: strings.TrimSpace(opts.ProjectID),
		}, nil

	default:
		// Treat bare path as file or directory cleanly.
		p := rawURI
		if !strings.HasSuffix(strings.ToLower(p), ".json") {
			pid := safeFileSegment(opts.ProjectID, "default")
			p = filepath.Join(p, pid+"-reviews.json")
		}
		return NewFileStore("file://"+filepath.ToSlash(p), p)
	}
}

// Sync copies review records from src into dst, returning the number of imported records.
func Sync(ctx context.Context, projectID string, src, dst ReviewStore) (int, error) {
	if src == nil || dst == nil {
		return 0, domain.InvalidInputError("source and destination review stores are required", nil)
	}
	recs, err := src.ExportAll(ctx, projectID)
	if err != nil {
		return 0, err
	}
	return dst.ImportAll(ctx, recs)
}

// SQLiteBridgeStore adapts the legacy daemon SQLite asset_feedback table to ReviewStore.
type SQLiteBridgeStore struct {
	uri string
	st  store.Store
}

var _ ReviewStore = (*SQLiteBridgeStore)(nil)

// URI returns sqlite://.
func (s *SQLiteBridgeStore) URI() string { return s.uri }

// Get fetches one review from SQLite asset_feedback.
func (s *SQLiteBridgeStore) Get(ctx context.Context, projectID, domainName, relAssetID string) (ReviewRecord, bool, error) {
	rec, err := s.st.GetAssetFeedback(ctx, projectID, domainName, relAssetID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return ReviewRecord{}, false, nil
		}
		return ReviewRecord{}, false, err
	}
	return fromSQLiteRecord(rec, s.uri), true, nil
}

// List lists all reviews from SQLite asset_feedback without artificial row truncation.
func (s *SQLiteBridgeStore) List(ctx context.Context, filter ListFilter) ([]ReviewRecord, error) {
	recs, err := s.st.ListAssetFeedback(ctx, filter.ProjectID, filter.Domain, 0)
	if err != nil {
		return nil, err
	}
	out := make([]ReviewRecord, 0, len(recs))
	for _, r := range recs {
		mapped := fromSQLiteRecord(r, s.uri)
		if filter.Status != "" && mapped.Status != filter.Status {
			continue
		}
		out = append(out, mapped)
	}
	sortReviews(out)
	return out, nil
}

// Upsert stores one review into SQLite asset_feedback.
func (s *SQLiteBridgeStore) Upsert(ctx context.Context, rec ReviewRecord) (ReviewRecord, error) {
	detail := encodeRecordDetail(rec)
	saved, err := s.st.UpsertAssetFeedback(ctx, store.AssetFeedbackRecord{
		WorkspaceSlug: rec.ProjectID,
		Domain:        rec.Domain,
		TargetID:      rec.RelAssetID,
		Status:        rec.Status,
		Notes:         rec.Notes,
		DetailJSON:    detail,
	})
	if err != nil {
		return ReviewRecord{}, err
	}
	rec.UpdatedAt = saved.UpdatedAt
	rec.StoreURI = s.uri
	return rec, nil
}

// BatchUpsert stores multiple reviews sequentially in SQLite.
func (s *SQLiteBridgeStore) BatchUpsert(ctx context.Context, recs []ReviewRecord) ([]ReviewRecord, error) {
	out := make([]ReviewRecord, 0, len(recs))
	for _, r := range recs {
		saved, err := s.Upsert(ctx, r)
		if err != nil {
			return nil, err
		}
		out = append(out, saved)
	}
	return out, nil
}

// Delete removes one review record from SQLite asset_feedback.
func (s *SQLiteBridgeStore) Delete(ctx context.Context, projectID, domainName, relAssetID string) error {
	return s.st.DeleteAssetFeedback(ctx, projectID, domainName, relAssetID)
}

// ExportAll exports all reviews for a project from SQLite.
func (s *SQLiteBridgeStore) ExportAll(ctx context.Context, projectID string) ([]ReviewRecord, error) {
	return s.List(ctx, ListFilter{ProjectID: projectID})
}

// ImportAll imports reviews into SQLite.
func (s *SQLiteBridgeStore) ImportAll(ctx context.Context, recs []ReviewRecord) (int, error) {
	saved, err := s.BatchUpsert(ctx, recs)
	if err != nil {
		return 0, err
	}
	return len(saved), nil
}

// HTTPStore is the remote/cloud ReviewStore transport seam speaking GForge HTTP API.
type HTTPStore struct {
	uri     string
	token   string
	client  *http.Client
	project string
}

var _ ReviewStore = (*HTTPStore)(nil)

// URI returns the configured remote server base URL.
func (s *HTTPStore) URI() string { return s.uri }

// Get fetches one review from the remote server via List filtering.
func (s *HTTPStore) Get(ctx context.Context, projectID, domainName, relAssetID string) (ReviewRecord, bool, error) {
	items, err := s.List(ctx, ListFilter{ProjectID: projectID, Domain: domainName})
	if err != nil {
		return ReviewRecord{}, false, err
	}
	for _, it := range items {
		if it.RelAssetID == relAssetID {
			return it, true, nil
		}
	}
	return ReviewRecord{}, false, nil
}

// List queries GET <uri>/api/v1/workspaces/{project}/reviews.
func (s *HTTPStore) List(ctx context.Context, filter ListFilter) ([]ReviewRecord, error) {
	pid := filter.ProjectID
	if pid == "" {
		pid = s.project
	}
	endpoint := fmt.Sprintf("%s/api/v1/workspaces/%s/reviews", s.uri, url.PathEscape(pid))
	q := url.Values{}
	if filter.Domain != "" {
		q.Set("domain", filter.Domain)
	}
	if filter.Status != "" {
		q.Set("status", filter.Status)
	}
	if encoded := q.Encode(); encoded != "" {
		endpoint += "?" + encoded
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	s.applyHeaders(req)
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("remote review list HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var payload struct {
		Reviews []struct {
			Domain        string         `json:"domain"`
			TargetID      string         `json:"targetId"`
			Status        string         `json:"status"`
			Notes         string         `json:"notes"`
			ContentSHA256 string         `json:"contentSha256"`
			Origin        string         `json:"origin"`
			SubTarget     map[string]any `json:"subTarget"`
			UpdatedAt     time.Time      `json:"updatedAt"`
		} `json:"reviews"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	out := make([]ReviewRecord, 0, len(payload.Reviews))
	for _, r := range payload.Reviews {
		out = append(out, ReviewRecord{
			ProjectID:     pid,
			Domain:        r.Domain,
			RelAssetID:    r.TargetID,
			ContentSHA256: r.ContentSHA256,
			Status:        r.Status,
			Notes:         r.Notes,
			Origin:        r.Origin,
			SubTarget:     r.SubTarget,
			StoreURI:      s.uri,
			UpdatedAt:     r.UpdatedAt,
		})
	}
	return out, nil
}

// Upsert sends PUT <uri>/api/v1/workspaces/{project}/reviews/{domain}/{id}.
func (s *HTTPStore) Upsert(ctx context.Context, rec ReviewRecord) (ReviewRecord, error) {
	endpoint := fmt.Sprintf("%s/api/v1/workspaces/%s/reviews/%s/%s",
		s.uri, url.PathEscape(rec.ProjectID), url.PathEscape(rec.Domain), url.PathEscape(rec.RelAssetID))
	bodyBytes, err := json.Marshal(map[string]any{
		"status":        rec.Status,
		"notes":         rec.Notes,
		"detailJson":    encodeRecordDetail(rec),
		"contentSha256": rec.ContentSHA256,
		"origin":        rec.Origin,
		"subTarget":     rec.SubTarget,
	})
	if err != nil {
		return ReviewRecord{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return ReviewRecord{}, err
	}
	s.applyHeaders(req)
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return ReviewRecord{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return ReviewRecord{}, fmt.Errorf("remote review upsert HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	rec.UpdatedAt = time.Now().UTC()
	rec.StoreURI = s.uri
	return rec, nil
}

// BatchUpsert sends POST <uri>/api/v1/workspaces/{project}/reviews/batch.
func (s *HTTPStore) BatchUpsert(ctx context.Context, recs []ReviewRecord) ([]ReviewRecord, error) {
	if len(recs) == 0 {
		return nil, nil
	}
	pid := recs[0].ProjectID
	if pid == "" {
		pid = s.project
	}
	endpoint := fmt.Sprintf("%s/api/v1/workspaces/%s/reviews/batch", s.uri, url.PathEscape(pid))
	items := make([]map[string]any, 0, len(recs))
	for _, r := range recs {
		items = append(items, map[string]any{
			"domain":        r.Domain,
			"targetId":      r.RelAssetID,
			"status":        r.Status,
			"notes":         r.Notes,
			"detailJson":    encodeRecordDetail(r),
			"contentSha256": r.ContentSHA256,
			"origin":        r.Origin,
			"subTarget":     r.SubTarget,
		})
	}
	raw, err := json.Marshal(map[string]any{"items": items})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	s.applyHeaders(req)
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("remote review batch HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	now := time.Now().UTC()
	for i := range recs {
		recs[i].UpdatedAt = now
		recs[i].StoreURI = s.uri
	}
	return recs, nil
}

// Delete is unsupported over remote HTTP in v1.
func (s *HTTPStore) Delete(_ context.Context, _, _, _ string) error {
	return domain.InvalidInputError("remote review delete is not supported; set status to dropped or pending", nil)
}

// ExportAll fetches all reviews from remote server.
func (s *HTTPStore) ExportAll(ctx context.Context, projectID string) ([]ReviewRecord, error) {
	return s.List(ctx, ListFilter{ProjectID: projectID})
}

// ImportAll pushes reviews to remote server.
func (s *HTTPStore) ImportAll(ctx context.Context, recs []ReviewRecord) (int, error) {
	saved, err := s.BatchUpsert(ctx, recs)
	if err != nil {
		return 0, err
	}
	return len(saved), nil
}

func (s *HTTPStore) applyHeaders(req *http.Request) {
	if s.token != "" {
		req.Header.Set("Authorization", "Bearer "+s.token)
	}
}

func fromSQLiteRecord(rec store.AssetFeedbackRecord, uri string) ReviewRecord {
	out := ReviewRecord{
		ProjectID:  rec.WorkspaceSlug,
		Domain:     rec.Domain,
		RelAssetID: rec.TargetID,
		Status:     rec.Status,
		Notes:      rec.Notes,
		DetailJSON: rec.DetailJSON,
		StoreURI:   uri,
		UpdatedAt:  rec.UpdatedAt,
	}
	if strings.TrimSpace(rec.DetailJSON) != "" {
		var meta struct {
			ContentSHA256 string         `json:"contentSha256"`
			Origin        string         `json:"origin"`
			SubTarget     map[string]any `json:"subTarget"`
		}
		if json.Unmarshal([]byte(rec.DetailJSON), &meta) == nil {
			out.ContentSHA256 = meta.ContentSHA256
			out.Origin = meta.Origin
			out.SubTarget = meta.SubTarget
		}
	}
	return out
}

func encodeRecordDetail(rec ReviewRecord) string {
	if strings.TrimSpace(rec.DetailJSON) != "" {
		return rec.DetailJSON
	}
	if rec.ContentSHA256 == "" && rec.Origin == "" && len(rec.SubTarget) == 0 {
		return ""
	}
	raw, _ := json.Marshal(map[string]any{
		"contentSha256": rec.ContentSHA256,
		"origin":        rec.Origin,
		"subTarget":     rec.SubTarget,
	})
	return string(raw)
}

func safeFileSegment(raw, fallback string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return fallback
	}
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	res := strings.Trim(b.String(), "-")
	if res == "" {
		return fallback
	}
	return res
}
