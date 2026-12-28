// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package portrait

import (
	"math"
	"sort"
)

const (
	eps      = 1e-6
	degToRad = math.Pi / 180.0
)

// UVPoint is a normalized [0, 1] texture coordinate pair.
type UVPoint struct {
	U float64
	V float64
}

// MeshTriangle holds vertex indices for one triangle in a grid mesh.
type MeshTriangle struct {
	A int
	B int
	C int
}

// MeshEdge holds vertex indices and pixel rest length for one unique grid mesh edge.
type MeshEdge struct {
	A       int
	B       int
	RestLen float64
}

// GridMesh holds the triangulated UV vertices, triangles, and unique edges of a layer mesh.
type GridMesh struct {
	UVs       []UVPoint
	Triangles []MeshTriangle
	Edges     []MeshEdge
}

// EvalVertex evaluates deformed pixel coordinates (xPx, yPx) of normalized UV point (u, v)
// at loop phase in [0, 1], with exact mathematical parity to audit_portrait_rig.py.
func EvalVertex(layer LayerSpec, u, v, phase, canvasW, canvasH float64) (float64, float64) {
	x0, y0, x1, y1, fixedR, inflR := resolvePin(layer.Pin)

	du := u - x0
	dv := v - y0
	dist := math.Hypot(du, dv)
	ax := x1 - x0
	ay := y1 - y0
	axisLen := math.Hypot(ax, ay)

	tx, ty := 0.0, 1.0
	if axisLen > eps {
		tx, ty = ax/axisLen, ay/axisLen
	}
	nx, ny := -ty, tx

	weight := evalPinWeight(du, dv, dist, ax, ay, axisLen, fixedR, inflR)
	dxU, dyU := evalSwayDelta(layer.Sway, du, dv, dist, tx, ty, nx, ny, weight, phase)
	cbDX, cbDY := evalChestBounceDelta(layer.ChestBounce, u, v, phase)
	dxU += cbDX
	dyU += cbDY

	xPx := (u + dxU) * canvasW
	yPx := (v + dyU) * canvasH

	xPx, yPx = applyMotion(layer.Motion, xPx, yPx, x0, y0, phase, canvasW, canvasH)
	xPx, yPx = applyParentPivot(layer.ParentPivot, xPx, yPx, phase, canvasW, canvasH)
	return xPx, yPx
}

// ComputeMaxDispPx computes additive worst-case theoretical displacement in pixels for Gate U.
func ComputeMaxDispPx(layer LayerSpec, canvasW, canvasH float64) float64 {
	if layer.Kind == KindBackground {
		return 0.0
	}

	scale := math.Max(canvasW, canvasH)
	bounds := layerBounds(layer)
	pinU, pinV := pinRoot(layer)

	swayPx := computeSwayDispPx(layer.Sway, scale)
	pendPx, floatPx := computeMotionDispPx(layer.Motion, bounds, pinU, pinV, canvasW, canvasH)
	parentPx := computeParentPivotDispPx(layer.ParentPivot, bounds, canvasW, canvasH)
	chestPx := computeChestDispPx(layer.ChestBounce, canvasH)

	return swayPx + pendPx + parentPx + floatPx + chestPx
}

// BuildGridMesh constructs a grid x grid triangulated UV mesh and its unique rest-length edges.
func BuildGridMesh(bounds [4]float64, grid int, canvasW, canvasH float64) GridMesh {
	if grid < 1 {
		grid = 1
	}
	x0, y0, x1, y1 := bounds[0], bounds[1], bounds[2], bounds[3]
	cols := grid + 1

	uvs := make([]UVPoint, 0, cols*cols)
	for j := 0; j < cols; j++ {
		v := y0 + (y1-y0)*(float64(j)/float64(grid))
		for i := 0; i < cols; i++ {
			u := x0 + (x1-x0)*(float64(i)/float64(grid))
			uvs = append(uvs, UVPoint{U: u, V: v})
		}
	}

	type edgeKey struct {
		a int
		b int
	}
	triangles := make([]MeshTriangle, 0, grid*grid*2)
	edgeSet := make(map[edgeKey]struct{}, grid*grid*5)
	for j := 0; j < grid; j++ {
		for i := 0; i < grid; i++ {
			p00 := j*cols + i
			p10 := p00 + 1
			p01 := p00 + cols
			p11 := p01 + 1
			triangles = append(triangles,
				MeshTriangle{A: p00, B: p10, C: p11},
				MeshTriangle{A: p00, B: p11, C: p01},
			)
			for _, pair := range [5][2]int{{p00, p10}, {p10, p11}, {p11, p01}, {p01, p00}, {p00, p11}} {
				a, b := pair[0], pair[1]
				if a > b {
					a, b = b, a
				}
				edgeSet[edgeKey{a: a, b: b}] = struct{}{}
			}
		}
	}

	keys := make([]edgeKey, 0, len(edgeSet))
	for k := range edgeSet {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].a != keys[j].a {
			return keys[i].a < keys[j].a
		}
		return keys[i].b < keys[j].b
	})

	edges := make([]MeshEdge, 0, len(keys))
	for _, k := range keys {
		ua, va := uvs[k.a].U, uvs[k.a].V
		ub, vb := uvs[k.b].U, uvs[k.b].V
		restLen := math.Hypot((ub-ua)*canvasW, (vb-va)*canvasH)
		edges = append(edges, MeshEdge{A: k.a, B: k.b, RestLen: restLen})
	}
	return GridMesh{UVs: uvs, Triangles: triangles, Edges: edges}
}

