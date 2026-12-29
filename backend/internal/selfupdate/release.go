// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package selfupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"
)

type githubRelease struct {
	TagName     string        `json:"tag_name"`
	HTMLURL     string        `json:"html_url"`
	Body        string        `json:"body"`
	Prerelease  bool          `json:"prerelease"`
	Draft       bool          `json:"draft"`
	PublishedAt time.Time     `json:"published_at"`
	Assets      []githubAsset `json:"assets"`
}

type githubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

func buildHTTPClient(opts Options) *http.Client {
	base := opts.HTTPClient
	if base == nil {
		base = &http.Client{Timeout: 60 * time.Second}
	}
	cloned := *base
	origCheck := base.CheckRedirect
	cloned.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		if len(via) > 0 {
			prev := via[len(via)-1]
			if !opts.AllowInsecureHTTP && strings.EqualFold(prev.URL.Scheme, "https") && !strings.EqualFold(req.URL.Scheme, "https") {
				return fmt.Errorf("refusing insecure redirect from %s to %s", prev.URL.Scheme, req.URL.Scheme)
			}
			if !strings.EqualFold(prev.URL.Host, req.URL.Host) {
				req.Header.Del("Authorization")
			}
		}
		if origCheck != nil {
			return origCheck(req, via)
		}
		return nil
	}
	return &cloned
}

func validateDownloadURL(raw string, allowInsecure bool) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return fmt.Errorf("malformed URL %q: %w", raw, err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme == "https" {
		return nil
	}
	if allowInsecure && scheme == "http" {
		return nil
	}
	return fmt.Errorf("refusing non-HTTPS URL %q", raw)
}

func fetchTargetRelease(ctx context.Context, client *http.Client, opts Options) (githubRelease, error) {
	if target := strings.TrimSpace(opts.TargetVersion); target != "" {
		sv, ok := ParseSemVer(target)
		if !ok {
			return githubRelease{}, fmt.Errorf("invalid target version %q (expected SemVer such as v0.2.0)", target)
		}
		tag := "v" + sv.String()
		endpoint := fmt.Sprintf("%s/repos/%s/releases/tags/%s", opts.GitHubAPIBase, opts.Repo, url.PathEscape(tag))
		raw, err := downloadBytesLimited(ctx, client, opts, endpoint, maxReleasesResponseBytes)
		if err != nil {
			return fetchTargetReleaseWebFallback(ctx, client, opts, fmt.Errorf("fetch release %s from %s: %w", tag, opts.Repo, err))
		}
		var rel githubRelease
		if err := json.Unmarshal(raw, &rel); err != nil {
			return fetchTargetReleaseWebFallback(ctx, client, opts, fmt.Errorf("decode GitHub release %s: %w", tag, err))
		}
		if rel.Draft {
			return githubRelease{}, fmt.Errorf("release %s is a draft and cannot be installed", tag)
		}
		return rel, nil
	}

	if opts.Channel == "stable" {
		if rel, ok := fetchLatestStableRelease(ctx, client, opts); ok {
			return rel, nil
		}
	}

	endpoint := fmt.Sprintf("%s/repos/%s/releases?per_page=20", opts.GitHubAPIBase, opts.Repo)
	raw, err := downloadBytesLimited(ctx, client, opts, endpoint, maxReleasesResponseBytes)
	if err != nil {
		return fetchTargetReleaseWebFallback(ctx, client, opts, fmt.Errorf("fetch releases from %s: %w", opts.Repo, err))
	}
	var releases []githubRelease
	if err := json.Unmarshal(raw, &releases); err != nil {
		return fetchTargetReleaseWebFallback(ctx, client, opts, fmt.Errorf("decode GitHub releases: %w", err))
	}
	best, ok := selectBestRelease(releases, opts.Channel)
	if !ok {
		return githubRelease{}, fmt.Errorf("no %s release found in %s", opts.Channel, opts.Repo)
	}
	return best, nil
}

func fetchLatestStableRelease(ctx context.Context, client *http.Client, opts Options) (githubRelease, bool) {
	latestEndpoint := fmt.Sprintf("%s/repos/%s/releases/latest", opts.GitHubAPIBase, opts.Repo)
	raw, err := downloadBytesLimited(ctx, client, opts, latestEndpoint, maxReleasesResponseBytes)
	if err != nil {
		return githubRelease{}, false
	}
	var rel githubRelease
	if err := json.Unmarshal(raw, &rel); err != nil {
		return githubRelease{}, false
	}
	if rel.Draft || rel.Prerelease || strings.TrimSpace(rel.TagName) == "" {
		return githubRelease{}, false
	}
	sv, ok := ParseSemVer(rel.TagName)
	if !ok || sv.Prerelease != "" {
		return githubRelease{}, false
	}
	return rel, true
}

func selectBestRelease(releases []githubRelease, channel string) (githubRelease, bool) {
	var best githubRelease
	var bestVer SemVer
	found := false
	for _, r := range releases {
		if r.Draft {
			continue
		}
		if channel == "stable" && r.Prerelease {
			continue
		}
		sv, ok := ParseSemVer(r.TagName)
		if !ok {
			continue
		}
		if channel == "stable" && sv.Prerelease != "" {
			continue
		}
		if !found || Compare(sv, bestVer) > 0 {
			best = r
			bestVer = sv
			found = true
		}
	}
	return best, found
}

