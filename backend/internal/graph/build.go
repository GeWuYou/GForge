// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package graph

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain/audio"
	"github.com/GeWuYou/GForge/internal/workspace"
)

type builder struct {
	slug        string
	root        string
	wfs         *workspace.LocalFS
	nodes       map[string]Node
	edges       []Edge
	brokenRefs  []Issue
	staleExps   []Issue
	referenced  map[string]struct{}
	audioCueIDs map[string]string // lower cueID -> nodeID
}

// Build constructs the cross-domain dependency graph for a workspace root and its observed catalog.
func Build(slug, root string, observed []workspace.ObservedAsset) (Report, error) {
	b := &builder{
		slug:        slug,
		root:        root,
		wfs:         workspace.NewLocalFS(root),
		nodes:       make(map[string]Node),
		referenced:  make(map[string]struct{}),
		audioCueIDs: make(map[string]string),
	}

	palByID, palFiles := b.indexPalettes()
	chromeFiles := b.indexUIChromes(palByID)
	spriteFiles := b.indexSprites()
	audioFiles := b.indexAudioPacks()
	portraitFiles := b.indexPortraits()
	b.indexMediaQA()
	tilesetFiles := b.indexTilesets()
	typographyFiles := b.indexTypography()
	b.indexObserved(observed)
	b.indexProvenance(map[string]map[string]string{
		"palette":    palFiles,
		"uichrome":   chromeFiles,
		"sprite":     spriteFiles,
		"audio":      audioFiles,
		"portrait":   portraitFiles,
		"tileset":    tilesetFiles,
		"typography": typographyFiles,
	})
	orphans := b.detectOrphanFiles()

	nodes := make([]Node, 0, len(b.nodes))
	for _, n := range b.nodes {
		nodes = append(nodes, n)
	}
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].ID < nodes[j].ID })
	sort.Slice(b.edges, func(i, j int) bool {
		if b.edges[i].From != b.edges[j].From {
			return b.edges[i].From < b.edges[j].From
		}
		if b.edges[i].To != b.edges[j].To {
			return b.edges[i].To < b.edges[j].To
		}
		return b.edges[i].Relation < b.edges[j].Relation
	})
	sort.Strings(orphans)

	if b.brokenRefs == nil {
		b.brokenRefs = []Issue{}
	}
	if b.staleExps == nil {
		b.staleExps = []Issue{}
	}
	if orphans == nil {
		orphans = []string{}
	}

	return Report{
		WorkspaceSlug: slug,
		Nodes:         nodes,
		Edges:         b.edges,
		BrokenRefs:    b.brokenRefs,
		StaleExports:  b.staleExps,
		OrphanFiles:   orphans,
		Stats: Stats{
			NodeCount:   len(nodes),
			EdgeCount:   len(b.edges),
			BrokenCount: len(b.brokenRefs),
			StaleCount:  len(b.staleExps),
			OrphanCount: len(orphans),
		},
	}, nil
}

func (b *builder) addNode(n Node) {
	if n.Path != "" {
		n.Path = filepath.ToSlash(filepath.Clean(n.Path))
		b.referenced[n.Path] = struct{}{}
	}
	if _, exists := b.nodes[n.ID]; !exists {
		b.nodes[n.ID] = n
	}
}

func (b *builder) relPath(absPath string) string {
	if rel, err := b.wfs.Rel(absPath); err == nil {
		return filepath.ToSlash(rel)
	}
	return filepath.ToSlash(absPath)
}

func (b *builder) indexPalettes() (map[string]map[string]struct{}, map[string]string) {
	biomesByPal := make(map[string]map[string]struct{})
	filesByPal := make(map[string]string)
	pals, err := workspace.ListPalettes(b.root)
	if err != nil {
		return biomesByPal, filesByPal
	}
	for _, p := range pals {
		rel := b.relPath(p.FilePath)
		nodeID := "palette:" + p.ID
		b.addNode(Node{ID: nodeID, Kind: "spec", Domain: "palette", Name: p.Name, Path: rel})
		filesByPal[p.ID] = p.FilePath
		bm := make(map[string]struct{}, len(p.Spec.Biomes))
		for _, bio := range p.Spec.Biomes {
			bm[bio.ID] = struct{}{}
		}
		biomesByPal[p.ID] = bm
	}
	return biomesByPal, filesByPal
}

