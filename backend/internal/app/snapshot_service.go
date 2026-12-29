// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/audio"
	"github.com/GeWuYou/GForge/internal/domain/mediaqa"
	"github.com/GeWuYou/GForge/internal/domain/palette"
	"github.com/GeWuYou/GForge/internal/domain/portrait"
	"github.com/GeWuYou/GForge/internal/domain/tileset"
	"github.com/GeWuYou/GForge/internal/domain/typography"
	"github.com/GeWuYou/GForge/internal/domain/uichrome"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// SpecSnapshotView represents a versioned spec snapshot returned by HTTP, CLI, and Studio UI.
type SpecSnapshotView struct {
	ID            string    `json:"id"`
	WorkspaceSlug string    `json:"workspaceSlug"`
	Domain        string    `json:"domain"`
	TargetID      string    `json:"targetId"`
	Version       int       `json:"version"`
	Label         string    `json:"label,omitempty"`
	Author        string    `json:"author"`
	ContentSHA256 string    `json:"contentSha256"`
	CreatedAt     time.Time `json:"createdAt"`
}

// SnapshotDiffEntry describes one changed JSON path between a snapshot and another snapshot or live spec.
type SnapshotDiffEntry struct {
	Path   string `json:"path"`
	Op     string `json:"op"` // added | removed | changed
	Before any    `json:"before,omitempty"`
	After  any    `json:"after,omitempty"`
}

// SnapshotDiffResult reports deterministic JSON field differences.
type SnapshotDiffResult struct {
	SnapshotID  string              `json:"snapshotId"`
	CompareTo   string              `json:"compareTo"` // "current" or snapshot ID
	Domain      string              `json:"domain"`
	TargetID    string              `json:"targetId"`
	Identical   bool                `json:"identical"`
	ChangeCount int                 `json:"changeCount"`
	Changes     []SnapshotDiffEntry `json:"changes"`
}

// RollbackSnapshotResult summarizes a restored snapshot and the automatic pre-rollback safety snapshot.
type RollbackSnapshotResult struct {
	Restored        SpecSnapshotView  `json:"restored"`
	SafetySnapshot  *SpecSnapshotView `json:"safetySnapshot,omitempty"`
	WorkspaceSlug   string            `json:"workspaceSlug"`
	Domain          string            `json:"domain"`
	TargetID        string            `json:"targetId"`
	RestoredFile    string            `json:"restoredFile"`
	RolledBackAtUTC time.Time         `json:"rolledBackAt"`
}

// CreateSpecSnapshot captures the current JSON spec for (domain, targetID) into versioned SQLite history.
func (a *App) CreateSpecSnapshot(ctx context.Context, slugOrPath, domainName, targetID, label, author string) (SpecSnapshotView, error) {
	if a.store == nil {
		return SpecSnapshotView{}, domain.InvalidInputError("snapshot store is unavailable", nil)
	}
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return SpecSnapshotView{}, err
	}
	dom := strings.ToLower(strings.TrimSpace(domainName))
	tid := strings.TrimSpace(targetID)
	raw, err := loadSpecJSONForSnapshot(ws.Path, dom, tid)
	if err != nil {
		return SpecSnapshotView{}, err
	}
	sum := sha256.Sum256(raw)
	rec, err := a.store.CreateSpecSnapshot(ctx, store.SpecSnapshotRecord{
		WorkspaceSlug: ws.Slug,
		Domain:        dom,
		TargetID:      tid,
		Label:         strings.TrimSpace(label),
		Author:        firstNonEmpty(strings.TrimSpace(author), "user"),
		ContentSHA256: hex.EncodeToString(sum[:]),
		PayloadJSON:   string(raw),
		CreatedAt:     time.Now().UTC(),
	})
	if err != nil {
		return SpecSnapshotView{}, err
	}
	a.PublishScoped(ctx, realtime.ScopedScope{
		WorkspaceSlug: ws.Slug, ProjectID: ws.Slug, Domain: dom, TargetID: tid,
	}, realtime.TopicSnapshot)
	return snapshotRecordToView(rec), nil
}

// ListSpecSnapshots lists versioned spec snapshots for a workspace, optionally filtered by domain and targetId.
func (a *App) ListSpecSnapshots(ctx context.Context, slugOrPath, domainName, targetID string, limit int) ([]SpecSnapshotView, error) {
	if a.store == nil {
		return []SpecSnapshotView{}, nil
	}
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return nil, err
	}
	recs, err := a.store.ListSpecSnapshots(ctx, ws.Slug, strings.ToLower(strings.TrimSpace(domainName)), strings.TrimSpace(targetID), limit)
	if err != nil {
		return nil, err
	}
	out := make([]SpecSnapshotView, 0, len(recs))
	for _, r := range recs {
		out = append(out, snapshotRecordToView(r))
	}
	return out, nil
}

