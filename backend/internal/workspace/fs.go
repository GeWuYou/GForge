// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"errors"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/palette"
)

var provenancePathStripes [64]sync.Mutex

func lockProvenancePath(sourcePath string) func() {
	h := fnv.New32a()
	_, _ = h.Write([]byte(filepath.Clean(sourcePath)))
	mu := &provenancePathStripes[h.Sum32()%uint32(len(provenancePathStripes))]
	mu.Lock()
	return mu.Unlock
}

// ResolveSafePath resolves rel inside root, evaluating symlinks on all existing path
// segments and rejecting any traversal or symlink escape outside root with domain.ErrPathEscape.
func ResolveSafePath(root, rel string) (string, error) {
	if strings.TrimSpace(root) == "" {
		return "", domain.InvalidInputError("workspace root is empty", nil)
	}
	if rel == "" || strings.ContainsRune(rel, '\x00') {
		return "", domain.PathEscapeError(rel)
	}

	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("abs root: %w", err)
	}
	rootReal, err := resolveExistingPath(rootAbs)
	if err != nil {
		return "", fmt.Errorf("resolve root: %w", err)
	}

	var candidate string
	if filepath.IsAbs(rel) {
		candidate = filepath.Clean(rel)
	} else {
		if strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, `\`) || filepath.VolumeName(rel) != "" || hasWindowsDrivePrefix(rel) {
			return "", domain.PathEscapeError(rel)
		}
		cleaned := filepath.Clean(rel)
		if cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
			return "", domain.PathEscapeError(rel)
		}
		candidate = filepath.Join(rootReal, cleaned)
	}

	resolved, err := resolveExistingPath(candidate)
	if err != nil {
		return "", fmt.Errorf("resolve target %q: %w", rel, err)
	}
	if !isWithinRoot(rootReal, resolved) {
		return "", domain.PathEscapeError(rel)
	}
	return resolved, nil
}

// AtomicWriteFile writes data to a temporary file in path's directory, syncs it to disk,
// sets permissions, and atomically renames it into place.
func AtomicWriteFile(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("create parent dir: %w", err)
	}

	tmp, err := os.CreateTemp(dir, ".gforge-tmp-*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}
	if perm != 0 {
		if err := os.Chmod(tmpPath, perm); err != nil {
			return fmt.Errorf("chmod temp file: %w", err)
		}
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("rename temp file: %w", err)
	}
	cleanup = false
	return nil
}

// ProvenanceEntry describes one exported artifact row written into SOURCE.md.
type ProvenanceEntry struct {
	Target  string
	Scope   string
	RelPath string
	SHA256  string
	Bytes   int
}

// UpdateProvenance deterministically updates a marked SHA-256 provenance section in <root>/SOURCE.md.
func UpdateProvenance(root, section string, artifacts []palette.ExportArtifact) (string, error) {
	if strings.TrimSpace(section) == "" {
		section = "palette-exports"
	}
	entries := make([]ProvenanceEntry, 0, len(artifacts))
	for _, art := range artifacts {
		entries = append(entries, ProvenanceEntry{
			Target:  art.Target,
			Scope:   art.BiomeID,
			RelPath: art.RelPath,
			SHA256:  art.SHA256,
			Bytes:   len(art.Data),
		})
	}
	return UpdateProvenanceEntries(root, section, "Biome", entries)
}

// UpdateProvenanceEntries deterministically updates a marked SHA-256 provenance table in the
// configured project.provenance file (defaulting to <root>/SOURCE.md).
func UpdateProvenanceEntries(root, section, scopeCol string, entries []ProvenanceEntry) (string, error) {
	if strings.TrimSpace(section) == "" {
		section = "exports"
	}
	if strings.TrimSpace(scopeCol) == "" {
		scopeCol = "Scope"
	}
	provRel := "SOURCE.md"
	if cfg, cfgErr := LoadConfig(root); cfgErr == nil && strings.TrimSpace(cfg.Project.Provenance) != "" {
		provRel = strings.TrimSpace(cfg.Project.Provenance)
	}
	sourcePath, err := ResolveSafePath(root, provRel)
	if err != nil {
		return "", err
	}

	unlockMem := lockProvenancePath(sourcePath)
	defer unlockMem()
	unlockOS, lockErr := acquireFileLock(sourcePath+".lock", true)
	if lockErr != nil {
		return "", fmt.Errorf("lock SOURCE.md: %w", lockErr)
	}
	defer unlockOS()

	existing := ""
	// #nosec G304 -- sourcePath is strictly jailed within root via ResolveSafePath.
	if raw, readErr := os.ReadFile(sourcePath); readErr == nil {
		existing = string(raw)
	} else if !errors.Is(readErr, os.ErrNotExist) {
		return "", fmt.Errorf("read SOURCE.md: %w", readErr)
	}

	block := renderProvenanceEntriesBlock(section, scopeCol, entries)
	updated := spliceProvenanceSection(existing, section, block)
	if err := AtomicWriteFile(sourcePath, []byte(updated), 0o600); err != nil {
		return "", fmt.Errorf("write SOURCE.md: %w", err)
	}
	return sourcePath, nil
}

func renderProvenanceEntriesBlock(section, scopeCol string, entries []ProvenanceEntry) string {
	sorted := make([]ProvenanceEntry, len(entries))
	copy(sorted, entries)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].RelPath != sorted[j].RelPath {
			return sorted[i].RelPath < sorted[j].RelPath
		}
		return sorted[i].Target < sorted[j].Target
	})

	startMarker := fmt.Sprintf("<!-- gforge:provenance:%s:start -->", section)
	endMarker := fmt.Sprintf("<!-- gforge:provenance:%s:end -->", section)

	var sb strings.Builder
	sb.WriteString(startMarker + "\n")
	fmt.Fprintf(&sb, "## GForge Provenance (%s)\n\n", section)
	fmt.Fprintf(&sb, "| Target | %s | Path | Bytes | SHA-256 |\n", scopeCol)
	sb.WriteString("| --- | --- | --- | ---: | --- |\n")
	for _, art := range sorted {
		fmt.Fprintf(&sb, "| `%s` | `%s` | `%s` | %d | `%s` |\n",
			art.Target, art.Scope, art.RelPath, art.Bytes, art.SHA256)
	}
	sb.WriteString(endMarker)
	return sb.String()
}

func spliceProvenanceSection(existing, section, block string) string {
	startMarker := fmt.Sprintf("<!-- gforge:provenance:%s:start -->", section)
	endMarker := fmt.Sprintf("<!-- gforge:provenance:%s:end -->", section)

	startIdx := strings.Index(existing, startMarker)
	endIdx := strings.Index(existing, endMarker)
	if startIdx >= 0 && endIdx >= startIdx {
		before := existing[:startIdx]
		after := existing[endIdx+len(endMarker):]
		return strings.TrimRight(before+block+after, "\n") + "\n"
	}

	trimmed := strings.TrimSpace(existing)
	if trimmed == "" {
		return "# Asset Provenance\n\n" + block + "\n"
	}
	return trimmed + "\n\n" + block + "\n"
}

func resolveExistingPath(target string) (string, error) {
	cleaned := filepath.Clean(target)
	if resolved, err := filepath.EvalSymlinks(cleaned); err == nil {
		return resolved, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}

	var tail []string
	cur := cleaned
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return cleaned, nil
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			parts := make([]string, 0, len(tail)+1)
			parts = append(parts, resolved)
			for i := len(tail) - 1; i >= 0; i-- {
				parts = append(parts, tail[i])
			}
			return filepath.Join(parts...), nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
	}
}

func isWithinRoot(root, candidate string) bool {
	rel, err := filepath.Rel(root, candidate)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return !filepath.IsAbs(rel)
}

func hasWindowsDrivePrefix(p string) bool {
	return len(p) >= 2 && p[1] == ':' && ((p[0] >= 'a' && p[0] <= 'z') || (p[0] >= 'A' && p[0] <= 'Z'))
}
