import type {
  PortraitChestBounceSpec,
  PortraitLayerSpec,
  PortraitMotionSpec,
  PortraitParentPivotSpec,
  PortraitSwaySpec,
} from '@/api/client'

const EPS = 1e-6
const DEG_TO_RAD = Math.PI / 180

function clamp(value: number, low: number, high: number): number {
  if (value < low) return low
  if (value > high) return high
  return value
}

function effectivePeriodMult(pm?: number): number {
  return pm === undefined || !Number.isFinite(pm) ? 1.0 : pm
}

function rotatePx(
  x: number,
  y: number,
  px: number,
  py: number,
  angleRad: number,
): [number, number] {
  const c = Math.cos(angleRad)
  const s = Math.sin(angleRad)
  const dx = x - px
  const dy = y - py
  return [px + dx * c - dy * s, py + dx * s + dy * c]
}

export function getLayerBounds(layer: PortraitLayerSpec): [number, number, number, number] {
  const b = layer.bounds
  if (
    b &&
    b.length === 4 &&
    Number.isFinite(b[0]) &&
    Number.isFinite(b[1]) &&
    Number.isFinite(b[2]) &&
    Number.isFinite(b[3])
  ) {
    return [b[0], b[1], b[2], b[3]]
  }
  return [0.1, 0.1, 0.9, 0.9]
}

function evalPinWeight(
  du: number,
  dv: number,
  dist: number,
  ax: number,
  ay: number,
  axisLen: number,
  fixedR: number,
  inflR: number,
): number {
  if (inflR > fixedR + 1e-9) {
    const rawW = clamp((dist - fixedR) / (inflR - fixedR), 0, 1)
    return rawW * rawW * (3 - 2 * rawW)
  }
  if (axisLen > EPS) {
    const along = clamp((du * ax + dv * ay) / (axisLen * axisLen), 0, 1)
    return along * along * (3 - 2 * along)
  }
  return 0
}

function evalSwayDelta(
  sway: PortraitSwaySpec | undefined,
  du: number,
  dv: number,
  dist: number,
  tx: number,
  ty: number,
  nx: number,
  ny: number,
  weight: number,
  phase: number,
): [number, number] {
  if (!sway || sway.amplitude === 0) return [0, 0]
  const mode = sway.mode || 'rigid'
  const amp = sway.amplitude
  const sPeriod = effectivePeriodMult(sway.periodMult)
  const sPhase = sway.phaseOffset || 0
  const dirRad = (sway.directionDeg || 0) * DEG_TO_RAD

  if (mode === 'linear') {
    const theta = 2 * Math.PI * sPeriod * phase + sPhase
    const disp = amp * weight * Math.sin(theta)
    return [disp * Math.cos(dirRad), disp * Math.sin(dirRad)]
  }
  if (mode === 'strand_flow') {
    const perp = du * nx + dv * ny
    const alongD = Math.max(0, du * tx + dv * ty)
    const theta =
      2 * Math.PI * sPeriod * phase +
      sPhase -
      2 * Math.PI * (sway.waveFreq || 0) * alongD +
      2 * Math.PI * (sway.strandSpread || 0) * perp
    const disp =
      amp * weight * (Math.sin(theta) + 0.35 * (sway.irregularity || 0) * Math.sin(2 * theta + 0.7))
    return [disp * Math.cos(dirRad), disp * Math.sin(dirRad)]
  }
  if (mode === 'spline_flow') {
    const theta = 2 * Math.PI * sPeriod * phase + sPhase - 2 * Math.PI * (sway.waveFreq || 0) * dist
    const nDisp = amp * weight * Math.sin(theta)
    const tDisp = 0.8 * amp * weight * Math.cos(theta)
    const cDir = Math.cos(dirRad)
    const sDir = Math.sin(dirRad)
    const rnx = nx * cDir - ny * sDir
    const rny = nx * sDir + ny * cDir
    const rtx = tx * cDir - ty * sDir
    const rty = tx * sDir + ty * cDir
    return [nDisp * rnx + tDisp * rtx, nDisp * rny + tDisp * rty]
  }
  return [0, 0]
}

function evalChestBounceDelta(
  cb: PortraitChestBounceSpec | undefined,
  u: number,
  v: number,
  phase: number,
): [number, number] {
  if (!cb) return [0, 0]
  const cbPeriod = effectivePeriodMult(cb.periodMult)
  const cbTheta = 2 * Math.PI * cbPeriod * phase + (cb.phaseOffset || 0)
  let dxU = 0
  let dyU = 0

  if (cb.rx > 1e-9 && cb.ry > 1e-9) {
    const rxTerm = (u - cb.cx) / cb.rx
    const ryTerm = (v - cb.cy) / cb.ry
    const r2 = rxTerm * rxTerm + ryTerm * ryTerm
    const gauss = Math.exp(-0.5 * Math.min(r2, 700))
    dyU +=
      gauss *
      (-(cb.breathLift || 0) * Math.sin(cbTheta) -
        (cb.jiggleAmp || 0) * Math.sin(2 * cbTheta - 0.4))
  }
  if (cb.breathSwell) {
    const sFactor = cb.breathSwell * Math.sin(cbTheta)
    dxU += sFactor * (u - cb.cx)
    dyU += sFactor * (v - cb.cy)
  }
  return [dxU, dyU]
}

