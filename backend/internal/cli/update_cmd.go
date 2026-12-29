// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/selfupdate"
)

func (rt *Runtime) runUpdate(ctx context.Context, args []string) error {
	sub := ""
	rest := args
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub = args[0]
		rest = args[1:]
	}
	switch sub {
	case "check":
		return rt.runUpdateCheck(ctx, rest)
	case "apply":
		return rt.runUpdateApply(ctx, rest)
	case "":
		return rt.runUpdateShorthand(ctx, rest)
	default:
		return fmt.Errorf("unknown update subcommand %q (expected: check|apply)", sub)
	}
}

func (rt *Runtime) runUpdateCheck(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("update check", rt.JSONOut)
	chFlag := fs.String("channel", "stable", "release channel: stable|beta")
	refreshFlag := fs.Bool("refresh", false, "bypass cached update metadata and query upstream")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	res, err := rt.execUpdateCheck(ctx, *chFlag, *refreshFlag)
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, res)
	}
	return printUpdateResult(rt.Stdout, res)
}

func (rt *Runtime) runUpdateApply(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("update apply", rt.JSONOut)
	chFlag := fs.String("channel", "stable", "release channel: stable|beta")
	verFlag := fs.String("version", "", "explicit version tag")
	forceFlag := fs.Bool("force", false, "overwrite dev build")
	restartFlag := fs.Bool("restart-daemon", true, "restart running daemon after swap")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	res, err := rt.execUpdateApply(ctx, *chFlag, *verFlag, *forceFlag, *restartFlag)
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, res)
	}
	return printUpdateResult(rt.Stdout, res)
}

func (rt *Runtime) runUpdateShorthand(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("update", rt.JSONOut)
	checkFlag := fs.Bool("check", false, "check for updates without downloading or replacing")
	refreshFlag := fs.Bool("refresh", false, "bypass cached update metadata when used with --check")
	chFlag := fs.String("channel", "stable", "release channel: stable|beta")
	verFlag := fs.String("version", "", "explicit version tag")
	forceFlag := fs.Bool("force", false, "overwrite dev build")
	restartFlag := fs.Bool("restart-daemon", true, "restart running daemon after swap")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	var res selfupdate.Result
	var err error
	if *checkFlag {
		res, err = rt.execUpdateCheck(ctx, *chFlag, *refreshFlag)
	} else {
		res, err = rt.execUpdateApply(ctx, *chFlag, *verFlag, *forceFlag, *restartFlag)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, res)
	}
	return printUpdateResult(rt.Stdout, res)
}

func (rt *Runtime) execUpdateCheck(ctx context.Context, channel string, refresh bool) (selfupdate.Result, error) {
	if rt.Remote != nil {
		q := url.Values{}
		if channel != "" {
			q.Set("channel", channel)
		}
		if refresh {
			q.Set("refresh", "true")
		}
		ep := "/api/v1/system/update"
		if enc := q.Encode(); enc != "" {
			ep += "?" + enc
		}
		var res selfupdate.Result
		err := rt.Remote.DecodeJSON(ctx, http.MethodGet, ep, nil, &res)
		return res, err
	}
	return rt.App.CheckUpdate(ctx, channel, refresh)
}

func (rt *Runtime) execUpdateApply(ctx context.Context, channel, targetVersion string, force, restart bool) (selfupdate.Result, error) {
	if rt.Remote != nil {
		var res selfupdate.Result
		err := rt.Remote.DecodeJSON(ctx, http.MethodPost, "/api/v1/system/update/apply", map[string]any{
			"channel":       channel,
			"targetVersion": targetVersion,
			"force":         force,
			"restartDaemon": restart,
		}, &res)
		return res, err
	}
	return rt.App.ApplyUpdate(ctx, app.ApplyUpdateInput{
		Channel:       channel,
		TargetVersion: targetVersion,
		Force:         force,
		RestartDaemon: restart,
	})
}

func printUpdateResult(w io.Writer, res selfupdate.Result) error {
	if _, err := fmt.Fprintln(w, res.Message); err != nil {
		return err
	}
	if errMsg := strings.TrimSpace(res.CheckError); errMsg != "" {
		if _, err := fmt.Fprintf(w, "Warning: update check error: %s\n", errMsg); err != nil {
			return err
		}
	}
	return nil
}
