// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/store"
)

func (rt *Runtime) runLabDelete(ctx context.Context, domainName string, args []string) error {
	fs, jsonFlag := newFlagSet(domainName+" delete", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	pos, err := requirePositionals(fs, args, 1, domainName+" delete requires <id>")
	if err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	id := pos[0]

	if rt.Remote != nil {
		ep, pErr := remoteLabDeletePath(ws, domainName, id)
		if pErr != nil {
			return pErr
		}
		if _, err := rt.Remote.DoJSON(ctx, http.MethodDelete, ep, nil); err != nil {
			return err
		}
	} else {
		switch domainName {
		case "palette":
			err = rt.App.DeletePalette(ctx, ws, id)
		case "uichrome":
			err = rt.App.DeleteUIChrome(ctx, ws, id)
		case "sprite":
			err = rt.App.DeleteSprite(ctx, ws, id)
		case "audio":
			err = rt.App.DeleteAudioPack(ctx, ws, id)
		case "portrait":
			err = rt.App.DeletePortrait(ctx, ws, id)
		case "vfx":
			err = rt.App.DeleteVfxManifest(ctx, ws, id)
		case "trailer":
			err = rt.App.DeleteTrailerManifest(ctx, ws, id)
		default:
			return fmt.Errorf("unsupported delete domain %q", domainName)
		}
		if err != nil {
			return err
		}
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"deleted": true, "domain": domainName, "id": id})
	}
	_, err = fmt.Fprintf(rt.Stdout, "Deleted %s %s.\n", domainName, id)
	return err
}

func remoteLabDeletePath(ws, domainName, id string) (string, error) {
	w := url.PathEscape(ws)
	i := url.PathEscape(id)
	switch domainName {
	case "palette":
		return fmt.Sprintf("/api/v1/workspaces/%s/palettes/%s", w, i), nil
	case "uichrome":
		return fmt.Sprintf("/api/v1/workspaces/%s/ui-chrome/%s", w, i), nil
	case "sprite":
		return fmt.Sprintf("/api/v1/workspaces/%s/sprites/%s", w, i), nil
	case "audio":
		return fmt.Sprintf("/api/v1/workspaces/%s/audio/%s", w, i), nil
	case "portrait":
		return fmt.Sprintf("/api/v1/workspaces/%s/portraits/%s", w, i), nil
	case "vfx":
		return fmt.Sprintf("/api/v1/workspaces/%s/media-qa/vfx/%s", w, i), nil
	case "trailer":
		return fmt.Sprintf("/api/v1/workspaces/%s/media-qa/trailers/%s", w, i), nil
	default:
		return "", fmt.Errorf("unsupported delete domain %q", domainName)
	}
}

func (rt *Runtime) runLabRename(ctx context.Context, domainName string, args []string) error {
	return rt.runLabMutate(ctx, domainName, "rename", args)
}

func (rt *Runtime) runLabDuplicate(ctx context.Context, domainName string, args []string) error {
	return rt.runLabMutate(ctx, domainName, "duplicate", args)
}

func (rt *Runtime) runLabMutate(ctx context.Context, domainName, action string, args []string) error {
	fs, jsonFlag := newFlagSet(domainName+" "+action, rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	nameFlag := fs.String("name", "", "optional new display name")
	pos, err := requirePositionals(fs, args, 2, fmt.Sprintf("%s %s requires <oldId> <newId>", domainName, action))
	if err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	res, err := rt.executeLabMutate(ctx, ws, domainName, action, pos[0], pos[1], *nameFlag)
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, res)
	}
	_, err = fmt.Fprintf(rt.Stdout, "%s %s: %s -> %s (%s)\n", strings.ToUpper(action[:1])+action[1:], res.Domain, res.OldID, res.NewID, res.FilePath)
	return err
}

func (rt *Runtime) executeLabMutate(ctx context.Context, ws, domainName, action, oldID, newID, newName string) (app.AssetMutationResult, error) {
	if rt.Remote != nil {
		ep := fmt.Sprintf("/api/v1/workspaces/%s/assets/%s/%s/%s",
			url.PathEscape(ws), url.PathEscape(domainName), url.PathEscape(oldID), action)
		body := map[string]any{"newId": newID}
		if newName != "" {
			body["newName"] = newName
		}
		var res app.AssetMutationResult
		err := rt.Remote.DecodeJSON(ctx, http.MethodPost, ep, body, &res)
		return res, err
	}
	if action == "rename" {
		return rt.App.RenameAsset(ctx, ws, domainName, oldID, newID, newName)
	}
	return rt.App.DuplicateAsset(ctx, ws, domainName, oldID, newID, newName)
}

