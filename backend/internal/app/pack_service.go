// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/store/reviewstore"
	"github.com/GeWuYou/GForge/internal/workspace"
)

const (
	maxPackEntryBytes = 32 << 20
	maxPackTotalBytes = 128 << 20
)

// ReviewPackManifest describes the contents and integrity hashes of a portable .gforge-pack.zip archive.
type ReviewPackManifest struct {
	SchemaVersion int               `json:"schemaVersion"`
	WorkspaceSlug string            `json:"workspaceSlug"`
	ExportedAt    time.Time         `json:"exportedAt"`
	ReviewCount   int               `json:"reviewCount"`
	ThreadCount   int               `json:"threadCount"`
	BlobCount     int               `json:"blobCount"`
	Checksums     map[string]string `json:"checksums"`
}

// ReviewPackBundle holds review records, base snapshot for 3-way merge, and threaded annotations.
type ReviewPackBundle struct {
	BaseReviews     []reviewstore.ReviewRecord     `json:"baseReviews"`
	IncomingReviews []reviewstore.ReviewRecord     `json:"incomingReviews"`
	Annotations     []store.ReviewAnnotationRecord `json:"annotations"`
	Replies         []store.ReviewReplyRecord      `json:"replies"`
}

// ExportPackInput configures offline .gforge-pack.zip export.
type ExportPackInput struct {
	OutPath      string
	IncludeBlobs bool
	Domain       string
}

// ExportPackResult summarizes an exported offline review pack archive.
type ExportPackResult struct {
	OutPath  string             `json:"outPath"`
	ByteSize int64              `json:"byteSize"`
	SHA256   string             `json:"sha256"`
	Manifest ReviewPackManifest `json:"manifest"`
}

// MergePackConflict records a deterministic 3-way verdict conflict and how it was resolved.
type MergePackConflict struct {
	Domain         string `json:"domain"`
	TargetID       string `json:"targetId"`
	BaseStatus     string `json:"baseStatus"`
	LocalStatus    string `json:"localStatus"`
	IncomingStatus string `json:"incomingStatus"`
	ResolvedStatus string `json:"resolvedStatus"`
	Strategy       string `json:"strategy"`
}

// MergePackResult summarizes an import or 3-way merge of an external .gforge-pack.zip archive.
type MergePackResult struct {
	WorkspaceSlug       string              `json:"workspaceSlug"`
	PackPath            string              `json:"packPath"`
	Strategy            string              `json:"strategy"`
	ReviewsImported     int                 `json:"reviewsImported"`
	ReviewsUnchanged    int                 `json:"reviewsUnchanged"`
	AnnotationsImported int                 `json:"annotationsImported"`
	RepliesImported     int                 `json:"repliesImported"`
	BlobsImported       int                 `json:"blobsImported"`
	Conflicts           []MergePackConflict `json:"conflicts"`
}

// ExportReviewPack bundles workspace review verdicts, annotation threads, and optional preview blobs
// into a self-contained portable `.gforge-pack.zip` archive.
func (a *App) ExportReviewPack(ctx context.Context, slugOrPath string, in ExportPackInput) (ExportPackResult, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return ExportPackResult{}, err
	}
	outRel := strings.TrimSpace(in.OutPath)
	if outRel == "" {
		outRel = filepath.Join("exports", "gforge", fmt.Sprintf("%s-review.gforge-pack.zip", ws.Slug))
	}
	safeOut, err := workspace.ResolveSafePath(ws.Path, outRel)
	if err != nil {
		return ExportPackResult{}, err
	}

	rs, _, err := a.OpenReviewStore(ws.Slug, ws.Path, "")
	if err != nil {
		return ExportPackResult{}, err
	}
	reviews, err := rs.List(ctx, reviewstore.ListFilter{ProjectID: ws.Slug, Domain: strings.TrimSpace(in.Domain)})
	if err != nil {
		return ExportPackResult{}, err
	}

	var annotations []store.ReviewAnnotationRecord
	var replies []store.ReviewReplyRecord
	if a.store != nil {
		annotations, _ = a.store.ListReviewAnnotations(ctx, ws.Slug, strings.TrimSpace(in.Domain), "")
		for _, ann := range annotations {
			rsList, _ := a.store.ListReviewReplies(ctx, ann.ID)
			replies = append(replies, rsList...)
		}
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	checksums := make(map[string]string)

	bundle := ReviewPackBundle{
		BaseReviews:     reviews,
		IncomingReviews: reviews,
		Annotations:     annotations,
		Replies:         replies,
	}
	bundleBytes, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		return ExportPackResult{}, err
	}
	if err := addZipEntry(zw, "reviews_bundle.json", append(bundleBytes, '\n'), checksums); err != nil {
		return ExportPackResult{}, err
	}

	blobCount := 0
	if in.IncludeBlobs {
		blobCount = a.appendPackBlobs(ctx, ws.Path, reviews, zw, checksums)
	}

	manifest := ReviewPackManifest{
		SchemaVersion: 1,
		WorkspaceSlug: ws.Slug,
		ExportedAt:    time.Now().UTC(),
		ReviewCount:   len(reviews),
		ThreadCount:   len(annotations),
		BlobCount:     blobCount,
		Checksums:     checksums,
	}
	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return ExportPackResult{}, err
	}
	if err := addZipEntry(zw, "pack_manifest.json", append(manifestBytes, '\n'), nil); err != nil {
		return ExportPackResult{}, err
	}
	if err := zw.Close(); err != nil {
		return ExportPackResult{}, fmt.Errorf("finalize pack zip: %w", err)
	}

	zipBytes := buf.Bytes()
	if err := workspace.AtomicWriteFile(safeOut, zipBytes, 0o600); err != nil {
		return ExportPackResult{}, fmt.Errorf("write pack archive: %w", err)
	}
	sum := sha256.Sum256(zipBytes)
	return ExportPackResult{
		OutPath:  safeOut,
		ByteSize: int64(len(zipBytes)),
		SHA256:   hex.EncodeToString(sum[:]),
		Manifest: manifest,
	}, nil
}

