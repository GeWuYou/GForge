// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package plugin discovers, validates, and executes external gforge-<name> plugins.
package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/GeWuYou/GForge/internal/schemas"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

const (
	pluginPrefix          = "gforge-"
	manifestSchemaFile    = "files/plugin-manifest.v1.schema.json"
	manifestSchemaID      = "plugin-manifest.v1.schema.json"
	manifestProbeTimeout  = 3 * time.Second
	defaultExecuteTimeout = 60 * time.Second
	maxManifestBytes      = 256 << 10
	maxPluginOutputBytes  = 16 << 20
)

// CommandSpec describes a CLI subcommand exposed by an external plugin.
type CommandSpec struct {
	Name    string `json:"name"`
	Summary string `json:"summary"`
}

// MCPToolSpec describes an MCP tool exposed by an external plugin.
type MCPToolSpec struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Manifest matches the canonical plugin-manifest.v1 JSON Schema.
type Manifest struct {
	SchemaVersion int           `json:"schemaVersion"`
	Name          string        `json:"name"`
	Version       string        `json:"version"`
	License       string        `json:"license"`
	Description   string        `json:"description"`
	Commands      []CommandSpec `json:"commands"`
	MCPTools      []MCPToolSpec `json:"mcpTools,omitempty"`
}

// Info binds a validated plugin manifest to its resolved executable path.
type Info struct {
	Manifest
	Executable string `json:"executable"`
}

var (
	schemaOnce     sync.Once
	compiledSchema *jsonschema.Schema
	schemaInitErr  error
)

func manifestSchema() (*jsonschema.Schema, error) {
	schemaOnce.Do(func() {
		raw, err := schemas.Files.ReadFile(manifestSchemaFile)
		if err != nil {
			schemaInitErr = fmt.Errorf("read embedded plugin schema: %w", err)
			return
		}
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if err != nil {
			schemaInitErr = fmt.Errorf("parse embedded plugin schema: %w", err)
			return
		}
		compiler := jsonschema.NewCompiler()
		if err := compiler.AddResource(manifestSchemaID, doc); err != nil {
			schemaInitErr = fmt.Errorf("register plugin schema resource: %w", err)
			return
		}
		compiledSchema, schemaInitErr = compiler.Compile(manifestSchemaID)
	})
	return compiledSchema, schemaInitErr
}

// ValidateManifestJSON validates raw JSON bytes against plugin-manifest.v1.schema.json
// and decodes them into a Manifest struct.
func ValidateManifestJSON(raw []byte) (Manifest, error) {
	schema, err := manifestSchema()
	if err != nil {
		return Manifest{}, err
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return Manifest{}, fmt.Errorf("decode manifest JSON: %w", err)
	}
	if err := schema.Validate(inst); err != nil {
		return Manifest{}, fmt.Errorf("plugin manifest schema violation: %w", err)
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return Manifest{}, fmt.Errorf("unmarshal manifest: %w", err)
	}
	return m, nil
}

// Discover scans extraDirs (highest priority, e.g. workspace plugins), the user's
// ~/.config/gforge/plugins directory, and $PATH (lowest priority) for gforge-<name>
// executables, probing each with --gforge-manifest and validating against the embedded
// v1 JSON Schema. Duplicate plugin names are resolved in favor of higher-priority dirs.
func Discover(ctx context.Context, extraDirs []string) []Info {
	dirs := collectSearchDirs(extraDirs)
	seen := make(map[string]Info)
	seenPaths := make(map[string]struct{})

	for _, dir := range dirs {
		candidates := scanPluginDir(dir)
		for _, exe := range candidates {
			cleaned := filepath.Clean(exe)
			if _, dupPath := seenPaths[cleaned]; dupPath {
				continue
			}
			seenPaths[cleaned] = struct{}{}

			manifest, err := probePluginManifest(ctx, cleaned)
			if err != nil {
				continue
			}
			if _, exists := seen[manifest.Name]; exists {
				continue
			}
			seen[manifest.Name] = Info{
				Manifest:   manifest,
				Executable: cleaned,
			}
		}
	}

	out := make([]Info, 0, len(seen))
	for _, info := range seen {
		out = append(out, info)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out
}

func collectSearchDirs(extraDirs []string) []string {
	var dirs []string
	seen := make(map[string]struct{})
	appendUnique := func(raw string) {
		p := strings.TrimSpace(raw)
		if p == "" {
			return
		}
		cleaned := filepath.Clean(p)
		if _, exists := seen[cleaned]; exists {
			return
		}
		seen[cleaned] = struct{}{}
		dirs = append(dirs, cleaned)
	}

	// Highest priority: caller-provided extra directories (e.g. <workspace>/.gforge/plugins).
	for _, d := range extraDirs {
		appendUnique(d)
	}
	// Middle priority: user config plugin directory.
	if userDir := userConfigPluginDir(); userDir != "" {
		appendUnique(userDir)
	}
	// Lowest priority: system PATH directories.
	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		appendUnique(p)
	}
	return dirs
}

