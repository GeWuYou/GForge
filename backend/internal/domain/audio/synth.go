// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package audio

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
)

const twoPi = 2.0 * math.Pi

func polyBLEP(t, dt float64) float64 {
	if dt <= 0.0 {
		return 0.0
	}
	if t < dt {
		x := t / dt
		return x + x - x*x - 1.0
	}
	if t > 1.0-dt {
		x := (t - 1.0) / dt
		return x*x + x + x + 1.0
	}
	return 0.0
}

func biquadProcess(samples []float64, sr int, filterType string, freq, q float64) []float64 {
	if len(samples) == 0 {
		return nil
	}
	srF := float64(max(1, sr))
	freq = max(10.0, min(freq, srF*0.45))
	q = max(0.1, q)
	w0 := twoPi * freq / srF
	cosW0 := math.Cos(w0)
	sinW0 := math.Sin(w0)
	alpha := sinW0 / (2.0 * q)

	b0, b1, b2, a0, a1, a2, ok := biquadCoeffs(filterType, cosW0, alpha)
	if !ok {
		out := make([]float64, len(samples))
		copy(out, samples)
		return out
	}

	nb0, nb1, nb2 := b0/a0, b1/a0, b2/a0
	na1, na2 := a1/a0, a2/a0
	out := make([]float64, len(samples))
	var x1, x2, y1, y2 float64
	for i, x0 := range samples {
		y0 := nb0*x0 + nb1*x1 + nb2*x2 - na1*y1 - na2*y2
		out[i] = y0
		x2, x1 = x1, x0
		y2, y1 = y1, y0
	}
	return out
}

func biquadCoeffs(filterType string, cosW0, alpha float64) (b0, b1, b2, a0, a1, a2 float64, ok bool) {
	switch strings.ToLower(filterType) {
	case FilterLowpass:
		b0 = (1.0 - cosW0) * 0.5
		b1 = 1.0 - cosW0
		b2 = b0
	case FilterHighpass:
		b0 = (1.0 + cosW0) * 0.5
		b1 = -(1.0 + cosW0)
		b2 = b0
	case FilterBandpass:
		b0 = alpha
		b1 = 0.0
		b2 = -alpha
	default:
		return 0, 0, 0, 0, 0, 0, false
	}
	a0 = 1.0 + alpha
	a1 = -2.0 * cosW0
	a2 = 1.0 - alpha
	return b0, b1, b2, a0, a1, a2, true
}

func applyFilter(samples []float64, sr int, flt *FilterSpec) []float64 {
	if flt == nil {
		return samples
	}
	freq := flt.Freq
	if freq <= 0 {
		freq = 2000.0
	}
	q := floatOr(flt.Q, 0.707)
	return biquadProcess(samples, sr, flt.Type, freq, q)
}

func envelopeValue(tSec, durSec float64, env *EnvelopeSpec) float64 {
	if env == nil {
		att := min(0.004, durSec*0.1)
		rel := min(0.015, durSec*0.25)
		v := 1.0
		if att > 0.0 && tSec < att {
			v *= tSec / att
		}
		if rel > 0.0 && tSec > durSec-rel {
			v *= max(0.0, (durSec-tSec)/rel)
		}
		return v
	}

	attack := max(0.0005, floatOr(env.AttackMs, 3.0)/1000.0)
	if env.DecayMs != nil && env.Sustain == nil {
		tau := max(0.001, *env.DecayMs/1000.0)
		attEnv := min(1.0, tSec/attack)
		return attEnv * math.Exp(-max(0.0, tSec-attack*0.2)/tau)
	}

	decay := max(0.001, floatOr(env.DecayMs, 40.0)/1000.0)
	sustain := max(0.0, min(1.0, floatOr(env.Sustain, 0.5)))
	release := max(0.002, floatOr(env.ReleaseMs, 30.0)/1000.0)
	relStart := max(attack, durSec-release)

	var base float64
	if tSec < attack {
		base = tSec / attack
	} else if tSec < attack+decay {
		frac := (tSec - attack) / decay
		base = 1.0 - (1.0-sustain)*frac
	} else {
		base = sustain
	}
	if tSec > relStart {
		base *= max(0.0, (durSec-tSec)/max(0.0005, durSec-relStart))
	}
	return base
}

