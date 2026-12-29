// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/palette"
	"github.com/GeWuYou/GForge/internal/store/reviewstore"
)

func computePackReviewUpserts(slug string, bundle ReviewPackBundle, localList []reviewstore.ReviewRecord, mode string, res *MergePackResult) []reviewstore.ReviewRecord {
	keyOf := func(dom, id string) string { return dom + "\x00" + id }
	baseMap := make(map[string]reviewstore.ReviewRecord, len(bundle.BaseReviews))
	for _, r := range bundle.BaseReviews {
		baseMap[keyOf(r.Domain, r.RelAssetID)] = r
	}
	localMap := make(map[string]reviewstore.ReviewRecord, len(localList))
	for _, r := range localList {
		localMap[keyOf(r.Domain, r.RelAssetID)] = r
	}
	toUpsert := make([]reviewstore.ReviewRecord, 0, len(bundle.IncomingReviews))
	for _, inc := range bundle.IncomingReviews {
		k := keyOf(inc.Domain, inc.RelAssetID)
		baseRec, hasBase := baseMap[k]
		locRec, hasLocal := localMap[k]
		merged, changed, conflict := threeWayMergeReview(slug, baseRec, hasBase, locRec, hasLocal, inc, mode)
		if conflict != nil {
			res.Conflicts = append(res.Conflicts, *conflict)
		}
		if changed {
			toUpsert = append(toUpsert, merged)
			res.ReviewsImported++
		} else {
			res.ReviewsUnchanged++
		}
	}
	return toUpsert
}

func threeWayMergeReview(
	slug string,
	base reviewstore.ReviewRecord, hasBase bool,
	local reviewstore.ReviewRecord, hasLocal bool,
	incoming reviewstore.ReviewRecord,
	strategy string,
) (reviewstore.ReviewRecord, bool, *MergePackConflict) {
	incoming.ProjectID = slug
	if !hasLocal {
		return incoming, true, nil
	}
	localUnchanged := hasBase && local.Status == base.Status && strings.TrimSpace(local.Notes) == strings.TrimSpace(base.Notes)
	incomingUnchanged := hasBase && incoming.Status == base.Status && strings.TrimSpace(incoming.Notes) == strings.TrimSpace(base.Notes)

	if incomingUnchanged && !localUnchanged {
		return local, false, nil
	}
	if localUnchanged || (local.Status == incoming.Status && strings.TrimSpace(local.Notes) == strings.TrimSpace(incoming.Notes)) {
		if local.Status == incoming.Status && strings.TrimSpace(local.Notes) == strings.TrimSpace(incoming.Notes) {
			return local, false, nil
		}
		return incoming, true, nil
	}

	// Both local and incoming diverged from base -> deterministic resolution.
	resolved := local
	resolved.ProjectID = slug
	switch strategy {
	case "incoming":
		resolved.Status = incoming.Status
		resolved.Notes = incoming.Notes
	case "local":
		// Keep local status, append incoming note if distinct.
		resolved.Notes = combineDistinctNotes(local.Notes, incoming.Notes)
	default: // strictest
		if verdictStrictnessRank(incoming.Status) > verdictStrictnessRank(local.Status) {
			resolved.Status = incoming.Status
		}
		resolved.Notes = combineDistinctNotes(local.Notes, incoming.Notes)
	}
	resolved.UpdatedAt = time.Now().UTC()
	return resolved, true, &MergePackConflict{
		Domain:         incoming.Domain,
		TargetID:       incoming.RelAssetID,
		BaseStatus:     base.Status,
		LocalStatus:    local.Status,
		IncomingStatus: incoming.Status,
		ResolvedStatus: resolved.Status,
		Strategy:       strategy,
	}
}

func verdictStrictnessRank(status string) int {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case palette.FeedbackRevise:
		return 4
	case palette.FeedbackDropped:
		return 3
	case palette.FeedbackPending:
		return 2
	case palette.FeedbackApproved:
		return 1
	default:
		return 2
	}
}

func combineDistinctNotes(a, b string) string {
	ta, tb := strings.TrimSpace(a), strings.TrimSpace(b)
	switch {
	case ta == "":
		return tb
	case tb == "" || ta == tb || strings.Contains(ta, tb):
		return ta
	default:
		return ta + "\n[pack] " + tb
	}
}

func addZipEntry(zw *zip.Writer, name string, data []byte, checksums map[string]string) error {
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	if _, err := w.Write(data); err != nil {
		return err
	}
	if checksums != nil {
		sum := sha256.Sum256(data)
		checksums[name] = hex.EncodeToString(sum[:])
	}
	return nil
}