func userConfigPluginDir() string {
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(xdg, "gforge", "plugins")
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	return filepath.Join(home, ".config", "gforge", "plugins")
}

func scanPluginDir(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var matches []string
	for _, entry := range entries {
		name := entry.Name()
		if !isPluginFilename(name) {
			continue
		}
		fullPath := filepath.Join(dir, name)
		info, err := os.Stat(fullPath)
		if err != nil || info.IsDir() {
			continue
		}
		if runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0 {
			continue
		}
		matches = append(matches, fullPath)
	}
	slices.Sort(matches)
	return matches
}

func isPluginFilename(name string) bool {
	if runtime.GOOS == "windows" {
		lower := strings.ToLower(name)
		return strings.HasPrefix(lower, pluginPrefix) &&
			strings.HasSuffix(lower, ".exe") &&
			len(lower) > len(pluginPrefix)+len(".exe")
	}
	return strings.HasPrefix(name, pluginPrefix) && len(name) > len(pluginPrefix)
}

func probePluginManifest(ctx context.Context, exe string) (Manifest, error) {
	probeCtx, cancel := context.WithTimeout(ctx, manifestProbeTimeout)
	defer cancel()

	cmd := exec.CommandContext(probeCtx, exe, "--gforge-manifest")
	stdout := &limitedBuffer{limit: maxManifestBytes}
	cmd.Stdout = stdout
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		return Manifest{}, err
	}
	return ValidateManifestJSON(stdout.Bytes())
}

// Execute invokes a discovered plugin executable with args, optional --workspace flag,
// and optional JSON stdin payload under a bounded execution timeout.
func Execute(
	ctx context.Context,
	info Info,
	args []string,
	workspacePath string,
	stdinJSON []byte,
) (stdout []byte, stderr string, exitCode int, err error) {
	exe := strings.TrimSpace(info.Executable)
	if exe == "" {
		return nil, "", -1, errors.New("plugin executable path is empty")
	}

	execCtx := ctx
	var cancel context.CancelFunc
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		execCtx, cancel = context.WithTimeout(ctx, defaultExecuteTimeout)
		defer cancel()
	}

	cmdArgs := make([]string, 0, len(args)+2)
	cmdArgs = append(cmdArgs, args...)
	if ws := strings.TrimSpace(workspacePath); ws != "" {
		cmdArgs = append(cmdArgs, "--workspace", ws)
	}

	cmd := exec.CommandContext(execCtx, exe, cmdArgs...)
	if len(stdinJSON) > 0 {
		cmd.Stdin = bytes.NewReader(stdinJSON)
	}
	outBuf := &limitedBuffer{limit: maxPluginOutputBytes}
	errBuf := &limitedBuffer{limit: maxPluginOutputBytes}
	cmd.Stdout = outBuf
	cmd.Stderr = errBuf

	runErr := cmd.Run()
	if runErr != nil {
		var exitErr *exec.ExitError
		if errors.As(runErr, &exitErr) {
			return outBuf.Bytes(), errBuf.String(), exitErr.ExitCode(), runErr
		}
		return outBuf.Bytes(), errBuf.String(), -1, runErr
	}
	return outBuf.Bytes(), errBuf.String(), 0, nil
}

type limitedBuffer struct {
	buf   bytes.Buffer
	limit int
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	remaining := l.limit - l.buf.Len()
	if remaining > 0 {
		if len(p) > remaining {
			_, _ = l.buf.Write(p[:remaining])
		} else {
			_, _ = l.buf.Write(p)
		}
	}
	return len(p), nil
}

func (l *limitedBuffer) Bytes() []byte {
	return l.buf.Bytes()
}

func (l *limitedBuffer) String() string {
	return l.buf.String()
}
