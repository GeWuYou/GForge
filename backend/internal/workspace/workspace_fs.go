// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// FS abstracts jailed workspace filesystem operations so domain loaders and
// observers can decouple from raw local OS paths and support remote/virtual backends later.
type FS interface {
	Root() string
	Resolve(rel string) (string, error)
	Open(rel string) (io.ReadSeekCloser, error)
	ReadFile(rel string) ([]byte, error)
	WriteFileAtomic(rel string, data []byte, perm os.FileMode) error
	Stat(rel string) (os.FileInfo, error)
	ReadDir(rel string) ([]os.DirEntry, error)
	WalkDir(rel string, fn fs.WalkDirFunc) error
	Rel(absOrRel string) (string, error)
}

// LocalFS implements FS jailed under a local root directory.
type LocalFS struct {
	root string
}

var _ FS = (*LocalFS)(nil)

// NewLocalFS constructs a jailed FS rooted at root.
func NewLocalFS(root string) *LocalFS {
	abs, err := filepath.Abs(root)
	if err != nil {
		abs = filepath.Clean(root)
	}
	return &LocalFS{root: abs}
}

// Root returns the canonical workspace root path.
func (f *LocalFS) Root() string { return f.root }

// Resolve validates and resolves rel inside the workspace jail.
func (f *LocalFS) Resolve(rel string) (string, error) {
	if strings.TrimSpace(rel) == "" || rel == "." {
		return f.root, nil
	}
	return ResolveSafePath(f.root, rel)
}

// Open opens a jailed workspace-relative file for streaming reads without loading it into RAM.
func (f *LocalFS) Open(rel string) (io.ReadSeekCloser, error) {
	resolved, err := f.Resolve(rel)
	if err != nil {
		return nil, err
	}
	// #nosec G304 -- resolved is strictly jailed within f.root via ResolveSafePath.
	return os.Open(resolved)
}

// ReadFile reads a jailed workspace-relative file.
func (f *LocalFS) ReadFile(rel string) ([]byte, error) {
	resolved, err := f.Resolve(rel)
	if err != nil {
		return nil, err
	}
	// #nosec G304 -- resolved is strictly jailed within f.root via ResolveSafePath.
	return os.ReadFile(resolved)
}

// WriteFileAtomic atomically writes data to a jailed workspace-relative file.
func (f *LocalFS) WriteFileAtomic(rel string, data []byte, perm os.FileMode) error {
	resolved, err := f.Resolve(rel)
	if err != nil {
		return err
	}
	return AtomicWriteFile(resolved, data, perm)
}

// Stat stats a jailed workspace-relative path.
func (f *LocalFS) Stat(rel string) (os.FileInfo, error) {
	resolved, err := f.Resolve(rel)
	if err != nil {
		return nil, err
	}
	return os.Stat(resolved)
}

// ReadDir lists immediate directory entries under a jailed workspace-relative path.
func (f *LocalFS) ReadDir(rel string) ([]os.DirEntry, error) {
	resolved, err := f.Resolve(rel)
	if err != nil {
		return nil, err
	}
	return os.ReadDir(resolved)
}

// WalkDir walks a jailed workspace-relative subtree, delivering POSIX relative paths to fn.
func (f *LocalFS) WalkDir(rel string, fn fs.WalkDirFunc) error {
	start, err := f.Resolve(rel)
	if err != nil {
		return err
	}
	rootReal, err := resolveExistingPath(f.root)
	if err != nil {
		rootReal = f.root
	}
	return filepath.WalkDir(start, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return fn(p, d, walkErr)
		}
		relPath, ok := relativeToEither(rootReal, f.root, p)
		if !ok {
			return nil
		}
		return fn(filepath.ToSlash(relPath), d, nil)
	})
}

func relativeToEither(primary, fallback, target string) (string, bool) {
	if rel, err := filepath.Rel(primary, target); err == nil {
		return rel, true
	}
	if rel, err := filepath.Rel(fallback, target); err == nil {
		return rel, true
	}
	return "", false
}

// Rel converts an absolute or workspace-relative path into a clean POSIX relative path.
func (f *LocalFS) Rel(absOrRel string) (string, error) {
	resolved, err := f.Resolve(absOrRel)
	if err != nil {
		return "", err
	}
	rootReal, err := resolveExistingPath(f.root)
	if err != nil {
		rootReal = f.root
	}
	rel, err := filepath.Rel(rootReal, resolved)
	if err != nil {
		rel, err = filepath.Rel(f.root, resolved)
	}
	if err != nil {
		return "", err
	}
	return filepath.ToSlash(rel), nil
}

// FindConfigRoot walks upward from startDir (like git) to locate the nearest ancestor directory
// containing gforge.toml. Returns ("", false) when none is found.
func FindConfigRoot(startDir string) (string, bool) {
	clean := strings.TrimSpace(startDir)
	if clean == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return "", false
		}
		clean = cwd
	}
	abs, err := filepath.Abs(clean)
	if err != nil {
		return "", false
	}
	if info, statErr := os.Stat(abs); statErr == nil && !info.IsDir() {
		abs = filepath.Dir(abs)
	}
	cur := abs
	for {
		cand := filepath.Join(cur, ConfigFileName)
		if info, statErr := os.Stat(cand); statErr == nil && !info.IsDir() {
			return cur, true
		} else if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
			return "", false
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", false
		}
		cur = parent
	}
}
