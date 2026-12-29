// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package audio

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"path"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
)

// Supported audio engine export targets.
const (
	TargetGodot  = "godot"
	TargetUnity  = "unity"
	TargetUnreal = "unreal"
)

// CategoryTargetLUFS maps each audio category to its default integrated LUFS target (EBU R128 / ITU-R BS.1770).
var CategoryTargetLUFS = map[string]float64{
	CategoryExplosion: -14.0,
	CategoryImpact:    -16.0,
	CategorySkill:     -16.0,
	CategoryUI:        -18.0,
	CategoryLoop:      -20.0,
	CategoryAmbient:   -23.0,
}

// ContainerMetadata describes stereo WAV/OGG-ready container export parameters for a cue variant.
type ContainerMetadata struct {
	Filename        string  `json:"filename"`
	CueID           string  `json:"cueId"`
	SourceFormat    string  `json:"sourceFormat"`
	RecommendedDist string  `json:"recommendedDistributionFormat"` // wav | ogg
	SampleRate      int     `json:"sampleRate"`
	Channels        int     `json:"channels"`
	ChannelLayout   string  `json:"channelLayout"` // mono | stereo
	BitDepth        int     `json:"bitDepth"`
	OggQuality      float64 `json:"oggQuality"`
	Loop            bool    `json:"loop"`
	DurationMs      float64 `json:"durationMs"`
	SHA256          string  `json:"sha256"`
}

// LoudnessEntry reports estimated integrated LUFS, true peak dBTP, and gain delta vs target LUFS.
type LoudnessEntry struct {
	CueID          string  `json:"cueId"`
	Filename       string  `json:"filename"`
	Category       string  `json:"category"`
	IntegratedLUFS float64 `json:"integratedLufs"`
	TargetLUFS     float64 `json:"targetLufs"`
	DeltaLUFS      float64 `json:"deltaLufs"`
	TruePeakDBTP   float64 `json:"truePeakDbtp"`
	WithinTarget   bool    `json:"withinTarget"`
}

// LoudnessReport summarizes pack-wide LUFS compliance and container export readiness.
type LoudnessReport struct {
	PackID            string              `json:"packId"`
	TargetEngine      string              `json:"targetEngine"`
	DefaultTargetLUFS float64             `json:"defaultTargetLufs"`
	Passed            bool                `json:"passed"`
	Containers        []ContainerMetadata `json:"containers"`
	Loudness          []LoudnessEntry     `json:"loudness"`
}

// EngineExportArtifact represents one deterministically generated engine audio file in memory.
type EngineExportArtifact struct {
	Target  string
	RelPath string
	Data    []byte
	SHA256  string
}

