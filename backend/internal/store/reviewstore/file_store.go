// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package reviewstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/workspace"
)

type fileEnvelope struct {
	SchemaVersion int            `json:"schemaVersion"`
	ProjectID     string         `json:"projectId,omitempty"`
	UpdatedAt     time.Time      `json:"updatedAt"`
	Reviews       []ReviewRecord `json:"reviews"`
}

var (
	fileStoreLocksMu sync.Mutex
	fileStoreLocks   = make(map[string]*sync.Mutex)
)

func lockForFilePath(cleanPath string) *sync.Mutex {
	key := filepath.Clean(cleanPath)
	if abs, err := filepath.Abs(key); err == nil {
		key = filepath.Clean(abs)
	}
	fileStoreLocksMu.Lock()
	defer fileStoreLocksMu.Unlock()
	mu, ok := fileStoreLocks[key]
	if !ok {
		mu = &sync.Mutex{}
		fileStoreLocks[key] = mu
	}
	return mu
}

// FileStore persists ReviewRecords in an atomic JSON file.
// It backs local://project, repo://<relpath>, file://<path>, and dir://<path>.
type FileStore struct {
	mu       *sync.Mutex
	uri      string
	filePath string
}

var _ ReviewStore = (*FileStore)(nil)

// NewFileStore creates a file-backed ReviewStore targeting filePath with logical URI label.
func NewFileStore(uri, filePath string) (*FileStore, error) {
	clean := strings.TrimSpace(filePath)
	if clean == "" {
		return nil, domain.InvalidInputError("review store file path is empty", nil)
	}
	cleaned := filepath.Clean(clean)
	return &FileStore{
		mu:       lockForFilePath(cleaned),
		uri:      uri,
		filePath: cleaned,
	}, nil
}

// URI returns the logical URI identifying this review store.
func (s *FileStore) URI() string { return s.uri }

// FilePath returns the resolved local filesystem path for diagnostics and tests.
func (s *FileStore) FilePath() string { return s.filePath }

// Get returns a single review record if present.
func (s *FileStore) Get(_ context.Context, projectID, domainName, relAssetID string) (ReviewRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := s.lockOS(false)
	if err != nil {
		return ReviewRecord{}, false, err
	}
	defer unlock()
	recs, err := s.readAllLocked()
	if err != nil {
		return ReviewRecord{}, false, err
	}
	target := recordKey(projectID, domainName, relAssetID)
	for _, r := range recs {
		if recordKey(r.ProjectID, r.Domain, r.RelAssetID) == target {
			r.StoreURI = s.uri
			return r, true, nil
		}
	}
	return ReviewRecord{}, false, nil
}

// List lists review records matching filter.
func (s *FileStore) List(_ context.Context, filter ListFilter) ([]ReviewRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := s.lockOS(false)
	if err != nil {
		return nil, err
	}
	defer unlock()
	recs, err := s.readAllLocked()
	if err != nil {
		return nil, err
	}
	out := make([]ReviewRecord, 0, len(recs))
	for _, r := range recs {
		if filter.ProjectID != "" && r.ProjectID != filter.ProjectID {
			continue
		}
		if filter.Domain != "" && r.Domain != filter.Domain {
			continue
		}
		if filter.Status != "" && r.Status != filter.Status {
			continue
		}
		r.StoreURI = s.uri
		out = append(out, r)
	}
	sortReviews(out)
	return out, nil
}

// Upsert inserts or replaces one review record atomically.
func (s *FileStore) Upsert(ctx context.Context, rec ReviewRecord) (ReviewRecord, error) {
	saved, err := s.BatchUpsert(ctx, []ReviewRecord{rec})
	if err != nil {
		return ReviewRecord{}, err
	}
	return saved[0], nil
}