func (b *builder) indexUIChromes(palBiomes map[string]map[string]struct{}) map[string]string {
	filesByChrome := make(map[string]string)
	chromes, err := workspace.ListUIChromes(b.root)
	if err != nil {
		return filesByChrome
	}
	for _, ch := range chromes {
		rel := b.relPath(ch.FilePath)
		nodeID := "uichrome:" + ch.ID
		b.addNode(Node{ID: nodeID, Kind: "spec", Domain: "uichrome", Name: ch.Name, Path: rel})
		filesByChrome[ch.ID] = ch.FilePath
		if ch.PaletteRef != nil && strings.TrimSpace(ch.PaletteRef.PaletteID) != "" {
			b.indexUIChromePaletteRef(nodeID, rel, strings.TrimSpace(ch.PaletteRef.PaletteID), strings.TrimSpace(ch.PaletteRef.BiomeID), palBiomes)
		}
	}
	return filesByChrome
}

func (b *builder) indexUIChromePaletteRef(nodeID, rel, pid, bid string, palBiomes map[string]map[string]struct{}) {
	palNodeID := "palette:" + pid
	biomes, hasPal := palBiomes[pid]
	broken, reason := validatePaletteBiomeRef(pid, bid, biomes, hasPal)
	b.edges = append(b.edges, Edge{
		From: palNodeID, To: nodeID, Relation: RelPaletteToUIChrome, Broken: broken, Reason: reason,
	})
	if broken {
		b.brokenRefs = append(b.brokenRefs, Issue{
			Code: "GRAPH_BROKEN_PALETTE_REF", Severity: "error", Domain: "uichrome",
			SourceID: palNodeID, TargetID: nodeID, Path: rel, Message: reason,
		})
	}
}

func validatePaletteBiomeRef(pid, bid string, biomes map[string]struct{}, hasPal bool) (bool, string) {
	if !hasPal {
		return true, fmt.Sprintf("referenced palette %q not found", pid)
	}
	if bid != "" {
		if _, hasBiome := biomes[bid]; !hasBiome {
			return true, fmt.Sprintf("referenced biome %q not found in palette %q", bid, pid)
		}
	}
	return false, ""
}

func (b *builder) indexSprites() map[string]string {
	filesBySprite := make(map[string]string)
	sprites, err := workspace.ListSprites(b.root)
	if err != nil {
		return filesBySprite
	}
	for _, sp := range sprites {
		rel := b.relPath(sp.FilePath)
		b.addNode(Node{ID: "sprite:" + sp.ID, Kind: "sprite", Domain: "sprite", Name: sp.ID, Path: rel})
		filesBySprite[sp.ID] = sp.FilePath
		if sp.MetaPath != "" {
			b.referenced[b.relPath(sp.MetaPath)] = struct{}{}
		}
	}
	return filesBySprite
}

func (b *builder) indexAudioPacks() map[string]string {
	filesByAudio := make(map[string]string)
	packs, err := workspace.ListAudioPacks(b.root)
	if err != nil {
		return filesByAudio
	}
	audioDir, _ := workspace.ResolveAudioDir(b.root)
	sourcesDir := filepath.Join(audioDir, "sources")
	if info, sErr := os.Stat(sourcesDir); sErr != nil || !info.IsDir() {
		sourcesDir = audioDir
	}
	for _, pk := range packs {
		rel := b.relPath(pk.FilePath)
		packNodeID := "audio:" + pk.ID
		b.addNode(Node{ID: packNodeID, Kind: "spec", Domain: "audio", Name: pk.Name, Path: rel})
		filesByAudio[pk.ID] = pk.FilePath
		for _, cue := range pk.Spec.Cues {
			cueNodeID := "audio_cue:" + pk.ID + "/" + cue.ID
			b.addNode(Node{ID: cueNodeID, Kind: "audio_cue", Domain: "audio", Name: cue.ID, Path: rel})
			b.audioCueIDs[strings.ToLower(cue.ID)] = cueNodeID
			b.indexAudioCueSamples(sourcesDir, cueNodeID, rel, cue.Layers)
		}
	}
	return filesByAudio
}

