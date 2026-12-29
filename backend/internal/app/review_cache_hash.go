// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain/audio"
	"github.com/GeWuYou/GForge/internal/domain/uichrome"
	"github.com/GeWuYou/GForge/internal/workspace"
)

func uiChromeCompositeSHA(wsPath string, spec uichrome.ChromeSpec) string {
	ramp := resolveChromeRamp(wsPath, spec)
	return jsonSHA256(struct {
		Spec uichrome.ChromeSpec `json:"spec"`
		Ramp [7]string           `json:"ramp"`
	}{Spec: spec, Ramp: ramp})
}

func spriteCompositeSHA(f workspace.SpriteFileInfo) string {
	h := sha256.New()
	_, _ = h.Write([]byte("png:"))
	_, _ = h.Write([]byte(fileSHA256(f.FilePath)))
	_, _ = h.Write([]byte("|meta:"))
	if strings.TrimSpace(f.MetaPath) != "" {
		_, _ = h.Write([]byte(fileSHA256(f.MetaPath)))
	} else if raw, err := json.Marshal(f.Meta); err == nil {
		_, _ = h.Write(raw)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func audioCompositeSHA(sourcesDir string, spec audio.AudioRecipePack) string {
	h := sha256.New()
	_, _ = h.Write([]byte("spec:"))
	_, _ = h.Write([]byte(jsonSHA256(spec)))
	for _, name := range collectAudioSampleRefs(spec) {
		hashAudioSampleRef(h, sourcesDir, name)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func collectAudioSampleRefs(spec audio.AudioRecipePack) []string {
	refs := make(map[string]struct{})
	for _, cue := range spec.Cues {
		for _, layer := range cue.Layers {
			if src := strings.TrimSpace(layer.Source); src != "" {
				refs[src] = struct{}{}
			}
			for _, vs := range layer.VariantSources {
				if trimmed := strings.TrimSpace(vs); trimmed != "" {
					refs[trimmed] = struct{}{}
				}
			}
		}
	}
	if len(refs) == 0 {
		return nil
	}
	names := make([]string, 0, len(refs))
	for k := range refs {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

func hashAudioSampleRef(h interface{ Write([]byte) (int, error) }, sourcesDir, name string) {
	filePart := name
	if archivePart, _, ok := strings.Cut(name, "::"); ok {
		filePart = archivePart
	}
	_, _ = h.Write([]byte("|sample:" + name + "="))
	resolved, err := workspace.ResolveSafePath(sourcesDir, filePart)
	if err != nil {
		return
	}
	info, err := os.Stat(resolved)
	if err != nil || info.IsDir() {
		return
	}
	_, _ = fmt.Fprintf(h, "%d:%d:%s", info.Size(), info.ModTime().UnixNano(), fileSHA256(resolved))
}

func vfxCompositeSHA(wsPath string, f workspace.VfxManifestFileInfo) string {
	h := sha256.New()
	_, _ = h.Write([]byte("manifest:"))
	_, _ = h.Write([]byte(fileSHA256(f.FilePath)))

	_, imgs, _, err := workspace.LoadVfxManifest(wsPath, f.ID)
	if err == nil && len(imgs) > 0 {
		keys := make([]string, 0, len(imgs))
		for k := range imgs {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			sum := sha256.Sum256(imgs[k])
			_, _ = h.Write([]byte("|" + k + ":" + hex.EncodeToString(sum[:])))
		}
	} else {
		dir := filepath.Dir(f.FilePath)
		for _, sp := range f.Manifest.Specimens {
			p := filepath.Join(dir, f.ID, filepath.FromSlash(sp.Path))
			_, _ = h.Write([]byte("|" + sp.Key + ":" + fileSHA256(p)))
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}