// BatchUpsert inserts or replaces multiple review records in one atomic write.
func (s *FileStore) BatchUpsert(_ context.Context, recs []ReviewRecord) ([]ReviewRecord, error) {
	if len(recs) == 0 {
		return nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := s.lockOS(true)
	if err != nil {
		return nil, err
	}
	defer unlock()

	existing, err := s.readAllLocked()
	if err != nil {
		return nil, err
	}
	index := make(map[string]ReviewRecord, len(existing)+len(recs))
	for _, r := range existing {
		index[recordKey(r.ProjectID, r.Domain, r.RelAssetID)] = r
	}

	now := time.Now().UTC()
	saved := make([]ReviewRecord, 0, len(recs))
	projectID := ""
	for _, r := range recs {
		if strings.TrimSpace(r.ProjectID) == "" || strings.TrimSpace(r.Domain) == "" || strings.TrimSpace(r.RelAssetID) == "" {
			return nil, domain.InvalidInputError("review projectId, domain, and relAssetId are required", nil)
		}
		if r.UpdatedAt.IsZero() {
			r.UpdatedAt = now
		}
		k := recordKey(r.ProjectID, r.Domain, r.RelAssetID)
		if prev, ok := index[k]; ok && r.Annotations == nil && len(prev.Annotations) > 0 {
			r.Annotations = prev.Annotations
		}
		r.StoreURI = s.uri
		index[k] = r
		saved = append(saved, r)
		projectID = r.ProjectID
	}

	merged := make([]ReviewRecord, 0, len(index))
	for _, r := range index {
		merged = append(merged, r)
	}
	sortReviews(merged)
	if err := s.writeAllLocked(projectID, merged); err != nil {
		return nil, err
	}
	return saved, nil
}

// Delete removes one review record if present.
func (s *FileStore) Delete(_ context.Context, projectID, domainName, relAssetID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := s.lockOS(true)
	if err != nil {
		return err
	}
	defer unlock()
	existing, err := s.readAllLocked()
	if err != nil {
		return err
	}
	target := recordKey(projectID, domainName, relAssetID)
	kept := make([]ReviewRecord, 0, len(existing))
	changed := false
	for _, r := range existing {
		if recordKey(r.ProjectID, r.Domain, r.RelAssetID) == target {
			changed = true
			continue
		}
		kept = append(kept, r)
	}
	if !changed {
		return nil
	}
	return s.writeAllLocked(projectID, kept)
}

// ExportAll returns all review records for projectID (or all projects when empty).
func (s *FileStore) ExportAll(ctx context.Context, projectID string) ([]ReviewRecord, error) {
	return s.List(ctx, ListFilter{ProjectID: projectID})
}

// ImportAll merges incoming review records, preferring newer UpdatedAt timestamps on conflict.
func (s *FileStore) ImportAll(_ context.Context, recs []ReviewRecord) (int, error) {
	if len(recs) == 0 {
		return 0, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := s.lockOS(true)
	if err != nil {
		return 0, err
	}
	defer unlock()
	existing, err := s.readAllLocked()
	if err != nil {
		return 0, err
	}
	index := make(map[string]ReviewRecord, len(existing)+len(recs))
	for _, r := range existing {
		index[recordKey(r.ProjectID, r.Domain, r.RelAssetID)] = r
	}
	imported := 0
	projectID := ""
	for _, r := range recs {
		k := recordKey(r.ProjectID, r.Domain, r.RelAssetID)
		if prev, ok := index[k]; ok && prev.UpdatedAt.After(r.UpdatedAt) {
			continue
		}
		r.StoreURI = s.uri
		index[k] = r
		imported++
		if r.ProjectID != "" {
			projectID = r.ProjectID
		}
	}
	merged := make([]ReviewRecord, 0, len(index))
	for _, r := range index {
		merged = append(merged, r)
	}
	sortReviews(merged)
	if err := s.writeAllLocked(projectID, merged); err != nil {
		return 0, err
	}
	return imported, nil
}

func (s *FileStore) lockOS(exclusive bool) (func(), error) {
	if !exclusive {
		if _, err := os.Stat(s.filePath); errors.Is(err, os.ErrNotExist) {
			return func() {}, nil
		}
	}
	return acquireFileLock(workspace.LockPathForFile(s.filePath), exclusive)
}

func (s *FileStore) readAllLocked() ([]ReviewRecord, error) {
	// #nosec G304 -- filePath is validated at FileStore construction via OpenOptions.
	raw, err := os.ReadFile(s.filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read review store %s: %w", s.filePath, err)
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil, nil
	}
	var env fileEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, domain.InvalidInputError(fmt.Sprintf("parse review store %s: %v", filepath.Base(s.filePath), err), nil)
	}
	return env.Reviews, nil
}

func (s *FileStore) writeAllLocked(projectID string, recs []ReviewRecord) error {
	env := fileEnvelope{
		SchemaVersion: 1,
		ProjectID:     projectID,
		UpdatedAt:     time.Now().UTC(),
		Reviews:       recs,
	}
	encoded, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return fmt.Errorf("encode review store: %w", err)
	}
	encoded = append(encoded, '\n')
	return workspace.AtomicWriteFile(s.filePath, encoded, 0o600)
}

func sortReviews(recs []ReviewRecord) {
	sort.Slice(recs, func(i, j int) bool {
		if recs[i].ProjectID != recs[j].ProjectID {
			return recs[i].ProjectID < recs[j].ProjectID
		}
		if recs[i].Domain != recs[j].Domain {
			return recs[i].Domain < recs[j].Domain
		}
		return recs[i].RelAssetID < recs[j].RelAssetID
	})
}
