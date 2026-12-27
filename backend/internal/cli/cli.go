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
	"github.com/GeWuYou/GForge/internal/mcpserver"
	"github.com/GeWuYou/GForge/internal/plugin"
)

// GlobalOptions captures top-level flags parsed before subcommand dispatch.
type GlobalOptions struct {
	DataDir  string
	StateDir string
	JSONOut  bool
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
	App       *app.App
	Build     app.BuildInfo
	Paths     daemon.Paths
	Stdout    io.Writer
	Stderr    io.Writer
	Stdin     io.Reader
	JSONOut   bool
	RunDaemon func(ctx context.Context, opts DaemonRunOptions) error
}

// DispatchCommand routes a gforge root subcommand to its handler or an external gforge-<name> plugin.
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

func (rt *Runtime) runMCP(ctx context.Context, _ []string) error {
	srv := mcpserver.New(rt.App)
	return srv.Serve(ctx, rt.Stdin, rt.Stdout)
}

func (rt *Runtime) runExternalPlugin(ctx context.Context, name string, args []string) error {
	plugins := rt.App.ListPlugins(ctx, "")
	for _, p := range plugins {
		if p.Name == name {
			stdout, stderr, code, err := plugin.Execute(ctx, p, args, "", nil)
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
	}
	return fmt.Errorf("unknown command %q (run `gforge --help`)", name)
}

func printRootUsage(w io.Writer) {
	_, _ = fmt.Fprint(w, `GForge — AI-native offline game development toolchain

Usage:
  gforge [--data-dir <dir>] [--state-dir <dir>] [--json] <command> [args]

Commands:
  version      Print version metadata
  init         Initialize gforge.toml in a game workspace
  doctor       Probe installed external game tools and plugins
  plugins      List discovered external gforge-<name> plugins
  workspace    Manage registered workspaces (list|register|show|remove)
  delivery     Manage clickable Studio delivery links (list|create)
  palette      Multi-biome color pipeline (list|show|extract|save|audit|export|sample|feedback-get|feedback-set)
  daemon       Manage local Studio background daemon (start|stop|status|restart|run|logs|install-service|uninstall-service)
  studio       Ensure daemon is running and print/open a clickable Studio URL
  mcp          Run JSON-RPC 2.0 MCP server over stdio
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

// ParseGlobalFlags strips leading --data-dir / --state-dir / --json flags before subcommand dispatch.
func ParseGlobalFlags(args []string) (GlobalOptions, []string, error) {
	var opts GlobalOptions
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