func newVariantRNG(baseSeed int64, variantIdx int) *rand.Rand {
	// #nosec G115 -- deterministic seed mixing for reproducible audio synthesis.
	s1 := uint64(baseSeed + int64(variantIdx)*9973)
	s2 := s1 ^ 0x9e3779b97f4a7c15
	// #nosec G404 -- deterministic fixed-seed PCG for reproducible audio synthesis.
	return rand.New(rand.NewPCG(s1, s2))
}

func rngUniform(rng *rand.Rand, lo, hi float64) float64 {
	return lo + rng.Float64()*(hi-lo)
}

func defaultCueSeed(cueID string) int64 {
	var sum int64
	for _, r := range cueID {
		sum += int64(r)
	}
	return sum*131 + 17
}

func renderLayer(
	layer LayerSpec,
	sampleRate int,
	cueDurMs float64,
	variantIdx int,
	rng *rand.Rand,
	loader SampleLoader,
	sampleCache map[string][]float64,
) (int, []float64, error) {
	ltype := strings.ToLower(layer.Type)
	if ltype == "" {
		ltype = LayerOsc
	}
	delayMs := max(0.0, layer.DelayMs)
	durMs := floatOr(layer.DurationMs, max(10.0, cueDurMs-delayMs))
	gain := floatOr(layer.Gain, 0.5)

	pitchScale := 1.0
	if variantIdx > 0 {
		pitchScale += rngUniform(rng, -0.04, 0.04)
	}
	if layer.LockPitch {
		pitchScale = 1.0
	}

	startIdx := max(0, int(delayMs*float64(sampleRate)/1000.0))
	n := max(1, int(durMs*float64(sampleRate)/1000.0))
	durSec := float64(n) / float64(sampleRate)

	var (
		buf []float64
		err error
	)
	switch ltype {
	case LayerOsc:
		buf = renderOscLayer(layer, sampleRate, n, durSec, gain, pitchScale)
	case LayerFM:
		buf = renderFMLayer(layer, sampleRate, n, durMs, durSec, gain, pitchScale)
	case LayerModal:
		buf = renderModalLayer(layer, sampleRate, n, gain, pitchScale)
	case LayerNoise:
		buf = renderNoiseLayer(layer, sampleRate, n, durSec, gain, rng)
	case LayerPluck:
		buf = renderPluckLayer(layer, sampleRate, n, gain, pitchScale, rng)
	case LayerSample:
		buf, err = renderSampleLayer(layer, sampleRate, n, gain, pitchScale, variantIdx, loader, sampleCache)
		if err != nil {
			return startIdx, nil, err
		}
		if len(buf) == 0 {
			return startIdx, nil, nil
		}
	default:
		buf = make([]float64, n)
	}

	buf = applyFilter(buf, sampleRate, layer.Filter)
	return startIdx, buf, nil
}

func renderOscLayer(layer LayerSpec, sr, n int, durSec, gain, pitchScale float64) []float64 {
	wf := strings.ToLower(layer.Waveform)
	if wf == "" {
		wf = WaveformSine
	}
	f0 := floatOr(layer.FreqStart, floatOr(layer.Freq, 440.0)) * pitchScale
	f1 := f0
	if layer.FreqEnd != nil {
		f1 = *layer.FreqEnd * pitchScale
	}
	curve := strings.ToLower(layer.Curve)
	buf := make([]float64, n)
	denom := float64(max(1, n-1))
	srF := float64(sr)
	phase := 0.0

	for i := range n {
		u := float64(i) / denom
		freq := sweepFreq(f0, f1, u, curve)
		dt := max(0.0, freq/srF)
		phase = math.Mod(phase+dt, 1.0)
		s := oscSample(wf, phase, dt)
		buf[i] = s * envelopeValue(float64(i)/srF, durSec, layer.Env) * gain
	}
	return buf
}

