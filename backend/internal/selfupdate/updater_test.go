// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package selfupdate

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSemVerParseAndCompare(t *testing.T) {
	a, ok := ParseSemVer("v1.2.3")
	if !ok || a.String() != "1.2.3" {
		t.Fatalf("ParseSemVer(v1.2.3) = (%+v, %v)", a, ok)
	}
	beta, ok := ParseSemVer("v1.2.3-beta.1")
	if !ok || Compare(a, beta) <= 0 {
		t.Fatalf("expected 1.2.3 > 1.2.3-beta.1")
	}
	beta2, _ := ParseSemVer("1.2.3-beta.2")
	if Compare(beta2, beta) <= 0 {
		t.Fatalf("expected 1.2.3-beta.2 > 1.2.3-beta.1")
	}
	if NormalizeVersion("v0.4.0") != "0.4.0" {
		t.Fatalf("NormalizeVersion(v0.4.0) = %q", NormalizeVersion("v0.4.0"))
	}
	if IsNewer("dev", "v1.0.0") {
		t.Fatal("expected dev build IsNewer to return false")
	}
	if !IsNewer("0.1.0", "v0.2.0") {
		t.Fatal("expected 0.2.0 to be newer than 0.1.0")
	}
	for _, devVer := range []string{"", "dev", "v0.1.0-dev", "v0.1.0-dev+abc123", "v0.1.0+local.abc123"} {
		if !IsLocalDevBuild(devVer) {
			t.Fatalf("expected %q to be treated as local dev build", devVer)
		}
	}
	for _, relVer := range []string{"v0.1.0", "0.1.0", "v0.2.0-beta.1"} {
		if IsLocalDevBuild(relVer) {
			t.Fatalf("expected %q to be treated as release build", relVer)
		}
	}
}

func TestManifestVerificationReleaseNotesAndNotifier(t *testing.T) {
	manifestBytes := []byte(`{"schema_version":1,"version":"0.2.0","release_tag":"v0.2.0","channel":"stable"}`)
	manifestSHA := sha256Hex(manifestBytes)
	tamperManifest := false

	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/GeWuYou/GForge/releases":
			rels := []githubRelease{
				{
					TagName: "v0.2.0",
					HTMLURL: "https://example.test/v0.2.0",
					Body:    "## v0.2.0\n- Added systemd service",
					Assets: []githubAsset{
						{Name: manifestAssetName, BrowserDownloadURL: srvURL + "/dl/manifest.json"},
						{Name: manifestShaAssetName, BrowserDownloadURL: srvURL + "/dl/manifest.sha"},
					},
				},
			}
			_ = json.NewEncoder(w).Encode(rels)
		case "/dl/manifest.json":
			_, _ = w.Write(manifestBytes)
		case "/dl/manifest.sha":
			if tamperManifest {
				_, _ = fmt.Fprintf(w, "%s  release-manifest.json\n", strings.Repeat("f", 64))
				return
			}
			_, _ = fmt.Fprintf(w, "%s  release-manifest.json\n", manifestSHA)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	res, err := Run(context.Background(), Options{
		CurrentVersion:    "v0.1.0",
		GitHubAPIBase:     srv.URL,
		AllowInsecureHTTP: true,
		CheckOnly:         true,
		ExecutablePath:    filepath.Join(t.TempDir(), "gforge"),
	})
	if err != nil {
		t.Fatalf("expected manifest-verified check, got %v", err)
	}
	if !res.ManifestVerified || !strings.Contains(res.ReleaseNotes, "Added systemd service") {
		t.Fatalf("unexpected manifest/notes result: %+v", res)
	}

	tamperManifest = true
	if _, err := Run(context.Background(), Options{
		CurrentVersion:    "v0.1.0",
		GitHubAPIBase:     srv.URL,
		AllowInsecureHTTP: true,
		CheckOnly:         true,
		ExecutablePath:    filepath.Join(t.TempDir(), "gforge"),
	}); err == nil || !strings.Contains(err.Error(), "SHA-256 mismatch") {
		t.Fatalf("expected tampered manifest failure, got %v", err)
	}

	// Notifier skips dev builds and emits notice from fresh cache for release builds.
	t.Setenv("CI", "")
	t.Setenv("GFORGE_NO_UPDATE_NOTIFIER", "")
	cacheFile := filepath.Join(t.TempDir(), "update-check.json")
	if h := StartBackgroundCheck(context.Background(), NotifierOptions{
		CurrentVersion: "dev",
		CachePath:      cacheFile,
		IsTTY:          true,
	}); h != nil {
		t.Fatal("expected nil notifier for dev build")
	}
	if err := writeNotifierCache(cacheFile, updateCheckCache{
		CheckedAt:  res.CheckedAt.UTC(),
		LatestTag:  "v0.2.0",
		ReleaseURL: "https://example.test/v0.2.0",
	}); err != nil {
		t.Fatalf("writeNotifierCache: %v", err)
	}
	h := StartBackgroundCheck(context.Background(), NotifierOptions{
		CurrentVersion: "v0.1.0",
		CachePath:      cacheFile,
		IsTTY:          true,
	})
	if h == nil || !strings.Contains(h.WaitNotice(), "v0.1.0 -> v0.2.0") {
		t.Fatalf("expected cached update notice, got %q", h.WaitNotice())
	}
}