// DiffSpecSnapshot compares a stored snapshot against either another snapshot (compareToID) or the live spec on disk.
func (a *App) DiffSpecSnapshot(ctx context.Context, slugOrPath, snapshotID, compareToID string) (SnapshotDiffResult, error) {
	if a.store == nil {
		return SnapshotDiffResult{}, domain.InvalidInputError("snapshot store is unavailable", nil)
	}
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return SnapshotDiffResult{}, err
	}
	snap, err := a.store.GetSpecSnapshot(ctx, snapshotID)
	if err != nil {
		return SnapshotDiffResult{}, err
	}
	if snap.WorkspaceSlug != ws.Slug {
		return SnapshotDiffResult{}, domain.NotFoundError("snapshot not found in workspace", nil)
	}

	compareLabel := "current"
	var otherBytes []byte
	if strings.TrimSpace(compareToID) != "" {
		other, oErr := a.store.GetSpecSnapshot(ctx, compareToID)
		if oErr != nil {
			return SnapshotDiffResult{}, oErr
		}
		compareLabel = other.ID
		otherBytes = []byte(other.PayloadJSON)
	} else {
		otherBytes, err = loadSpecJSONForSnapshot(ws.Path, snap.Domain, snap.TargetID)
		if err != nil {
			return SnapshotDiffResult{}, err
		}
	}

	var beforeVal, afterVal any
	_ = json.Unmarshal([]byte(snap.PayloadJSON), &beforeVal)
	_ = json.Unmarshal(otherBytes, &afterVal)

	changes := make([]SnapshotDiffEntry, 0)
	diffJSONValues("$", beforeVal, afterVal, &changes)
	sort.Slice(changes, func(i, j int) bool { return changes[i].Path < changes[j].Path })

	return SnapshotDiffResult{
		SnapshotID:  snap.ID,
		CompareTo:   compareLabel,
		Domain:      snap.Domain,
		TargetID:    snap.TargetID,
		Identical:   len(changes) == 0,
		ChangeCount: len(changes),
		Changes:     changes,
	}, nil
}

// RollbackSpecSnapshot saves a pre-rollback safety snapshot of the live spec, then restores the target snapshot to disk.
func (a *App) RollbackSpecSnapshot(ctx context.Context, slugOrPath, snapshotID, author string) (RollbackSnapshotResult, error) {
	if a.store == nil {
		return RollbackSnapshotResult{}, domain.InvalidInputError("snapshot store is unavailable", nil)
	}
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return RollbackSnapshotResult{}, err
	}
	snap, err := a.store.GetSpecSnapshot(ctx, snapshotID)
	if err != nil {
		return RollbackSnapshotResult{}, err
	}
	if snap.WorkspaceSlug != ws.Slug {
		return RollbackSnapshotResult{}, domain.NotFoundError("snapshot not found in workspace", nil)
	}

	var safety *SpecSnapshotView
	if curSnap, sErr := a.CreateSpecSnapshot(ctx, ws.Slug, snap.Domain, snap.TargetID, fmt.Sprintf("pre-rollback-to-v%d", snap.Version), author); sErr == nil {
		safety = &curSnap
	}

	restoredFile, err := writeSpecJSONFromSnapshot(ws.Path, snap.Domain, snap.TargetID, []byte(snap.PayloadJSON))
	if err != nil {
		return RollbackSnapshotResult{}, err
	}
	a.PublishScoped(ctx, realtime.ScopedScope{
		WorkspaceSlug: ws.Slug, ProjectID: ws.Slug, Domain: snap.Domain, TargetID: snap.TargetID,
	}, topicForDomain(snap.Domain), realtime.TopicSnapshot, realtime.TopicWorkspace)

	return RollbackSnapshotResult{
		Restored:        snapshotRecordToView(snap),
		SafetySnapshot:  safety,
		WorkspaceSlug:   ws.Slug,
		Domain:          snap.Domain,
		TargetID:        snap.TargetID,
		RestoredFile:    restoredFile,
		RolledBackAtUTC: time.Now().UTC(),
	}, nil
}

func snapshotRecordToView(rec store.SpecSnapshotRecord) SpecSnapshotView {
	return SpecSnapshotView{
		ID:            rec.ID,
		WorkspaceSlug: rec.WorkspaceSlug,
		Domain:        rec.Domain,
		TargetID:      rec.TargetID,
		Version:       rec.Version,
		Label:         rec.Label,
		Author:        rec.Author,
		ContentSHA256: rec.ContentSHA256,
		CreatedAt:     rec.CreatedAt,
	}
}