// BuildLoudnessReport computes K-weighted integrated LUFS estimates, true-peak dBTP,
// and stereo WAV/OGG container metadata for all rendered variants.
func BuildLoudnessReport(pack AudioRecipePack, variants []RenderedVariant, targetEngine string, overrideTargetLUFS float64) LoudnessReport {
	cueByID := make(map[string]CueSpec, len(pack.Cues))
	for _, c := range pack.Cues {
		cueByID[c.ID] = c
	}
	if strings.TrimSpace(targetEngine) == "" {
		targetEngine = TargetGodot
	}
	defaultTarget := -16.0
	if overrideTargetLUFS < 0 {
		defaultTarget = overrideTargetLUFS
	}

	report := LoudnessReport{
		PackID:            pack.ID,
		TargetEngine:      targetEngine,
		DefaultTargetLUFS: defaultTarget,
		Passed:            true,
		Containers:        make([]ContainerMetadata, 0, len(variants)),
		Loudness:          make([]LoudnessEntry, 0, len(variants)),
	}

	for _, v := range variants {
		cue := cueByID[v.CueID]
		cat := strings.ToLower(cue.Category)
		if cat == "" {
			cat = CategoryImpact
		}
		targetLUFS := defaultTarget
		if overrideTargetLUFS >= 0 {
			if catTarget, ok := CategoryTargetLUFS[cat]; ok {
				targetLUFS = catTarget
			}
		}

		sr, ch, chSamples, err := DecodeWAVChannels(v.WAVBytes)
		if err != nil || sr <= 0 {
			sr = max(DefaultSampleRate, pack.SampleRate)
			ch = 1
		}
		lufs, peakDBTP := MeasureLoudnessBS1770Channels(chSamples, sr)
		delta := roundTo(lufs-targetLUFS, 2)
		within := math.Abs(delta) <= 6.5 && peakDBTP <= -0.9
		if !within {
			report.Passed = false
		}

		distFmt := "wav"
		if cue.Loop || cat == CategoryAmbient || v.DurationMs >= 2000 {
			distFmt = "ogg"
		}
		outChannels := max(1, ch)
		layout := "mono"
		switch {
		case outChannels == 2:
			layout = "stereo"
		case outChannels > 2:
			layout = fmt.Sprintf("%dch", outChannels)
		}

		report.Containers = append(report.Containers, ContainerMetadata{
			Filename:        v.Filename,
			CueID:           v.CueID,
			SourceFormat:    "wav_pcm16",
			RecommendedDist: distFmt,
			SampleRate:      sr,
			Channels:        outChannels,
			ChannelLayout:   layout,
			BitDepth:        16,
			OggQuality:      0.65,
			Loop:            cue.Loop,
			DurationMs:      v.DurationMs,
			SHA256:          v.SHA256,
		})
		report.Loudness = append(report.Loudness, LoudnessEntry{
			CueID:          v.CueID,
			Filename:       v.Filename,
			Category:       cat,
			IntegratedLUFS: roundTo(lufs, 2),
			TargetLUFS:     roundTo(targetLUFS, 2),
			DeltaLUFS:      delta,
			TruePeakDBTP:   roundTo(peakDBTP, 2),
			WithinTarget:   within,
		})
	}
	return report
}

// CompileEngineArtifacts generates engine-specific cue manifests, container metadata,
// and the LUFS loudness report for godot, unity, or unreal.
func CompileEngineArtifacts(pack AudioRecipePack, manifest AudioManifest, variants []RenderedVariant, target string, overrideTargetLUFS float64) ([]EngineExportArtifact, LoudnessReport, error) {
	normTarget := strings.ToLower(strings.TrimSpace(target))
	if normTarget == "" {
		normTarget = TargetGodot
	}
	switch normTarget {
	case TargetGodot, TargetUnity, TargetUnreal:
	default:
		return nil, LoudnessReport{}, domain.InvalidInputError(fmt.Sprintf("unsupported audio export target %q (expected: godot|unity|unreal)", target), nil)
	}

	loudness := BuildLoudnessReport(pack, variants, normTarget, overrideTargetLUFS)
	loudRaw, err := json.MarshalIndent(loudness, "", "  ")
	if err != nil {
		return nil, LoudnessReport{}, fmt.Errorf("marshal loudness report: %w", err)
	}

	var out []EngineExportArtifact
	out = append(out, newAudioEngineArtifact(normTarget, "loudness_report.json", append(loudRaw, '\n')))

	switch normTarget {
	case TargetGodot:
		for _, v := range variants {
			var imp []byte
			if strings.HasSuffix(strings.ToLower(v.Filename), ".ogg") {
				imp = renderGodotOGGImport(pack.ResPrefix, v.Filename, isLoopingCue(pack, v.CueID))
			} else {
				imp = renderGodotWAVImport(pack.ResPrefix, v.Filename, isLoopingCue(pack, v.CueID))
			}
			out = append(out, newAudioEngineArtifact(TargetGodot, v.Filename+".import", imp))
		}
	case TargetUnity:
		unityDoc := map[string]any{
			"schemaVersion": 1,
			"assetType":     "GForge.AudioCueBankScriptableObject",
			"packId":        pack.ID,
			"name":          pack.Name,
			"sampleRate":    manifest.SampleRate,
			"cues":          manifest.Cues,
			"containers":    loudness.Containers,
		}
		raw, mErr := json.MarshalIndent(unityDoc, "", "  ")
		if mErr != nil {
			return nil, LoudnessReport{}, mErr
		}
		out = append(out, newAudioEngineArtifact(TargetUnity, path.Join("unity", pack.ID+".audiobank.asset.json"), append(raw, '\n')))
	case TargetUnreal:
		rows := make([]map[string]any, 0, len(manifest.Cues))
		for _, c := range manifest.Cues {
			rows = append(rows, map[string]any{
				"Name":             c.CueID,
				"Category":         c.Category,
				"bLooping":         c.Loop,
				"SoundWaveAssets":  c.Variants,
				"SoundClass":       c.Bus,
				"VolumeMultiplier": roundTo(math.Pow(10, c.GainDB/20.0), 4),
				"PitchModulation":  c.PitchJitter,
				"MaxConcurrency":   c.MaxConcurrentSameCue,
			})
		}
		raw, mErr := json.MarshalIndent(rows, "", "  ")
		if mErr != nil {
			return nil, LoudnessReport{}, mErr
		}
		out = append(out, newAudioEngineArtifact(TargetUnreal, path.Join("unreal", fmt.Sprintf("DT_%s_AudioCues.json", pack.ID)), append(raw, '\n')))
	}

	return out, loudness, nil
}

