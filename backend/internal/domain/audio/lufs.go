// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package audio

import "math"

// ITU-R BS.1770-4 K-weighting filter reference parameters (bilinear-generalized to any sample rate,
// reproducing exact BS.1770-4 Table 1 & Table 2 coefficients at 48 kHz).
const (
	bs1770ShelfGainDB = 3.999843853973347
	bs1770ShelfFreqHz = 1681.974450955533
	bs1770ShelfQ      = 0.7071752369554196
	bs1770ShelfVbExp  = 0.4996667741545416

	bs1770RLBFreqHz = 38.13547087602444
	bs1770RLBQ      = 0.5003270373238773

	bs1770OffsetDB       = -0.691
	bs1770AbsGateLUFS    = -70.0
	bs1770RelGateDeltaLU = 10.0
	bs1770BlockSec       = 0.4
	bs1770HopSec         = 0.1
	bs1770SilenceLUFS    = -70.0
	bs1770SilenceDBTP    = -96.0

	truePeakPhasesCount = 4
	truePeakTapsPerPh   = 12
	truePeakCenterTap   = 5
)

type bs1770Biquad struct {
	b0, b1, b2 float64
	a1, a2     float64
}

// truePeakPolyphase holds the precomputed 4-phase windowed-sinc FIR interpolator taps
// used for zero-allocation 4x oversampled True Peak estimation.
var truePeakPolyphase = buildTruePeakPolyphase()

func buildTruePeakPolyphase() [truePeakPhasesCount][truePeakTapsPerPh]float64 {
	var bank [truePeakPhasesCount][truePeakTapsPerPh]float64
	// Phase 0 represents exact integer sample positions.
	bank[0][truePeakCenterTap] = 1.0

	const halfWindow = 6.0
	for p := 1; p < truePeakPhasesCount; p++ {
		frac := float64(p) / float64(truePeakPhasesCount)
		var sum float64
		for k := range truePeakTapsPerPh {
			t := float64(k-truePeakCenterTap) - frac
			var sinc float64
			if math.Abs(t) < 1e-12 {
				sinc = 1.0
			} else {
				pt := math.Pi * t
				sinc = math.Sin(pt) / pt
			}
			// Hann window over [-6, +6] samples.
			win := 0.5 * (1.0 + math.Cos(math.Pi*t/halfWindow))
			val := sinc * win
			bank[p][k] = val
			sum += val
		}
		if sum != 0 {
			for k := range truePeakTapsPerPh {
				bank[p][k] /= sum
			}
		}
	}
	return bank
}

// bs1770Stage1Coeffs computes the Stage 1 K-weighting high-shelf pre-filter biquad
// via bilinear transform for any sample rate (exact ITU-R BS.1770-4 match at 48 kHz).
func bs1770Stage1Coeffs(sampleRate int) bs1770Biquad {
	fs := float64(max(8000, sampleRate))
	f0 := min(bs1770ShelfFreqHz, 0.45*fs)
	k := math.Tan(math.Pi * f0 / fs)
	vh := math.Pow(10.0, bs1770ShelfGainDB/20.0)
	vb := math.Pow(vh, bs1770ShelfVbExp)
	k2 := k * k
	a0 := 1.0 + k/bs1770ShelfQ + k2
	return bs1770Biquad{
		b0: (vh + vb*k/bs1770ShelfQ + k2) / a0,
		b1: 2.0 * (k2 - vh) / a0,
		b2: (vh - vb*k/bs1770ShelfQ + k2) / a0,
		a1: 2.0 * (k2 - 1.0) / a0,
		a2: (1.0 - k/bs1770ShelfQ + k2) / a0,
	}
}

