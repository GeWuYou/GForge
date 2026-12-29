// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package cli implements the English-first gforge command-line interface sharing internal/app
// directly in-process with HTTP Studio and MCP tools.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/plugin"
)

// GlobalOptions captures top-level flags parsed before subcommand dispatch.
type GlobalOptions struct {
	DataDir               string
	StateDir              string
	ServerURL             string
	Token                 string
	ReviewStore           string
	PreviewStore          string
	JSONOut               bool
	TrustWorkspacePlugins bool
}

// DaemonRunOptions configures foreground Studio daemon execution.
type DaemonRunOptions struct {
	Host           string
	Port           int
	PublicURL      string
	Paths          daemon.Paths
	WaitPID        int
	SecurityMode   string
	BearerToken    string
	AllowedOrigins []string
}

// Runtime bundles dependencies needed by CLI subcommands.
type Runtime struct {
	App          *app.App
	Build        app.BuildInfo
	Paths        daemon.Paths
	Remote       *RemoteClient
	ReviewStore  string
	PreviewStore string
	Stdout       io.Writer
	Stderr       io.Writer
	Stdin        io.Reader
	JSONOut      bool
	RunDaemon    func(ctx context.Context, opts DaemonRunOptions) error
}

// DispatchCommand routes a gforge root subcommand to its handler or an external gforge-<name> plugin.
//
//nolint:funlen // Top-level CLI subcommand dispatch table kept flat for readability and static parity inspection.
func DispatchCommand(ctx context.Context, rt *Runtime, args []string) error {
	if len(args) == 0 {
		printRootUsage(rt.Stdout)
		return nil
	}
	cmd := strings.TrimSpace(args[0])
	rest := args[1:]

	switch cmd {
	case "-h", "--help", "help":
		printRootUsage(rt.Stdout)
		return nil
	case "version", "-v", "--version":
		return rt.runVersion(rest)
	case "completion":
		return rt.runCompletion(rest)
	case "init":
		return rt.runInit(ctx, rest)
	case "register":
		return rt.runWorkspaceRegister(ctx, rest)
	case "context":
		return rt.runContext(ctx, rest)
	case "observe":
		return rt.runObserve(ctx, rest)
	case "stage":
		return rt.runStage(ctx, rest)
	case "staged":
		return rt.runStaged(ctx, rest)
	case "schema":
		return rt.runSchema(rest)
	case "doctor":
		return rt.runDoctor(ctx, rest)
	case "plugin", "plugins":
		return rt.runPlugins(ctx, rest)
	case "workspace":
		return rt.runWorkspace(ctx, rest)
	case "delivery":
		return rt.runDelivery(ctx, rest)
	case "palette":
		return rt.runPalette(ctx, rest)
	case "ui":
		return rt.runUIChrome(ctx, rest)
	case "sprite":
		return rt.runSprite(ctx, rest)
	case "texture":
		return rt.runTexture(ctx, rest)
	case "audio":
		return rt.runAudio(ctx, rest)
	case "portrait":
		return rt.runPortrait(ctx, rest)
	case "tileset":
		return rt.runTileset(ctx, rest)
	case "typography":
		return rt.runTypography(ctx, rest)
	case "vfx":
		return rt.runVfx(ctx, rest)
	case "trailer":
		return rt.runTrailer(ctx, rest)
	case "snapshot":
		return rt.runSnapshot(ctx, rest)
	case "pack":
		return rt.runPack(ctx, rest)
	case "review":
		return rt.runReview(ctx, rest)
	case "job":
		return rt.runJob(ctx, rest)
	case "ci":
		return rt.runCI(ctx, rest)
	case "build":
		return rt.runBuild(ctx, rest)
	case "cache":
		return rt.runCache(ctx, rest)
	case "recipe":
		return rt.runRecipe(ctx, rest)
	case "sbom":
		return rt.runSbom(ctx, rest)
	case "budgets":
		return rt.runBudgets(ctx, rest)
	case "engine-kit":
		return rt.runEngineKit(ctx, rest)
	case "graph":
		return rt.runGraph(ctx, rest)
	case "gc":
		return rt.runGC(ctx, rest)
	case "tag":
		return rt.runTag(ctx, rest)
	case "daemon":
		return rt.runDaemon(ctx, rest)
	case "studio":
		return rt.runStudio(ctx, rest)
	case "mcp":
		return rt.runMCP(ctx, rest)
	case "update", "upgrade", "self-update":
		return rt.runUpdate(ctx, rest)
	default:
		return rt.runExternalPlugin(ctx, cmd, rest)
	}
}

