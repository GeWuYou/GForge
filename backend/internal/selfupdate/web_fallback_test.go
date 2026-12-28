// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package selfupdate

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWebFallbackStableRedirectManifestAndInstall(t *testing.T) {
	newBin := []byte("#!/bin/sh\necho 'gforge 0.5.1'\n")
	tarBytes := buildTarGz(t, "gforge", newBin)
	tarSHA := sha256Hex(tarBytes)
	manifestBytes := []byte(`{"schema_version":1,"version":"0.5.1","release_tag":"v0.5.1","channel":"stable","published_at":"2026-12-28T10:00:00Z"}`)
	manifestSHA := sha256Hex(manifestBytes)

	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "API rate limit exceeded", http.StatusForbidden)
	}))
	defer apiSrv.Close()

	var sawAuthOnWeb bool
	webSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			sawAuthOnWeb = true
		}
		switch r.URL.Path {
		case "/GeWuYou/GForge/releases/latest":
			http.Redirect(w, r, "/GeWuYou/GForge/releases/tag/v0.5.1", http.StatusFound)
		case "/GeWuYou/GForge/releases/download/v0.5.1/release-manifest.json":
			_, _ = w.Write(manifestBytes)
		case "/GeWuYou/GForge/releases/download/v0.5.1/release-manifest.json.sha256":
			_, _ = fmt.Fprintf(w, "%s  release-manifest.json\n", manifestSHA)
		case "/GeWuYou/GForge/releases/download/v0.5.1/SHA256SUMS.txt":
			_, _ = fmt.Fprintf(w, "%s  gforge_v0.5.1_linux_amd64.tar.gz\n", tarSHA)
		case "/GeWuYou/GForge/releases/download/v0.5.1/gforge_v0.5.1_linux_amd64.tar.gz":
			_, _ = w.Write(tarBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer webSrv.Close()

	exePath := filepath.Join(t.TempDir(), "gforge")
	if err := os.WriteFile(exePath, []byte("old-binary"), 0o755); err != nil {
		t.Fatalf("write original exe: %v", err)
	}

	res, err := Run(context.Background(), Options{
		CurrentVersion:    "v0.5.0",
		GitHubAPIBase:     apiSrv.URL,
		GitHubWebBase:     webSrv.URL,
		GitHubToken:       "ghp_secret_must_not_leak_to_web",
		AllowInsecureHTTP: true,
		GOOS:              "linux",
		GOARCH:            "amd64",
		ExecutablePath:    exePath,
		VerifyBinary:      func(context.Context, string) error { return nil },
	})
	if err != nil {
		t.Fatalf("expected web fallback install to succeed, got %v", err)
	}
	if sawAuthOnWeb {
		t.Fatal("Authorization header leaked to GitHubWebBase")
	}
	if !res.Updated || !res.ManifestVerified || res.LatestTag != "v0.5.1" || res.AssetSHA256 != tarSHA {
		t.Fatalf("unexpected web fallback result: %+v", res)
	}
	if res.PublishedAt == nil || res.PublishedAt.Format("2006-01-02") != "2026-12-28" {
		t.Fatalf("expected PublishedAt populated from manifest, got %v", res.PublishedAt)
	}
	got, _ := os.ReadFile(exePath)
	if !bytes.Equal(got, newBin) {
		t.Fatalf("binary mismatch after web fallback install")
	}
}

func TestWebFallbackBetaAtomFeedSelectsHighestBeta(t *testing.T) {
	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "API rate limit exceeded", http.StatusForbidden)
	}))
	defer apiSrv.Close()

	manifestBytes := []byte(`{"schema_version":1,"version":"0.6.0-beta.2","release_tag":"v0.6.0-beta.2","channel":"beta"}`)
	manifestSHA := sha256Hex(manifestBytes)
	atomXML := `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <entry>
    <id>tag:github.com,2008:Repository/1/v0.5.0</id>
    <updated>2026-12-20T00:00:00Z</updated>
    <link rel="alternate" type="text/html" href="https://github.com/GeWuYou/GForge/releases/tag/v0.5.0"/>
    <title>v0.5.0</title>
  </entry>
  <entry>
    <id>tag:github.com,2008:Repository/1/v0.6.0-beta.1</id>
    <updated>2026-12-25T00:00:00Z</updated>
    <link rel="alternate" type="text/html" href="https://github.com/GeWuYou/GForge/releases/tag/v0.6.0-beta.1"/>
    <title>v0.6.0-beta.1</title>
  </entry>
  <entry>
    <id>tag:github.com,2008:Repository/1/v0.6.0-beta.2</id>
    <updated>2026-12-28T09:00:00Z</updated>
    <link rel="alternate" type="text/html" href="https://github.com/GeWuYou/GForge/releases/tag/v0.6.0-beta.2"/>
    <title>v0.6.0-beta.2</title>
  </entry>
</feed>`

	webSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/GeWuYou/GForge/releases.atom":
			_, _ = w.Write([]byte(atomXML))
		case "/GeWuYou/GForge/releases/download/v0.6.0-beta.2/release-manifest.json":
			_, _ = w.Write(manifestBytes)
		case "/GeWuYou/GForge/releases/download/v0.6.0-beta.2/release-manifest.json.sha256":
			_, _ = fmt.Fprintf(w, "%s  release-manifest.json\n", manifestSHA)
		default:
			http.NotFound(w, r)
		}
	}))
	defer webSrv.Close()

	res, err := Run(context.Background(), Options{
		CurrentVersion:    "v0.5.0",
		Channel:           "beta",
		GitHubAPIBase:     apiSrv.URL,
		GitHubWebBase:     webSrv.URL,
		AllowInsecureHTTP: true,
		CheckOnly:         true,
		ExecutablePath:    filepath.Join(t.TempDir(), "gforge"),
	})
	if err != nil {
		t.Fatalf("beta atom fallback failed: %v", err)
	}
	if res.LatestTag != "v0.6.0-beta.2" || !res.UpdateAvailable || !res.ManifestVerified {
		t.Fatalf("unexpected beta atom fallback result: %+v", res)
	}
}

