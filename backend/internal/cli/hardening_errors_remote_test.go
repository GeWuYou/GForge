// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/cli"
	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/mcpserver"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/router"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
)

func TestRemoteClientURLHardening(t *testing.T) {
	allowed := []string{
		"http://localhost:4173",
		"http://127.0.0.1:4173",
		"http://[::1]:4173",
		"https://gforge.example.com",
		"https://192.168.1.50:8443/",
	}
	for _, raw := range allowed {
		if _, err := cli.ValidateRemoteServerURL(raw); err != nil {
			t.Errorf("expected %q to be allowed, got error: %v", raw, err)
		}
	}

	rejected := []string{
		"",
		"not-a-url",
		"ftp://127.0.0.1:4173",
		"http://gforge.example.com",
		"http://192.168.1.10:4173",
		"http://0.0.0.0:4173",
		"http://10.0.0.5:4173",
	}
	for _, raw := range rejected {
		rc := cli.NewRemoteClient(raw, "secret")
		if err := rc.Validate(); !errors.Is(err, domain.ErrInvalidInput) {
			t.Errorf("Validate(%q) = %v, want domain.ErrInvalidInput", raw, err)
		}
		if _, err := rc.DoJSON(context.Background(), http.MethodGet, "/api/v1/doctor", nil); !errors.Is(err, domain.ErrInvalidInput) {
			t.Errorf("DoJSON(%q) = %v, want domain.ErrInvalidInput", raw, err)
		}
	}
}