function applyMotion(
  motion: PortraitMotionSpec | undefined,
  xPx: number,
  yPx: number,
  x0: number,
  y0: number,
  phase: number,
  canvasW: number,
  canvasH: number,
): [number, number] {
  if (!motion) return [xPx, yPx]
  const mPeriod = effectivePeriodMult(motion.periodMult)
  const mTheta = 2 * Math.PI * mPeriod * phase + (motion.phaseOffset || 0)
  let outX = xPx
  let outY = yPx
  if (motion.pendulumDeg) {
    const ang = motion.pendulumDeg * DEG_TO_RAD * Math.sin(mTheta)
    ;[outX, outY] = rotatePx(outX, outY, x0 * canvasW, y0 * canvasH, ang)
  }
  if (motion.floatEnabled) {
    outY += (motion.floatAmp || 0) * canvasH * Math.sin(mTheta)
  }
  return [outX, outY]
}

function applyParentPivot(
  pp: PortraitParentPivotSpec | undefined,
  xPx: number,
  yPx: number,
  phase: number,
  canvasW: number,
  canvasH: number,
): [number, number] {
  if (!pp || !pp.pendulumDeg) return [xPx, yPx]
  const pPeriod = effectivePeriodMult(pp.periodMult)
  const pAng =
    pp.pendulumDeg * DEG_TO_RAD * Math.sin(2 * Math.PI * pPeriod * phase + (pp.phaseOffset || 0))
  return rotatePx(xPx, yPx, pp.x * canvasW, pp.y * canvasH, pAng)
}

/** Exact TypeScript port of Go `portrait.EvalVertex`. */
export function evalPortraitVertex(
  layer: PortraitLayerSpec,
  u: number,
  v: number,
  phase: number,
  canvasW: number,
  canvasH: number,
): [number, number] {
  const x0 = layer.pin?.x0 ?? 0.5
  const y0 = layer.pin?.y0 ?? 0.2
  const x1 = layer.pin?.x1 ?? 0.5
  const y1 = layer.pin?.y1 ?? 0.7
  const fixedR = layer.pin?.fixedRadius ?? 0
  const inflR = layer.pin?.influenceRadius ?? 0

  const du = u - x0
  const dv = v - y0
  const dist = Math.hypot(du, dv)
  const ax = x1 - x0
  const ay = y1 - y0
  const axisLen = Math.hypot(ax, ay)

  const tx = axisLen > EPS ? ax / axisLen : 0
  const ty = axisLen > EPS ? ay / axisLen : 1
  const nx = -ty
  const ny = tx

  const weight = evalPinWeight(du, dv, dist, ax, ay, axisLen, fixedR, inflR)
  const [swayDx, swayDy] = evalSwayDelta(layer.sway, du, dv, dist, tx, ty, nx, ny, weight, phase)
  const [cbDx, cbDy] = evalChestBounceDelta(layer.chestBounce, u, v, phase)

  let xPx = (u + swayDx + cbDx) * canvasW
  let yPx = (v + swayDy + cbDy) * canvasH
  ;[xPx, yPx] = applyMotion(layer.motion, xPx, yPx, x0, y0, phase, canvasW, canvasH)
  ;[xPx, yPx] = applyParentPivot(layer.parentPivot, xPx, yPx, phase, canvasW, canvasH)
  return [xPx, yPx]
}

function maxLeverPx(
  bounds: [number, number, number, number],
  pivotU: number,
  pivotV: number,
  canvasW: number,
  canvasH: number,
): number {
  const [x0, y0, x1, y1] = bounds
  const px = pivotU * canvasW
  const py = pivotV * canvasH
  const corners: readonly [number, number][] = [
    [x0, y0],
    [x1, y0],
    [x1, y1],
    [x0, y1],
  ]
  let best = 0
  for (const [cu, cv] of corners) {
    best = Math.max(best, Math.hypot(cu * canvasW - px, cv * canvasH - py))
  }
  return best
}

/** Exact TypeScript port of Go `portrait.ComputeMaxDispPx`. */
export function computeLayerMaxDispPx(
  layer: PortraitLayerSpec,
  canvasW: number,
  canvasH: number,
): number {
  if (layer.kind === 'background') return 0
  const scale = Math.max(canvasW, canvasH)
  const bounds = getLayerBounds(layer)
  const pinU = layer.pin?.x0 ?? 0.5
  const pinV = layer.pin?.y0 ?? 0.2

  let swayPx = 0
  if (layer.sway) {
    const mode = layer.sway.mode || 'rigid'
    const amp = Math.abs(layer.sway.amplitude || 0)
    if (mode === 'strand_flow') {
      swayPx = amp * (1 + 0.35 * Math.abs(layer.sway.irregularity || 0)) * scale
    } else if (mode !== 'rigid') {
      swayPx = amp * scale
    }
  }

  let pendPx = 0
  let floatPx = 0
  if (layer.motion) {
    pendPx =
      Math.abs(layer.motion.pendulumDeg || 0) *
      DEG_TO_RAD *
      maxLeverPx(bounds, pinU, pinV, canvasW, canvasH)
    if (layer.motion.floatEnabled) {
      floatPx = Math.abs(layer.motion.floatAmp || 0) * canvasH
    }
  }

  const parentPx = layer.parentPivot
    ? Math.abs(layer.parentPivot.pendulumDeg || 0) *
      DEG_TO_RAD *
      maxLeverPx(bounds, layer.parentPivot.x, layer.parentPivot.y, canvasW, canvasH)
    : 0

  const chestPx = layer.chestBounce
    ? (Math.abs(layer.chestBounce.breathLift || 0) +
        Math.abs(layer.chestBounce.jiggleAmp || 0) +
        0.5 * Math.abs(layer.chestBounce.breathSwell || 0)) *
      canvasH
    : 0

  return swayPx + pendPx + parentPx + floatPx + chestPx
}
