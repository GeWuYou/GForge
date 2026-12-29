// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/GeWuYou/GForge/internal/app"
)

func (rt *Runtime) runPack(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("pack requires a subcommand: export|import|merge")
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "export":
		return rt.runPackExport(ctx, rest)
	case "import":
		return rt.runPackMergeOrImport(ctx, rest, false)
	case "merge":
		return rt.runPackMergeOrImport(ctx, rest, true)
	default:
		return fmt.Errorf("unknown pack subcommand %q (expected: export|import|merge)", sub)
	}
}

func (rt *Runtime) runPackExport(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("pack export", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	outFlag := fs.String("out", "", "relative output .gforge-pack.zip path")
	domFlag := fs.String("domain", "", "optional domain filter")
	blobsFlag := fs.Bool("include-blobs", true, "include referenced preview blobs in pack")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var res app.ExportPackResult
	var err error
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%s/packs/export", url.PathEscape(ws)), map[string]any{
			"outPath":      *outFlag,
			"domain":       *domFlag,
			"includeBlobs": *blobsFlag,
		}, &res)
	} else {
		res, err = rt.App.ExportReviewPack(ctx, ws, app.ExportPackInput{
			OutPath:      *outFlag,
			Domain:       *domFlag,
			IncludeBlobs: *blobsFlag,
		})
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, res)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Exported review pack -> %s (%d reviews, %d threads, %d blobs)\n",
		res.OutPath, res.Manifest.ReviewCount, res.Manifest.ThreadCount, res.Manifest.BlobCount)
	return err
}

func (rt *Runtime) runPackMergeOrImport(ctx context.Context, args []string, isMerge bool) error {
	name := "pack import"
	if isMerge {
		name = "pack merge"
	}
	fs, jsonFlag := newFlagSet(name, rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	fileFlag := fs.String("file", "", "path to .gforge-pack.zip")
	stratFlag := fs.String("strategy", "strictest", "3-way merge conflict strategy: strictest|incoming|local")
	pos, err := splitFlagsAndPositionals(fs, args)
	if err != nil {
		return err
	}
	packFile := *fileFlag
	if packFile == "" && len(pos) > 0 {
		packFile = pos[0]
	}
	if packFile == "" {
		return fmt.Errorf("%s requires <pack.gforge-pack.zip>", name)
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var res app.MergePackResult
	if rt.Remote != nil {
		ep := "import"
		if isMerge {
			ep = "merge"
		}
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%s/packs/%s", url.PathEscape(ws), ep), map[string]any{
			"file":     packFile,
			"strategy": *stratFlag,
		}, &res)
	} else if isMerge {
		res, err = rt.App.MergeReviewPack(ctx, ws, packFile, *stratFlag)
	} else {
		res, err = rt.App.ImportReviewPack(ctx, ws, packFile)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, res)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Pack %s complete (%s): imported=%d unchanged=%d conflicts=%d annotations=%d\n",
		name, res.Strategy, res.ReviewsImported, res.ReviewsUnchanged, len(res.Conflicts), res.AnnotationsImported)
	return err
}