func TestRemoteClientRedirectHardening(t *testing.T) {
	ctx := context.Background()

	// 1. HTTPS -> HTTP protocol downgrade MUST be rejected.
	plainTarget := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer plainTarget.Close()

	tlsRedirector := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plainTarget.URL+"/api/v1/doctor", http.StatusFound)
	}))
	defer tlsRedirector.Close()

	rcTLS := cli.NewRemoteClient(tlsRedirector.URL, "super-secret")
	rcTLS.HTTP.Transport = tlsRedirector.Client().Transport
	_, err := rcTLS.DoJSON(ctx, http.MethodGet, "/api/v1/doctor", nil)
	if err == nil || !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected HTTPS->HTTP redirect downgrade to fail with ErrInvalidInput, got: %v", err)
	}

	// 2. Cross-origin redirect MUST strip Authorization header.
	var seenAuthOnOtherOrigin string
	otherOrigin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuthOnOtherOrigin = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer otherOrigin.Close()

	sameOriginRedirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect-cross" {
			http.Redirect(w, r, otherOrigin.URL+"/target", http.StatusFound)
			return
		}
		if r.URL.Path == "/redirect-same" {
			http.Redirect(w, r, "/final", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"auth":"` + r.Header.Get("Authorization") + `"}`))
	}))
	defer sameOriginRedirector.Close()

	rcLoop := cli.NewRemoteClient(sameOriginRedirector.URL, "secret-tok")
	if _, err := rcLoop.DoJSON(ctx, http.MethodGet, "/redirect-cross", nil); err != nil {
		t.Fatalf("cross-origin loopback redirect failed unexpectedly: %v", err)
	}
	if seenAuthOnOtherOrigin != "" {
		t.Fatalf("expected Authorization header to be stripped on cross-origin redirect, got %q", seenAuthOnOtherOrigin)
	}

	// 3. Same-origin redirect keeps Authorization header.
	rawSame, err := rcLoop.DoJSON(ctx, http.MethodGet, "/redirect-same", nil)
	if err != nil {
		t.Fatalf("same-origin redirect failed: %v", err)
	}
	if !strings.Contains(string(rawSame), "Bearer secret-tok") {
		t.Fatalf("expected Authorization header retained on same-origin redirect, got %s", string(rawSame))
	}
}

func TestCLIHasJSONFlagAndStructuredErrorsWithExitCodes(t *testing.T) {
	if !cli.HasJSONFlag([]string{"--json", "palette", "show", "missing"}) {
		t.Fatal("expected global --json to be detected")
	}
	if !cli.HasJSONFlag([]string{"palette", "show", "missing", "--json"}) {
		t.Fatal("expected subcommand --json to be detected")
	}
	if !cli.HasJSONFlag([]string{"palette", "show", "--json=true", "missing"}) {
		t.Fatal("expected --json=true to be detected")
	}
	if cli.HasJSONFlag([]string{"--json", "palette", "show", "--json=false"}) {
		t.Fatal("expected explicit --json=false override to disable JSON output")
	}
	if cli.HasJSONFlag([]string{"palette", "show", "--", "--json"}) {
		t.Fatal("expected --json after -- terminator to be ignored")
	}

	cases := []struct {
		name       string
		err        error
		wantExit   int
		wantCode   string
		wantStatus int
	}{
		{
			name:       "gate_failed_exit_2",
			err:        &cli.ExitCodeError{Code: 2, Err: errors.New("ci audit failed")},
			wantExit:   cli.ExitCodeGateFailed,
			wantCode:   "gate_failed",
			wantStatus: http.StatusUnprocessableEntity,
		},
		{
			name:       "invalid_input_exit_3",
			err:        domain.InvalidInputError("bad cluster count", nil),
			wantExit:   cli.ExitCodeInvalidInput,
			wantCode:   "invalid_input",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "schema_invalid_exit_3",
			err:        domain.SchemaValidationError("biome-theme.v1 schema validation failed", errors.New("missing biomes")),
			wantExit:   cli.ExitCodeInvalidInput,
			wantCode:   "schema_invalid",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "not_found_exit_4",
			err:        domain.NotFoundError("palette missing not found", nil),
			wantExit:   cli.ExitCodeNotFound,
			wantCode:   "not_found",
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "conflict_exit_5",
			err:        domain.ConflictError("slug already exists", nil),
			wantExit:   cli.ExitCodeConflict,
			wantCode:   "conflict",
			wantStatus: http.StatusConflict,
		},
		{
			name:       "remote_401_exit_6",
			err:        &cli.RemoteAPIError{Code: "unauthorized", Message: "missing bearer token", HTTPStatus: http.StatusUnauthorized},
			wantExit:   cli.ExitCodeAuth,
			wantCode:   "unauthorized",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "remote_403_exit_6",
			err:        &cli.RemoteAPIError{Code: "forbidden_origin", Message: "origin denied", HTTPStatus: http.StatusForbidden},
			wantExit:   cli.ExitCodeAuth,
			wantCode:   "forbidden_origin",
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "generic_exit_1",
			err:        errors.New("disk full"),
			wantExit:   cli.ExitCodeGeneric,
			wantCode:   "internal_error",
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			gotExit := cli.WriteError(&buf, tc.err, true)
			if gotExit != tc.wantExit {
				t.Fatalf("exit code = %d, want %d", gotExit, tc.wantExit)
			}
			var se cli.StructuredError
			if err := json.Unmarshal(buf.Bytes(), &se); err != nil {
				t.Fatalf("expected valid JSON error payload, got %q: %v", buf.String(), err)
			}
			if se.Code != tc.wantCode || se.HTTPStatus != tc.wantStatus || strings.TrimSpace(se.Message) == "" {
				t.Fatalf("got structured error %+v, want code=%q httpStatus=%d non-empty message", se, tc.wantCode, tc.wantStatus)
			}
		})
	}
}

func TestRemoteClientPreservesStructuredAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"code":"not_found","message":"workspace ghost not found"}`))
	}))
	defer srv.Close()

	rc := cli.NewRemoteClient(srv.URL, "")
	_, err := rc.DoJSON(context.Background(), http.MethodGet, "/api/v1/workspaces/ghost", nil)
	var apiErr *cli.RemoteAPIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *cli.RemoteAPIError, got %T (%v)", err, err)
	}
	if apiErr.Code != "not_found" || apiErr.Message != "workspace ghost not found" || apiErr.HTTPStatus != http.StatusNotFound {
		t.Fatalf("unexpected RemoteAPIError: %+v", apiErr)
	}
	se, exitCode := cli.ClassifyError(err)
	if exitCode != cli.ExitCodeNotFound || se.Code != "not_found" || se.HTTPStatus != http.StatusNotFound {
		t.Fatalf("unexpected ClassifyError result: %+v exit=%d", se, exitCode)
	}
}