// bs1770Stage2Coeffs computes the Stage 2 RLB high-pass biquad via bilinear transform
// for any sample rate (exact ITU-R BS.1770-4 Table 2 match at 48 kHz).
func bs1770Stage2Coeffs(sampleRate int) bs1770Biquad {
	fs := float64(max(8000, sampleRate))
	f0 := min(bs1770RLBFreqHz, 0.45*fs)
	k := math.Tan(math.Pi * f0 / fs)
	k2 := k * k
	a0 := 1.0 + k/bs1770RLBQ + k2
	return bs1770Biquad{
		b0: 1.0,
		b1: -2.0,
		b2: 1.0,
		a1: 2.0 * (k2 - 1.0) / a0,
		a2: (1.0 - k/bs1770RLBQ + k2) / a0,
	}
}

func applyBiquadInPlace(buf []float64, c bs1770Biquad) {
	var z1, z2 float64
	for i, x := range buf {
		y := c.b0*x + z1
		z1 = c.b1*x - c.a1*y + z2
		z2 = c.b2*x - c.a2*y
		buf[i] = y
	}
}

// MeasureTruePeak4xDBTP computes the 4x oversampled True Peak level in dBTP using
// a deterministic 4-phase windowed-sinc FIR interpolator with zero inner-loop allocations.
// Returns -96.0 dBTP for empty or silent buffers.
func MeasureTruePeak4xDBTP(samples []float64) float64 {
	n := len(samples)
	if n == 0 {
		return bs1770SilenceDBTP
	}
	maxPeak := 0.0
	for i := range n {
		if a := math.Abs(samples[i]); a > maxPeak {
			maxPeak = a
		}
		for p := 1; p < truePeakPhasesCount; p++ {
			taps := &truePeakPolyphase[p]
			var acc float64
			base := i - truePeakCenterTap
			for k := range truePeakTapsPerPh {
				idx := base + k
				if idx >= 0 && idx < n {
					acc += samples[idx] * taps[k]
				}
			}
			if a := math.Abs(acc); a > maxPeak {
				maxPeak = a
			}
		}
	}
	if maxPeak <= 0 || math.IsNaN(maxPeak) || math.IsInf(maxPeak, 0) {
		return bs1770SilenceDBTP
	}
	db := 20.0 * math.Log10(maxPeak)
	if db < bs1770SilenceDBTP {
		return bs1770SilenceDBTP
	}
	return db
}

// MeasureLoudnessBS1770 measures ITU-R BS.1770-4 K-weighted Integrated LUFS (with 400 ms
// 75%-overlapping absolute & relative gating blocks and short-clip fallback) alongside
// 4x oversampled True Peak (dBTP) for a mono signal.
func MeasureLoudnessBS1770(samples []float64, sampleRate int) (integratedLUFS float64, truePeakDBTP float64) {
	if len(samples) == 0 {
		return bs1770SilenceLUFS, bs1770SilenceDBTP
	}
	return MeasureLoudnessBS1770Channels([][]float64{samples}, sampleRate)
}

// MeasureLoudnessBS1770Channels measures ITU-R BS.1770-4 multi-channel Integrated LUFS
// (summing per-channel K-weighted mean-square powers with standard channel weights) and
// the maximum 4x oversampled True Peak (dBTP) across all channels.
func MeasureLoudnessBS1770Channels(channels [][]float64, sampleRate int) (integratedLUFS float64, truePeakDBTP float64) {
	if len(channels) == 0 || len(channels[0]) == 0 {
		return bs1770SilenceLUFS, bs1770SilenceDBTP
	}
	sr := sampleRate
	if sr <= 0 {
		sr = DefaultSampleRate
	}

	s1 := bs1770Stage1Coeffs(sr)
	s2 := bs1770Stage2Coeffs(sr)
	n := len(channels[0])
	truePeakDBTP = bs1770SilenceDBTP

	weightedKW := make([][]float64, 0, len(channels))
	weights := make([]float64, 0, len(channels))
	for chIdx, ch := range channels {
		if len(ch) == 0 {
			continue
		}
		if tp := MeasureTruePeak4xDBTP(ch); tp > truePeakDBTP {
			truePeakDBTP = tp
		}
		w := bs1770ChannelWeight(len(channels), chIdx)
		if w <= 0 {
			continue
		}
		if len(ch) < n {
			n = len(ch)
		}
		kw := make([]float64, len(ch))
		copy(kw, ch)
		applyBiquadInPlace(kw, s1)
		applyBiquadInPlace(kw, s2)
		weightedKW = append(weightedKW, kw)
		weights = append(weights, w)
	}
	if len(weightedKW) == 0 || n == 0 {
		return bs1770SilenceLUFS, truePeakDBTP
	}

	blockLen := max(1, int(math.Round(bs1770BlockSec*float64(sr))))
	if n < blockLen {
		return measureUngatedMultiLUFS(weightedKW, weights, n), truePeakDBTP
	}
	hopLen := max(1, int(math.Round(bs1770HopSec*float64(sr))))
	return measureGatedMultiLUFS(weightedKW, weights, n, blockLen, hopLen), truePeakDBTP
}

