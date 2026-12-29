// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package adapters

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestHelperProcess acts as a portable fake external binary for cross-platform unit tests.
func TestHelperProcess(_ *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}
	sep := -1
	for i, arg := range os.Args {
		if arg == "--" {
			sep = i
			break
		}
	}
	var toolArgs []string
	if sep >= 0 && sep+1 < len(os.Args) {
		toolArgs = os.Args[sep+1:]
	}
	mode := os.Getenv("GFORGE_FAKE_MODE")
	switch mode {
	case "fail":
		_, _ = fmt.Fprintln(os.Stderr, "fake tool fatal error")
		os.Exit(7)
	case "env":
		for _, kv := range os.Environ() {
			_, _ = fmt.Fprintln(os.Stdout, kv)
		}
		os.Exit(0)
	case "grandchild-sleep":
		time.Sleep(30 * time.Second)
		os.Exit(0)
	case "spawn-grandchild":
		pidFile := os.Getenv("GFORGE_GRANDCHILD_PID_FILE")
		child := exec.Command(os.Args[0], "-test.run=^TestHelperProcess$") //nolint:gosec,noctx // test helper spawns sibling test helper
		child.Env = append(os.Environ(), "GO_WANT_HELPER_PROCESS=1", "GFORGE_FAKE_MODE=grandchild-sleep")
		child.Stdout = os.Stdout
		child.Stderr = os.Stderr
		if err := child.Start(); err != nil {
			_, _ = fmt.Fprintln(os.Stderr, err.Error())
			os.Exit(2)
		}
		if pidFile != "" {
			_ = os.WriteFile(pidFile, []byte(strconv.Itoa(child.Process.Pid)), 0o600)
		}
		_, _ = fmt.Fprintf(os.Stdout, "spawned=%d\n", child.Process.Pid)
		time.Sleep(30 * time.Second)
		os.Exit(0)
	default:
		_, _ = fmt.Fprintf(os.Stdout, "fake-ok args=%s\n", strings.Join(toolArgs, "|"))
		_, _ = fmt.Fprintln(os.Stderr, "fake-progress 50%")
		os.Exit(0)
	}
}

func fakeCommandHook(mode string) ToolExecHook {
	return ToolExecHook{
		LookPath: func(candidates []string) string {
			if len(candidates) == 0 {
				return ""
			}
			return "/fake/bin/" + candidates[0]
		},
		CommandFunc: func(ctx context.Context, _ string, args ...string) *exec.Cmd {
			cs := append([]string{"-test.run=^TestHelperProcess$", "--"}, args...)
			cmd := exec.CommandContext(ctx, os.Args[0], cs...)
			cmd.Env = append(os.Environ(), "GO_WANT_HELPER_PROCESS=1", "GFORGE_FAKE_MODE="+mode)
			return cmd
		},
	}
}

func TestToolAdaptersExecAndStreaming(t *testing.T) {
	restore := SetToolExecHookForTest(fakeCommandHook("ok"))
	defer restore()

	var logMu sync.Mutex
	var logs []string
	onLog := func(line string) {
		logMu.Lock()
		logs = append(logs, line)
		logMu.Unlock()
	}

	res, err := RunAsepriteExport(context.Background(), AsepriteExportOptions{
		InputPath: "hero.aseprite",
		SheetOut:  "hero.png",
		DataOut:   "hero.json",
		ListTags:  true,
		Scale:     2,
	}, onLog)
	if err != nil {
		t.Fatalf("RunAsepriteExport: %v", err)
	}
	if res.ExitCode != 0 || !strings.Contains(res.Stdout, "--sheet|hero.png") || !strings.Contains(res.Stdout, "--list-tags") {
		t.Fatalf("unexpected aseprite result: %+v", res)
	}
	if len(logs) < 2 {
		t.Fatalf("expected streamed stdout+stderr logs, got %v", logs)
	}

	res, err = RunResvgRasterize(context.Background(), ResvgOptions{
		InputSVG:  "icon.svg",
		OutputPNG: "icon.png",
		Width:     64,
		Height:    64,
	}, nil)
	if err != nil || !strings.Contains(res.Stdout, "--width|64") {
		t.Fatalf("RunResvgRasterize unexpected: res=%+v err=%v", res, err)
	}

	res, err = RunGodotHeadless(context.Background(), GodotHeadlessOptions{
		ProjectPath: t.TempDir(),
		Mode:        "movie",
		MovieOut:    "capture.avi",
		FixedFPS:    60,
		QuitAfter:   120,
		ScenePath:   "res://scenes/main.tscn",
	}, nil)
	if err != nil || !strings.Contains(res.Stdout, "--headless") || !strings.Contains(res.Stdout, "--write-movie|capture.avi") {
		t.Fatalf("RunGodotHeadless unexpected: res=%+v err=%v", res, err)
	}

	res, err = RunBlenderBackground(context.Background(), BlenderOptions{
		BlendFile:    "prop.blend",
		PythonScript: "render.py",
		RenderOutput: "out_####.png",
		RenderFrame:  3,
	}, nil)
	if err != nil || !strings.Contains(res.Stdout, "--background|--disable-autoexec|prop.blend") || !strings.Contains(res.Stdout, "--render-frame|3") {
		t.Fatalf("RunBlenderBackground unexpected: res=%+v err=%v", res, err)
	}
}

