// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package adapters

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/plugin"
)

const (
	defaultToolExecTimeout = 5 * time.Minute
	maxToolOutputBytes     = 4 << 20
)

// ToolUnavailableError reports that an optional external binary is not installed or not on PATH,
// along with OS-appropriate remediation hints.
type ToolUnavailableError struct {
	Tool        string   `json:"tool"`
	Candidates  []string `json:"candidates"`
	OS          string   `json:"os"`
	InstallHint string   `json:"installHint"`
}

func (e *ToolUnavailableError) Error() string {
	return fmt.Sprintf("external tool %q is not installed (tried: %s); install via: %s",
		e.Tool, strings.Join(e.Candidates, ", "), e.InstallHint)
}

// ToolExecResult summarizes a completed non-interactive external tool invocation.
type ToolExecResult struct {
	Tool       string   `json:"tool"`
	Executable string   `json:"executable"`
	Args       []string `json:"args"`
	ExitCode   int      `json:"exitCode"`
	Stdout     string   `json:"stdout,omitempty"`
	Stderr     string   `json:"stderr,omitempty"`
	DurationMs int64    `json:"durationMs"`
}

// ToolExecHook allows tests to override binary discovery or command creation without
// requiring external binaries on the host machine.
type ToolExecHook struct {
	LookPath    func(candidates []string) string
	CommandFunc func(ctx context.Context, exe string, args ...string) *exec.Cmd
}

var (
	execHookMu sync.RWMutex
	execHook   ToolExecHook
)

// SetToolExecHookForTest installs a test hook and returns a restore function.
func SetToolExecHookForTest(hook ToolExecHook) func() {
	execHookMu.Lock()
	prev := execHook
	execHook = hook
	execHookMu.Unlock()
	return func() {
		execHookMu.Lock()
		execHook = prev
		execHookMu.Unlock()
	}
}

func resolveToolBinary(toolName string, candidates []string) (string, error) {
	execHookMu.RLock()
	lp := execHook.LookPath
	execHookMu.RUnlock()

	var found string
	if lp != nil {
		found = lp(candidates)
	} else {
		found = lookupCandidate(candidates)
	}
	if strings.TrimSpace(found) == "" {
		return "", &ToolUnavailableError{
			Tool:        toolName,
			Candidates:  append([]string(nil), candidates...),
			OS:          runtime.GOOS,
			InstallHint: InstallHintForTool(toolName, runtime.GOOS),
		}
	}
	return found, nil
}

// AsepriteExportOptions configures non-interactive Aseprite sprite sheet & tag export.
type AsepriteExportOptions struct {
	InputPath  string
	SheetOut   string
	DataOut    string
	Format     string // json-hash | json-array
	ListTags   bool
	ListLayers bool
	Scale      int
	WorkDir    string
}

// RunAsepriteExport runs `aseprite -b` non-interactively to export a spritesheet and JSON metadata.
func RunAsepriteExport(ctx context.Context, opts AsepriteExportOptions, onLog func(string)) (ToolExecResult, error) {
	if strings.TrimSpace(opts.InputPath) == "" {
		return ToolExecResult{}, domain.InvalidInputError("aseprite export requires inputPath", nil)
	}
	if strings.TrimSpace(opts.SheetOut) == "" {
		return ToolExecResult{}, domain.InvalidInputError("aseprite export requires sheetOut", nil)
	}
	if err := rejectFlagArg("inputPath", opts.InputPath); err != nil {
		return ToolExecResult{}, err
	}
	if err := rejectFlagArg("sheetOut", opts.SheetOut); err != nil {
		return ToolExecResult{}, err
	}
	if err := rejectFlagArg("dataOut", opts.DataOut); err != nil {
		return ToolExecResult{}, err
	}
	args := []string{"-b", opts.InputPath}
	if opts.Scale > 1 {
		args = append(args, "--scale", strconv.Itoa(opts.Scale))
	}
	args = append(args, "--sheet", opts.SheetOut)
	if strings.TrimSpace(opts.DataOut) != "" {
		format := strings.TrimSpace(opts.Format)
		if format == "" {
			format = "json-hash"
		}
		if format != "json-hash" && format != "json-array" {
			return ToolExecResult{}, domain.InvalidInputError(fmt.Sprintf("unsupported aseprite format %q (expected: json-hash|json-array)", format), nil)
		}
		args = append(args, "--data", opts.DataOut, "--format", format)
	}
	if opts.ListTags {
		args = append(args, "--list-tags")
	}
	if opts.ListLayers {
		args = append(args, "--list-layers")
	}
	return runExternalTool(ctx, "aseprite", []string{"aseprite"}, args, opts.WorkDir, onLog)
}

// ResvgOptions configures non-interactive SVG-to-PNG rasterization via resvg.
type ResvgOptions struct {
	InputSVG  string
	OutputPNG string
	Width     int
	Height    int
	Zoom      float64
	WorkDir   string
}

