// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package portrait implements pure-Go deterministic mesh evaluation and QA auditing
// (Gates A, B, C, F, U, S6, and advisory Gate G) for layered 2D live portrait rigs.
package portrait

import (
	"encoding/json"
	"math"

	"github.com/GeWuYou/GForge/internal/domain"
)

// Supported sway deformation modes matching portrait-rig.v1.schema.json.
const (
	SwayModeRigid      = "rigid"
	SwayModeLinear     = "linear"
	SwayModeStrandFlow = "strand_flow"
	SwayModeSplineFlow = "spline_flow"
)

// Common portrait layer kinds.
const (
	KindBackground = "background"
	KindPart       = "part"
	KindBlink      = "blink"
)

// Common semantic layer roles evaluated by Gates C and G.
const (
	RoleBackground = "background"
	RoleBody       = "body"
	RoleHead       = "head"
	RoleBlink      = "blink"
	RoleHairBack   = "hair_back"
	RoleHairFront  = "hair_front"
	RoleAccessory  = "accessory"
	RoleWeapon     = "weapon"
)

// Portrait audit gate identifiers.
const (
	GateA  = "A"
	GateB  = "B"
	GateC  = "C"
	GateF  = "F"
	GateU  = "U"
	GateS6 = "S6"
	GateG  = "G"
)

// Default evaluation parameters matching audit_portrait_rig.py.
const (
	DefaultPhases = 12
	DefaultGrid   = 12
	DefaultCanvas = 1024
)

// Float64Ptr returns a pointer to v for optional float64 fields such as PeriodMult.
func Float64Ptr(v float64) *float64 {
	return &v
}

// RigSpec is the canonical v1 layered live portrait rig specification.
type RigSpec struct {
	SchemaVersion int                    `json:"schemaVersion,omitempty"`
	ID            string                 `json:"id,omitempty"`
	Name          string                 `json:"name,omitempty"`
	CanvasWidth   int                    `json:"canvasWidth"`
	CanvasHeight  int                    `json:"canvasHeight"`
	Camera        *CameraConfig          `json:"camera,omitempty"`
	QA            *QAConfig              `json:"qa,omitempty"`
	Layers        []LayerSpec            `json:"layers"`
	Provenance    *domain.ProvenanceMeta `json:"provenance,omitempty"`
}

// CameraConfig configures optional global camera sway (advised off by Gate G).
type CameraConfig struct {
	Enabled bool `json:"enabled"`
}

// QAConfig declares protected anchor points and accessory-to-host bindings for QA gates.
type QAConfig struct {
	ProtectedPoints []ProtectedPoint `json:"protectedPoints,omitempty"`
	AccessoryPairs  []AccessoryPair  `json:"accessoryPairs,omitempty"`
}

