// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package portrait

// SamplePortraitRig builds a 5-layer character bust portrait rig (bg, torso, head, blink,
// hair_front) engineered to pass all hard QA gates (A, B, C, F, U, S6) with 0 Gate G warnings.
func SamplePortraitRig(id, name string) RigSpec {
	if id == "" {
		id = "starter-portrait"
	}
	if name == "" {
		name = "Starter Live Portrait"
	}

	return RigSpec{
		SchemaVersion: 1,
		ID:            id,
		Name:          name,
		CanvasWidth:   DefaultCanvas,
		CanvasHeight:  DefaultCanvas,
		Camera:        &CameraConfig{Enabled: false},
		Layers: []LayerSpec{
			sampleBackgroundLayer(),
			sampleTorsoLayer(),
			sampleHeadLayer(),
			sampleBlinkLayer(),
			sampleHairFrontLayer(),
		},
		QA: &QAConfig{
			ProtectedPoints: []ProtectedPoint{
				{Name: "neck", LayerID: "torso", X: 0.50, Y: 0.34},
			},
		},
	}
}

func sampleBackgroundLayer() LayerSpec {
	return LayerSpec{
		ID:     "bg",
		Kind:   KindBackground,
		Role:   RoleBackground,
		ZDepth: 0,
		Bounds: []float64{0.0, 0.0, 1.0, 1.0},
		Sway: &SwaySpec{
			Mode:         SwayModeRigid,
			Amplitude:    0.0,
			WaveFreq:     1.0,
			PeriodMult:   Float64Ptr(1),
			StrandSpread: 1.0,
		},
		Motion: &MotionSpec{
			PendulumDeg:  0.0,
			PeriodMult:   Float64Ptr(1),
			FloatEnabled: false,
		},
	}
}

func sampleTorsoLayer() LayerSpec {
	return LayerSpec{
		ID:     "torso",
		Kind:   KindPart,
		Role:   RoleBody,
		ZDepth: 20,
		Bounds: []float64{0.28, 0.36, 0.72, 0.96},
		Pin:    &PinSpec{X0: 0.50, Y0: 0.92, X1: 0.50, Y1: 0.36},
		Sway: &SwaySpec{
			Mode:         SwayModeRigid,
			Amplitude:    0.0,
			WaveFreq:     1.0,
			PeriodMult:   Float64Ptr(1),
			StrandSpread: 1.0,
		},
		Motion: &MotionSpec{
			PendulumDeg:  0.0,
			PeriodMult:   Float64Ptr(1),
			FloatEnabled: false,
		},
		ChestBounce: &ChestBounceSpec{
			CX:          0.50,
			CY:          0.52,
			RX:          0.036,
			RY:          0.034,
			BreathLift:  0.004,
			JiggleAmp:   0.001,
			BreathSwell: 0.0,
			PeriodMult:  Float64Ptr(1),
		},
		OccludedBy: []string{"head", "hair_front"},
		UnderlapPx: 40,
	}
}

func sampleHeadLayer() LayerSpec {
	return LayerSpec{
		ID:     "head",
		Kind:   KindPart,
		Role:   RoleHead,
		ZDepth: 40,
		Bounds: []float64{0.38, 0.14, 0.62, 0.38},
		Pin:    &PinSpec{X0: 0.50, Y0: 0.36, X1: 0.50, Y1: 0.14},
		Sway: &SwaySpec{
			Mode:         SwayModeRigid,
			Amplitude:    0.0,
			WaveFreq:     1.0,
			PeriodMult:   Float64Ptr(1),
			StrandSpread: 1.0,
		},
		Motion: &MotionSpec{
			PendulumDeg:  1.0,
			PeriodMult:   Float64Ptr(1),
			FloatEnabled: false,
		},
		OccludedBy: []string{"hair_front"},
		UnderlapPx: 40,
	}
}

func sampleBlinkLayer() LayerSpec {
	return LayerSpec{
		ID:     "blink",
		Kind:   KindBlink,
		Role:   RoleBlink,
		ZDepth: 50,
		Bounds: []float64{0.42, 0.22, 0.58, 0.29},
		Pin:    &PinSpec{X0: 0.50, Y0: 0.36, X1: 0.50, Y1: 0.14},
		Sway: &SwaySpec{
			Mode:         SwayModeRigid,
			Amplitude:    0.0,
			WaveFreq:     1.0,
			PeriodMult:   Float64Ptr(1),
			StrandSpread: 1.0,
		},
		Motion: &MotionSpec{
			PendulumDeg:  1.0,
			PeriodMult:   Float64Ptr(1),
			FloatEnabled: false,
		},
		Blink: &BlinkSpec{
			HeadLayerID: "head",
			EyeEllipses: []EyeEllipse{
				{CX: 0.46, CY: 0.255, RX: 0.024, RY: 0.014},
				{CX: 0.54, CY: 0.255, RX: 0.024, RY: 0.014},
			},
			BlinkDurationSec: 0.16,
		},
	}
}

func sampleHairFrontLayer() LayerSpec {
	return LayerSpec{
		ID:     "hair_front",
		Kind:   KindPart,
		Role:   RoleHairFront,
		ZDepth: 60,
		Bounds: []float64{0.34, 0.14, 0.66, 0.54},
		Pin: &PinSpec{
			X0:              0.50,
			Y0:              0.16,
			X1:              0.50,
			Y1:              0.52,
			FixedRadius:     0.05,
			InfluenceRadius: 0.36,
		},
		Sway: &SwaySpec{
			Mode:         SwayModeStrandFlow,
			Amplitude:    0.012,
			WaveFreq:     1.1,
			PeriodMult:   Float64Ptr(2),
			PhaseOffset:  0.2,
			DirectionDeg: 0.0,
			Irregularity: 0.2,
			StrandSpread: 1.2,
		},
		Motion: &MotionSpec{
			PendulumDeg:  0.0,
			PeriodMult:   Float64Ptr(1),
			FloatEnabled: false,
		},
		ParentPivot: &ParentPivotSpec{
			X:           0.50,
			Y:           0.36,
			PendulumDeg: 1.0,
			PeriodMult:  Float64Ptr(1),
		},
	}
}