// RunResvgRasterize runs `resvg` non-interactively to rasterize an SVG icon or UI vector to PNG.
func RunResvgRasterize(ctx context.Context, opts ResvgOptions, onLog func(string)) (ToolExecResult, error) {
	if strings.TrimSpace(opts.InputSVG) == "" || strings.TrimSpace(opts.OutputPNG) == "" {
		return ToolExecResult{}, domain.InvalidInputError("resvg rasterize requires inputSvg and outputPng", nil)
	}
	if err := rejectFlagArg("inputSvg", opts.InputSVG); err != nil {
		return ToolExecResult{}, err
	}
	if err := rejectFlagArg("outputPng", opts.OutputPNG); err != nil {
		return ToolExecResult{}, err
	}
	args := make([]string, 0, 8)
	if opts.Width > 0 {
		args = append(args, "--width", strconv.Itoa(opts.Width))
	}
	if opts.Height > 0 {
		args = append(args, "--height", strconv.Itoa(opts.Height))
	}
	if opts.Zoom > 0 {
		args = append(args, "--zoom", strconv.FormatFloat(opts.Zoom, 'f', -1, 64))
	}
	args = append(args, opts.InputSVG, opts.OutputPNG)
	return runExternalTool(ctx, "resvg", []string{"resvg"}, args, opts.WorkDir, onLog)
}

// GodotHeadlessOptions configures non-interactive Godot 4 headless execution (import, script, or movie capture).
type GodotHeadlessOptions struct {
	ProjectPath string
	Mode        string // import | script | movie
	ScriptPath  string
	ScenePath   string
	MovieOut    string
	FixedFPS    int
	QuitAfter   int
	ExtraArgs   []string
}

// RunGodotHeadless invokes `godot4`/`godot --headless` non-interactively.
func RunGodotHeadless(ctx context.Context, opts GodotHeadlessOptions, onLog func(string)) (ToolExecResult, error) {
	if strings.TrimSpace(opts.ProjectPath) == "" {
		return ToolExecResult{}, domain.InvalidInputError("godot headless requires projectPath", nil)
	}
	for name, val := range map[string]string{
		"projectPath": opts.ProjectPath,
		"scriptPath":  opts.ScriptPath,
		"scenePath":   opts.ScenePath,
		"movieOut":    opts.MovieOut,
	} {
		if err := rejectFlagArg(name, val); err != nil {
			return ToolExecResult{}, err
		}
	}
	safeExtra, err := ValidateGodotExtraArgs(opts.ExtraArgs)
	if err != nil {
		return ToolExecResult{}, err
	}
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = "import"
	}
	args := []string{"--headless", "--path", opts.ProjectPath}
	switch mode {
	case "import":
		args = append(args, "--import", "--quit")
	case "script":
		if strings.TrimSpace(opts.ScriptPath) == "" {
			return ToolExecResult{}, domain.InvalidInputError("godot script mode requires scriptPath", nil)
		}
		args = append(args, "--script", opts.ScriptPath)
	case "movie":
		if strings.TrimSpace(opts.MovieOut) == "" {
			return ToolExecResult{}, domain.InvalidInputError("godot movie mode requires movieOut", nil)
		}
		args = append(args, "--write-movie", opts.MovieOut)
		if opts.FixedFPS > 0 {
			args = append(args, "--fixed-fps", strconv.Itoa(opts.FixedFPS))
		}
		if opts.QuitAfter > 0 {
			args = append(args, "--quit-after", strconv.Itoa(opts.QuitAfter))
		}
		if strings.TrimSpace(opts.ScenePath) != "" {
			args = append(args, opts.ScenePath)
		}
	default:
		return ToolExecResult{}, domain.InvalidInputError(fmt.Sprintf("unsupported godot headless mode %q (expected: import|script|movie)", opts.Mode), nil)
	}
	args = append(args, safeExtra...)
	return runExternalTool(ctx, "godot", []string{"godot4", "godot"}, args, opts.ProjectPath, onLog)
}

// BlenderOptions configures non-interactive `blender --background` render or Python export runs.
type BlenderOptions struct {
	BlendFile    string
	PythonScript string
	RenderOutput string
	RenderFrame  int
	WorkDir      string
	ExtraArgs    []string
}