// ProtectedPoint identifies a normalized UV coordinate that must stay stationary under chestBounce.
type ProtectedPoint struct {
	Name    string  `json:"name"`
	LayerID string  `json:"layerId,omitempty"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
}

// UnmarshalJSON applies audit_portrait_rig.py defaults (x=0.5, y=0.5) when omitted.
func (p *ProtectedPoint) UnmarshalJSON(data []byte) error {
	type rawPoint struct {
		Name    string   `json:"name"`
		LayerID string   `json:"layerId"`
		X       *float64 `json:"x"`
		Y       *float64 `json:"y"`
	}
	var r rawPoint
	if err := json.Unmarshal(data, &r); err != nil {
		return err
	}
	p.Name = r.Name
	p.LayerID = r.LayerID
	p.X = 0.5
	if r.X != nil {
		p.X = *r.X
	}
	p.Y = 0.5
	if r.Y != nil {
		p.Y = *r.Y
	}
	return nil
}

// AccessoryPair links an accessory layer to its host layer for Gate S6 parity checks.
type AccessoryPair struct {
	Accessory string `json:"accessory"`
	Host      string `json:"host"`
}

// LayerSpec defines geometry, pin anchor, deformation physics, blink, and underlap budget for one layer.
type LayerSpec struct {
	ID          string           `json:"id"`
	Kind        string           `json:"kind,omitempty"`
	Role        string           `json:"role,omitempty"`
	ZDepth      int              `json:"zDepth,omitempty"`
	Bounds      []float64        `json:"bounds,omitempty"`
	Pin         *PinSpec         `json:"pin,omitempty"`
	Sway        *SwaySpec        `json:"sway,omitempty"`
	ChestBounce *ChestBounceSpec `json:"chestBounce,omitempty"`
	Motion      *MotionSpec      `json:"motion,omitempty"`
	ParentPivot *ParentPivotSpec `json:"parentPivot,omitempty"`
	Pulse       *PulseSpec       `json:"pulse,omitempty"`
	Blink       *BlinkSpec       `json:"blink,omitempty"`
	OccludedBy  []string         `json:"occludedBy,omitempty"`
	UnderlapPx  float64          `json:"underlapPx,omitempty"`
}

// PinSpec defines the normalized pin root, sway axis endpoint, and influence falloff radii.
type PinSpec struct {
	X0              float64 `json:"x0"`
	Y0              float64 `json:"y0"`
	X1              float64 `json:"x1"`
	Y1              float64 `json:"y1"`
	FixedRadius     float64 `json:"fixedRadius"`
	InfluenceRadius float64 `json:"influenceRadius"`
}

// UnmarshalJSON applies audit_portrait_rig.py pin defaults when coordinates are omitted.
func (p *PinSpec) UnmarshalJSON(data []byte) error {
	type rawPin struct {
		X0              *float64 `json:"x0"`
		Y0              *float64 `json:"y0"`
		X1              *float64 `json:"x1"`
		Y1              *float64 `json:"y1"`
		FixedRadius     float64  `json:"fixedRadius"`
		InfluenceRadius float64  `json:"influenceRadius"`
	}
	var r rawPin
	if err := json.Unmarshal(data, &r); err != nil {
		return err
	}
	p.X0 = 0.5
	if r.X0 != nil {
		p.X0 = *r.X0
	}
	p.Y0 = 0.2
	if r.Y0 != nil {
		p.Y0 = *r.Y0
	}
	p.X1 = p.X0
	if r.X1 != nil {
		p.X1 = *r.X1
	}
	p.Y1 = math.Min(1.0, p.Y0+0.5)
	if r.Y1 != nil {
		p.Y1 = *r.Y1
	}
	p.FixedRadius = r.FixedRadius
	p.InfluenceRadius = r.InfluenceRadius
	return nil
}

// SwaySpec configures mesh wave deformation along or across a layer's pin axis.
type SwaySpec struct {
	Mode         string   `json:"mode"`
	Amplitude    float64  `json:"amplitude"`
	WaveFreq     float64  `json:"waveFreq"`
	PeriodMult   *float64 `json:"periodMult,omitempty"`
	PhaseOffset  float64  `json:"phaseOffset"`
	DirectionDeg float64  `json:"directionDeg"`
	Irregularity float64  `json:"irregularity"`
	StrandSpread float64  `json:"strandSpread"`
}

// UnmarshalJSON applies audit_portrait_rig.py sway defaults when fields are omitted.
func (s *SwaySpec) UnmarshalJSON(data []byte) error {
	type rawSway struct {
		Mode         *string  `json:"mode"`
		Amplitude    float64  `json:"amplitude"`
		WaveFreq     *float64 `json:"waveFreq"`
		PeriodMult   *float64 `json:"periodMult"`
		PhaseOffset  float64  `json:"phaseOffset"`
		DirectionDeg float64  `json:"directionDeg"`
		Irregularity float64  `json:"irregularity"`
		StrandSpread *float64 `json:"strandSpread"`
	}
	var r rawSway
	if err := json.Unmarshal(data, &r); err != nil {
		return err
	}
	s.Mode = SwayModeRigid
	if r.Mode != nil {
		s.Mode = *r.Mode
	}
	s.Amplitude = r.Amplitude
	s.WaveFreq = 1.0
	if r.WaveFreq != nil {
		s.WaveFreq = *r.WaveFreq
	}
	s.PeriodMult = r.PeriodMult
	s.PhaseOffset = r.PhaseOffset
	s.DirectionDeg = r.DirectionDeg
	s.Irregularity = r.Irregularity
	s.StrandSpread = 1.0
	if r.StrandSpread != nil {
		s.StrandSpread = *r.StrandSpread
	}
	return nil
}

// ChestBounceSpec configures localized Gaussian breathing lift and secondary motion.
type ChestBounceSpec struct {
	CX          float64  `json:"cx"`
	CY          float64  `json:"cy"`
	RX          float64  `json:"rx"`
	RY          float64  `json:"ry"`
	BreathLift  float64  `json:"breathLift"`
	JiggleAmp   float64  `json:"jiggleAmp"`
	BreathSwell float64  `json:"breathSwell"`
	PeriodMult  *float64 `json:"periodMult,omitempty"`
	PhaseOffset float64  `json:"phaseOffset"`
}

// UnmarshalJSON applies audit_portrait_rig.py center defaults (cx=0.5, cy=0.5) when omitted.
func (c *ChestBounceSpec) UnmarshalJSON(data []byte) error {
	type rawChestBounce struct {
		CX          *float64 `json:"cx"`
		CY          *float64 `json:"cy"`
		RX          float64  `json:"rx"`
		RY          float64  `json:"ry"`
		BreathLift  float64  `json:"breathLift"`
		JiggleAmp   float64  `json:"jiggleAmp"`
		BreathSwell float64  `json:"breathSwell"`
		PeriodMult  *float64 `json:"periodMult"`
		PhaseOffset float64  `json:"phaseOffset"`
	}
	var r rawChestBounce
	if err := json.Unmarshal(data, &r); err != nil {
		return err
	}
	c.CX = 0.5
	if r.CX != nil {
		c.CX = *r.CX
	}
	c.CY = 0.5
	if r.CY != nil {
		c.CY = *r.CY
	}
	c.RX = r.RX
	c.RY = r.RY
	c.BreathLift = r.BreathLift
	c.JiggleAmp = r.JiggleAmp
	c.BreathSwell = r.BreathSwell
	c.PeriodMult = r.PeriodMult
	c.PhaseOffset = r.PhaseOffset
	return nil
}

// MotionSpec configures rigid pendulum rotation around the pin root and optional vertical float.
type MotionSpec struct {
	PendulumDeg  float64  `json:"pendulumDeg"`
	PeriodMult   *float64 `json:"periodMult,omitempty"`
	PhaseOffset  float64  `json:"phaseOffset"`
	FloatEnabled bool     `json:"floatEnabled"`
	FloatAmp     float64  `json:"floatAmp"`
}

// UnmarshalJSON applies audit_portrait_rig.py floatAmp default (0.005) when omitted.
func (m *MotionSpec) UnmarshalJSON(data []byte) error {
	type rawMotion struct {
		PendulumDeg  float64  `json:"pendulumDeg"`
		PeriodMult   *float64 `json:"periodMult"`
		PhaseOffset  float64  `json:"phaseOffset"`
		FloatEnabled bool     `json:"floatEnabled"`
		FloatAmp     *float64 `json:"floatAmp"`
	}
	var r rawMotion
	if err := json.Unmarshal(data, &r); err != nil {
		return err
	}
	m.PendulumDeg = r.PendulumDeg
	m.PeriodMult = r.PeriodMult
	m.PhaseOffset = r.PhaseOffset
	m.FloatEnabled = r.FloatEnabled
	m.FloatAmp = 0.005
	if r.FloatAmp != nil {
		m.FloatAmp = *r.FloatAmp
	}
	return nil
}

// ParentPivotSpec applies inherited pendulum rotation from a parent joint pivot.
type ParentPivotSpec struct {
	X           float64  `json:"x"`
	Y           float64  `json:"y"`
	PendulumDeg float64  `json:"pendulumDeg"`
	PeriodMult  *float64 `json:"periodMult,omitempty"`
	PhaseOffset float64  `json:"phaseOffset"`
}

// UnmarshalJSON applies audit_portrait_rig.py pivot center defaults (x=0.5, y=0.5) when omitted.
func (p *ParentPivotSpec) UnmarshalJSON(data []byte) error {
	type rawParentPivot struct {
		X           *float64 `json:"x"`
		Y           *float64 `json:"y"`
		PendulumDeg float64  `json:"pendulumDeg"`
		PeriodMult  *float64 `json:"periodMult"`
		PhaseOffset float64  `json:"phaseOffset"`
	}
	var r rawParentPivot
	if err := json.Unmarshal(data, &r); err != nil {
		return err
	}
	p.X = 0.5
	if r.X != nil {
		p.X = *r.X
	}
	p.Y = 0.5
	if r.Y != nil {
		p.Y = *r.Y
	}
	p.PendulumDeg = r.PendulumDeg
	p.PeriodMult = r.PeriodMult
	p.PhaseOffset = r.PhaseOffset
	return nil
}

// PulseSpec configures periodic emissive or opacity pulsing checked by Gate B.
type PulseSpec struct {
	Enabled     bool     `json:"enabled,omitempty"`
	Amplitude   float64  `json:"amplitude,omitempty"`
	PeriodMult  *float64 `json:"periodMult,omitempty"`
	PhaseOffset float64  `json:"phaseOffset,omitempty"`
}

// BlinkSpec binds a blink overlay layer to its head host and eye ellipses.
type BlinkSpec struct {
	HeadLayerID      string       `json:"headLayerId,omitempty"`
	EyeEllipses      []EyeEllipse `json:"eyeEllipses"`
	BlinkDurationSec float64      `json:"blinkDurationSec"`
}

// EyeEllipse defines one normalized eye region masked by a blink overlay.
type EyeEllipse struct {
	CX float64 `json:"cx"`
	CY float64 `json:"cy"`
	RX float64 `json:"rx"`
	RY float64 `json:"ry"`
}

// CanvasSize reports the integer pixel dimensions evaluated by AuditRig.
type CanvasSize struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// LayerMeshMetrics captures Gate A triangle flip counts and edge stretch bounds for one layer.
type LayerMeshMetrics struct {
	Flips      int     `json:"flips"`
	MinStretch float64 `json:"minStretch"`
	MaxStretch float64 `json:"maxStretch"`
}

// GateResult summarizes the pass/fail status, messages, and optional metrics for one audit gate.
type GateResult struct {
	Name              string                      `json:"name"`
	Passed            bool                        `json:"passed"`
	Failures          []string                    `json:"failures,omitempty"`
	Warnings          []string                    `json:"warnings,omitempty"`
	Metrics           map[string]LayerMeshMetrics `json:"metrics,omitempty"`
	ProtectedPointsPx map[string]float64          `json:"protectedPointsPx,omitempty"`
	MaxDispPx         map[string]float64          `json:"maxDispPx,omitempty"`
}

// RigAuditReport aggregates all hard gates (A, B, C, F, U, S6) and advisory Gate G.
type RigAuditReport struct {
	Passed     bool                  `json:"passed"`
	Canvas     CanvasSize            `json:"canvas"`
	Phases     int                   `json:"phases"`
	Grid       int                   `json:"grid"`
	LayerCount int                   `json:"layerCount"`
	Gates      map[string]GateResult `json:"gates"`
}
