// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package selfupdate

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"unicode/utf8"
)

func TestTrimReleaseNotesUTF8RuneSafe(t *testing.T) {
	// Multi-byte UTF-8 notes exceeding maxReleaseNotesBytes must truncate cleanly on a rune boundary.
	input := strings.Repeat("更新说明", maxReleaseNotesBytes)
	trimmed := trimReleaseNotes(input)
	if !utf8.ValidString(trimmed) {
		t.Fatalf("trimReleaseNotes produced invalid UTF-8 string")
	}
	if len(trimmed) > maxReleaseNotesBytes || len(trimmed) == 0 {
		t.Fatalf("trimmed byte len = %d, want in (0, %d]", len(trimmed), maxReleaseNotesBytes)
	}
	if len(trimmed) >= len(input) {
		t.Fatalf("expected input to be truncated")
	}
}

func TestStableChannelPrefersReleasesLatestEndpoint(t *testing.T) {
	var hitLatest atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/releases/latest") {
			hitLatest.Store(true)
			_ = json.NewEncoder(w).Encode(githubRelease{
				TagName: "v1.2.3",
				HTMLURL: "https://github.com/example/repo/releases/tag/v1.2.3",
				Body:    "Stable release notes",
				Assets: []githubAsset{
					{Name: "gforge_1.2.3_linux_amd64.tar.gz", BrowserDownloadURL: "http://example/bin.tar.gz"},
				},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	res, err := Run(context.Background(), Options{
		CurrentVersion:    "v1.0.0",
		Repo:              "example/repo",
		Channel:           "stable",
		CheckOnly:         true,
		GitHubAPIBase:     srv.URL,
		AllowInsecureHTTP: true,
		GOOS:              "linux",
		GOARCH:            "amd64",
		HTTPClient:        srv.Client(),
	})
	if err != nil {
		t.Fatalf("Run check-only: %v", err)
	}
	if !hitLatest.Load() {
		t.Fatalf("expected stable channel to query /releases/latest first")
	}
	if res.LatestTag != "v1.2.3" || !res.UpdateAvailable {
		t.Fatalf("unexpected update result: %+v", res)
	}
}
