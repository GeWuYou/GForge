// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package audio

// SampleAudioPack builds a starter 4-cue procedural SFX & loop pack engineered so
// RenderPack + AuditRenderedPack passes 100% of acoustic QA gates with zero issues.
func SampleAudioPack(id, name string) AudioRecipePack {
	if id == "" {
		id = "starter-sfx"
	}
	if name == "" {
		name = "Starter SFX Pack"
	}
	return AudioRecipePack{
		SchemaVersion: 1,
		ID:            id,
		Name:          name,
		SampleRate:    DefaultSampleRate,
		PeakCeilingDB: Float64Ptr(DefaultPeakCeilingDB),
		HighpassHz:    Float64Ptr(DefaultHighpassHz),
		LowpassHz:     Float64Ptr(DefaultLowpassHz),
		ResPrefix:     DefaultResPrefix,
		Cues: []CueSpec{
			sampleUIClickCue(),
			sampleHitImpactCue(),
			samplePlasmaBurstCue(),
			sampleWindLoopCue(),
		},
	}
}

func sampleUIClickCue() CueSpec {
	return CueSpec{
		ID:                   "ui_click",
		Category:             CategoryUI,
		DurationMs:           75,
		Variants:             2,
		Loop:                 false,
		Seed:                 Int64Ptr(101),
		VoiceGroup:           "Interface",
		Priority:             1,
		MinIntervalMsec:      IntPtr(45),
		MaxConcurrentSameCue: 2,
		PitchJitter:          Float64Ptr(0.03),
		VolumeJitterDB:       Float64Ptr(0.5),
		Bus:                  "UI",
		Layers: []LayerSpec{
			{
				Type:      LayerOsc,
				Waveform:  WaveformTriangle,
				FreqStart: Float64Ptr(1650),
				FreqEnd:   Float64Ptr(880),
				Curve:     CurveExp,
				Gain:      Float64Ptr(0.65),
				Env: &EnvelopeSpec{
					AttackMs: Float64Ptr(2.0),
					DecayMs:  Float64Ptr(22.0),
				},
				Filter: &FilterSpec{
					Type: FilterBandpass,
					Freq: 1400,
					Q:    Float64Ptr(1.2),
				},
			},
			{
				Type:       LayerNoise,
				Color:      NoiseWhite,
				DurationMs: Float64Ptr(28),
				Gain:       Float64Ptr(0.25),
				Env: &EnvelopeSpec{
					AttackMs: Float64Ptr(1.0),
					DecayMs:  Float64Ptr(10.0),
				},
				Filter: &FilterSpec{
					Type: FilterHighpass,
					Freq: 2400,
					Q:    Float64Ptr(0.8),
				},
			},
		},
	}
}

func sampleHitImpactCue() CueSpec {
	return CueSpec{
		ID:                   "hit_impact",
		Category:             CategoryImpact,
		DurationMs:           180,
		Variants:             2,
		Loop:                 false,
		Seed:                 Int64Ptr(202),
		VoiceGroup:           "Combat",
		Priority:             2,
		MinIntervalMsec:      IntPtr(60),
		MaxConcurrentSameCue: 3,
		PitchJitter:          Float64Ptr(0.05),
		VolumeJitterDB:       Float64Ptr(1.0),
		Bus:                  "SFX",
		Layers: []LayerSpec{
			{
				Type:      LayerOsc,
				Waveform:  WaveformSine,
				FreqStart: Float64Ptr(185),
				FreqEnd:   Float64Ptr(52),
				Curve:     CurveExp,
				Gain:      Float64Ptr(0.85),
				Env: &EnvelopeSpec{
					AttackMs: Float64Ptr(2.0),
					DecayMs:  Float64Ptr(65.0),
				},
			},
			{
				Type:     LayerModal,
				Gain:     Float64Ptr(0.45),
				AttackMs: Float64Ptr(1.5),
				Partials: []ModalPartial{
					{Freq: 310, Gain: Float64Ptr(0.7), DecayMs: Float64Ptr(55), DropHz: 45},
					{Freq: 690, Gain: Float64Ptr(0.45), DecayMs: Float64Ptr(40), DropHz: 80},
				},
			},
			{
				Type:       LayerNoise,
				Color:      NoisePink,
				DurationMs: Float64Ptr(90),
				Gain:       Float64Ptr(0.4),
				Env: &EnvelopeSpec{
					AttackMs: Float64Ptr(1.5),
					DecayMs:  Float64Ptr(35.0),
				},
				Filter: &FilterSpec{
					Type: FilterBandpass,
					Freq: 1100,
					Q:    Float64Ptr(0.9),
				},
			},
		},
	}
}

