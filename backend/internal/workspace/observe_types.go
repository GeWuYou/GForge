// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"context"
	"encoding/base64"
	"errors"
	"io/fs"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
)

// ObservedAsset represents one asset discovered in read-only observe mode across any domain.
type ObservedAsset struct {
	CanonicalID string         `json:"canonicalId"`
	Domain      string         `json:"domain"`
	SourceID    string         `json:"sourceId"`
	Kind        string         `json:"kind"` // sprite | sheet | nine_slice | portrait_cel | audio_cue | audio_file | ui_audit | specimen | trailer | capture | shader
	Name        string         `json:"name"`
	RelPath     string         `json:"relPath"`
	MIMEType    string         `json:"mimeType,omitempty"`
	ByteSize    int64          `json:"byteSize"`
	SHA256      string         `json:"sha256,omitempty"`
	GitStatus   string         `json:"gitStatus"` // clean | modified | added | untracked
	AuditPassed *bool          `json:"auditPassed,omitempty"`
	FailCount   int            `json:"failCount"`
	Metadata    map[string]any `json:"metadata,omitempty"`
}

// ObservedCatalog aggregates observed assets and non-fatal discovery warnings for a workspace.
type ObservedCatalog struct {
	Assets   []ObservedAsset `json:"assets"`
	Warnings []string        `json:"warnings,omitempty"`
}

// ObserveWorkspace runs all configured observe-mode sources in gforge.toml v2 without mutating disk.
func ObserveWorkspace(ctx context.Context, root string, domainFilter string) (ObservedCatalog, error) {
	cfg, err := LoadConfig(root)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return ObservedCatalog{Assets: []ObservedAsset{}}, nil
		}
		return ObservedCatalog{}, err
	}
	if len(cfg.Sources) == 0 {
		return ObservedCatalog{Assets: []ObservedAsset{}}, nil
	}
	wfs := NewLocalFS(root)
	gitMap := GitStatusMap(ctx, root)

	out := ObservedCatalog{Assets: make([]ObservedAsset, 0)}
	seen := make(map[string]struct{})
	domFilter := strings.TrimSpace(domainFilter)

	for _, src := range cfg.Sources {
		if src.Mode != "" && src.Mode != "observe" {
			continue
		}
		if domFilter != "" && src.Domain != domFilter {
			continue
		}
		var assets []ObservedAsset
		var warns []string
		switch src.Kind {
		case "images":
			assets, warns = observeImageSource(wfs, cfg, src, gitMap)
		case "audio":
			assets, warns = observeAudioSource(wfs, cfg, src, gitMap)
		case "media":
			assets, warns = observeMediaSource(wfs, cfg, src, gitMap)
		}
		out.Warnings = append(out.Warnings, warns...)
		for _, a := range assets {
			key := a.Domain + "\x00" + a.CanonicalID
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			out.Assets = append(out.Assets, a)
		}
	}

	sort.Slice(out.Assets, func(i, j int) bool {
		if out.Assets[i].Domain != out.Assets[j].Domain {
			return out.Assets[i].Domain < out.Assets[j].Domain
		}
		return out.Assets[i].CanonicalID < out.Assets[j].CanonicalID
	})
	return out, nil
}

// EncodeRelBlobRef encodes a workspace-relative POSIX path for `/api/v1/workspaces/{slug}/blobs/rel:{encoded}`.
func EncodeRelBlobRef(relPath string) string {
	clean := filepath.ToSlash(filepath.Clean(relPath))
	return "rel:" + base64.RawURLEncoding.EncodeToString([]byte(clean))
}

// DecodeRelBlobRef decodes a `rel:<base64url>` blob reference back into a workspace-relative POSIX path.
func DecodeRelBlobRef(ref string) (string, bool) {
	if !strings.HasPrefix(ref, "rel:") {
		return "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(ref, "rel:"))
	if err != nil {
		return "", false
	}
	clean := filepath.ToSlash(filepath.Clean(string(raw)))
	if clean == "" || clean == "." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
		return "", false
	}
	return clean, true
}

func walkMatchingFiles(wfs FS, roots, globs, excludes []string) []string {
	if len(roots) == 0 {
		roots = []string{"."}
	}
	seen := make(map[string]struct{})
	var out []string
	for _, r := range roots {
		walkOneRoot(wfs, strings.TrimSpace(r), globs, excludes, seen, &out)
	}
	sort.Strings(out)
	return out
}