// RunBlenderBackground invokes `blender --background` non-interactively with optional script or frame render.
func RunBlenderBackground(ctx context.Context, opts BlenderOptions, onLog func(string)) (ToolExecResult, error) {
	if strings.TrimSpace(opts.BlendFile) == "" && strings.TrimSpace(opts.PythonScript) == "" {
		return ToolExecResult{}, domain.InvalidInputError("blender background requires blendFile or pythonScript", nil)
	}
	for name, val := range map[string]string{
		"blendFile":    opts.BlendFile,
		"pythonScript": opts.PythonScript,
		"renderOutput": opts.RenderOutput,
	} {
		if err := rejectFlagArg(name, val); err != nil {
			return ToolExecResult{}, err
		}
	}
	safeExtra, err := ValidateBlenderExtraArgs(opts.ExtraArgs)
	if err != nil {
		return ToolExecResult{}, err
	}
	args := []string{"--background", "--disable-autoexec"}
	args = append(args, safeExtra...)
	if strings.TrimSpace(opts.BlendFile) != "" {
		args = append(args, opts.BlendFile)
	}
	if strings.TrimSpace(opts.PythonScript) != "" {
		args = append(args, "--python", opts.PythonScript)
	}
	if strings.TrimSpace(opts.RenderOutput) != "" {
		args = append(args, "--render-output", opts.RenderOutput)
		if opts.RenderFrame > 0 {
			args = append(args, "--render-frame", strconv.Itoa(opts.RenderFrame))
		} else {
			args = append(args, "--render-frame", "1")
		}
	}
	return runExternalTool(ctx, "blender", []string{"blender"}, args, opts.WorkDir, onLog)
}

// ValidateGodotExtraArgs allowlists safe non-script boolean flags for Godot headless execution.
func ValidateGodotExtraArgs(raw []string) ([]string, error) {
	return filterAllowedFlags("godot", raw, map[string]bool{
		"--verbose":             true,
		"--quiet":               true,
		"--disable-render-loop": true,
	})
}

// ValidateBlenderExtraArgs allowlists safe non-script boolean flags for Blender background execution.
func ValidateBlenderExtraArgs(raw []string) ([]string, error) {
	return filterAllowedFlags("blender", raw, map[string]bool{
		"--factory-startup": true,
	})
}

func filterAllowedFlags(tool string, raw []string, allowed map[string]bool) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		if !allowed[trimmed] {
			return nil, domain.InvalidInputError(fmt.Sprintf("disallowed %s extraArgs value %q", tool, trimmed), nil)
		}
		out = append(out, trimmed)
	}
	return out, nil
}

func rejectFlagArg(field, raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	if strings.HasPrefix(trimmed, "-") {
		return domain.InvalidInputError(fmt.Sprintf("%s must not start with '-': %q", field, trimmed), nil)
	}
	if strings.ContainsRune(trimmed, '\x00') {
		return domain.InvalidInputError(fmt.Sprintf("%s contains invalid NUL byte", field), nil)
	}
	return nil
}

func runExternalTool(
	ctx context.Context,
	toolName string,
	candidates []string,
	args []string,
	workDir string,
	onLog func(string),
) (ToolExecResult, error) {
	exe, err := resolveToolBinary(toolName, candidates)
	if err != nil {
		return ToolExecResult{}, err
	}

	execCtx := ctx
	var cancel context.CancelFunc
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		execCtx, cancel = context.WithTimeout(ctx, defaultToolExecTimeout)
		defer cancel()
	}

	execHookMu.RLock()
	cmdFn := execHook.CommandFunc
	execHookMu.RUnlock()

	var cmd *exec.Cmd
	if cmdFn != nil {
		cmd = cmdFn(execCtx, exe, args...)
	} else {
		cmd = exec.CommandContext(execCtx, exe, args...)
	}
	if strings.TrimSpace(workDir) != "" {
		cmd.Dir = workDir
	}
	if cmd.Env == nil {
		cmd.Env = plugin.ScrubEnv(os.Environ())
	} else {
		cmd.Env = plugin.ScrubEnv(cmd.Env)
	}

	procGuard := newToolSubprocessGuard(cmd)
	defer procGuard.Close()

	var stdoutBuf, stderrBuf boundedLogBuffer
	stdoutBuf.limit = maxToolOutputBytes
	stderrBuf.limit = maxToolOutputBytes

	stdoutW := newToolLineWriter(&stdoutBuf, "stdout", onLog)
	stderrW := newToolLineWriter(&stderrBuf, "stderr", onLog)
	cmd.Stdout = stdoutW
	cmd.Stderr = stderrW

	start := time.Now()
	if err := cmd.Start(); err != nil {
		return ToolExecResult{}, fmt.Errorf("start %s: %w", toolName, err)
	}
	procGuard.Attach(cmd)

	waitErr := cmd.Wait()
	stdoutW.Flush()
	stderrW.Flush()

	res := ToolExecResult{
		Tool:       toolName,
		Executable: exe,
		Args:       append([]string(nil), args...),
		ExitCode:   0,
		Stdout:     strings.TrimSpace(stdoutBuf.String()),
		Stderr:     strings.TrimSpace(stderrBuf.String()),
		DurationMs: time.Since(start).Milliseconds(),
	}
	if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			res.ExitCode = exitErr.ExitCode()
		} else {
			res.ExitCode = -1
		}
		return res, fmt.Errorf("%s exited with code %d: %w", toolName, res.ExitCode, waitErr)
	}
	return res, nil
}