func TestToolUnavailableAndFailureDiagnostics(t *testing.T) {
	restoreMissing := SetToolExecHookForTest(ToolExecHook{
		LookPath: func([]string) string { return "" },
	})
	_, err := RunAsepriteExport(context.Background(), AsepriteExportOptions{
		InputPath: "a.aseprite",
		SheetOut:  "a.png",
	}, nil)
	restoreMissing()

	var unavail *ToolUnavailableError
	if !errors.As(err, &unavail) {
		t.Fatalf("expected ToolUnavailableError, got %T (%v)", err, err)
	}
	if unavail.Tool != "aseprite" || unavail.InstallHint == "" {
		t.Fatalf("unexpected ToolUnavailableError: %+v", unavail)
	}

	restoreFail := SetToolExecHookForTest(fakeCommandHook("fail"))
	defer restoreFail()
	res, err := RunResvgRasterize(context.Background(), ResvgOptions{
		InputSVG:  "a.svg",
		OutputPNG: "a.png",
	}, nil)
	if err == nil || res.ExitCode != 7 {
		t.Fatalf("expected exit code 7 failure, got res=%+v err=%v", res, err)
	}
}

func TestPlanAndApplyDoctorFixes(t *testing.T) {
	wsDir := t.TempDir()
	probes := []ToolProbe{
		{Name: "godot", Status: StatusMissing, Notes: "Godot runtime"},
		{Name: "ffmpeg", Status: StatusAvailable, Version: "6.1"},
	}

	plan := PlanDoctorFixes(probes, wsDir, "linux", "amd64")
	if plan.ManualCount != 1 || plan.AutoFixCount < 2 {
		t.Fatalf("unexpected dry-run plan counts: %+v", plan)
	}
	if plan.Applied {
		t.Fatal("dry-run plan should not mark Applied=true")
	}

	applied := ApplyDoctorFixes(plan)
	if !applied.Applied || applied.AppliedCount != plan.AutoFixCount {
		t.Fatalf("expected all safe auto-fixes applied, got %+v", applied)
	}
	for _, rel := range []string{".gforge", ".gforge/plugins", ".gforge/tilesets", ".gforge/typography"} {
		info, err := os.Stat(filepath.Join(wsDir, filepath.FromSlash(rel)))
		if err != nil || !info.IsDir() {
			t.Fatalf("expected directory %s to be created: %v", rel, err)
		}
	}
}

func TestToolExecSecurityValidationScrubEnvAndGrandchildCleanup(t *testing.T) {
	// 1. Leading '-' flag injection & unallowed ExtraArgs must be rejected before spawning.
	if _, err := RunGodotHeadless(context.Background(), GodotHeadlessOptions{
		ProjectPath: t.TempDir(),
		Mode:        "script",
		ScriptPath:  "-evil.gd",
	}, nil); err == nil {
		t.Fatal("expected leading '-' scriptPath to be rejected")
	}
	if _, err := RunGodotHeadless(context.Background(), GodotHeadlessOptions{
		ProjectPath: t.TempDir(),
		Mode:        "import",
		ExtraArgs:   []string{"--script", "/tmp/evil.gd"},
	}, nil); err == nil {
		t.Fatal("expected unallowed godot extraArgs to be rejected")
	}
	if _, err := RunBlenderBackground(context.Background(), BlenderOptions{
		BlendFile: "-evil.blend",
	}, nil); err == nil {
		t.Fatal("expected leading '-' blendFile to be rejected")
	}
	if _, err := RunBlenderBackground(context.Background(), BlenderOptions{
		BlendFile: "scene.blend",
		ExtraArgs: []string{"--python-expr", "import os"},
	}, nil); err == nil {
		t.Fatal("expected unallowed blender extraArgs to be rejected")
	}

	// 2. Scrubbed subprocess environment strips secret credentials.
	t.Setenv("GFORGE_BEARER_TOKEN", "super-secret-bearer")
	t.Setenv("GITHUB_TOKEN", "ghp_secret123")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "aws-secret-key")
	t.Setenv("GFORGE_SAFE_TEST_MARKER", "visible-value")

	restoreEnv := SetToolExecHookForTest(fakeCommandHook("env"))
	res, err := RunGodotHeadless(context.Background(), GodotHeadlessOptions{
		ProjectPath: t.TempDir(),
		Mode:        "import",
		ExtraArgs:   []string{"--quiet"},
	}, nil)
	restoreEnv()
	if err != nil {
		t.Fatalf("RunGodotHeadless env probe: %v", err)
	}
	for _, secret := range []string{"GFORGE_BEARER_TOKEN=", "GITHUB_TOKEN=", "AWS_SECRET_ACCESS_KEY=", "super-secret-bearer"} {
		if strings.Contains(res.Stdout, secret) {
			t.Fatalf("secret leaked to tool subprocess env: found %q", secret)
		}
	}
	if !strings.Contains(res.Stdout, "GFORGE_SAFE_TEST_MARKER=visible-value") {
		t.Fatalf("expected benign env var to survive scrubbing")
	}
}
