// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package selfupdate

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

const (
	manifestAssetName    = "release-manifest.json"
	manifestShaAssetName = "release-manifest.json.sha256"
	maxManifestBytes     = 1 << 20
	maxManifestShaBytes  = 4 << 10
)

// ManifestIntegrityError indicates a release manifest failed cryptographic,
// structural, or version/tag integrity verification and must always fail closed.
type ManifestIntegrityError struct {
	Reason string
	Err    error
}

func (e *ManifestIntegrityError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %v", e.Reason, e.Err)
	}
	return e.Reason
}

func (e *ManifestIntegrityError) Unwrap() error { return e.Err }

// ReleaseManifest mirrors the checksum-verified release-manifest.json published alongside GForge releases.
type ReleaseManifest struct {
	SchemaVersion   int    `json:"schema_version"`
	Version         string `json:"version"`
	ReleaseTag      string `json:"release_tag"`
	Channel         string `json:"channel"`
	PublishedAt     string `json:"published_at"`
	ReleaseNotesURL string `json:"release_notes_url"`
	ChecksumsAsset  string `json:"checksums_asset"`
}

// verifyOptionalManifest verifies release-manifest.json against release-manifest.json.sha256
// when both assets are attached to the GitHub Release, failing closed on any tamper or mismatch.
func verifyOptionalManifest(ctx context.Context, client *http.Client, opts Options, rel githubRelease) (*ReleaseManifest, bool, error) {
	var manifestURL, shaURL string
	for _, a := range rel.Assets {
		switch a.Name {
		case manifestAssetName:
			manifestURL = a.BrowserDownloadURL
		case manifestShaAssetName:
			shaURL = a.BrowserDownloadURL
		}
	}
	if manifestURL == "" || shaURL == "" {
		return nil, false, nil
	}

	manifestRaw, err := downloadBytesLimited(ctx, client, opts, manifestURL, maxManifestBytes)
	if err != nil {
		return nil, false, err
	}
	shaRaw, err := downloadBytesLimited(ctx, client, opts, shaURL, maxManifestShaBytes)
	if err != nil {
		return nil, false, err
	}
	expected := firstChecksumToken(string(shaRaw))
	if !isHexSHA256(expected) {
		return nil, false, &ManifestIntegrityError{Reason: "invalid release-manifest.json.sha256 format"}
	}
	sum := sha256.Sum256(manifestRaw)
	actual := hex.EncodeToString(sum[:])
	if subtle.ConstantTimeCompare([]byte(actual), []byte(expected)) != 1 {
		return nil, false, &ManifestIntegrityError{Reason: "release-manifest.json SHA-256 mismatch"}
	}

	var m ReleaseManifest
	if err := json.Unmarshal(manifestRaw, &m); err != nil {
		return nil, false, &ManifestIntegrityError{Reason: "parse release-manifest.json", Err: err}
	}
	if m.SchemaVersion != 1 || m.ReleaseTag != rel.TagName {
		return nil, false, &ManifestIntegrityError{
			Reason: fmt.Sprintf(
				"release-manifest.json tag/schema mismatch (got schema=%d tag=%q, want tag=%q)",
				m.SchemaVersion, m.ReleaseTag, rel.TagName,
			),
		}
	}
	if NormalizeVersion(m.Version) != NormalizeVersion(rel.TagName) {
		return nil, false, &ManifestIntegrityError{
			Reason: fmt.Sprintf(
				"release-manifest.json version mismatch (got %q, want %q)",
				m.Version, rel.TagName,
			),
		}
	}
	return &m, true, nil
}

func firstChecksumToken(raw string) string {
	fields := strings.Fields(strings.TrimSpace(raw))
	if len(fields) == 0 {
		return ""
	}
	return strings.ToLower(fields[0])
}