func (rt *Runtime) runVersion(args []string) error {
	fs, jsonFlag := newFlagSet("version", rt.JSONOut)
	if err := fs.Parse(args); err != nil {
		return err
	}
	payload := map[string]any{
		"version":   rt.Build.Version,
		"gitCommit": rt.Build.GitCommit,
		"buildTime": rt.Build.BuildTime,
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, payload)
	}
	_, err := fmt.Fprintf(rt.Stdout, "gforge %s (commit=%s, built=%s)\n", rt.Build.Version, rt.Build.GitCommit, rt.Build.BuildTime)
	return err
}

const maxPluginStdinBytes = 4 << 20

func (rt *Runtime) runExternalPlugin(ctx context.Context, name string, args []string) error {
	wsArg, trustWS, forwardedArgs, err := extractPluginExecFlags(args)
	if err != nil {
		return err
	}
	if trustWS {
		ctx = app.WithTrustWorkspacePlugins(ctx)
	}
	plugins := rt.App.ListPlugins(ctx, wsArg)
	matched, ok := findPluginByName(plugins, name)
	if !ok {
		return fmt.Errorf("unknown command %q (run `gforge --help`)", name)
	}
	if matched.Status == plugin.TrustStatusUntrusted {
		return fmt.Errorf("workspace plugin %q (%s) is untrusted; re-run with --trust-workspace-plugins or trust it with `gforge plugins trust %s`",
			matched.Name, matched.Executable, matched.Executable)
	}
	wsPath := resolvePluginWorkspacePath(ctx, rt.App, wsArg)
	stdinBytes, err := readPipedStdin(rt.Stdin)
	if err != nil {
		return err
	}
	stdout, stderr, code, err := plugin.Execute(ctx, matched, forwardedArgs, wsPath, stdinBytes)
	if len(stdout) > 0 {
		_, _ = rt.Stdout.Write(stdout)
	}
	if stderr != "" {
		_, _ = fmt.Fprint(rt.Stderr, stderr)
	}
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("plugin %s exited with status %d", name, code)
	}
	return nil
}

func findPluginByName(plugins []plugin.Info, name string) (plugin.Info, bool) {
	for _, p := range plugins {
		if p.Name == name {
			return p, true
		}
	}
	return plugin.Info{}, false
}

func extractPluginExecFlags(args []string) (string, bool, []string, error) {
	var ws string
	var trustWS bool
	remaining := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			remaining = append(remaining, args[i:]...)
			break
		}
		if arg == "--trust-workspace-plugins" {
			trustWS = true
			continue
		}
		if arg == "--workspace" {
			if i+1 >= len(args) {
				return "", false, nil, errors.New("--workspace requires a value")
			}
			ws = strings.TrimSpace(args[i+1])
			i++
			continue
		}
		if strings.HasPrefix(arg, "--workspace=") {
			ws = strings.TrimSpace(strings.TrimPrefix(arg, "--workspace="))
			continue
		}
		remaining = append(remaining, arg)
	}
	return ws, trustWS, remaining, nil
}

func resolvePluginWorkspacePath(ctx context.Context, application *app.App, wsArg string) string {
	trimmed := strings.TrimSpace(wsArg)
	if trimmed == "" || application == nil {
		return trimmed
	}
	if ws, err := application.ResolveWorkspace(ctx, trimmed); err == nil && strings.TrimSpace(ws.Path) != "" {
		return ws.Path
	}
	return trimmed
}

func readPipedStdin(r io.Reader) ([]byte, error) {
	if r == nil {
		return nil, nil
	}
	if f, ok := r.(*os.File); ok && isInteractiveOrUnavailableFile(f) {
		return nil, nil
	}
	data, err := io.ReadAll(io.LimitReader(r, maxPluginStdinBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read plugin stdin: %w", err)
	}
	if len(data) > maxPluginStdinBytes {
		return nil, fmt.Errorf("plugin stdin exceeds %d bytes limit", maxPluginStdinBytes)
	}
	if len(data) == 0 {
		return nil, nil
	}
	return data, nil
}

func isInteractiveOrUnavailableFile(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return true
	}
	return info.Mode()&os.ModeCharDevice != 0
}