func sweepFreq(f0, f1, u float64, curve string) float64 {
	switch curve {
	case CurveSqrt:
		return f0 + (f1-f0)*math.Sqrt(u)
	case CurveExp:
		if f0 > 0.0 && f1 > 0.0 {
			return f0 * math.Pow(f1/f0, u)
		}
		return f0 + (f1-f0)*u
	default:
		return f0 + (f1-f0)*u
	}
}

func oscSample(wf string, phase, dt float64) float64 {
	switch wf {
	case WaveformSquare:
		base := -1.0
		if phase < 0.5 {
			base = 1.0
		}
		return base + polyBLEP(phase, dt) - polyBLEP(math.Mod(phase+0.5, 1.0), dt)
	case WaveformSaw:
		return (2.0*phase - 1.0) - polyBLEP(phase, dt)
	case WaveformTriangle:
		return 4.0*math.Abs(phase-0.5) - 1.0
	default:
		return math.Sin(twoPi * phase)
	}
}

func renderFMLayer(layer LayerSpec, sr, n int, durMs, durSec, gain, pitchScale float64) []float64 {
	c0 := floatOr(layer.CarrierHz, 440.0) * pitchScale
	c1 := c0
	if layer.CarrierEndHz != nil {
		c1 = *layer.CarrierEndHz * pitchScale
	}
	mHz := c0 * 1.5 * pitchScale
	if layer.ModHz != nil {
		mHz = *layer.ModHz * pitchScale
	}
	mIdx := floatOr(layer.ModIndex, 2.5)
	mDecay := max(0.005, floatOr(layer.ModDecayMs, durMs*0.6)/1000.0)

	buf := make([]float64, n)
	denom := float64(max(1, n-1))
	srF := float64(sr)
	var cPhase, mPhase float64
	for i := range n {
		tSec := float64(i) / srF
		u := float64(i) / denom
		cFreq := c0 + (c1-c0)*u
		cPhase += twoPi * cFreq / srF
		mPhase += twoPi * mHz / srF
		idxNow := mIdx * math.Exp(-tSec/mDecay)
		s := math.Sin(cPhase + idxNow*math.Sin(mPhase))
		buf[i] = s * envelopeValue(tSec, durSec, layer.Env) * gain
	}
	return buf
}

func renderModalLayer(layer LayerSpec, sr, n int, gain, pitchScale float64) []float64 {
	buf := make([]float64, n)
	att := max(0.0005, floatOr(layer.AttackMs, 1.5)/1000.0)
	srF := float64(sr)
	for _, p := range layer.Partials {
		freq := p.Freq
		if freq <= 0 {
			freq = 440.0
		}
		baseHz := freq * pitchScale
		pGain := floatOr(p.Gain, 0.5) * gain
		decayS := max(0.004, floatOr(p.DecayMs, 80.0)/1000.0)
		pDelay := max(0, int(p.DelayMs*srF/1000.0))
		for i := pDelay; i < n; i++ {
			tSec := float64(i-pDelay) / srF
			phase := twoPi * (baseHz*tSec + p.DropHz*0.022*(1.0-math.Exp(-tSec/0.022)))
			envV := min(1.0, tSec/att) * math.Exp(-tSec/decayS)
			buf[i] += math.Sin(phase) * pGain * envV
		}
	}
	return buf
}

