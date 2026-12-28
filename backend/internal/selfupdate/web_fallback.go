// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package selfupdate

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const defaultGitHubWebBase = "https://github.com"

type atomFeed struct {
	Entries []atomEntry `xml:"entry"`
}

type atomEntry struct {
	ID      string     `xml:"id"`
	Title   string     `xml:"title"`
	Updated string     `xml:"updated"`
	Links   []atomLink `xml:"link"`
}

type atomLink struct {
	Rel  string `xml:"rel,attr"`
	Href string `xml:"href,attr"`
}

func fetchTargetReleaseWebFallback(
	ctx context.Context,
	client *http.Client,
	opts Options,
	apiErr error,
) (githubRelease, error) {
	if strings.TrimSpace(opts.GitHubWebBase) == "" {
		return githubRelease{}, apiErr
	}
	if target := strings.TrimSpace(opts.TargetVersion); target != "" {
		sv, ok := ParseSemVer(target)
		if !ok {
			return githubRelease{}, fmt.Errorf("invalid target version %q (expected SemVer such as v0.2.0)", target)
		}
		tag := "v" + sv.String()
		return synthesizeWebRelease(opts, tag, sv.Prerelease != ""), nil
	}
	if opts.Channel == "beta" {
		return fetchBetaReleaseFromAtom(ctx, client, opts, apiErr)
	}
	return fetchStableReleaseFromWebRedirect(ctx, client, opts, apiErr)
}

