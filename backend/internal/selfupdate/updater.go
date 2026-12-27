// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package selfupdate

import (
	"context"
	"crypto/subtle"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// DefaultRepo and safety limits governing GitHub Release discovery and artifact verification.
const (
	DefaultRepo              = "GeWuYou/GForge"
	defaultGitHubAPIBase     = "https://api.github.com"
	maxReleasesResponseBytes = 4 << 20
	maxChecksumsBytes        = 64 << 10
	maxArchiveBytes          = 128 << 20
	maxBinaryBytes           = 128 << 20
	checksumsAssetName       = "SHA256SUMS.txt"
	smokeTestTimeout         = 5 * time.Second
)

// Action describes the outcome of a self-update check or execution.
const (
	ActionUpToDate        = "up_to_date"
	ActionCheckOnly       = "check_only"
	ActionDevBuildSkipped = "dev_build_skipped"
	ActionUpdated         = "updated"
)

// Options configures a GForge self-update check or installation run.
type Options struct {
	CurrentVersion    string
	Repo              string
	Channel           string // "stable" (default) | "beta"
	TargetVersion     string // optional explicit tag/version
	Force             bool
	CheckOnly         bool
	GitHubToken       string
	GitHubAPIBase     string
	AllowInsecureHTTP bool
	GOOS              string
	GOARCH            string
	ExecutablePath    string
	HTTPClient        *http.Client
	VerifyBinary      func(ctx context.Context, stagedPath string) error
}

// Result captures the structured outcome of Run.
type Result struct {
	CurrentVersion  string `json:"currentVersion"`
	LatestVersion   string `json:"latestVersion"`
	LatestTag       string `json:"latestTag"`
	ReleaseURL      string `json:"releaseUrl,omitempty"`
	AssetName       string `json:"assetName,omitempty"`
	AssetSHA256     string `json:"assetSha256,omitempty"`
	ExecutablePath  string `json:"executablePath,omitempty"`
	UpdateAvailable bool   `json:"updateAvailable"`
	Updated         bool   `json:"updated"`
	Action          string `json:"action"`
	Message         string `json:"message"`
}

// Run checks GitHub Releases for a newer GForge binary and, unless CheckOnly or skipped,
// verifies SHA-256 checksums, runs a smoke test, and atomically swaps the executable.
func Run(ctx context.Context, opts Options) (Result, error) {
	opts = normalizeOptions(opts)
	client := buildHTTPClient(opts)

	resolvedExe, exeErr := resolveExecutablePath(opts.ExecutablePath)
	if exeErr != nil && !opts.CheckOnly {
		return Result{}, fmt.Errorf("resolve current executable path: %w", exeErr)
	}

	rel, err := fetchTargetRelease(ctx, client, opts)
	if err != nil {
		return Result{}, err
	}

	targetTag := strings.TrimSpace(rel.TagName)
	targetSV, okTarget := ParseSemVer(targetTag)
	if !okTarget {
		return Result{}, fmt.Errorf("upstream release tag %q is not a valid SemVer", targetTag)
	}

	assetName, expectedBinary := expectedArtifact(targetTag, opts.GOOS, opts.GOARCH)
	curSV, okCur := ParseSemVer(opts.CurrentVersion)

	res := Result{
		CurrentVersion:  opts.CurrentVersion,
		LatestVersion:   NormalizeVersion(targetTag),
		LatestTag:       targetTag,
		ReleaseURL:      rel.HTMLURL,
		AssetName:       assetName,
		ExecutablePath:  resolvedExe,
		UpdateAvailable: !okCur || Compare(targetSV, curSV) > 0,
	}

	if handled := applyCheckOrSkipOutcome(&res, opts, okCur, targetTag); handled {
		return res, nil
	}

	if err := installVerifiedRelease(ctx, client, opts, rel, resolvedExe, assetName, expectedBinary, &res); err != nil {
		return res, err
	}

	res.Updated = true
	res.Action = ActionUpdated
	res.Message = fmt.Sprintf("Updated gforge %s -> %s (%s)", opts.CurrentVersion, targetTag, resolvedExe)
	return res, nil
}

func applyCheckOrSkipOutcome(res *Result, opts Options, okCur bool, targetTag string) bool {
	if opts.CheckOnly {
		res.Action = ActionCheckOnly
		switch {
		case !okCur:
			res.Message = fmt.Sprintf("Local build %s; latest %s release is %s", opts.CurrentVersion, opts.Channel, targetTag)
		case res.UpdateAvailable:
			res.Message = fmt.Sprintf("Update available: %s -> %s", opts.CurrentVersion, targetTag)
		default:
			res.Message = fmt.Sprintf("Already up to date (%s)", opts.CurrentVersion)
		}
		return true
	}
	if opts.TargetVersion != "" || opts.Force {
		return false
	}
	if !okCur {
		res.Action = ActionDevBuildSkipped
		res.Message = fmt.Sprintf("Local development build (%s) not overwritten; pass --force or --version %s to install", opts.CurrentVersion, targetTag)
		return true
	}
	if !res.UpdateAvailable {
		res.Action = ActionUpToDate
		res.Message = fmt.Sprintf("Already up to date (%s)", opts.CurrentVersion)
		return true
	}
	return false
}

func installVerifiedRelease(
	ctx context.Context,
	client *http.Client,
	opts Options,
	rel githubRelease,
	resolvedExe, assetName, expectedBinary string,
	res *Result,
) error {
	assetURL, checksumsURL, err := resolveRequiredAssets(rel, res.LatestTag, opts.GOOS, opts.GOARCH, assetName)
	if err != nil {
		return err
	}

	targetDir := filepath.Dir(resolvedExe)
	if err := probeDirWritable(targetDir); err != nil {
		return fmt.Errorf("cannot write to %s: %w", targetDir, err)
	}

	expectedSHA, err := fetchExpectedAssetSHA(ctx, client, opts, checksumsURL, assetName)
	if err != nil {
		return err
	}
	res.AssetSHA256 = expectedSHA

	archiveFile, actualSHA, err := downloadAndHashArchive(ctx, client, opts, assetURL)
	if err != nil {
		return fmt.Errorf("download %s: %w", assetName, err)
	}
	defer func() { _ = os.Remove(archiveFile) }()

	if subtle.ConstantTimeCompare([]byte(actualSHA), []byte(expectedSHA)) != 1 {
		return fmt.Errorf("SHA-256 mismatch for %s: expected %s, got %s", assetName, expectedSHA, actualSHA)
	}

	mode := targetFileMode(resolvedExe)
	stagedPath, err := extractVerifiedBinary(archiveFile, assetName, expectedBinary, targetDir, mode)
	if err != nil {
		return fmt.Errorf("extract %s: %w", assetName, err)
	}
	stagedSwapped := false
	defer func() {
		if !stagedSwapped {
			_ = os.Remove(stagedPath)
		}
	}()

	verifyFn := opts.VerifyBinary
	if verifyFn == nil {
		verifyFn = verifyExtractedBinary
	}
	if err := verifyFn(ctx, stagedPath); err != nil {
		return fmt.Errorf("downloaded binary failed smoke check (original untouched): %w", err)
	}
	if err := replaceExecutable(stagedPath, resolvedExe, mode); err != nil {
		return fmt.Errorf("replace executable %s: %w", resolvedExe, err)
	}
	stagedSwapped = true
	return nil
}

func normalizeOptions(opts Options) Options {
	if strings.TrimSpace(opts.Repo) == "" {
		opts.Repo = DefaultRepo
	}
	opts.Repo = strings.Trim(strings.TrimSpace(opts.Repo), "/")
	if strings.EqualFold(strings.TrimSpace(opts.Channel), "beta") || strings.EqualFold(strings.TrimSpace(opts.Channel), "prerelease") {
		opts.Channel = "beta"
	} else {
		opts.Channel = "stable"
	}
	if strings.TrimSpace(opts.GitHubAPIBase) == "" {
		opts.GitHubAPIBase = defaultGitHubAPIBase
	}
	opts.GitHubAPIBase = strings.TrimRight(strings.TrimSpace(opts.GitHubAPIBase), "/")
	if strings.TrimSpace(opts.GitHubToken) == "" {
		opts.GitHubToken = firstNonEmpty(os.Getenv("GITHUB_TOKEN"), os.Getenv("GH_TOKEN"))
	}
	if strings.TrimSpace(opts.GOOS) == "" {
		opts.GOOS = runtime.GOOS
	}
	if strings.TrimSpace(opts.GOARCH) == "" {
		opts.GOARCH = runtime.GOARCH
	}
	if strings.TrimSpace(opts.CurrentVersion) == "" {
		opts.CurrentVersion = "dev"
	}
	return opts
}

func verifyExtractedBinary(ctx context.Context, stagedPath string) error {
	verifyCtx, cancel := context.WithTimeout(ctx, smokeTestTimeout)
	defer cancel()
	out, err := exec.CommandContext(verifyCtx, stagedPath, "version").CombinedOutput()
	if err != nil {
		return fmt.Errorf("execute %s version: %w (output: %s)", filepath.Base(stagedPath), err, strings.TrimSpace(string(out)))
	}
	trimmed := strings.TrimSpace(string(out))
	if trimmed == "" {
		return fmt.Errorf("empty version output from %s", filepath.Base(stagedPath))
	}
	return nil
}

func resolveExecutablePath(explicit string) (string, error) {
	p := strings.TrimSpace(explicit)
	if p == "" {
		exe, err := os.Executable()
		if err != nil {
			return "", err
		}
		p = exe
	}
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		return resolved, nil
	}
	return filepath.Clean(p), nil
}

func targetFileMode(targetPath string) os.FileMode {
	if info, err := os.Stat(targetPath); err == nil {
		perm := info.Mode().Perm() | 0o111
		if perm != 0 {
			return perm
		}
	}
	return 0o755
}

func probeDirWritable(dir string) error {
	f, err := os.CreateTemp(dir, ".gforge-writecheck-*")
	if err != nil {
		return err
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