func loadSpecJSONForSnapshot(wsPath, dom, targetID string) ([]byte, error) {
	switch dom {
	case DomainPalette:
		spec, _, err := workspace.LoadPalette(wsPath, targetID)
		if err != nil {
			return nil, err
		}
		return json.Marshal(spec)
	case DomainUIChrome:
		spec, _, err := workspace.LoadUIChrome(wsPath, targetID)
		if err != nil {
			return nil, err
		}
		return json.Marshal(spec)
	case DomainAudio:
		spec, _, err := workspace.LoadAudioPack(wsPath, targetID)
		if err != nil {
			return nil, err
		}
		return json.Marshal(spec)
	case DomainPortrait:
		spec, _, err := workspace.LoadPortrait(wsPath, targetID)
		if err != nil {
			return nil, err
		}
		return json.Marshal(spec)
	case DomainTileset:
		spec, _, err := workspace.LoadTileset(wsPath, targetID)
		if err != nil {
			return nil, err
		}
		return json.Marshal(spec)
	case DomainTypography:
		spec, _, err := workspace.LoadTypography(wsPath, targetID)
		if err != nil {
			return nil, err
		}
		return json.Marshal(spec)
	case "trailer":
		spec, _, err := workspace.LoadTrailerManifest(wsPath, targetID)
		if err != nil {
			return nil, err
		}
		return json.Marshal(spec)
	default:
		return nil, domain.InvalidInputError("snapshots unsupported for domain: "+dom, nil)
	}
}

func writeSpecJSONFromSnapshot(wsPath, dom, targetID string, raw []byte) (string, error) {
	switch dom {
	case DomainPalette:
		var spec palette.BiomeThemeSpec
		if err := json.Unmarshal(raw, &spec); err != nil {
			return "", err
		}
		spec.ID = targetID
		return workspace.SavePalette(wsPath, spec)
	case DomainUIChrome:
		var spec uichrome.ChromeSpec
		if err := json.Unmarshal(raw, &spec); err != nil {
			return "", err
		}
		spec.ID = targetID
		return workspace.SaveUIChrome(wsPath, spec)
	case DomainAudio:
		var spec audio.AudioRecipePack
		if err := json.Unmarshal(raw, &spec); err != nil {
			return "", err
		}
		spec.ID = targetID
		return workspace.SaveAudioPack(wsPath, spec)
	case DomainPortrait:
		var spec portrait.RigSpec
		if err := json.Unmarshal(raw, &spec); err != nil {
			return "", err
		}
		spec.ID = targetID
		return workspace.SavePortrait(wsPath, spec)
	case DomainTileset:
		var spec tileset.TilesetSpec
		if err := json.Unmarshal(raw, &spec); err != nil {
			return "", err
		}
		spec.ID = targetID
		return workspace.SaveTileset(wsPath, spec)
	case DomainTypography:
		var spec typography.TypographySpec
		if err := json.Unmarshal(raw, &spec); err != nil {
			return "", err
		}
		spec.ID = targetID
		return workspace.SaveTypography(wsPath, spec)
	case "trailer":
		var spec mediaqa.TrailerManifest
		if err := json.Unmarshal(raw, &spec); err != nil {
			return "", err
		}
		spec.ID = targetID
		return workspace.SaveTrailerManifest(wsPath, spec)
	default:
		return "", domain.InvalidInputError("rollback unsupported for domain: "+dom, nil)
	}
}

func diffJSONValues(path string, before, after any, out *[]SnapshotDiffEntry) {
	if reflect.DeepEqual(before, after) {
		return
	}
	bMap, bIsMap := before.(map[string]any)
	aMap, aIsMap := after.(map[string]any)
	if bIsMap && aIsMap {
		keys := make(map[string]struct{}, len(bMap)+len(aMap))
		for k := range bMap {
			keys[k] = struct{}{}
		}
		for k := range aMap {
			keys[k] = struct{}{}
		}
		for k := range keys {
			bv, bok := bMap[k]
			av, aok := aMap[k]
			childPath := path + "." + k
			switch {
			case !bok:
				*out = append(*out, SnapshotDiffEntry{Path: childPath, Op: "added", After: av})
			case !aok:
				*out = append(*out, SnapshotDiffEntry{Path: childPath, Op: "removed", Before: bv})
			default:
				diffJSONValues(childPath, bv, av, out)
			}
		}
		return
	}
	*out = append(*out, SnapshotDiffEntry{Path: path, Op: "changed", Before: before, After: after})
}