func walkOneRoot(wfs FS, cleanRoot string, globs, excludes []string, seen map[string]struct{}, out *[]string) {
	if cleanRoot == "" {
		return
	}
	if _, err := wfs.Stat(cleanRoot); err != nil {
		return
	}
	_ = wfs.WalkDir(cleanRoot, func(rel string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return fs.SkipDir
		}
		if d.IsDir() {
			if isIgnoredWalkDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		norm := filepath.ToSlash(rel)
		if shouldIncludeObservedFile(norm, globs, excludes) {
			if _, ok := seen[norm]; !ok {
				seen[norm] = struct{}{}
				*out = append(*out, norm)
			}
		}
		return nil
	})
}

func isIgnoredWalkDir(name string) bool {
	return name == ".git" || name == ".godot" || name == "node_modules" || name == ".worktrees"
}

func shouldIncludeObservedFile(norm string, globs, excludes []string) bool {
	if strings.HasSuffix(strings.ToLower(norm), ".import") {
		return false
	}
	if matchesAnyGlob(norm, excludes) {
		return false
	}
	return len(globs) == 0 || matchesAnyGlob(norm, globs)
}

func matchesAnyGlob(rel string, patterns []string) bool {
	if len(patterns) == 0 {
		return false
	}
	for _, p := range patterns {
		if matchGlob(rel, filepath.ToSlash(strings.TrimSpace(p))) {
			return true
		}
	}
	return false
}

// matchGlob supports ** recursive segments, brace expansion {a,b}, and standard path.Match wildcards.
func matchGlob(rel, pattern string) bool {
	if pattern == "" {
		return false
	}
	for _, expanded := range expandBraces(pattern) {
		if matchDoubleStar(rel, expanded) {
			return true
		}
	}
	return false
}

func expandBraces(pat string) []string {
	openIdx := strings.IndexByte(pat, '{')
	if openIdx < 0 {
		return []string{pat}
	}
	closeIdx := strings.IndexByte(pat[openIdx:], '}')
	if closeIdx < 0 {
		return []string{pat}
	}
	closeIdx += openIdx
	prefix := pat[:openIdx]
	suffix := pat[closeIdx+1:]
	parts := strings.Split(pat[openIdx+1:closeIdx], ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		out = append(out, expandBraces(prefix+part+suffix)...)
	}
	return out
}

func matchDoubleStar(rel, pattern string) bool {
	if !strings.Contains(pattern, "/") {
		if ok, err := path.Match(pattern, path.Base(rel)); err == nil && ok {
			return true
		}
	}
	relSegs := splitPath(rel)
	patSegs := splitPath(pattern)
	return matchSegs(relSegs, patSegs)
}

func splitPath(p string) []string {
	clean := strings.Trim(filepath.ToSlash(p), "/")
	if clean == "" || clean == "." {
		return nil
	}
	return strings.Split(clean, "/")
}

func matchSegs(rel, pat []string) bool {
	rows := len(rel) + 1
	cols := len(pat) + 1
	memo := make([]uint8, rows*cols) // 0=unknown, 1=false, 2=true
	var solve func(ri, pi int) bool
	solve = func(ri, pi int) bool {
		idx := ri*cols + pi
		if state := memo[idx]; state != 0 {
			return state == 2
		}
		var res bool
		switch {
		case pi == len(pat):
			res = ri == len(rel)
		case pat[pi] == "**":
			res = solve(ri, pi+1) || (ri < len(rel) && solve(ri+1, pi))
		case ri == len(rel):
			res = false
		default:
			ok, err := path.Match(pat[pi], rel[ri])
			res = err == nil && ok && solve(ri+1, pi+1)
		}
		if res {
			memo[idx] = 2
		} else {
			memo[idx] = 1
		}
		return res
	}
	return solve(0, 0)
}

func fileGitStatus(gitMap map[string]string, rel string) string {
	if st, ok := gitMap[filepath.ToSlash(rel)]; ok {
		return st
	}
	return "clean"
}

func inferMIME(rel string) string {
	switch strings.ToLower(filepath.Ext(rel)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".svg":
		return "image/svg+xml"
	case ".wav":
		return "audio/wav"
	case ".ogg":
		return "audio/ogg"
	case ".mp3":
		return "audio/mpeg"
	case ".mp4":
		return "video/mp4"
	case ".gdshader":
		return "text/plain"
	default:
		return "application/octet-stream"
	}
}
