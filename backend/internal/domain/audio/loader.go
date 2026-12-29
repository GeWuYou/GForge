// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package audio

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
)

const maxSampleBytes = 32 << 20 // 32 MiB cap for pure-Go WAV/ZIP sample loading.

// NewDirSampleLoader returns a pure-Go SampleLoader reading 16-bit PCM WAV files
// directly from sourcesDir or from ZIP archives via "archive.zip::inner/path.wav".
func NewDirSampleLoader(sourcesDir string) SampleLoader {
	cleanRoot := filepath.Clean(sourcesDir)
	return func(sourceSpec string, sampleRate int) ([]float64, error) {
		raw, err := readSourceSpecBytes(cleanRoot, sourceSpec)
		if err != nil {
			return nil, err
		}
		return NormalizeSampleWAVBytes(raw, sampleRate)
	}
}

// NormalizeSampleWAVBytes decodes a 16-bit PCM WAV byte slice into mono float64 samples,
// linearly resamples to targetSampleRate, removes DC offset, trims leading silence,
// and peak-normalizes to [-1, 1] matching audio_pipeline.py.
func NormalizeSampleWAVBytes(raw []byte, targetSampleRate int) ([]float64, error) {
	sr, _, mono, err := DecodeWAV(raw)
	if err != nil {
		return nil, err
	}
	if len(mono) == 0 {
		return nil, nil
	}
	if targetSampleRate > 0 && sr != targetSampleRate {
		mono = sincResample(mono, sr, targetSampleRate)
		sr = targetSampleRate
	}
	removeDC(mono)
	peak := maxAbs(mono)
	if peak == 0 {
		return mono, nil
	}
	threshold := peak * 0.03
	first := 0
	for i, x := range mono {
		if math.Abs(x) > threshold {
			first = max(0, i-int(float64(sr)*0.0005))
			break
		}
	}
	trimmed := mono[first:]
	trimPeak := maxAbs(trimmed)
	if trimPeak == 0 {
		trimPeak = 1.0
	}
	out := make([]float64, len(trimmed))
	for i, x := range trimmed {
		out[i] = x / trimPeak
	}
	return out, nil
}

func readSourceSpecBytes(cleanRoot, sourceSpec string) ([]byte, error) {
	if archiveName, innerName, ok := strings.Cut(sourceSpec, "::"); ok {
		archivePath, err := safeJoinUnder(cleanRoot, archiveName)
		if err != nil {
			return nil, err
		}
		return readZipEntryBytes(archivePath, innerName)
	}
	filePath, err := safeJoinUnder(cleanRoot, sourceSpec)
	if err != nil {
		return nil, err
	}
	// #nosec G304 -- filePath is verified to stay within cleanRoot via safeJoinUnder.
	f, err := os.Open(filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, domain.InvalidInputError(fmt.Sprintf("sample file %q not found", sourceSpec), nil)
		}
		return nil, domain.InvalidInputError(fmt.Sprintf("read sample %q: %v", sourceSpec, err), nil)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxSampleBytes+1))
	if err != nil {
		return nil, domain.InvalidInputError(fmt.Sprintf("read sample %q: %v", sourceSpec, err), nil)
	}
	if len(data) > maxSampleBytes {
		return nil, domain.InvalidInputError(fmt.Sprintf("sample file %q exceeds %d byte limit", sourceSpec, maxSampleBytes), nil)
	}
	return data, nil
}

func readZipEntryBytes(archivePath, innerName string) ([]byte, error) {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return nil, domain.InvalidInputError(fmt.Sprintf("open zip %q: %v", filepath.Base(archivePath), err), nil)
	}
	defer func() { _ = zr.Close() }()

	target := strings.TrimPrefix(filepath.ToSlash(innerName), "/")
	for _, f := range zr.File {
		if f.Name != target {
			continue
		}
		return readLimitedZipFile(f, innerName)
	}
	return nil, domain.InvalidInputError(fmt.Sprintf("zip entry %q not found in %q", innerName, filepath.Base(archivePath)), nil)
}