func (b *builder) indexAudioCueSamples(sourcesDir, cueNodeID, specRel string, layers []audio.LayerSpec) {
	seen := make(map[string]struct{})
	addSample := func(raw string) {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return
		}
		if _, dup := seen[trimmed]; dup {
			return
		}
		seen[trimmed] = struct{}{}
		filePart := trimmed
		if archive, _, ok := strings.Cut(trimmed, "::"); ok {
			filePart = archive
		}
		resolved, err := workspace.ResolveSafePath(sourcesDir, filePart)
		broken := true
		reason := ""
		samplePath := filePart
		if err == nil {
			if info, sErr := os.Stat(resolved); sErr == nil && !info.IsDir() {
				broken = false
				samplePath = b.relPath(resolved)
			} else {
				reason = fmt.Sprintf("audio sample %q missing", trimmed)
			}
		} else {
			reason = fmt.Sprintf("invalid audio sample path %q", trimmed)
		}
		sampleNodeID := "sample:" + filepath.ToSlash(samplePath)
		b.addNode(Node{ID: sampleNodeID, Kind: "sample", Domain: "audio", Name: filepath.Base(filePart), Path: samplePath})
		b.edges = append(b.edges, Edge{
			From: sampleNodeID, To: cueNodeID, Relation: RelSampleToAudioCue, Broken: broken, Reason: reason,
		})
		if broken {
			b.brokenRefs = append(b.brokenRefs, Issue{
				Code: "GRAPH_MISSING_AUDIO_SAMPLE", Severity: "error", Domain: "audio",
				SourceID: sampleNodeID, TargetID: cueNodeID, Path: specRel, Message: reason,
			})
		}
	}
	for _, layer := range layers {
		addSample(layer.Source)
		for _, vs := range layer.VariantSources {
			addSample(vs)
		}
	}
}

func (b *builder) indexPortraits() map[string]string {
	filesByPortrait := make(map[string]string)
	portraits, err := workspace.ListPortraits(b.root)
	if err != nil {
		return filesByPortrait
	}
	for _, pt := range portraits {
		b.addNode(Node{
			ID:     "portrait:" + pt.ID,
			Kind:   "spec",
			Domain: "portrait",
			Name:   pt.Name,
			Path:   b.relPath(pt.FilePath),
		})
		filesByPortrait[pt.ID] = pt.FilePath
	}
	return filesByPortrait
}

func (b *builder) indexTilesets() map[string]string {
	filesByTileset := make(map[string]string)
	tilesets, err := workspace.ListTilesets(b.root)
	if err != nil {
		return filesByTileset
	}
	tilesetsDir, _ := workspace.ResolveTilesetsDir(b.root)
	for _, ts := range tilesets {
		nodeID := "tileset:" + ts.ID
		b.addNode(Node{
			ID:     nodeID,
			Kind:   "spec",
			Domain: "tileset",
			Name:   ts.Name,
			Path:   b.relPath(ts.FilePath),
		})
		filesByTileset[ts.ID] = ts.FilePath
		if texRaw := strings.TrimSpace(ts.Spec.TexturePath); texRaw != "" {
			if resolved, ok := resolveExistingCandidate(b.root,
				filepath.FromSlash(texRaw),
				filepath.Join(tilesetsDir, filepath.FromSlash(texRaw)),
				filepath.Join(tilesetsDir, ts.ID, filepath.FromSlash(texRaw)),
			); ok {
				texRel := b.relPath(resolved)
				mediaNodeID := "media:" + texRel
				b.addNode(Node{ID: mediaNodeID, Kind: "media", Domain: "tileset", Name: filepath.Base(texRel), Path: texRel})
				b.edges = append(b.edges, Edge{From: nodeID, To: mediaNodeID, Relation: RelManifestToMedia})
			}
		}
	}
	return filesByTileset
}

func (b *builder) indexTypography() map[string]string {
	filesByTypo := make(map[string]string)
	items, err := workspace.ListTypography(b.root)
	if err != nil {
		return filesByTypo
	}
	for _, ty := range items {
		b.addNode(Node{
			ID:     "typography:" + ty.ID,
			Kind:   "spec",
			Domain: "typography",
			Name:   ty.Name,
			Path:   b.relPath(ty.FilePath),
		})
		filesByTypo[ty.ID] = ty.FilePath
	}
	return filesByTypo
}

