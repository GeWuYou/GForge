// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package plugin

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// TrustStatusUntrusted marks a discovered workspace plugin that was skipped without executing
// because its canonical path and SHA-256 are not present in the local trust registry.
const (
	TrustStatusTrusted   = "trusted"
	TrustStatusUntrusted = "untrusted"
)

// TrustedPluginEntry pins a workspace plugin executable by canonical path and SHA-256 digest.
type TrustedPluginEntry struct {
	Path      string    `json:"path"`
	SHA256    string    `json:"sha256"`
	TrustedAt time.Time `json:"trustedAt"`
}

// TrustRegistry stores explicitly trusted workspace plugin binaries under <StateDir>/trusted-plugins.json.
type TrustRegistry struct {
	SchemaVersion int                  `json:"schemaVersion"`
	Entries       []TrustedPluginEntry `json:"entries"`
}

// DefaultTrustRegistryPath returns <stateDir>/trusted-plugins.json.
func DefaultTrustRegistryPath(stateDir string) string {
	trimmed := strings.TrimSpace(stateDir)
	if trimmed == "" {
		return ""
	}
	return filepath.Join(trimmed, "trusted-plugins.json")
}

// LoadTrustRegistry reads trusted-plugins.json, returning an empty registry if missing.
func LoadTrustRegistry(path string) (TrustRegistry, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return TrustRegistry{SchemaVersion: 1}, nil
	}
	// #nosec G304 -- registry path is derived from local daemon StateDir.
	raw, err := os.ReadFile(filepath.Clean(trimmed))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return TrustRegistry{SchemaVersion: 1}, nil
		}
		return TrustRegistry{SchemaVersion: 1}, err
	}
	var reg TrustRegistry
	if err := json.Unmarshal(raw, &reg); err != nil {
		return TrustRegistry{SchemaVersion: 1}, err
	}
	if reg.SchemaVersion == 0 {
		reg.SchemaVersion = 1
	}
	return reg, nil
}

// SaveTrustRegistry atomically writes trusted-plugins.json with 0600 permissions.
func SaveTrustRegistry(path string, reg TrustRegistry) error {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return errors.New("trust registry path is empty")
	}
	if reg.SchemaVersion == 0 {
		reg.SchemaVersion = 1
	}
	dir := filepath.Dir(trimmed)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(reg, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".trusted-plugins-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(append(raw, '\n')); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, trimmed); err != nil {
		return err
	}
	ok = true
	return nil
}

// TrustFile computes the canonical path and SHA-256 of exePath and records it in the registry.
func TrustFile(registryPath, exePath string) (TrustedPluginEntry, error) {
	canon, digest, err := canonicalPathAndSHA256(exePath)
	if err != nil {
		return TrustedPluginEntry{}, err
	}
	reg, err := LoadTrustRegistry(registryPath)
	if err != nil {
		return TrustedPluginEntry{}, err
	}
	entry := TrustedPluginEntry{
		Path:      canon,
		SHA256:    digest,
		TrustedAt: time.Now().UTC(),
	}
	updated := false
	for i := range reg.Entries {
		if reg.Entries[i].Path == canon {
			reg.Entries[i] = entry
			updated = true
			break
		}
	}
	if !updated {
		reg.Entries = append(reg.Entries, entry)
	}
	if err := SaveTrustRegistry(registryPath, reg); err != nil {
		return TrustedPluginEntry{}, err
	}
	return entry, nil
}

// UntrustFile removes any trusted entry matching exePath (or its canonical path) from the registry.
func UntrustFile(registryPath, exePath string) (bool, error) {
	reg, err := LoadTrustRegistry(registryPath)
	if err != nil {
		return false, err
	}
	target := filepath.Clean(strings.TrimSpace(exePath))
	if abs, absErr := filepath.Abs(target); absErr == nil {
		target = abs
	}
	if resolved, evalErr := filepath.EvalSymlinks(target); evalErr == nil {
		target = resolved
	}
	filtered := make([]TrustedPluginEntry, 0, len(reg.Entries))
	removed := false
	for _, e := range reg.Entries {
		if e.Path == target || e.Path == strings.TrimSpace(exePath) {
			removed = true
			continue
		}
		filtered = append(filtered, e)
	}
	if !removed {
		return false, nil
	}
	reg.Entries = filtered
	if err := SaveTrustRegistry(registryPath, reg); err != nil {
		return false, err
	}
	return true, nil
}

// IsTrusted checks whether exePath's canonical path and current SHA-256 match a trusted entry.
func (r TrustRegistry) IsTrusted(exePath string) (bool, string) {
	canon, digest, err := canonicalPathAndSHA256(exePath)
	if err != nil {
		return false, ""
	}
	for _, e := range r.Entries {
		if e.Path == canon && strings.EqualFold(strings.TrimSpace(e.SHA256), digest) {
			return true, digest
		}
	}
	return false, digest
}

func canonicalPathAndSHA256(exePath string) (string, string, error) {
	abs, err := filepath.Abs(strings.TrimSpace(exePath))
	if err != nil {
		return "", "", err
	}
	canon := filepath.Clean(abs)
	if resolved, evalErr := filepath.EvalSymlinks(canon); evalErr == nil {
		canon = resolved
	}
	// #nosec G304 -- hashing discovered plugin binary before trust check.
	f, err := os.Open(canon)
	if err != nil {
		return "", "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", "", err
	}
	return canon, hex.EncodeToString(h.Sum(nil)), nil
}

// ScrubEnv removes sensitive credential/secret/token/key variables from env before plugin execution.
func ScrubEnv(environ []string) []string {
	out := make([]string, 0, len(environ))
	for _, kv := range environ {
		key, _, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if isSensitiveEnvKey(key) {
			continue
		}
		out = append(out, kv)
	}
	return out
}

func isSensitiveEnvKey(key string) bool {
	upper := strings.ToUpper(strings.TrimSpace(key))
	if upper == "" {
		return true
	}
	switch upper {
	case "GITHUB_TOKEN", "GH_TOKEN":
		return true
	}
	for _, prefix := range []string{"AWS_", "OPENAI_", "ANTHROPIC_", "GEMINI_", "SSH_"} {
		if strings.HasPrefix(upper, prefix) {
			return true
		}
	}
	for _, fragment := range []string{"_SECRET", "_TOKEN", "_KEY"} {
		if strings.Contains(upper, fragment) {
			return true
		}
	}
	return false
}

func untrustedPluginInfo(exePath, sha string) Info {
	base := filepath.Base(exePath)
	name := strings.TrimPrefix(base, pluginPrefix)
	name = strings.TrimSuffix(name, ".exe")
	name = strings.TrimSuffix(name, ".EXE")
	return Info{
		Manifest: Manifest{
			SchemaVersion: 1,
			Name:          name,
			Version:       "untrusted",
			License:       "unknown",
			Description:   fmt.Sprintf("Untrusted workspace plugin skipped without execution (sha256=%s); pass --trust-workspace-plugins or register in trusted-plugins.json", shortHash(sha)),
			Commands:      []CommandSpec{},
		},
		Executable: exePath,
		Status:     TrustStatusUntrusted,
		SHA256:     sha,
	}
}

func shortHash(h string) string {
	if len(h) > 12 {
		return h[:12]
	}
	return h
}