func isLoopingCue(pack AudioRecipePack, cueID string) bool {
	for _, c := range pack.Cues {
		if c.ID == cueID {
			return c.Loop
		}
	}
	return false
}

func renderGodotWAVImport(resPrefix, filename string, loop bool) []byte {
	prefix := strings.TrimRight(strings.TrimSpace(resPrefix), "/")
	if prefix == "" {
		prefix = DefaultResPrefix
	}
	// Godot 4 ResourceImporterWAV edit/loop_mode: 0=Detect, 1=Disabled, 2=Forward.
	loopMode := 1
	if loop {
		loopMode = 2
	}
	sourcePath := escapeGodotImportString(prefix + "/" + filename)
	var sb strings.Builder
	sb.WriteString("[remap]\n\nimporter=\"wav\"\ntype=\"AudioStreamWAV\"\n\n[deps]\n\n")
	fmt.Fprintf(&sb, "source_file=\"%s\"\n\n", sourcePath)
	sb.WriteString("[params]\n\nforce/8_bit=false\nforce/mono=false\nforce/max_rate=false\n")
	fmt.Fprintf(&sb, "edit/trim=false\nedit/normalize=false\nedit/loop_mode=%d\ncompress/mode=0\n", loopMode)
	return []byte(sb.String())
}

func renderGodotOGGImport(resPrefix, filename string, loop bool) []byte {
	prefix := strings.TrimRight(strings.TrimSpace(resPrefix), "/")
	if prefix == "" {
		prefix = DefaultResPrefix
	}
	sourcePath := escapeGodotImportString(prefix + "/" + filename)
	var sb strings.Builder
	sb.WriteString("[remap]\n\nimporter=\"oggvorbisstr\"\ntype=\"AudioStreamOggVorbis\"\n\n[deps]\n\n")
	fmt.Fprintf(&sb, "source_file=\"%s\"\n\n", sourcePath)
	fmt.Fprintf(&sb, "[params]\n\nloop=%v\nloop_offset=0\nbpm=0\nbeat_count=0\nbar_beats=4\n", loop)
	return []byte(sb.String())
}

func escapeGodotImportString(raw string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`).Replace(raw)
}

func newAudioEngineArtifact(target, relPath string, data []byte) EngineExportArtifact {
	sum := sha256.Sum256(data)
	return EngineExportArtifact{
		Target:  target,
		RelPath: relPath,
		Data:    data,
		SHA256:  hex.EncodeToString(sum[:]),
	}
}