func (b *builder) indexMediaQA() {
	vfxDir, _ := workspace.ResolveVfxDir(b.root)
	if vfxList, err := workspace.ListVfxManifests(b.root); err == nil {
		for _, vf := range vfxList {
			manifestRel := b.relPath(vf.FilePath)
			mNodeID := "vfx:" + vf.ID
			b.addNode(Node{ID: mNodeID, Kind: "manifest", Domain: "mediaqa", Name: vf.Name, Path: manifestRel})
			for _, sp := range vf.Manifest.Specimens {
				b.indexVfxSpecimen(vfxDir, vf.ID, mNodeID, manifestRel, sp.Key, sp.Name, sp.Path)
			}
		}
	}
	trailersDir, _ := workspace.ResolveTrailersDir(b.root)
	if trlList, err := workspace.ListTrailerManifests(b.root); err == nil {
		for _, tf := range trlList {
			manifestRel := b.relPath(tf.FilePath)
			mNodeID := "trailer:" + tf.ID
			b.addNode(Node{ID: mNodeID, Kind: "manifest", Domain: "mediaqa", Name: tf.Name, Path: manifestRel})
			keys := make([]string, 0, len(tf.Manifest.Deliverables))
			for k := range tf.Manifest.Deliverables {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				deliv := tf.Manifest.Deliverables[k]
				b.indexTrailerDeliverable(trailersDir, tf.ID, mNodeID, manifestRel, k, deliv.Path)
			}
		}
	}
}

func (b *builder) indexVfxSpecimen(vfxDir, manifestID, mNodeID, manifestRel, key, name, rawPath string) {
	resolved, ok := resolveExistingCandidate(b.root,
		filepath.Join(vfxDir, manifestID, filepath.FromSlash(rawPath)),
		filepath.Join(vfxDir, filepath.FromSlash(rawPath)),
		filepath.FromSlash(rawPath),
	)
	mediaPath := filepath.ToSlash(rawPath)
	if ok {
		mediaPath = b.relPath(resolved)
	}
	mediaNodeID := "media:" + mediaPath
	b.addNode(Node{ID: mediaNodeID, Kind: "media", Domain: "mediaqa", Name: name, Path: mediaPath})
	reason := ""
	if !ok {
		reason = fmt.Sprintf("vfx specimen %q file %q not found", key, rawPath)
		b.brokenRefs = append(b.brokenRefs, Issue{
			Code: "GRAPH_MISSING_MEDIA", Severity: "error", Domain: "mediaqa",
			SourceID: mNodeID, TargetID: mediaNodeID, Path: manifestRel, Message: reason,
		})
	}
	b.edges = append(b.edges, Edge{
		From: mNodeID, To: mediaNodeID, Relation: RelManifestToMedia, Broken: !ok, Reason: reason,
	})
	if audioNodeID, match := b.audioCueIDs[strings.ToLower(key)]; match {
		b.edges = append(b.edges, Edge{
			From: mNodeID, To: audioNodeID, Relation: RelVfxToAudioBeat,
		})
	}
}

func (b *builder) indexTrailerDeliverable(trailersDir, manifestID, mNodeID, manifestRel, variant, rawPath string) {
	resolved, ok := resolveExistingCandidate(b.root,
		filepath.Join(trailersDir, manifestID, filepath.FromSlash(rawPath)),
		filepath.Join(trailersDir, filepath.FromSlash(rawPath)),
		filepath.FromSlash(rawPath),
	)
	mediaPath := filepath.ToSlash(rawPath)
	if ok {
		mediaPath = b.relPath(resolved)
	}
	mediaNodeID := "media:" + mediaPath
	b.addNode(Node{ID: mediaNodeID, Kind: "media", Domain: "mediaqa", Name: variant, Path: mediaPath})
	reason := ""
	if !ok {
		reason = fmt.Sprintf("trailer deliverable %q file %q not found", variant, rawPath)
		b.brokenRefs = append(b.brokenRefs, Issue{
			Code: "GRAPH_MISSING_MEDIA", Severity: "error", Domain: "mediaqa",
			SourceID: mNodeID, TargetID: mediaNodeID, Path: manifestRel, Message: reason,
		})
	}
	b.edges = append(b.edges, Edge{
		From: mNodeID, To: mediaNodeID, Relation: RelManifestToMedia, Broken: !ok, Reason: reason,
	})
}

func resolveExistingCandidate(root string, candidates ...string) (string, bool) {
	for _, cand := range candidates {
		if strings.TrimSpace(cand) == "" {
			continue
		}
		safe, err := workspace.ResolveSafePath(root, cand)
		if err != nil {
			continue
		}
		if info, sErr := os.Stat(safe); sErr == nil && !info.IsDir() { //nolint:gosec // G703: safe is jailed within root via workspace.ResolveSafePath
			return safe, true
		}
	}
	return "", false
}