type archiveFileEntry struct {
	name string
	body []byte
	mode int64
}

func buildTarGzEntries(t *testing.T, entries []archiveFileEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, entry := range entries {
		mode := entry.mode
		if mode == 0 {
			mode = 0o644
		}
		hdr := &tar.Header{
			Name: entry.name,
			Mode: mode,
			Size: int64(len(entry.body)),
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatalf("tar header %s: %v", entry.name, err)
		}
		if _, err := tw.Write(entry.body); err != nil {
			t.Fatalf("tar body %s: %v", entry.name, err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("tar close: %v", err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}
	return buf.Bytes()
}

func buildZipEntries(t *testing.T, entries []archiveFileEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, entry := range entries {
		w, err := zw.Create(entry.name)
		if err != nil {
			t.Fatalf("zip create %s: %v", entry.name, err)
		}
		if _, err := w.Write(entry.body); err != nil {
			t.Fatalf("zip write %s: %v", entry.name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func buildTarGz(t *testing.T, name string, body []byte) []byte {
	t.Helper()
	return buildTarGzEntries(t, []archiveFileEntry{
		{name: name, body: body, mode: 0o755},
		{name: "LICENSE", body: []byte("Apache-2.0\n")},
		{name: "README.md", body: []byte("# GForge\n")},
	})
}

func buildZip(t *testing.T, name string, body []byte) []byte {
	t.Helper()
	return buildZipEntries(t, []archiveFileEntry{
		{name: name, body: body},
		{name: "LICENSE", body: []byte("Apache-2.0\n")},
		{name: "README.md", body: []byte("# GForge\n")},
	})
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestRunCheckOnlyUpToDateAndDevSkip(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/GeWuYou/GForge/releases" {
			http.NotFound(w, r)
			return
		}
		rels := []githubRelease{
			{TagName: "v0.3.0-beta.1", Prerelease: true, HTMLURL: "https://example.test/beta"},
			{TagName: "v0.2.0", Prerelease: false, HTMLURL: "https://example.test/stable"},
		}
		_ = json.NewEncoder(w).Encode(rels)
	}))
	defer srv.Close()

	base := Options{
		Repo:              DefaultRepo,
		GitHubAPIBase:     srv.URL,
		AllowInsecureHTTP: true,
		GOOS:              "linux",
		GOARCH:            "amd64",
		ExecutablePath:    filepath.Join(t.TempDir(), "gforge"),
	}

	// Check-only on stable sees v0.2.0.
	checkOpts := base
	checkOpts.CurrentVersion = "0.1.0"
	checkOpts.CheckOnly = true
	res, err := Run(context.Background(), checkOpts)
	if err != nil {
		t.Fatalf("check-only Run failed: %v", err)
	}
	if res.Action != ActionCheckOnly || !res.UpdateAvailable || res.LatestTag != "v0.2.0" {
		t.Fatalf("unexpected check-only result: %+v", res)
	}

	// Check-only on beta sees v0.3.0-beta.1.
	betaOpts := checkOpts
	betaOpts.Channel = "beta"
	res, err = Run(context.Background(), betaOpts)
	if err != nil {
		t.Fatalf("beta check-only Run failed: %v", err)
	}
	if res.LatestTag != "v0.3.0-beta.1" {
		t.Fatalf("beta LatestTag = %q, want v0.3.0-beta.1", res.LatestTag)
	}

	// Up-to-date.
	upOpts := base
	upOpts.CurrentVersion = "0.2.0"
	res, err = Run(context.Background(), upOpts)
	if err != nil {
		t.Fatalf("up-to-date Run failed: %v", err)
	}
	if res.Action != ActionUpToDate || res.UpdateAvailable || res.Updated {
		t.Fatalf("unexpected up-to-date result: %+v", res)
	}

	// Dev build skipped without --force and does not falsely claim an update is available.
	devOpts := base
	devOpts.CurrentVersion = "dev"
	res, err = Run(context.Background(), devOpts)
	if err != nil {
		t.Fatalf("dev-skip Run failed: %v", err)
	}
	if res.Action != ActionDevBuildSkipped || res.Updated || res.UpdateAvailable || res.CanApply || res.LatestTag != "v0.2.0" {
		t.Fatalf("unexpected dev-skip result: %+v", res)
	}

	// Dev build check-only also reports UpdateAvailable=false and CanApply=false while keeping LatestTag.
	devCheckOpts := devOpts
	devCheckOpts.CheckOnly = true
	res, err = Run(context.Background(), devCheckOpts)
	if err != nil {
		t.Fatalf("dev check-only Run failed: %v", err)
	}
	if res.Action != ActionCheckOnly || res.UpdateAvailable || res.CanApply || res.LatestTag != "v0.2.0" {
		t.Fatalf("unexpected dev check-only result: %+v", res)
	}
}

func TestRunTamperedChecksumAndAtomicSwap(t *testing.T) {
	newBinContent := []byte("#!/bin/sh\necho 'gforge 0.2.0'\n")
	tarBytes := buildTarGz(t, "gforge", newBinContent)
	zipBytes := buildZip(t, "gforge.exe", newBinContent)
	validTarSHA := sha256Hex(tarBytes)
	validZipSHA := sha256Hex(zipBytes)

	tamper := false
	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/GeWuYou/GForge/releases":
			rels := []githubRelease{
				{
					TagName: "v0.2.0",
					HTMLURL: "https://example.test/v0.2.0",
					Assets: []githubAsset{
						{Name: "gforge_v0.2.0_linux_amd64.tar.gz", BrowserDownloadURL: srvURL + "/dl/linux.tar.gz"},
						{Name: "gforge_v0.2.0_windows_amd64.zip", BrowserDownloadURL: srvURL + "/dl/win.zip"},
						{Name: checksumsAssetName, BrowserDownloadURL: srvURL + "/dl/SHA256SUMS.txt"},
					},
				},
			}
			_ = json.NewEncoder(w).Encode(rels)
		case "/dl/linux.tar.gz":
			_, _ = w.Write(tarBytes)
		case "/dl/win.zip":
			_, _ = w.Write(zipBytes)
		case "/dl/SHA256SUMS.txt":
			sha := validTarSHA
			if tamper {
				sha = strings.Repeat("0", 64)
			}
			_, _ = fmt.Fprintf(w, "%s  gforge_v0.2.0_linux_amd64.tar.gz\n%s  gforge_v0.2.0_windows_amd64.zip\n", sha, validZipSHA)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	exePath := filepath.Join(t.TempDir(), "gforge")
	original := []byte("original-binary-v0.1.0")
	if err := os.WriteFile(exePath, original, 0o755); err != nil {
		t.Fatalf("write original exe: %v", err)
	}

	// 1. Tampered SHA-256 must fail closed and leave original binary untouched.
	tamper = true
	_, err := Run(context.Background(), Options{
		CurrentVersion:    "0.1.0",
		GitHubAPIBase:     srv.URL,
		AllowInsecureHTTP: true,
		GOOS:              "linux",
		GOARCH:            "amd64",
		ExecutablePath:    exePath,
		VerifyBinary:      func(context.Context, string) error { return nil },
	})
	if err == nil || !strings.Contains(err.Error(), "SHA-256 mismatch") {
		t.Fatalf("expected SHA-256 mismatch error, got %v", err)
	}
	gotBytes, _ := os.ReadFile(exePath)
	if !bytes.Equal(gotBytes, original) {
		t.Fatalf("original binary was modified on checksum failure")
	}

	// 2. Smoke check failure must fail closed and leave original binary untouched.
	tamper = false
	_, err = Run(context.Background(), Options{
		CurrentVersion:    "0.1.0",
		GitHubAPIBase:     srv.URL,
		AllowInsecureHTTP: true,
		GOOS:              "linux",
		GOARCH:            "amd64",
		ExecutablePath:    exePath,
		VerifyBinary:      func(context.Context, string) error { return errors.New("boom") },
	})
	if err == nil || !strings.Contains(err.Error(), "smoke check") {
		t.Fatalf("expected smoke check error, got %v", err)
	}
	gotBytes, _ = os.ReadFile(exePath)
	if !bytes.Equal(gotBytes, original) {
		t.Fatalf("original binary was modified on smoke check failure")
	}

	// 3. Valid tar.gz atomic swap succeeds.
	verifiedCalled := false
	res, err := Run(context.Background(), Options{
		CurrentVersion:    "0.1.0",
		GitHubAPIBase:     srv.URL,
		AllowInsecureHTTP: true,
		GOOS:              "linux",
		GOARCH:            "amd64",
		ExecutablePath:    exePath,
		VerifyBinary: func(_ context.Context, stagedPath string) error {
			verifiedCalled = true
			b, readErr := os.ReadFile(stagedPath)
			if readErr != nil || !bytes.Equal(b, newBinContent) {
				return errors.New("staged content mismatch")
			}
			return nil
		},
	})
	if err != nil {
		t.Fatalf("expected successful swap, got %v", err)
	}
	if !verifiedCalled || !res.Updated || res.Action != ActionUpdated || res.AssetSHA256 != validTarSHA {
		t.Fatalf("unexpected updated result: %+v (verified=%v)", res, verifiedCalled)
	}
	gotBytes, _ = os.ReadFile(exePath)
	if !bytes.Equal(gotBytes, newBinContent) {
		t.Fatalf("swapped binary content mismatch: got %q", string(gotBytes))
	}

	// 4. Valid zip extraction & swap also succeeds.
	winExe := filepath.Join(t.TempDir(), "gforge.exe")
	if err := os.WriteFile(winExe, original, 0o755); err != nil {
		t.Fatalf("write win exe: %v", err)
	}
	res, err = Run(context.Background(), Options{
		CurrentVersion:    "0.1.0",
		GitHubAPIBase:     srv.URL,
		AllowInsecureHTTP: true,
		GOOS:              "windows",
		GOARCH:            "amd64",
		ExecutablePath:    winExe,
		VerifyBinary:      func(context.Context, string) error { return nil },
	})
	if err != nil || !res.Updated || res.AssetSHA256 != validZipSHA {
		t.Fatalf("zip update failed: res=%+v err=%v", res, err)
	}
	gotBytes, _ = os.ReadFile(winExe)
	if !bytes.Equal(gotBytes, newBinContent) {
		t.Fatalf("swapped zip binary mismatch: got %q", string(gotBytes))
	}
}

func TestArchiveRejectsUnexpectedEntries(t *testing.T) {
	dir := t.TempDir()
	badTar := filepath.Join(dir, "bad.tar.gz")
	if err := os.WriteFile(badTar, buildTarGzEntries(t, []archiveFileEntry{
		{name: "gforge", body: []byte("bin"), mode: 0o755},
		{name: "evil.sh", body: []byte("echo pwn"), mode: 0o755},
	}), 0o600); err != nil {
		t.Fatalf("write bad tar: %v", err)
	}
	if _, err := extractVerifiedBinary(badTar, "bad.tar.gz", "gforge", dir, 0o755); err == nil {
		t.Fatal("expected unexpected tar entry evil.sh to be rejected")
	}

	traversalZip := filepath.Join(dir, "bad.zip")
	if err := os.WriteFile(traversalZip, buildZipEntries(t, []archiveFileEntry{
		{name: "../gforge.exe", body: []byte("bin")},
	}), 0o600); err != nil {
		t.Fatalf("write bad zip: %v", err)
	}
	if _, err := extractVerifiedBinary(traversalZip, "bad.zip", "gforge.exe", dir, 0o755); err == nil {
		t.Fatal("expected path traversal zip entry to be rejected")
	}
}