func readLimitedZipFile(f *zip.File, innerName string) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, domain.InvalidInputError(fmt.Sprintf("open zip entry %q: %v", innerName, err), nil)
	}
	defer func() { _ = rc.Close() }()

	data, err := io.ReadAll(io.LimitReader(rc, maxSampleBytes+1))
	if err != nil {
		return nil, domain.InvalidInputError(fmt.Sprintf("read zip entry %q: %v", innerName, err), nil)
	}
	if len(data) > maxSampleBytes {
		return nil, domain.InvalidInputError(fmt.Sprintf("zip entry %q exceeds %d byte limit", innerName, maxSampleBytes), nil)
	}
	return data, nil
}

func safeJoinUnder(root, rel string) (string, error) {
	if filepath.IsAbs(rel) {
		return "", domain.InvalidInputError(fmt.Sprintf("sample path %q must be relative", rel), nil)
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", domain.PathEscapeError(rel)
	}
	joined := filepath.Clean(filepath.Join(absRoot, rel))
	if !isWithinRoot(absRoot, joined) {
		return "", domain.PathEscapeError(rel)
	}
	realRoot := absRoot
	if evalRoot, rErr := filepath.EvalSymlinks(absRoot); rErr == nil {
		realRoot = evalRoot
	}
	if realJoined, jErr := filepath.EvalSymlinks(joined); jErr == nil {
		if !isWithinRoot(realRoot, realJoined) {
			return "", domain.PathEscapeError(rel)
		}
		return realJoined, nil
	} else if !errors.Is(jErr, os.ErrNotExist) {
		return "", domain.PathEscapeError(rel)
	}
	// Target does not exist yet: still ensure nearest existing ancestor stays inside realRoot.
	probe := filepath.Dir(joined)
	for {
		if realAnc, aErr := filepath.EvalSymlinks(probe); aErr == nil {
			if !isWithinRoot(realRoot, realAnc) {
				return "", domain.PathEscapeError(rel)
			}
			break
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			break
		}
		probe = parent
	}
	return joined, nil
}

func isWithinRoot(root, candidate string) bool {
	relCheck, err := filepath.Rel(root, candidate)
	if err != nil {
		return false
	}
	return relCheck != ".." && !strings.HasPrefix(relCheck, ".."+string(os.PathSeparator)) && !filepath.IsAbs(relCheck)
}

// sincResample performs anti-aliased Hann-windowed sinc resampling from srcSR to dstSR,
// applying a low-pass cutoff at min(1, dstSR/srcSR) to suppress Nyquist aliasing on downsampling.
func sincResample(mono []float64, srcSR, dstSR int) []float64 {
	if len(mono) == 0 || srcSR <= 0 || dstSR <= 0 || srcSR == dstSR {
		out := make([]float64, len(mono))
		copy(out, mono)
		return out
	}
	ratio := float64(srcSR) / float64(dstSR)
	outLen := max(1, int(math.Round(float64(len(mono))/ratio)))
	resampled := make([]float64, outLen)
	cutoff := 1.0
	if dstSR < srcSR {
		cutoff = float64(dstSR) / float64(srcSR)
	}
	const halfLobes = 8
	radius := int(math.Ceil(float64(halfLobes) / cutoff))
	n := len(mono)
	for i := range outLen {
		center := float64(i) * ratio
		start := max(0, int(math.Floor(center))-radius)
		end := min(n-1, int(math.Ceil(center))+radius)
		var acc, weightSum float64
		for j := start; j <= end; j++ {
			dt := float64(j) - center
			x := dt * cutoff
			if math.Abs(x) >= float64(halfLobes) {
				continue
			}
			var sinc float64
			if math.Abs(x) < 1e-12 {
				sinc = 1.0
			} else {
				px := math.Pi * x
				sinc = math.Sin(px) / px
			}
			win := 0.5 * (1.0 + math.Cos(math.Pi*x/float64(halfLobes)))
			w := sinc * win
			acc += mono[j] * w
			weightSum += w
		}
		if weightSum > 1e-12 {
			resampled[i] = acc / weightSum
		}
	}
	return resampled
}