func printRootUsage(w io.Writer) {
	_, _ = fmt.Fprint(w, `GForge — AI-native offline game development toolchain

Usage:
  gforge [--data-dir <dir>] [--state-dir <dir>] [--server <url>] [--token <tok>] [--review-store <uri>] [--preview-store <uri>] [--json] <command> [args]

Commands:
  version      Print version metadata
  init         Initialize gforge.toml in a game workspace (--detect for v2 read-only observe mode)
  register     Register a workspace/worktree with the local daemon
  context      Emit compact AI-native project snapshot, counts, active stores, and Studio URL
  observe      List read-only observed repository assets declared in gforge.toml v2
  stage        Stage candidate audio/image/media files into the pluggable preview blob store
  staged       List staged candidate preview batches
  schema       Print embedded canonical JSON Schemas on demand (e.g. workspace.v2)
  doctor       Probe installed external game tools and plugins (--fix [--apply] for safe remediation)
  plugin       Manage external gforge-<name> plugins (list|init|doctor|trust)
  workspace    Manage registered workspaces and checkouts (list|register|show|remove|checkouts|switch-checkout)
  delivery     Manage clickable Studio delivery links (list|create)
  palette      Multi-biome color pipeline (list|show|extract|save|audit|export|swap-lut|sample|delete|rename|duplicate|tag|feedback-get|feedback-set)
  ui           Procedural 9-slice UI chrome pipeline (list|show|sample|save|audit|export|delete|rename|duplicate|tag)
  sprite       2D sprite & spritesheet pipeline (list|show|sample|import|import-aseprite|meta|adjust|mirror-row|audit|export|pack|delete|rename|duplicate|tag|process|spritesheet|double-bg-matte|splice-row|audit-layers|audit-walk|run-recipe)
  texture      GPU texture compression & VRAM estimation pipeline (export --format png|webp|ktx2)
  audio        Procedural & sample audio pipeline (list|show|sample|save|audit|export|render|delete|rename|duplicate|tag)
  portrait     Layered live portrait rig QA pipeline (list|show|sample|save|audit|export|delete|rename|duplicate|tag)
  tileset      Tileset & autotile QA pipeline (list|get|sample|save|audit|export|delete|rename|duplicate|tag)
  typography   Typography & localization QA pipeline (list|get|sample|save|audit|export|import-l10n|subset|delete|rename|duplicate|tag)
  recipe       Non-destructive image transform DAG pipeline (list|get|sample|save|delete|execute)
  vfx          2D VFX craft preview QA pipeline (list|show|sample|audit|delete|rename|duplicate|tag)
  trailer      Game trailer deliverable QA & contact-sheet pipeline (list|show|sample|audit|contact-sheet|delete|rename|duplicate|tag)
  snapshot     Versioned spec snapshot history & rollback (list|create|diff|rollback)
  pack         Portable offline .gforge-pack.zip review packs (export|import|merge)
  review       Unified cross-domain asset review queue (inbox|list|summary|set|batch|annotate|reply|resolve|sync|export)
  job          Persistent async background jobs (list|get|run|cancel|watch)
  ci           Unified workspace asset CI runner (json|sarif|junit|github, exit 2 on failure)
  build        Deterministic content-addressed asset build pipeline (--dry-run|--no-cache|--target|--plan)
  cache        Content-addressed build cache & remote CAS sync (status|push|pull|prune)
  sbom         Export asset SBOM & AI-provenance manifest (export --format cyclonedx|spdx|json)
  budgets      Evaluate workspace runtime VRAM & audio-bank resource budgets (BUD001-BUD004)
  engine-kit   Export companion Godot 4 / Unity / Unreal importer & hot-reload bridge kits (list|export)
  graph        Cross-domain asset dependency graph and broken/stale/orphan diagnostics
  gc           Prune unreferenced CAS preview blobs (--dry-run default, --execute to prune)
  tag          Manage cross-domain asset tags and collections (list|set)
  daemon       Manage local Studio background daemon (start|stop|status|restart|run|logs|install-service|uninstall-service)
  studio       Ensure daemon is running and print/open a clickable Studio URL
  mcp          Run JSON-RPC 2.0 MCP server over stdio or emit client config (install-config)
  update       Check or apply verified GitHub Releases self-update (check|apply|--check|--version)
  completion   Generate shell completion script (bash|zsh|fish|powershell)
`)
}

