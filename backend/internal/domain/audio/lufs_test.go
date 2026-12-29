// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package audio

import (
	"math"
	"testing"
)

func TestBS1770Reference48kHzCoefficients(t *testing.T) {
	s1 := bs1770Stage1Coeffs(48000)
	checkCoeff := func(name string, got, want float64) {
		t.Helper()
		if math.Abs(got-want) > 1e-10 {
			t.Fatalf("Stage 1/2 %s = %.14f, want %.14f", name, got, want)
		}
	}
	// Exact ITU-R BS.1770-4 Table 1 (48 kHz pre-filter high-shelf).
	checkCoeff("s1.b0", s1.b0, 1.53512485958697)
	checkCoeff("s1.b1", s1.b1, -2.69169618940638)
	checkCoeff("s1.b2", s1.b2, 1.19839281085285)
	checkCoeff("s1.a1", s1.a1, -1.69065929318241)
	checkCoeff("s1.a2", s1.a2, 0.73248077421585)

	// Exact ITU-R BS.1770-4 Table 2 (48 kHz RLB high-pass).
	s2 := bs1770Stage2Coeffs(48000)
	checkCoeff("s2.b0", s2.b0, 1.0)
	checkCoeff("s2.b1", s2.b1, -2.0)
	checkCoeff("s2.b2", s2.b2, 1.0)
	checkCoeff("s2.a1", s2.a1, -1.99004745483398)
	checkCoeff("s2.a2", s2.a2, 0.99007225036621)
}

func TestMeasureLoudnessBS1770CalibrationAndGating(t *testing.T) {
	// 1. 997 Hz full-scale (0 dBFS peak) sine wave for 2 seconds at 48 kHz & 24 kHz:
	// ITU-R BS.1770-4 mono reference yields approx -3.01 LUFS (within +/- 0.15 LU across rates).
	for _, sr := range []int{24000, 44100, 48000} {
		n := sr * 2
		sine := make([]float64, n)
		for i := range n {
			sine[i] = math.Sin(2.0 * math.Pi * 997.0 * float64(i) / float64(sr))
		}
		lufs, peak := MeasureLoudnessBS1770(sine, sr)
		if math.Abs(lufs-(-3.01)) > 0.2 {
			t.Fatalf("sr=%d 997Hz full-scale sine LUFS = %.3f, want ~-3.01", sr, lufs)
		}
		if math.Abs(peak) > 0.15 {
			t.Fatalf("sr=%d 997Hz full-scale sine TruePeak = %.3f dBTP, want ~0.0", sr, peak)
		}
	}

	// 2. Relative gating ignores quiet leading passages (-40 dBFS vs -6 dBFS loud segment).
	sr := 48000
	buf := make([]float64, sr*4) // 2s quiet (-40 dBFS), 2s loud (-6 dBFS -> -9.03 LUFS)
	for i := range 2 * sr {
		buf[i] = 0.01 * math.Sin(2.0*math.Pi*997.0*float64(i)/float64(sr))
	}
	for i := 2 * sr; i < 4*sr; i++ {
		buf[i] = 0.5 * math.Sin(2.0*math.Pi*997.0*float64(i)/float64(sr))
	}
	gatedLUFS, _ := MeasureLoudnessBS1770(buf, sr)
	// Pure 0.5 amplitude 997Hz sine is ~-9.03 LUFS; relative gate excludes the 2s quiet passage
	// (only 3 partial 100ms transition blocks straddle the boundary, shifting < 0.6 LU),
	// whereas ungated RMS over all 4s would drop by 3.01 LU to ~-12.04 LUFS.
	if gatedLUFS < -9.8 || gatedLUFS > -8.6 {
		t.Fatalf("relative-gated LUFS = %.2f, expected near -9.03 LUFS (within [-9.8, -8.6])", gatedLUFS)
	}

	// 3. Short clip (< 400 ms) fallback returns accurate loudness instead of -70 LUFS.
	shortClip := make([]float64, 2400) // 100 ms @ 24 kHz
	for i := range shortClip {
		shortClip[i] = 0.5 * math.Sin(2.0*math.Pi*997.0*float64(i)/24000.0)
	}
	shortLUFS, shortPeak := MeasureLoudnessBS1770(shortClip, 24000)
	if math.Abs(shortLUFS-(-9.03)) > 0.4 {
		t.Fatalf("short clip (<400ms) LUFS = %.2f, want ~-9.03", shortLUFS)
	}
	if math.Abs(shortPeak-(-6.02)) > 0.25 {
		t.Fatalf("short clip TruePeak = %.2f dBTP, want ~-6.02", shortPeak)
	}

	// 4. Silence / empty returns exact floor (-70.0 LUFS, -96.0 dBTP).
	silLUFS, silPeak := MeasureLoudnessBS1770(make([]float64, 1000), 48000)
	if silLUFS != -70.0 || silPeak != -96.0 {
		t.Fatalf("silence returned LUFS=%.2f Peak=%.2f, want -70.0 / -96.0", silLUFS, silPeak)
	}
	emptyLUFS, emptyPeak := MeasureLoudnessBS1770(nil, 48000)
	if emptyLUFS != -70.0 || emptyPeak != -96.0 {
		t.Fatalf("empty returned LUFS=%.2f Peak=%.2f, want -70.0 / -96.0", emptyLUFS, emptyPeak)
	}
}

func TestMeasureTruePeak4xDetectsIntersamplePeak(t *testing.T) {
	// Fs/4 sine sampled at 45, 135, 225, 315 degrees has sample peak 0.7071 (-3.01 dBFS),
	// while continuous inter-sample True Peak reaches 1.0 (0.00 dBTP).
	samples := make([]float64, 128)
	for i := range samples {
		samples[i] = math.Sin(math.Pi/4.0 + float64(i)*math.Pi/2.0)
	}
	samplePeakDB := 20.0 * math.Log10(math.Abs(samples[0]))
	truePeakDBTP := MeasureTruePeak4xDBTP(samples)
	if truePeakDBTP <= samplePeakDB+2.5 {
		t.Fatalf("expected 4x oversampling to detect inter-sample peak above %.2f dBFS, got %.2f dBTP", samplePeakDB, truePeakDBTP)
	}
	if math.Abs(truePeakDBTP) > 0.25 {
		t.Fatalf("expected inter-sample True Peak near 0.0 dBTP, got %.2f dBTP", truePeakDBTP)
	}
}

func TestAuditWAVBytesPopulatesLUFSAndTruePeak(t *testing.T) {
	// Invalid WAV returns exact silence floor values.
	bad := AuditWAVBytes([]byte("BAD"), "bad.wav", "cue_bad", CategoryImpact, false, nil, 0)
	if bad.IntegratedLUFS != -70.0 || bad.TruePeakDBTP != -96.0 {
		t.Fatalf("decode error expected -70.0/-96.0, got %.2f/%.2f", bad.IntegratedLUFS, bad.TruePeakDBTP)
	}

	// Valid rendered WAV populates real finite LUFS and TruePeakDBTP.
	pack := SampleAudioPack("lufs-check", "LUFS Check")
	variants, _, err := RenderPack(pack, nil)
	if err != nil {
		t.Fatalf("RenderPack: %v", err)
	}
	m := AuditWAVBytes(variants[0].WAVBytes, variants[0].Filename, variants[0].CueID, CategoryImpact, false, nil, 0)
	if m.IntegratedLUFS <= -69.0 || m.TruePeakDBTP <= -90.0 {
		t.Fatalf("expected valid BS.1770 metrics, got LUFS=%.2f TruePeak=%.2f", m.IntegratedLUFS, m.TruePeakDBTP)
	}
}