func samplePlasmaBurstCue() CueSpec {
	return CueSpec{
		ID:                   "plasma_burst",
		Category:             CategorySkill,
		DurationMs:           320,
		Variants:             2,
		Loop:                 false,
		Seed:                 Int64Ptr(303),
		VoiceGroup:           "Combat",
		Priority:             3,
		MinIntervalMsec:      IntPtr(60),
		MaxConcurrentSameCue: 3,
		PitchJitter:          Float64Ptr(0.05),
		VolumeJitterDB:       Float64Ptr(1.0),
		Bus:                  "SFX",
		Layers: []LayerSpec{
			{
				Type:         LayerFM,
				CarrierHz:    Float64Ptr(620),
				CarrierEndHz: Float64Ptr(190),
				ModHz:        Float64Ptr(310),
				ModIndex:     Float64Ptr(3.2),
				ModDecayMs:   Float64Ptr(140),
				Gain:         Float64Ptr(0.6),
				Env: &EnvelopeSpec{
					AttackMs:  Float64Ptr(6.0),
					DecayMs:   Float64Ptr(110.0),
					Sustain:   Float64Ptr(0.3),
					ReleaseMs: Float64Ptr(85.0),
				},
				Filter: &FilterSpec{
					Type: FilterLowpass,
					Freq: 3800,
					Q:    Float64Ptr(0.85),
				},
			},
			{
				Type:      LayerOsc,
				Waveform:  WaveformSaw,
				FreqStart: Float64Ptr(260),
				FreqEnd:   Float64Ptr(95),
				Curve:     CurveSqrt,
				Gain:      Float64Ptr(0.35),
				Env: &EnvelopeSpec{
					AttackMs: Float64Ptr(4.0),
					DecayMs:  Float64Ptr(120.0),
				},
				Filter: &FilterSpec{
					Type: FilterLowpass,
					Freq: 1800,
					Q:    Float64Ptr(0.707),
				},
			},
			{
				Type:       LayerNoise,
				Color:      NoisePink,
				DurationMs: Float64Ptr(240),
				Gain:       Float64Ptr(0.35),
				Env: &EnvelopeSpec{
					AttackMs: Float64Ptr(8.0),
					DecayMs:  Float64Ptr(95.0),
				},
				Filter: &FilterSpec{
					Type: FilterBandpass,
					Freq: 2100,
					Q:    Float64Ptr(1.1),
				},
			},
		},
	}
}

func sampleWindLoopCue() CueSpec {
	return CueSpec{
		ID:                   "wind_loop",
		Category:             CategoryLoop,
		DurationMs:           1200,
		Variants:             1,
		Loop:                 true,
		Seed:                 Int64Ptr(404),
		VoiceGroup:           "Ambient",
		Priority:             0,
		MinIntervalMsec:      IntPtr(100),
		MaxConcurrentSameCue: 1,
		PitchJitter:          Float64Ptr(0.02),
		VolumeJitterDB:       Float64Ptr(0.5),
		Bus:                  "SFX",
		Layers: []LayerSpec{
			{
				Type:      LayerNoise,
				Color:     NoisePink,
				Gain:      Float64Ptr(0.75),
				FlutterMs: 140,
				Env: &EnvelopeSpec{
					AttackMs:  Float64Ptr(20.0),
					DecayMs:   Float64Ptr(40.0),
					Sustain:   Float64Ptr(1.0),
					ReleaseMs: Float64Ptr(20.0),
				},
				Filter: &FilterSpec{
					Type: FilterBandpass,
					Freq: 520,
					Q:    Float64Ptr(1.3),
				},
			},
			{
				Type:      LayerOsc,
				Waveform:  WaveformSine,
				Freq:      Float64Ptr(110),
				LockPitch: true,
				Gain:      Float64Ptr(0.15),
				Env: &EnvelopeSpec{
					AttackMs:  Float64Ptr(20.0),
					DecayMs:   Float64Ptr(40.0),
					Sustain:   Float64Ptr(1.0),
					ReleaseMs: Float64Ptr(20.0),
				},
			},
		},
	}
}
