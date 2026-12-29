// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/cli"
	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/domain/palette"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
)

func TestCLIFlagParseErrorsNotSwallowedAndAuditExitCode(t *testing.T) {
	ctx := context.Background()
	st, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer func() { _ = st.Close() }()

	application := app.New(app.Config{
		Build: app.BuildInfo{Version: "v0.5.0-test"},
		Paths: daemon.ResolvePaths(t.TempDir(), t.TempDir()),
		Store: st,
	})

	// 1. Unknown flag must report the flag parse error instead of "requires <id>".
	var stdout, stderr bytes.Buffer
	rt := &cli.Runtime{
		App:     application,
		Build:   application.Build(),
		Paths:   application.Paths(),
		Stdout:  &stdout,
		Stderr:  &stderr,
		JSONOut: true,
	}
	err = cli.DispatchCommand(ctx, rt, []string{"palette", "show", "--bogus-flag"})
	if err == nil || !strings.Contains(err.Error(), "bogus-flag") {
		t.Fatalf("expected flag parse error mentioning bogus-flag, got: %v", err)
	}

	// 2. Failing palette audit returns ExitCodeError{Code: 2}; --no-fail returns nil.
	wsDir := t.TempDir()
	if _, err := application.RegisterWorkspace(ctx, app.RegisterWorkspaceInput{
		Path: wsDir, Slug: "cli-exit", Name: "CLI Exit", Engine: "godot4", InitIfMissing: true,
	}); err != nil {
		t.Fatalf("register ws: %v", err)
	}
	badSpec := palette.SampleThemeSpec("bad-pal", "Bad Palette")
	// Force PAL002 contrast failure: identical UISurface and UIText lightness.
	badSpec.Biomes[0].Anchors.UISurface.L = 0.50
	badSpec.Biomes[0].Anchors.UIText.L = 0.50
	if _, err := application.SavePalette(ctx, "cli-exit", "bad-pal", badSpec); err != nil {
		t.Fatalf("save bad palette: %v", err)
	}

	stdout.Reset()
	stderr.Reset()
	err = cli.DispatchCommand(ctx, rt, []string{"palette", "audit", "bad-pal", "--workspace", "cli-exit"})
	var exitErr *cli.ExitCodeError
	if !errors.As(err, &exitErr) || exitErr.Code != 2 {
		t.Fatalf("expected ExitCodeError{Code: 2} on failing palette audit, got %v", err)
	}

	stdout.Reset()
	stderr.Reset()
	if err := cli.DispatchCommand(ctx, rt, []string{"palette", "audit", "bad-pal", "--workspace", "cli-exit", "--no-fail"}); err != nil {
		t.Fatalf("expected --no-fail to return nil, got %v", err)
	}
}