func bs1770ChannelWeight(totalCh, idx int) float64 {
	if totalCh >= 6 {
		switch idx {
		case 3: // LFE excluded from BS.1770-4 loudness sum
			return 0.0
		case 4, 5: // Ls, Rs surround channels (+1.5 dB -> ~1.41)
			return 1.41
		}
	}
	return 1.0
}

func measureUngatedMultiLUFS(kw [][]float64, weights []float64, n int) float64 {
	if n == 0 || len(kw) == 0 {
		return bs1770SilenceLUFS
	}
	invN := 1.0 / float64(n)
	var totalPower float64
	for c, ch := range kw {
		var sumSq float64
		for i := range n {
			v := ch[i]
			sumSq += v * v
		}
		totalPower += weights[c] * (sumSq * invN)
	}
	if totalPower <= 1e-12 || math.IsNaN(totalPower) || math.IsInf(totalPower, 0) {
		return bs1770SilenceLUFS
	}
	lufs := bs1770OffsetDB + 10.0*math.Log10(totalPower)
	if lufs < bs1770SilenceLUFS {
		return bs1770SilenceLUFS
	}
	return lufs
}

func measureGatedMultiLUFS(kw [][]float64, weights []float64, n, blockLen, hopLen int) float64 {
	numBlocks := 1 + (n-blockLen)/hopLen
	absPowers := make([]float64, 0, numBlocks)

	// Absolute threshold linear power corresponding to -70.0 LUFS.
	absThreshPower := math.Pow(10.0, (bs1770AbsGateLUFS-bs1770OffsetDB)/10.0)
	invBlock := 1.0 / float64(blockLen)

	var sumAbsPower float64
	for start := 0; start+blockLen <= n; start += hopLen {
		var blockPower float64
		for c, ch := range kw {
			var sumSq float64
			for i := start; i < start+blockLen; i++ {
				v := ch[i]
				sumSq += v * v
			}
			blockPower += weights[c] * (sumSq * invBlock)
		}
		if blockPower > absThreshPower {
			absPowers = append(absPowers, blockPower)
			sumAbsPower += blockPower
		}
	}
	if len(absPowers) == 0 {
		return bs1770SilenceLUFS
	}

	ungatedMean := sumAbsPower / float64(len(absPowers))
	relThreshLUFS := bs1770OffsetDB + 10.0*math.Log10(ungatedMean) - bs1770RelGateDeltaLU
	relThreshPower := math.Pow(10.0, (relThreshLUFS-bs1770OffsetDB)/10.0)

	var sumRelPower float64
	relCount := 0
	for _, p := range absPowers {
		if p > relThreshPower {
			sumRelPower += p
			relCount++
		}
	}
	if relCount == 0 {
		return bs1770SilenceLUFS
	}
	meanRel := sumRelPower / float64(relCount)
	lufs := bs1770OffsetDB + 10.0*math.Log10(meanRel)
	if lufs < bs1770SilenceLUFS {
		return bs1770SilenceLUFS
	}
	return lufs
}