func TestCLIRemoteSpriteAndPaletteExtract(t *testing.T) {
	ctx := context.Background()
	st, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	broker := realtime.NewBroker(realtime.WithCoalesceWindow(10 * time.Millisecond))
	t.Cleanup(broker.Close)

	application := app.New(app.Config{
		Build:    app.BuildInfo{Version: "v0.13.0-remote"},
		Paths:    daemon.ResolvePaths(t.TempDir(), t.TempDir()),
		Store:    st,
		Broker:   broker,
		InDaemon: true,
	})
	t.Cleanup(application.Close)

	wsDir := t.TempDir()
	if _, err := application.RegisterWorkspace(ctx, app.RegisterWorkspaceInput{
		Path: wsDir, Slug: "rem-art", Name: "Remote Art", Engine: "godot4", InitIfMissing: true,
	}); err != nil {
		t.Fatalf("register workspace: %v", err)
	}

	const tok = "wave2-remote-token"
	sec := router.SecurityPolicy{
		Mode:           router.SecurityModeBearer,
		BearerToken:    tok,
		AllowedOrigins: []string{"https://studio.example.com"},
	}
	ts := httptest.NewServer(router.New(router.Options{
		App:      application,
		Broker:   broker,
		MCP:      mcpserver.New(application),
		Security: &sec,
	}))
	t.Cleanup(ts.Close)

	runRemote := func(args ...string) (string, error) {
		var stdout, stderr bytes.Buffer
		rt := &cli.Runtime{
			Build:  app.BuildInfo{Version: "v0.13.0-cli"},
			Remote: cli.NewRemoteClient(ts.URL, tok),
			Stdout: &stdout,
			Stderr: &stderr,
		}
		err := cli.DispatchCommand(ctx, rt, args)
		return stdout.String(), err
	}

	// Create a local PNG outside wsDir to exercise base64 remote upload.
	localDir := t.TempDir()
	localPNG := filepath.Join(localDir, "meadow_ref.png")
	writeSolidPatternPNG(t, localPNG)

	// 1. Remote sprite import (mode=sample), adjust, mirror-row.
	impOut, err := runRemote("sprite", "import", "--workspace", "rem-art", "--id", "hero", "--mode", "sample", "--json")
	if err != nil {
		t.Fatalf("remote sprite import sample: %v", err)
	}
	type remoteSpriteJSON struct {
		ID     string `json:"id"`
		SHA256 string `json:"sha256"`
		Meta   struct {
			Cols       int   `json:"cols"`
			Rows       int   `json:"rows"`
			CellWidth  int   `json:"cellWidth"`
			CellHeight int   `json:"cellHeight"`
			RowFrames  []int `json:"rowFrames"`
		} `json:"meta"`
	}
	var spDetail remoteSpriteJSON
	if err := json.Unmarshal([]byte(impOut), &spDetail); err != nil || spDetail.ID != "hero" || spDetail.Meta.CellWidth <= 0 || spDetail.Meta.CellHeight <= 0 {
		t.Fatalf("unexpected remote sprite import output: %s (err=%v)", impOut, err)
	}
	origRows := spDetail.Meta.Rows
	origSHA := spDetail.SHA256

	adjOut, err := runRemote("sprite", "adjust", "--workspace", "rem-art", "hero", "--offsets", `{"0:0":[1,-1]}`, "--exclude", "0:3", "--bleed", "1", "--json")
	if err != nil {
		t.Fatalf("remote sprite adjust: %v", err)
	}
	var adjusted remoteSpriteJSON
	if err := json.Unmarshal([]byte(adjOut), &adjusted); err != nil || adjusted.SHA256 == origSHA || len(adjusted.Meta.RowFrames) == 0 || adjusted.Meta.RowFrames[0] != 3 {
		t.Fatalf("expected adjusted sprite with new sha256 and rowFrames[0]=3, got: %s (err=%v)", adjOut, err)
	}

	mirOut, err := runRemote("sprite", "mirror-row", "--workspace", "rem-art", "hero", "--source-row", "0", "--target-name", "idle_left", "--flip", "horizontal", "--json")
	if err != nil {
		t.Fatalf("remote sprite mirror-row: %v", err)
	}
	var mirrored remoteSpriteJSON
	if err := json.Unmarshal([]byte(mirOut), &mirrored); err != nil || mirrored.Meta.Rows != origRows+1 {
		t.Fatalf("expected mirrored rows=%d, got %d (raw=%s err=%v)", origRows+1, mirrored.Meta.Rows, mirOut, err)
	}

	// 2. Remote sprite import from local PNG file outside remote workspace (uploaded via dataBase64).
	rawImpOut, err := runRemote("sprite", "import", "--workspace", "rem-art", "--id", "prop-icon", "--mode", "raw", "--input", localPNG, "--json")
	if err != nil {
		t.Fatalf("remote sprite import raw local png: %v", err)
	}
	if !strings.Contains(rawImpOut, `"prop-icon"`) {
		t.Fatalf("unexpected raw import response: %s", rawImpOut)
	}

	// 3. Missing host-absolute path fails cleanly with invalid_input instead of leaking host paths.
	missingAbs := filepath.Join(localDir, "does-not-exist.png")
	if _, err := runRemote("sprite", "import", "--workspace", "rem-art", "--id", "bad", "--mode", "raw", "--input", missingAbs, "--json"); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for missing host-absolute sprite input, got %v", err)
	}

	// 4. Remote palette extract from local PNG with --save.
	extOut, err := runRemote("palette", "extract", "--workspace", "rem-art", "--palette-id", "extracted-meadow", "--save", localPNG, "--json")
	if err != nil {
		t.Fatalf("remote palette extract --save: %v", err)
	}
	var extRes app.ExtractPaletteResult
	if err := json.Unmarshal([]byte(extOut), &extRes); err != nil || extRes.SuggestedSpec.ID != "extracted-meadow" || len(extRes.Results) != 1 {
		t.Fatalf("unexpected remote palette extract result: %s (err=%v)", extOut, err)
	}
	// Verify --save actually persisted remotely.
	showOut, err := runRemote("palette", "show", "--workspace", "rem-art", "extracted-meadow", "--json")
	if err != nil || !strings.Contains(showOut, `"extracted-meadow"`) {
		t.Fatalf("expected extracted-meadow persisted remotely, got out=%s err=%v", showOut, err)
	}
	if _, err := runRemote("palette", "extract", "--workspace", "rem-art", missingAbs, "--json"); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for missing host-absolute palette extract input, got %v", err)
	}
}

func writeSolidPatternPNG(t *testing.T, outPath string) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	paletteColors := []color.NRGBA{
		{R: 48, G: 132, B: 84, A: 255},
		{R: 120, G: 188, B: 96, A: 255},
		{R: 235, G: 198, B: 92, A: 255},
		{R: 32, G: 44, B: 68, A: 255},
	}
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			c := paletteColors[(x/8+y/8)%len(paletteColors)]
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode test png: %v", err)
	}
	if err := os.WriteFile(outPath, buf.Bytes(), 0o600); err != nil {
		t.Fatalf("write test png: %v", err)
	}
}