func resolvePin(pin *PinSpec) (float64, float64, float64, float64, float64, float64) {
	if pin == nil {
		return 0.5, 0.2, 0.5, 0.7, 0.0, 0.0
	}
	return pin.X0, pin.Y0, pin.X1, pin.Y1, pin.FixedRadius, pin.InfluenceRadius
}

func pinRoot(layer LayerSpec) (float64, float64) {
	if layer.Pin == nil {
		return 0.5, 0.2
	}
	return layer.Pin.X0, layer.Pin.Y0
}

func layerBounds(layer LayerSpec) [4]float64 {
	if len(layer.Bounds) == 4 &&
		isFinite(layer.Bounds[0]) &&
		isFinite(layer.Bounds[1]) &&
		isFinite(layer.Bounds[2]) &&
		isFinite(layer.Bounds[3]) {
		return [4]float64{layer.Bounds[0], layer.Bounds[1], layer.Bounds[2], layer.Bounds[3]}
	}
	return [4]float64{0.1, 0.1, 0.9, 0.9}
}

func evalPinWeight(du, dv, dist, ax, ay, axisLen, fixedR, inflR float64) float64 {
	if inflR > fixedR+1e-9 {
		rawW := clamp((dist-fixedR)/(inflR-fixedR), 0.0, 1.0)
		return rawW * rawW * (3.0 - 2.0*rawW)
	}
	if axisLen > eps {
		along := clamp((du*ax+dv*ay)/(axisLen*axisLen), 0.0, 1.0)
		return along * along * (3.0 - 2.0*along)
	}
	return 0.0
}

func evalSwayDelta(
	sway *SwaySpec,
	du, dv, dist, tx, ty, nx, ny, weight, phase float64,
) (float64, float64) {
	if sway == nil || sway.Amplitude == 0.0 {
		return 0.0, 0.0
	}
	mode := effectiveSwayMode(sway)
	amp := sway.Amplitude
	sPeriod := effectivePeriodMult(sway.PeriodMult)
	sPhase := sway.PhaseOffset
	dirRad := sway.DirectionDeg * degToRad

	switch mode {
	case SwayModeLinear:
		theta := 2.0*math.Pi*sPeriod*phase + sPhase
		disp := amp * weight * math.Sin(theta)
		return disp * math.Cos(dirRad), disp * math.Sin(dirRad)
	case SwayModeStrandFlow:
		perp := du*nx + dv*ny
		alongD := math.Max(0.0, du*tx+dv*ty)
		theta := 2.0*math.Pi*sPeriod*phase +
			sPhase -
			2.0*math.Pi*sway.WaveFreq*alongD +
			2.0*math.Pi*sway.StrandSpread*perp
		disp := amp * weight * (math.Sin(theta) + 0.35*sway.Irregularity*math.Sin(2.0*theta+0.7))
		return disp * math.Cos(dirRad), disp * math.Sin(dirRad)
	case SwayModeSplineFlow:
		theta := 2.0*math.Pi*sPeriod*phase + sPhase - 2.0*math.Pi*sway.WaveFreq*dist
		nDisp := amp * weight * math.Sin(theta)
		tDisp := 0.8 * amp * weight * math.Cos(theta)
		cDir, sDir := math.Cos(dirRad), math.Sin(dirRad)
		rnx, rny := nx*cDir-ny*sDir, nx*sDir+ny*cDir
		rtx, rty := tx*cDir-ty*sDir, tx*sDir+ty*cDir
		return nDisp*rnx + tDisp*rtx, nDisp*rny + tDisp*rty
	default:
		return 0.0, 0.0
	}
}

func evalChestBounceDelta(cb *ChestBounceSpec, u, v, phase float64) (float64, float64) {
	if cb == nil {
		return 0.0, 0.0
	}
	cbPeriod := effectivePeriodMult(cb.PeriodMult)
	cbTheta := 2.0*math.Pi*cbPeriod*phase + cb.PhaseOffset
	dxU, dyU := 0.0, 0.0

	if cb.RX > 1e-9 && cb.RY > 1e-9 {
		rxTerm := (u - cb.CX) / cb.RX
		ryTerm := (v - cb.CY) / cb.RY
		r2 := rxTerm*rxTerm + ryTerm*ryTerm
		gauss := math.Exp(-0.5 * math.Min(r2, 700.0))
		dyU += gauss * (-cb.BreathLift*math.Sin(cbTheta) - cb.JiggleAmp*math.Sin(2.0*cbTheta-0.4))
	}
	if cb.BreathSwell != 0.0 {
		sFactor := cb.BreathSwell * math.Sin(cbTheta)
		dxU += sFactor * (u - cb.CX)
		dyU += sFactor * (v - cb.CY)
	}
	return dxU, dyU
}