func readReviewPackZip(rawZip []byte) (ReviewPackBundle, map[string][]byte, error) {
	entries, actualHashes, err := readPackZipEntries(rawZip)
	if err != nil {
		return ReviewPackBundle{}, nil, err
	}
	if err := verifyPackManifest(entries, actualHashes); err != nil {
		return ReviewPackBundle{}, nil, err
	}
	bundleRaw, hasBundle := entries["reviews_bundle.json"]
	if !hasBundle {
		return ReviewPackBundle{}, nil, domain.InvalidInputError("review pack missing reviews_bundle.json", nil)
	}
	var bundle ReviewPackBundle
	if err := json.Unmarshal(bundleRaw, &bundle); err != nil {
		return ReviewPackBundle{}, nil, domain.InvalidInputError("invalid reviews_bundle.json: "+err.Error(), nil)
	}
	blobs, err := extractVerifiedPackBlobs(entries, actualHashes)
	if err != nil {
		return ReviewPackBundle{}, nil, err
	}
	return bundle, blobs, nil
}

func readPackZipEntries(rawZip []byte) (map[string][]byte, map[string]string, error) {
	zr, err := zip.NewReader(bytes.NewReader(rawZip), int64(len(rawZip)))
	if err != nil {
		return nil, nil, domain.InvalidInputError("invalid .gforge-pack.zip archive: "+err.Error(), nil)
	}
	entries := make(map[string][]byte, len(zr.File))
	actualHashes := make(map[string]string, len(zr.File))
	var totalRead int64
	for _, f := range zr.File {
		name := filepath.ToSlash(filepath.Clean(f.Name))
		if strings.HasPrefix(name, "/") || strings.Contains(name, "..") {
			return nil, nil, domain.InvalidInputError("unsafe path in review pack archive: "+f.Name, nil)
		}
		if _, dup := entries[name]; dup {
			return nil, nil, domain.InvalidInputError("duplicate entry in review pack archive: "+name, nil)
		}
		data, rErr := readBoundedZipFile(f, maxPackEntryBytes)
		if rErr != nil {
			return nil, nil, rErr
		}
		totalRead += int64(len(data))
		if totalRead > maxPackTotalBytes {
			return nil, nil, domain.InvalidInputError("pack total uncompressed size exceeds limit", nil)
		}
		entries[name] = data
		sum := sha256.Sum256(data)
		actualHashes[name] = hex.EncodeToString(sum[:])
	}
	return entries, actualHashes, nil
}

func readBoundedZipFile(f *zip.File, maxBytes int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	data, rErr := io.ReadAll(io.LimitReader(rc, maxBytes+1))
	_ = rc.Close()
	if rErr != nil {
		return nil, rErr
	}
	if int64(len(data)) > maxBytes {
		return nil, domain.InvalidInputError("pack entry exceeds size limit: "+f.Name, nil)
	}
	return data, nil
}

func verifyPackManifest(entries map[string][]byte, actualHashes map[string]string) error {
	manifestRaw, hasManifest := entries["pack_manifest.json"]
	if !hasManifest {
		return domain.InvalidInputError("review pack missing pack_manifest.json", nil)
	}
	var manifest ReviewPackManifest
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		return domain.InvalidInputError("invalid pack_manifest.json: "+err.Error(), nil)
	}
	if len(manifest.Checksums) == 0 {
		return domain.InvalidInputError("review pack manifest contains no checksums", nil)
	}
	for name, expectedSHA := range manifest.Checksums {
		actualSHA, exists := actualHashes[name]
		if !exists {
			return domain.InvalidInputError("review pack missing manifest entry: "+name, nil)
		}
		if !strings.EqualFold(actualSHA, strings.TrimSpace(expectedSHA)) {
			return domain.InvalidInputError("review pack checksum mismatch for "+name, nil)
		}
	}
	for name := range entries {
		if name == "pack_manifest.json" {
			continue
		}
		if _, covered := manifest.Checksums[name]; !covered {
			return domain.InvalidInputError("review pack contains unverified entry: "+name, nil)
		}
	}
	return nil
}

func extractVerifiedPackBlobs(entries map[string][]byte, actualHashes map[string]string) (map[string][]byte, error) {
	blobs := make(map[string][]byte)
	for name, data := range entries {
		if !strings.HasPrefix(name, "blobs/") || strings.HasSuffix(name, ".meta.json") {
			continue
		}
		sha := strings.TrimPrefix(name, "blobs/")
		if len(sha) != 64 || !strings.EqualFold(actualHashes[name], sha) {
			return nil, domain.InvalidInputError("review pack blob hash mismatch for "+name, nil)
		}
		blobs[strings.ToLower(sha)] = data
	}
	return blobs, nil
}