func expectedArtifact(tag, goos, goarch string) (assetName, binaryName string) {
	if goos == "windows" {
		return fmt.Sprintf("gforge_%s_%s_%s.zip", tag, goos, goarch), "gforge.exe"
	}
	return fmt.Sprintf("gforge_%s_%s_%s.tar.gz", tag, goos, goarch), "gforge"
}

func resolveRequiredAssets(rel githubRelease, targetTag, goos, goarch, assetName string) (string, string, error) {
	var assetURL, checksumsURL string
	var available []string
	for _, a := range rel.Assets {
		switch a.Name {
		case assetName:
			assetURL = a.BrowserDownloadURL
		case checksumsAssetName:
			checksumsURL = a.BrowserDownloadURL
		}
		if strings.HasPrefix(a.Name, "gforge_") && (strings.HasSuffix(a.Name, ".tar.gz") || strings.HasSuffix(a.Name, ".zip")) {
			available = append(available, a.Name)
		}
	}
	sort.Strings(available)
	if assetURL == "" {
		if len(available) > 0 {
			return "", "", fmt.Errorf("release %s lacks asset %s for %s/%s (available: %s)", targetTag, assetName, goos, goarch, strings.Join(available, ", "))
		}
		return "", "", fmt.Errorf("release %s lacks asset %s for %s/%s", targetTag, assetName, goos, goarch)
	}
	if checksumsURL == "" {
		return "", "", fmt.Errorf("release %s is missing mandatory %s; refusing unverified update", targetTag, checksumsAssetName)
	}
	return assetURL, checksumsURL, nil
}

func fetchExpectedAssetSHA(ctx context.Context, client *http.Client, opts Options, checksumsURL, assetName string) (string, error) {
	raw, err := downloadBytesLimited(ctx, client, opts, checksumsURL, maxChecksumsBytes)
	if err != nil {
		return "", fmt.Errorf("download %s: %w", checksumsAssetName, err)
	}
	expectedSHA, ok := lookupChecksum(string(raw), assetName)
	if !ok {
		return "", fmt.Errorf("%s does not contain a SHA-256 entry for %s", checksumsAssetName, assetName)
	}
	return expectedSHA, nil
}

func downloadBytesLimited(ctx context.Context, client *http.Client, opts Options, rawURL string, maxBytes int64) ([]byte, error) {
	if err := validateDownloadURL(rawURL, opts.AllowInsecureHTTP); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "gforge/"+opts.CurrentVersion)
	if strings.HasPrefix(rawURL, opts.GitHubAPIBase) {
		req.Header.Set("Accept", "application/vnd.github+json")
	}
	if tok := strings.TrimSpace(opts.GitHubToken); tok != "" && isSameOriginHost(rawURL, opts.GitHubAPIBase) {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := client.Do(req) //nolint:gosec // G704: URL scheme and origin checked by validateDownloadURL
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d from %s", resp.StatusCode, rawURL)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("response from %s exceeds %d byte safety limit", rawURL, maxBytes)
	}
	return data, nil
}

func downloadAndHashArchive(ctx context.Context, client *http.Client, opts Options, rawURL string) (tempPath, shaHex string, err error) {
	if err := validateDownloadURL(rawURL, opts.AllowInsecureHTTP); err != nil {
		return "", "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("User-Agent", "gforge/"+opts.CurrentVersion)
	if tok := strings.TrimSpace(opts.GitHubToken); tok != "" && isSameOriginHost(rawURL, opts.GitHubAPIBase) {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := client.Do(req) //nolint:gosec // G704: URL scheme validated by validateDownloadURL
	if err != nil {
		return "", "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("HTTP %d from %s", resp.StatusCode, rawURL)
	}

	tmp, err := os.CreateTemp("", "gforge-archive-*")
	if err != nil {
		return "", "", err
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}

	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(resp.Body, maxArchiveBytes+1))
	if err != nil {
		cleanup()
		return "", "", err
	}
	if n > maxArchiveBytes {
		cleanup()
		return "", "", fmt.Errorf("archive exceeds %d byte safety limit", maxArchiveBytes)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", "", err
	}
	return tmpPath, hex.EncodeToString(h.Sum(nil)), nil
}

func lookupChecksum(raw, assetName string) (string, bool) {
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 2 {
			continue
		}
		sum := strings.ToLower(fields[0])
		if !isHexSHA256(sum) {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		name = strings.TrimPrefix(name, "./")
		if name == assetName {
			return sum, true
		}
	}
	return "", false
}

func isHexSHA256(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func isSameOriginHost(rawURL, apiBase string) bool {
	u1, err1 := url.Parse(rawURL)
	u2, err2 := url.Parse(apiBase)
	if err1 != nil || err2 != nil {
		return false
	}
	return strings.EqualFold(u1.Host, u2.Host)
}