func fetchStableReleaseFromWebRedirect(
	ctx context.Context,
	client *http.Client,
	opts Options,
	apiErr error,
) (githubRelease, error) {
	latestURL := fmt.Sprintf("%s/%s/releases/latest", opts.GitHubWebBase, opts.Repo)
	if err := validateDownloadURL(latestURL, opts.AllowInsecureHTTP); err != nil {
		return githubRelease{}, fmt.Errorf("%w (web fallback invalid URL: %w)", apiErr, err)
	}

	noRedirect := *client
	noRedirect.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, latestURL, nil)
	if err != nil {
		return githubRelease{}, fmt.Errorf("%w (web fallback request: %w)", apiErr, err)
	}
	req.Header.Set("User-Agent", "gforge/"+opts.CurrentVersion)
	if tok := strings.TrimSpace(opts.GitHubToken); tok != "" && isSameOriginHost(latestURL, opts.GitHubAPIBase) {
		req.Header.Set("Authorization", "Bearer "+tok)
	}

	resp, err := noRedirect.Do(req) //nolint:gosec // G704: URL scheme checked by validateDownloadURL
	if err != nil {
		return githubRelease{}, fmt.Errorf("%w (web fallback failed: %w)", apiErr, err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()

	var resolvedURL *url.URL
	switch resp.StatusCode {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		loc, locErr := resp.Location()
		if locErr != nil {
			return githubRelease{}, fmt.Errorf("%w (web fallback redirect missing Location: %w)", apiErr, locErr)
		}
		if err := validateDownloadURL(loc.String(), opts.AllowInsecureHTTP); err != nil {
			return githubRelease{}, fmt.Errorf("%w (web fallback redirect rejected: %w)", apiErr, err)
		}
		resolvedURL = loc
	case http.StatusOK:
		resolvedURL = resp.Request.URL
	default:
		return githubRelease{}, fmt.Errorf("%w (web fallback HTTP %d from %s)", apiErr, resp.StatusCode, latestURL)
	}

	tag, ok := extractReleaseTagFromURL(resolvedURL)
	if !ok {
		return githubRelease{}, fmt.Errorf("%w (web fallback could not extract release tag from %s)", apiErr, resolvedURL.String())
	}
	sv, ok := ParseSemVer(tag)
	if !ok || sv.Prerelease != "" {
		return githubRelease{}, fmt.Errorf("%w (web fallback tag %q is not a stable SemVer)", apiErr, tag)
	}
	return synthesizeWebRelease(opts, tag, false), nil
}

func fetchBetaReleaseFromAtom(
	ctx context.Context,
	client *http.Client,
	opts Options,
	apiErr error,
) (githubRelease, error) {
	atomURL := fmt.Sprintf("%s/%s/releases.atom", opts.GitHubWebBase, opts.Repo)
	raw, err := downloadBytesLimited(ctx, client, opts, atomURL, maxReleasesResponseBytes)
	if err != nil {
		return githubRelease{}, fmt.Errorf("%w (atom fallback failed: %w)", apiErr, err)
	}

	var feed atomFeed
	if err := xml.Unmarshal(raw, &feed); err != nil {
		return githubRelease{}, fmt.Errorf("%w (decode releases.atom failed: %w)", apiErr, err)
	}

	candidates := make([]githubRelease, 0, len(feed.Entries))
	for _, entry := range feed.Entries {
		tag, ok := extractReleaseTagFromAtomEntry(entry)
		if !ok {
			continue
		}
		sv, ok := ParseSemVer(tag)
		if !ok {
			continue
		}
		cand := githubRelease{
			TagName:    tag,
			Prerelease: sv.Prerelease != "",
		}
		if updated := strings.TrimSpace(entry.Updated); updated != "" {
			if parsed, parseErr := time.Parse(time.RFC3339, updated); parseErr == nil {
				cand.PublishedAt = parsed.UTC()
			}
		}
		candidates = append(candidates, cand)
	}

	best, ok := selectBestRelease(candidates, "beta")
	if !ok {
		return githubRelease{}, fmt.Errorf("%w (atom fallback found no valid SemVer release in %s)", apiErr, opts.Repo)
	}
	rel := synthesizeWebRelease(opts, best.TagName, best.Prerelease)
	rel.PublishedAt = best.PublishedAt
	return rel, nil
}

func extractReleaseTagFromAtomEntry(entry atomEntry) (string, bool) {
	for _, link := range entry.Links {
		if u, err := url.Parse(strings.TrimSpace(link.Href)); err == nil {
			if tag, ok := extractReleaseTagFromURL(u); ok {
				return tag, true
			}
		}
	}
	if id := strings.TrimSpace(entry.ID); id != "" {
		if idx := strings.LastIndexByte(id, '/'); idx >= 0 && idx+1 < len(id) {
			candidate := strings.TrimSpace(id[idx+1:])
			if _, ok := ParseSemVer(candidate); ok {
				return candidate, true
			}
		}
	}
	if title := strings.TrimSpace(entry.Title); title != "" {
		if _, ok := ParseSemVer(title); ok {
			return title, true
		}
	}
	return "", false
}

func extractReleaseTagFromURL(u *url.URL) (string, bool) {
	if u == nil {
		return "", false
	}
	const marker = "/releases/tag/"
	idx := strings.Index(u.Path, marker)
	if idx < 0 {
		return "", false
	}
	rest := strings.TrimPrefix(u.Path[idx+len(marker):], "/")
	if slash := strings.IndexByte(rest, '/'); slash >= 0 {
		rest = rest[:slash]
	}
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return "", false
	}
	return rest, true
}

func synthesizeWebRelease(opts Options, tag string, prerelease bool) githubRelease {
	escapedTag := url.PathEscape(tag)
	dlBase := fmt.Sprintf("%s/%s/releases/download/%s", opts.GitHubWebBase, opts.Repo, escapedTag)
	assetName, _ := expectedArtifact(tag, opts.GOOS, opts.GOARCH)
	return githubRelease{
		TagName:    tag,
		HTMLURL:    fmt.Sprintf("%s/%s/releases/tag/%s", opts.GitHubWebBase, opts.Repo, escapedTag),
		Prerelease: prerelease,
		Assets: []githubAsset{
			{Name: manifestAssetName, BrowserDownloadURL: dlBase + "/" + manifestAssetName},
			{Name: manifestShaAssetName, BrowserDownloadURL: dlBase + "/" + manifestShaAssetName},
			{Name: checksumsAssetName, BrowserDownloadURL: dlBase + "/" + checksumsAssetName},
			{Name: assetName, BrowserDownloadURL: dlBase + "/" + assetName},
		},
	}
}