func TestManifestTransientErrorVsIntegrityTamper(t *testing.T) {
	manifestBytes := []byte(`{"schema_version":1,"version":"0.5.1","release_tag":"v0.5.1","channel":"stable"}`)
	mode := "transient"

	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/GeWuYou/GForge/releases":
			rels := []githubRelease{
				{
					TagName: "v0.5.1",
					HTMLURL: "https://example.test/v0.5.1",
					Assets: []githubAsset{
						{Name: manifestAssetName, BrowserDownloadURL: srvURL + "/dl/manifest.json"},
						{Name: manifestShaAssetName, BrowserDownloadURL: srvURL + "/dl/manifest.sha"},
					},
				},
			}
			_ = json.NewEncoder(w).Encode(rels)
		case "/dl/manifest.json":
			if mode == "transient" {
				http.Error(w, "upstream gateway error", http.StatusBadGateway)
				return
			}
			_, _ = w.Write(manifestBytes)
		case "/dl/manifest.sha":
			_, _ = fmt.Fprintf(w, "%s  release-manifest.json\n", strings.Repeat("a", 64))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	exePath := filepath.Join(t.TempDir(), "gforge")
	if err := os.WriteFile(exePath, []byte("orig"), 0o755); err != nil {
		t.Fatalf("write exe: %v", err)
	}

	// 1. CheckOnly + transient manifest download error preserves discovered version with warning.
	res, err := Run(context.Background(), Options{
		CurrentVersion:    "v0.5.0",
		GitHubAPIBase:     srv.URL,
		AllowInsecureHTTP: true,
		CheckOnly:         true,
		ExecutablePath:    exePath,
	})
	if err != nil {
		t.Fatalf("expected CheckOnly transient manifest failure to preserve release, got err=%v", err)
	}
	if res.LatestTag != "v0.5.1" || !res.UpdateAvailable || res.ManifestVerified {
		t.Fatalf("unexpected transient manifest CheckOnly result: %+v", res)
	}
	if !strings.Contains(res.CheckError, "manifest check failed") {
		t.Fatalf("expected CheckError warning, got %q", res.CheckError)
	}

	// 2. ApplyUpdate + transient manifest download error MUST still fail closed.
	if _, err := Run(context.Background(), Options{
		CurrentVersion:    "v0.5.0",
		GitHubAPIBase:     srv.URL,
		AllowInsecureHTTP: true,
		CheckOnly:         false,
		ExecutablePath:    exePath,
	}); err == nil {
		t.Fatal("expected ApplyUpdate to fail closed on manifest fetch failure")
	}

	// 3. Tampered manifest SHA-256 MUST fail closed in both CheckOnly and ApplyUpdate.
	mode = "tamper"
	for _, checkOnly := range []bool{true, false} {
		if _, err := Run(context.Background(), Options{
			CurrentVersion:    "v0.5.0",
			GitHubAPIBase:     srv.URL,
			AllowInsecureHTTP: true,
			CheckOnly:         checkOnly,
			ExecutablePath:    exePath,
		}); err == nil || !strings.Contains(err.Error(), "SHA-256 mismatch") {
			t.Fatalf("expected tampered manifest failure (checkOnly=%v), got %v", checkOnly, err)
		}
	}
}