func applyMotion(
	motion *MotionSpec,
	xPx, yPx, x0, y0, phase, canvasW, canvasH float64,
) (float64, float64) {
	if motion == nil {
		return xPx, yPx
	}
	mPeriod := effectivePeriodMult(motion.PeriodMult)
	mTheta := 2.0*math.Pi*mPeriod*phase + motion.PhaseOffset
	if motion.PendulumDeg != 0.0 {
		ang := (motion.PendulumDeg * degToRad) * math.Sin(mTheta)
		xPx, yPx = rotatePx(xPx, yPx, x0*canvasW, y0*canvasH, ang)
	}
	if motion.FloatEnabled {
		yPx += motion.FloatAmp * canvasH * math.Sin(mTheta)
	}
	return xPx, yPx
}

func applyParentPivot(
	pp *ParentPivotSpec,
	xPx, yPx, phase, canvasW, canvasH float64,
) (float64, float64) {
	if pp == nil || pp.PendulumDeg == 0.0 {
		return xPx, yPx
	}
	pPeriod := effectivePeriodMult(pp.PeriodMult)
	pAng := (pp.PendulumDeg * degToRad) * math.Sin(2.0*math.Pi*pPeriod*phase+pp.PhaseOffset)
	return rotatePx(xPx, yPx, pp.X*canvasW, pp.Y*canvasH, pAng)
}

func rotatePx(x, y, px, py, angleRad float64) (float64, float64) {
	c := math.Cos(angleRad)
	s := math.Sin(angleRad)
	dx := x - px
	dy := y - py
	return px + dx*c - dy*s, py + dx*s + dy*c
}

func maxLeverPx(bounds [4]float64, pivotU, pivotV, canvasW, canvasH float64) float64 {
	x0, y0, x1, y1 := bounds[0], bounds[1], bounds[2], bounds[3]
	px := pivotU * canvasW
	py := pivotV * canvasH
	corners := [4][2]float64{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}}
	best := 0.0
	for _, corner := range corners {
		d := math.Hypot(corner[0]*canvasW-px, corner[1]*canvasH-py)
		if d > best {
			best = d
		}
	}
	return best
}

func computeSwayDispPx(sway *SwaySpec, scale float64) float64 {
	if sway == nil {
		return 0.0
	}
	mode := effectiveSwayMode(sway)
	amp := math.Abs(sway.Amplitude)
	switch mode {
	case SwayModeRigid:
		return 0.0
	case SwayModeStrandFlow:
		return amp * (1.0 + 0.35*math.Abs(sway.Irregularity)) * scale
	default:
		return amp * scale
	}
}

func computeMotionDispPx(
	motion *MotionSpec,
	bounds [4]float64,
	pinU, pinV, canvasW, canvasH float64,
) (float64, float64) {
	if motion == nil {
		return 0.0, 0.0
	}
	pendPx := (math.Abs(motion.PendulumDeg) * degToRad) * maxLeverPx(bounds, pinU, pinV, canvasW, canvasH)
	floatPx := 0.0
	if motion.FloatEnabled {
		floatPx = math.Abs(motion.FloatAmp) * canvasH
	}
	return pendPx, floatPx
}

func computeParentPivotDispPx(pp *ParentPivotSpec, bounds [4]float64, canvasW, canvasH float64) float64 {
	if pp == nil {
		return 0.0
	}
	return (math.Abs(pp.PendulumDeg) * degToRad) * maxLeverPx(bounds, pp.X, pp.Y, canvasW, canvasH)
}

func computeChestDispPx(cb *ChestBounceSpec, canvasH float64) float64 {
	if cb == nil {
		return 0.0
	}
	return (math.Abs(cb.BreathLift) + math.Abs(cb.JiggleAmp) + 0.5*math.Abs(cb.BreathSwell)) * canvasH
}

func effectiveSwayMode(s *SwaySpec) string {
	if s == nil || s.Mode == "" {
		return SwayModeRigid
	}
	return s.Mode
}

func effectivePeriodMult(pm *float64) float64 {
	if pm == nil {
		return 1.0
	}
	return *pm
}

func isValidSwayMode(mode string) bool {
	switch mode {
	case SwayModeRigid, SwayModeLinear, SwayModeStrandFlow, SwayModeSplineFlow:
		return true
	default:
		return false
	}
}

func isPositiveInt(v float64) bool {
	return isFinite(v) && v >= 1.0 && math.Trunc(v) == v
}

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func clamp(value, low, high float64) float64 {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}

func roundTo(v float64, decimals int) float64 {
	pow := math.Pow(10, float64(decimals))
	return math.Round(v*pow) / pow
}
