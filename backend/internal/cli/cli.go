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
	DataDir      string
	StateDir     string
	ServerURL    string
	Token        string
	ReviewStore  string
	PreviewStore string
	JSONOut      bool
}

// DaemonRunOptions configures foreground Studio daemon execution.
type DaemonRunOptions struct {
	Host    string
	Port    int
	Paths   daemon.Paths
	WaitPID int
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
	case "plugins":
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
	case "audio":
		return rt.runAudio(ctx, rest)
	case "portrait":
		return rt.runPortrait(ctx, rest)
	case "vfx":
		return rt.runVfx(ctx, rest)
	case "trailer":
		return rt.runTrailer(ctx, rest)
	case "review":
		return rt.runReview(ctx, rest)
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
	wsArg, forwardedArgs, err := extractWorkspaceFlag(args)
	if err != nil {
		return err
	}
	plugins := rt.App.ListPlugins(ctx, wsArg)
	matched, ok := findPluginByName(plugins, name)
	if !ok {
		return fmt.Errorf("unknown command %q (run `gforge --help`)", name)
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

func extractWorkspaceFlag(args []string) (string, []string, error) {
	var ws string
	remaining := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			remaining = append(remaining, args[i:]...)
			break
		}
		if arg == "--workspace" {
			if i+1 >= len(args) {
				return "", nil, errors.New("--workspace requires a value")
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
	return ws, remaining, nil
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
  doctor       Probe installed external game tools and plugins
  plugins      List discovered external gforge-<name> plugins
  workspace    Manage registered workspaces and checkouts (list|register|show|remove|checkouts|switch-checkout)
  delivery     Manage clickable Studio delivery links (list|create)
  palette      Multi-biome color pipeline (list|show|extract|save|audit|export|sample|feedback-get|feedback-set)
  ui           Procedural 9-slice UI chrome pipeline (list|show|sample|save|audit|export)
  sprite       2D sprite & spritesheet pipeline (list|show|sample|import|adjust|mirror-row|audit|process|spritesheet|double-bg-matte|splice-row|audit-layers|audit-walk|run-recipe)
  audio        Procedural & sample audio pipeline (list|show|sample|save|audit|export|render)
  portrait     Layered live portrait rig QA pipeline (list|show|sample|save|audit)
  vfx          2D VFX craft preview QA pipeline (list|show|sample|audit)
  trailer      Game trailer deliverable QA & contact-sheet pipeline (list|show|sample|audit|contact-sheet)
  review       Unified cross-domain asset review queue (inbox|list|summary|set|batch|sync|export)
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
	rest := args
	for len(rest) > 0 {
		arg := rest[0]
		switch {
		case arg == "--json":
			opts.JSONOut = true
			rest = rest[1:]
		case arg == "--data-dir":
			if len(rest) < 2 {
				return opts, nil, errors.New("--data-dir requires a value")
			}
			opts.DataDir = rest[1]
			rest = rest[2:]
		case strings.HasPrefix(arg, "--data-dir="):
			opts.DataDir = strings.TrimPrefix(arg, "--data-dir=")
			rest = rest[1:]
		case arg == "--state-dir":
			if len(rest) < 2 {
				return opts, nil, errors.New("--state-dir requires a value")
			}
			opts.StateDir = rest[1]
			rest = rest[2:]
		case strings.HasPrefix(arg, "--state-dir="):
			opts.StateDir = strings.TrimPrefix(arg, "--state-dir=")
			rest = rest[1:]
		case arg == "--server":
			if len(rest) < 2 {
				return opts, nil, errors.New("--server requires a value")
			}
			opts.ServerURL = rest[1]
			rest = rest[2:]
		case strings.HasPrefix(arg, "--server="):
			opts.ServerURL = strings.TrimPrefix(arg, "--server=")
			rest = rest[1:]
		case arg == "--token":
			if len(rest) < 2 {
				return opts, nil, errors.New("--token requires a value")
			}
			opts.Token = rest[1]
			rest = rest[2:]
		case strings.HasPrefix(arg, "--token="):
			opts.Token = strings.TrimPrefix(arg, "--token=")
			rest = rest[1:]
		case arg == "--review-store":
			if len(rest) < 2 {
				return opts, nil, errors.New("--review-store requires a value")
			}
			opts.ReviewStore = rest[1]
			rest = rest[2:]
		case strings.HasPrefix(arg, "--review-store="):
			opts.ReviewStore = strings.TrimPrefix(arg, "--review-store=")
			rest = rest[1:]
		case arg == "--preview-store":
			if len(rest) < 2 {
				return opts, nil, errors.New("--preview-store requires a value")
			}
			opts.PreviewStore = rest[1]
			rest = rest[2:]
		case strings.HasPrefix(arg, "--preview-store="):
			opts.PreviewStore = strings.TrimPrefix(arg, "--preview-store=")
			rest = rest[1:]
		default:
			return opts, rest, nil
		}
	}
	return opts, rest, nil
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