func newFlagSet(name string, defaultJSON bool) (*flag.FlagSet, *bool) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	jsonFlag := fs.Bool("json", defaultJSON, "output machine-readable JSON")
	return fs, jsonFlag
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// ParseGlobalFlags strips leading global flags before subcommand dispatch.
func ParseGlobalFlags(args []string) (GlobalOptions, []string, error) {
	opts := GlobalOptions{
		ServerURL:    strings.TrimSpace(os.Getenv("GFORGE_URL")),
		Token:        strings.TrimSpace(os.Getenv("GFORGE_TOKEN")),
		ReviewStore:  strings.TrimSpace(os.Getenv("GFORGE_REVIEW_STORE")),
		PreviewStore: strings.TrimSpace(os.Getenv("GFORGE_PREVIEW_STORE")),
	}
	valueTargets := map[string]*string{
		"--data-dir":      &opts.DataDir,
		"--state-dir":     &opts.StateDir,
		"--server":        &opts.ServerURL,
		"--token":         &opts.Token,
		"--review-store":  &opts.ReviewStore,
		"--preview-store": &opts.PreviewStore,
	}
	rest := args
	for len(rest) > 0 {
		arg := rest[0]
		if arg == "--json" {
			opts.JSONOut = true
			rest = rest[1:]
			continue
		}
		if arg == "--trust-workspace-plugins" {
			opts.TrustWorkspacePlugins = true
			rest = rest[1:]
			continue
		}
		matched, nextRest, err := consumeGlobalValueFlag(rest, valueTargets)
		if err != nil {
			return opts, nil, err
		}
		if !matched {
			return opts, rest, nil
		}
		rest = nextRest
	}
	return opts, rest, nil
}

func consumeGlobalValueFlag(rest []string, targets map[string]*string) (bool, []string, error) {
	arg := rest[0]
	if name, val, hasEq := strings.Cut(arg, "="); hasEq {
		if dst, ok := targets[name]; ok {
			*dst = val
			return true, rest[1:], nil
		}
		return false, rest, nil
	}
	dst, ok := targets[arg]
	if !ok {
		return false, rest, nil
	}
	if len(rest) < 2 {
		return true, nil, fmt.Errorf("%s requires a value", arg)
	}
	*dst = rest[1]
	return true, rest[2:], nil
}

// ExitCodeError carries an explicit process exit code (e.g., 2 when audit gates fail).
type ExitCodeError struct {
	Code int
	Err  error
}

func (e *ExitCodeError) Error() string {
	if e.Err != nil {
		return e.Err.Error()
	}
	return fmt.Sprintf("exit status %d", e.Code)
}

func (e *ExitCodeError) Unwrap() error { return e.Err }

func auditExitError(passed, noFail bool, label string) error {
	if passed || noFail {
		return nil
	}
	return &ExitCodeError{Code: 2, Err: fmt.Errorf("%s audit failed", label)}
}

func requirePositionals(fs *flag.FlagSet, args []string, minPos int, usageErr string) ([]string, error) {
	pos, err := splitFlagsAndPositionals(fs, args)
	if err != nil {
		return nil, err
	}
	if len(pos) < minPos {
		return nil, errors.New(usageErr)
	}
	return pos, nil
}

// splitFlagsAndPositionals lets users place flags either before or after positional arguments.
func splitFlagsAndPositionals(fs *flag.FlagSet, args []string) ([]string, error) {
	var positionals []string
	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		rem := fs.Args()
		if len(rem) == 0 {
			break
		}
		positionals = append(positionals, rem[0])
		args = rem[1:]
	}
	return positionals, nil
}

func defaultWorkspaceArg(ws string) string {
	if strings.TrimSpace(ws) != "" {
		return ws
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return cwd
}