func renderNoiseLayer(layer LayerSpec, sr, n int, durSec, gain float64, rng *rand.Rand) []float64 {
	color := strings.ToLower(layer.Color)
	buf := make([]float64, n)
	srF := float64(sr)
	var b0, b1, b2 float64
	flutterStep := 0
	if layer.FlutterMs > 0 {
		flutterStep = max(1, int(layer.FlutterMs*srF/1000.0))
	}
	flPrev := rngUniform(rng, 0.55, 1.0)
	flNext := rngUniform(rng, 0.55, 1.0)

	for i := range n {
		w := rngUniform(rng, -1.0, 1.0)
		var s float64
		switch color {
		case NoisePink:
			b0 = 0.99765*b0 + w*0.0990460
			b1 = 0.96300*b1 + w*0.2965164
			b2 = 0.57000*b2 + w*1.0526913
			s = (b0 + b1 + b2 + w*0.1848) * 0.22
		case NoiseCrackle:
			if math.Abs(w) > 0.88 {
				s = w
			} else {
				s = w * 0.06
			}
		default:
			s = w
		}
		if flutterStep > 0 {
			pos := i % flutterStep
			if pos == 0 && i > 0 {
				flPrev = flNext
				flNext = rngUniform(rng, 0.52, 1.0)
			}
			s *= flPrev + (flNext-flPrev)*(float64(pos)/float64(flutterStep))
		}
		buf[i] = s * envelopeValue(float64(i)/srF, durSec, layer.Env) * gain
	}
	return buf
}

func renderPluckLayer(layer LayerSpec, sr, n int, gain, pitchScale float64, rng *rand.Rand) []float64 {
	freq := max(30.0, floatOr(layer.Freq, 220.0)*pitchScale)
	damping := max(0.85, min(0.999, floatOr(layer.Damping, 0.988)))
	brightness := max(0.1, min(0.95, floatOr(layer.Brightness, 0.5)))
	period := max(2, int(math.Round(float64(sr)/freq)))

	ring := make([]float64, period)
	for i := range ring {
		ring[i] = rngUniform(rng, -1.0, 1.0)
	}
	buf := make([]float64, n)
	for i := range n {
		idx := i % period
		nxt := (idx + 1) % period
		val := ring[idx]
		buf[i] = val * gain
		ring[idx] = damping * (brightness*val + (1.0-brightness)*ring[nxt])
	}
	return buf
}

func renderSampleLayer(
	layer LayerSpec,
	sr, n int,
	gain, pitchScale float64,
	variantIdx int,
	loader SampleLoader,
	sampleCache map[string][]float64,
) ([]float64, error) {
	sourceName := layer.Source
	if len(layer.VariantSources) > 0 {
		sourceName = layer.VariantSources[variantIdx%len(layer.VariantSources)]
	}
	if sourceName == "" {
		return nil, nil
	}
	src, cached := sampleCache[sourceName]
	if !cached {
		if loader == nil {
			return nil, domain.InvalidInputError(fmt.Sprintf("sample layer %q requires a SampleLoader", sourceName), nil)
		}
		loaded, err := loader(sourceName, sr)
		if err != nil {
			return nil, fmt.Errorf("load sample %q: %w", sourceName, err)
		}
		src = loaded
		sampleCache[sourceName] = src
	}
	if len(src) == 0 {
		return nil, nil
	}

	speed := floatOr(layer.Speed, 1.0) * pitchScale
	offsetSamples := layer.OffsetMs * float64(sr) / 1000.0
	attSamples := max(1.0, floatOr(layer.AttackMs, 1.0)*float64(sr)/1000.0)
	buf := make([]float64, n)
	maxPos := float64(len(src) - 1)
	for i := range n {
		pos := offsetSamples + float64(i)*speed
		if pos < 0 {
			continue
		}
		if pos >= maxPos {
			break
		}
		idx := int(pos)
		frac := pos - float64(idx)
		s := src[idx] + (src[idx+1]-src[idx])*frac
		attV := min(1.0, float64(i)/attSamples)
		buf[i] = s * attV * gain
	}
	return buf, nil
}