func (rt *Runtime) runLabTag(ctx context.Context, domainName string, args []string) error {
	fs, jsonFlag := newFlagSet(domainName+" tag", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	tagsFlag := fs.String("tags", "", "comma-separated tags")
	colFlag := fs.String("collection", "", "optional collection name")
	pos, err := requirePositionals(fs, args, 1, domainName+" tag requires <id>")
	if err != nil {
		return err
	}
	return rt.setAssetTagsCLI(ctx, defaultWorkspaceArg(*wsFlag), domainName, pos[0], splitCSV(*tagsFlag), *colFlag, *jsonFlag)
}

func (rt *Runtime) runTag(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("tag requires a subcommand: list|set|batch")
	}
	switch args[0] {
	case "list":
		return rt.runTagList(ctx, args[1:])
	case "set":
		return rt.runTagSet(ctx, args[1:])
	case "batch":
		return rt.runTagBatch(ctx, args[1:])
	default:
		return fmt.Errorf("unknown tag subcommand %q (expected: list|set|batch)", args[0])
	}
}

func (rt *Runtime) runTagList(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("tag list", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	domFlag := fs.String("domain", "", "optional domain filter")
	tagFlag := fs.String("tag", "", "optional tag filter")
	colFlag := fs.String("collection", "", "optional collection filter")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var items []store.AssetTagsRecord
	var err error
	if rt.Remote != nil {
		items, err = rt.fetchRemoteAssetTags(ctx, ws, *domFlag, *tagFlag, *colFlag)
	} else {
		items, err = rt.App.ListAssetTags(ctx, ws, *domFlag, *tagFlag, *colFlag)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"items": items})
	}
	for _, it := range items {
		_, _ = fmt.Fprintf(rt.Stdout, "  %-9s %-24s collection=%-12s tags=%s\n",
			it.Domain, it.TargetID, it.Collection, strings.Join(it.Tags, ","))
	}
	return nil
}

func (rt *Runtime) fetchRemoteAssetTags(ctx context.Context, ws, domain, tag, collection string) ([]store.AssetTagsRecord, error) {
	q := url.Values{}
	if domain != "" {
		q.Set("domain", domain)
	}
	if tag != "" {
		q.Set("tag", tag)
	}
	if collection != "" {
		q.Set("collection", collection)
	}
	ep := fmt.Sprintf("/api/v1/workspaces/%s/tags", url.PathEscape(ws))
	if enc := q.Encode(); enc != "" {
		ep += "?" + enc
	}
	var resp struct {
		Items []store.AssetTagsRecord `json:"items"`
	}
	if err := rt.Remote.DecodeJSON(ctx, http.MethodGet, ep, nil, &resp); err != nil {
		return nil, err
	}
	return resp.Items, nil
}

func (rt *Runtime) runTagSet(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("tag set", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	tagsFlag := fs.String("tags", "", "comma-separated tags")
	colFlag := fs.String("collection", "", "optional collection name")
	pos, err := requirePositionals(fs, args, 2, "tag set requires <domain> <id>")
	if err != nil {
		return err
	}
	return rt.setAssetTagsCLI(ctx, defaultWorkspaceArg(*wsFlag), pos[0], pos[1], splitCSV(*tagsFlag), *colFlag, *jsonFlag)
}

func (rt *Runtime) setAssetTagsCLI(ctx context.Context, ws, domainName, targetID string, tags []string, collection string, jsonOut bool) error {
	var rec store.AssetTagsRecord
	var err error
	if rt.Remote != nil {
		ep := fmt.Sprintf("/api/v1/workspaces/%s/assets/%s/%s/tags",
			url.PathEscape(ws), url.PathEscape(domainName), url.PathEscape(targetID))
		err = rt.Remote.DecodeJSON(ctx, http.MethodPut, ep, map[string]any{
			"tags":       tags,
			"collection": collection,
		}, &rec)
	} else {
		rec, err = rt.App.SetAssetTags(ctx, ws, domainName, targetID, tags, collection)
	}
	if err != nil {
		return err
	}
	if jsonOut {
		return writeJSON(rt.Stdout, rec)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Tagged %s/%s: tags=[%s] collection=%q\n", rec.Domain, rec.TargetID, strings.Join(rec.Tags, ","), rec.Collection)
	return err
}

func splitCSV(raw string) []string {
	out := make([]string, 0)
	for _, tok := range strings.Split(raw, ",") {
		if clean := strings.TrimSpace(tok); clean != "" {
			out = append(out, clean)
		}
	}
	return out
}