// ImportReviewPack imports reviews, threads, and blobs from a `.gforge-pack.zip` using incoming-wins merge.
func (a *App) ImportReviewPack(ctx context.Context, slugOrPath, packPath string) (MergePackResult, error) {
	return a.MergeReviewPack(ctx, slugOrPath, packPath, "incoming")
}

// MergeReviewPack merges an external `.gforge-pack.zip` archive into the workspace using deterministic
// 3-way verdict & annotation merge (strategy: "strictest" | "incoming" | "local").
func (a *App) MergeReviewPack(ctx context.Context, slugOrPath, packPath, strategy string) (MergePackResult, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return MergePackResult{}, err
	}
	mode, err := normalizeMergeStrategy(strategy)
	if err != nil {
		return MergePackResult{}, err
	}
	safePack, err := jailPathForContext(ctx, ws.Path, packPath)
	if err != nil {
		return MergePackResult{}, err
	}
	// #nosec G304 -- path validated by jailPathForContext.
	rawZip, err := os.ReadFile(safePack)
	if err != nil {
		return MergePackResult{}, fmt.Errorf("read review pack: %w", err)
	}
	bundle, blobs, err := readReviewPackZip(rawZip)
	if err != nil {
		return MergePackResult{}, err
	}

	rs, _, err := a.OpenReviewStore(ws.Slug, ws.Path, "")
	if err != nil {
		return MergePackResult{}, err
	}
	localList, err := rs.List(ctx, reviewstore.ListFilter{ProjectID: ws.Slug})
	if err != nil {
		return MergePackResult{}, err
	}

	res := MergePackResult{
		WorkspaceSlug: ws.Slug,
		PackPath:      safePack,
		Strategy:      mode,
		Conflicts:     make([]MergePackConflict, 0),
	}
	toUpsert := computePackReviewUpserts(ws.Slug, bundle, localList, mode, &res)
	if len(toUpsert) > 0 {
		if _, err := rs.BatchUpsert(ctx, toUpsert); err != nil {
			return MergePackResult{}, err
		}
	}
	if a.store != nil {
		res.AnnotationsImported, res.RepliesImported = a.mergePackThreads(ctx, ws.Slug, bundle.Annotations, bundle.Replies)
	}
	res.BlobsImported = a.importPackBlobs(ctx, ws.Path, blobs)

	a.PublishScoped(ctx, realtime.ScopedScope{WorkspaceSlug: ws.Slug, ProjectID: ws.Slug}, realtime.TopicDelivery, realtime.TopicWorkspace)
	return res, nil
}

func normalizeMergeStrategy(strategy string) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(strategy))
	if mode == "" {
		return "strictest", nil
	}
	switch mode {
	case "strictest", "incoming", "local":
		return mode, nil
	default:
		return "", domain.InvalidInputError("merge strategy must be strictest, incoming, or local", nil)
	}
}

func (a *App) appendPackBlobs(ctx context.Context, wsPath string, reviews []reviewstore.ReviewRecord, zw *zip.Writer, checksums map[string]string) int {
	bs, _, bsErr := a.OpenBlobStore(wsPath, "")
	if bsErr != nil {
		return 0
	}
	seenBlobs := make(map[string]bool)
	count := 0
	for _, rev := range reviews {
		sha := strings.TrimSpace(rev.ContentSHA256)
		if len(sha) != 64 || seenBlobs[sha] {
			continue
		}
		rc, meta, oErr := bs.Open(ctx, sha)
		if oErr != nil {
			continue
		}
		blobData, rErr := io.ReadAll(io.LimitReader(rc, maxPackEntryBytes))
		_ = rc.Close()
		if rErr != nil {
			continue
		}
		seenBlobs[sha] = true
		count++
		_ = addZipEntry(zw, "blobs/"+sha, blobData, checksums)
		metaRaw, _ := json.Marshal(meta)
		_ = addZipEntry(zw, "blobs/"+sha+".meta.json", metaRaw, checksums)
	}
	return count
}

func (a *App) importPackBlobs(ctx context.Context, wsPath string, blobs map[string][]byte) int {
	if len(blobs) == 0 {
		return 0
	}
	bs, _, bsErr := a.OpenBlobStore(wsPath, "")
	if bsErr != nil {
		return 0
	}
	imported := 0
	for sha, data := range blobs {
		if _, exists, _ := bs.Stat(ctx, sha); exists {
			continue
		}
		if _, pErr := bs.Put(ctx, data, sha, ""); pErr == nil {
			imported++
		}
	}
	return imported
}

func (a *App) mergePackThreads(ctx context.Context, slug string, anns []store.ReviewAnnotationRecord, replies []store.ReviewReplyRecord) (int, int) {
	annAdded, repAdded := 0, 0
	for _, ann := range anns {
		ann.WorkspaceSlug = slug
		if _, err := a.store.GetReviewAnnotation(ctx, ann.ID); err == nil {
			continue
		}
		if _, err := a.store.CreateReviewAnnotation(ctx, ann); err == nil {
			annAdded++
		}
	}
	for _, rep := range replies {
		existing, _ := a.store.ListReviewReplies(ctx, rep.AnnotationID)
		dup := false
		for _, e := range existing {
			if e.ID == rep.ID {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		if _, err := a.store.CreateReviewReply(ctx, rep); err == nil {
			repAdded++
		}
	}
	return annAdded, repAdded
}
