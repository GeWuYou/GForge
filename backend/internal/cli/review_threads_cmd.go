// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/store/reviewstore"
)

func (rt *Runtime) runReviewAnnotate(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("review annotate", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	authorFlag := fs.String("author", "reviewer", "annotation author")
	kindFlag := fs.String("kind", "pin", "annotation kind: pin|rect|timecode|frame|biome")
	coordsFlag := fs.String("coords", "", `optional JSON coords '{"x":0.5,"y":0.5,"w":0.2,"h":0.2}'`)
	rangeFlag := fs.String("range-ms", "", "optional timecode range startMs,endMs")
	frameFlag := fs.Int("frame", -1, "optional 0-based sprite frame index")
	biomeFlag := fs.String("biome", "", "optional biome ID")
	bodyFlag := fs.String("body", "", "annotation message body")
	storeFlag := fs.String("review-store", rt.ReviewStore, "override review store URI")
	pos, err := requirePositionals(fs, args, 2, "review annotate requires <domain> <id> --body <text>")
	if err != nil {
		return err
	}
	var coords *reviewstore.AnnotationCoords
	if strings.TrimSpace(*coordsFlag) != "" {
		var c reviewstore.AnnotationCoords
		if err := json.Unmarshal([]byte(*coordsFlag), &c); err != nil {
			return fmt.Errorf("parse --coords JSON: %w", err)
		}
		coords = &c
	}
	var rangeMs []float64
	if strings.TrimSpace(*rangeFlag) != "" {
		parts := strings.Split(*rangeFlag, ",")
		if len(parts) != 2 {
			return fmt.Errorf("invalid --range-ms %q: expected startMs,endMs", *rangeFlag)
		}
		s0, e0 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
		s1, e1 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
		if e0 != nil || e1 != nil {
			return fmt.Errorf("invalid --range-ms numbers %q", *rangeFlag)
		}
		rangeMs = []float64{s0, s1}
	}
	var framePtr *int
	if *frameFlag >= 0 {
		f := *frameFlag
		framePtr = &f
	}

	targetWS := defaultWorkspaceArg(*wsFlag)
	var ann reviewstore.ReviewAnnotation
	if rt.Remote != nil {
		ep := fmt.Sprintf("/api/v1/workspaces/%s/reviews/%s/%s/annotations",
			url.PathEscape(targetWS), url.PathEscape(pos[0]), url.PathEscape(pos[1]))
		body := map[string]any{
			"author":      *authorFlag,
			"kind":        *kindFlag,
			"coords":      coords,
			"rangeMs":     rangeMs,
			"frame":       framePtr,
			"biome":       *biomeFlag,
			"body":        *bodyFlag,
			"reviewStore": *storeFlag,
		}
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, ep, body, &ann)
	} else {
		ann, err = rt.App.AddReviewAnnotation(ctx, targetWS, pos[0], pos[1], app.AddAnnotationInput{
			Author:         *authorFlag,
			Kind:           *kindFlag,
			Coords:         coords,
			RangeMs:        rangeMs,
			Frame:          framePtr,
			Biome:          *biomeFlag,
			Body:           *bodyFlag,
			ReviewStoreURI: *storeFlag,
		})
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, ann)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Added %s annotation %s on %s/%s.\n", ann.Kind, ann.ID, pos[0], pos[1])
	return err
}

func (rt *Runtime) runReviewReply(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("review reply", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	authorFlag := fs.String("author", "reviewer", "reply author")
	bodyFlag := fs.String("body", "", "reply message body")
	storeFlag := fs.String("review-store", rt.ReviewStore, "override review store URI")
	pos, err := requirePositionals(fs, args, 3, "review reply requires <domain> <id> <annotationId> --body <text>")
	if err != nil {
		return err
	}
	targetWS := defaultWorkspaceArg(*wsFlag)
	var reply reviewstore.ReviewReply
	if rt.Remote != nil {
		ep := fmt.Sprintf("/api/v1/workspaces/%s/reviews/%s/%s/annotations/%s/replies",
			url.PathEscape(targetWS), url.PathEscape(pos[0]), url.PathEscape(pos[1]), url.PathEscape(pos[2]))
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, ep, map[string]any{
			"author":      *authorFlag,
			"body":        *bodyFlag,
			"reviewStore": *storeFlag,
		}, &reply)
	} else {
		reply, err = rt.App.ReplyReviewAnnotation(ctx, targetWS, pos[0], pos[1], pos[2], app.ReplyAnnotationInput{
			Author:         *authorFlag,
			Body:           *bodyFlag,
			ReviewStoreURI: *storeFlag,
		})
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, reply)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Added reply %s to annotation %s.\n", reply.ID, pos[2])
	return err
}

func (rt *Runtime) runReviewResolve(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("review resolve", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	resolvedFlag := fs.Bool("resolved", true, "resolved state (true or false)")
	storeFlag := fs.String("review-store", rt.ReviewStore, "override review store URI")
	pos, err := requirePositionals(fs, args, 3, "review resolve requires <domain> <id> <annotationId>")
	if err != nil {
		return err
	}
	targetWS := defaultWorkspaceArg(*wsFlag)
	var ann reviewstore.ReviewAnnotation
	if rt.Remote != nil {
		ep := fmt.Sprintf("/api/v1/workspaces/%s/reviews/%s/%s/annotations/%s",
			url.PathEscape(targetWS), url.PathEscape(pos[0]), url.PathEscape(pos[1]), url.PathEscape(pos[2]))
		err = rt.Remote.DecodeJSON(ctx, http.MethodPatch, ep, map[string]any{
			"resolved":    *resolvedFlag,
			"reviewStore": *storeFlag,
		}, &ann)
	} else {
		ann, err = rt.App.ResolveReviewAnnotation(ctx, targetWS, pos[0], pos[1], pos[2], *resolvedFlag, *storeFlag)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, ann)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Annotation %s resolved=%v.\n", ann.ID, ann.Resolved)
	return err
}
