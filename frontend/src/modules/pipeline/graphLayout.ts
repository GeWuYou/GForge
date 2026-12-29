import type {
  AssetGraphEdge,
  AssetGraphNode,
  BuildPlanStep,
  RecipeEdge,
  RecipeNode,
} from '@/api/client'

export interface LayoutNode<TMeta = Record<string, unknown>> {
  id: string
  label: string
  subtitle: string
  rank: number
  order: number
  x: number
  y: number
  width: number
  height: number
  meta: TMeta
}

export interface LayoutEdge {
  index: number
  from: string
  to: string
  label?: string
  broken?: boolean
  stale?: boolean
  path: string
}

export interface GraphLayoutResult<TMeta = Record<string, unknown>> {
  nodes: LayoutNode<TMeta>[]
  edges: LayoutEdge[]
  width: number
  height: number
}

export interface ImpactCone {
  selectedId: string
  upstreamIds: Set<string>
  downstreamIds: Set<string>
  connectedEdgeIndices: Set<number>
}

interface RawLayoutNode<TMeta> {
  id: string
  label: string
  subtitle: string
  meta: TMeta
}

interface RawLayoutEdge {
  from: string
  to: string
  label?: string
  broken?: boolean
  stale?: boolean
}

const NODE_WIDTH = 188
const NODE_HEIGHT = 58
const RANK_GAP_X = 76
const NODE_GAP_Y = 24
const PADDING_X = 36
const PADDING_Y = 36

/**
 * Computes upstream ancestors and downstream descendants of a selected node
 * along directed edges so the graph UI can highlight the full impact cone.
 */
export function computeImpactCone(
  nodeId: string,
  edges: readonly { from: string; to: string }[],
): ImpactCone {
  const incoming = new Map<string, Array<{ from: string; idx: number }>>()
  const outgoing = new Map<string, Array<{ to: string; idx: number }>>()

  edges.forEach((edge, idx) => {
    const inList = incoming.get(edge.to) ?? []
    inList.push({ from: edge.from, idx })
    incoming.set(edge.to, inList)

    const outList = outgoing.get(edge.from) ?? []
    outList.push({ to: edge.to, idx })
    outgoing.set(edge.from, outList)
  })

  const upstreamIds = new Set<string>()
  const downstreamIds = new Set<string>()
  const connectedEdgeIndices = new Set<number>()

  const upQueue = [nodeId]
  while (upQueue.length > 0) {
    const cur = upQueue.shift()!
    for (const item of incoming.get(cur) ?? []) {
      connectedEdgeIndices.add(item.idx)
      if (item.from !== nodeId && !upstreamIds.has(item.from)) {
        upstreamIds.add(item.from)
        upQueue.push(item.from)
      }
    }
  }

  const downQueue = [nodeId]
  while (downQueue.length > 0) {
    const cur = downQueue.shift()!
    for (const item of outgoing.get(cur) ?? []) {
      connectedEdgeIndices.add(item.idx)
      if (item.to !== nodeId && !downstreamIds.has(item.to)) {
        downstreamIds.add(item.to)
        downQueue.push(item.to)
      }
    }
  }

  return {
    selectedId: nodeId,
    upstreamIds,
    downstreamIds,
    connectedEdgeIndices,
  }
}

function buildCubicPath(x1: number, y1: number, x2: number, y2: number): string {
  const dx = Math.max(36, Math.abs(x2 - x1) * 0.45)
  if (x2 >= x1) {
    return `M ${x1} ${y1} C ${x1 + dx} ${y1}, ${x2 - dx} ${y2}, ${x2} ${y2}`
  }
  const archY = Math.min(y1, y2) - 42
  return `M ${x1} ${y1} C ${x1 + 48} ${archY}, ${x2 - 48} ${archY}, ${x2} ${y2}`
}

/**
 * Deterministic left-to-right Sugiyama-style layered topological layout:
 * 1. Kahn topological pass with deterministic ID tie-breaking (cycle-safe)
 * 2. Longest-path rank assignment
 * 3. Two-pass barycenter crossing reduction per layer
 * 4. Smooth cubic Bezier edge routing
 */
export function computeLayeredLayout<TMeta>(
  rawNodes: readonly RawLayoutNode<TMeta>[],
  rawEdges: readonly RawLayoutEdge[],
): GraphLayoutResult<TMeta> {
  if (rawNodes.length === 0) {
    return { nodes: [], edges: [], width: 480, height: 240 }
  }

  const sortedNodes = [...rawNodes].sort((a, b) => a.id.localeCompare(b.id))
  const nodeIds = new Set(sortedNodes.map((n) => n.id))
  const validEdges = rawEdges.filter(
    (e) => nodeIds.has(e.from) && nodeIds.has(e.to) && e.from !== e.to,
  )

  const inDegree = new Map<string, number>()
  const outgoing = new Map<string, string[]>()
  const incoming = new Map<string, string[]>()

  for (const n of sortedNodes) {
    inDegree.set(n.id, 0)
    outgoing.set(n.id, [])
    incoming.set(n.id, [])
  }

  for (const e of validEdges) {
    outgoing.get(e.from)!.push(e.to)
    incoming.get(e.to)!.push(e.from)
    inDegree.set(e.to, (inDegree.get(e.to) ?? 0) + 1)
  }

  const topoOrder: string[] = []
  const ready = sortedNodes
    .map((n) => n.id)
    .filter((id) => (inDegree.get(id) ?? 0) === 0)
    .sort((a, b) => a.localeCompare(b))
  const visited = new Set<string>()

  while (topoOrder.length < sortedNodes.length) {
    if (ready.length === 0) {
      const nextFallback = sortedNodes.find((n) => !visited.has(n.id))
      if (!nextFallback) break
      ready.push(nextFallback.id)
    }
    const cur = ready.shift()!
    if (visited.has(cur)) continue
    visited.add(cur)
    topoOrder.push(cur)

    for (const next of outgoing.get(cur) ?? []) {
      const deg = (inDegree.get(next) ?? 1) - 1
      inDegree.set(next, deg)
      if (deg <= 0 && !visited.has(next)) {
        ready.push(next)
        ready.sort((a, b) => a.localeCompare(b))
      }
    }
  }

  const topoIndex = new Map(topoOrder.map((id, idx) => [id, idx]))
  const rankById = new Map<string, number>()
  for (const id of topoOrder) {
    let bestRank = 0
    for (const parent of incoming.get(id) ?? []) {
      const parentIdx = topoIndex.get(parent) ?? -1
      const curIdx = topoIndex.get(id) ?? -1
      if (parentIdx < curIdx) {
        bestRank = Math.max(bestRank, (rankById.get(parent) ?? 0) + 1)
      }
    }
    rankById.set(id, bestRank)
  }

  const maxRank = Math.max(0, ...rankById.values())
  const layers: string[][] = Array.from({ length: maxRank + 1 }, () => [])
  for (const id of topoOrder) {
    layers[rankById.get(id) ?? 0].push(id)
  }

  // Two-pass barycenter heuristic to reduce crossings deterministically.
  const orderMap = new Map<string, number>()
  const refreshOrderMap = () => {
    layers.forEach((layer) => {
      layer.forEach((id, idx) => orderMap.set(id, idx))
    })
  }
  refreshOrderMap()

  for (let pass = 0; pass < 2; pass++) {
    for (let r = 1; r <= maxRank; r++) {
      layers[r].sort((a, b) => {
        const score = (id: string) => {
          const parents = (incoming.get(id) ?? []).filter((p) => (rankById.get(p) ?? 0) < r)
          if (parents.length === 0) return orderMap.get(id) ?? 0
          return parents.reduce((sum, p) => sum + (orderMap.get(p) ?? 0), 0) / parents.length
        }
        const diff = score(a) - score(b)
        return Math.abs(diff) > 1e-4 ? diff : a.localeCompare(b)
      })
    }
    refreshOrderMap()
    for (let r = maxRank - 1; r >= 0; r--) {
      layers[r].sort((a, b) => {
        const score = (id: string) => {
          const children = (outgoing.get(id) ?? []).filter((c) => (rankById.get(c) ?? 0) > r)
          if (children.length === 0) return orderMap.get(id) ?? 0
          return children.reduce((sum, c) => sum + (orderMap.get(c) ?? 0), 0) / children.length
        }
        const diff = score(a) - score(b)
        return Math.abs(diff) > 1e-4 ? diff : a.localeCompare(b)
      })
    }
    refreshOrderMap()
  }

  const maxLayerSize = Math.max(1, ...layers.map((l) => l.length))
  const totalHeight =
    PADDING_Y * 2 + maxLayerSize * NODE_HEIGHT + Math.max(0, maxLayerSize - 1) * NODE_GAP_Y
  const totalWidth = PADDING_X * 2 + (maxRank + 1) * NODE_WIDTH + Math.max(0, maxRank) * RANK_GAP_X

  const rawById = new Map(sortedNodes.map((n) => [n.id, n]))
  const layoutNodes: LayoutNode<TMeta>[] = []
  const nodePos = new Map<string, LayoutNode<TMeta>>()

  layers.forEach((layer, rank) => {
    const layerHeight = layer.length * NODE_HEIGHT + Math.max(0, layer.length - 1) * NODE_GAP_Y
    const startY = Math.max(PADDING_Y, Math.round((totalHeight - layerHeight) / 2))
    const x = PADDING_X + rank * (NODE_WIDTH + RANK_GAP_X)
    layer.forEach((id, order) => {
      const raw = rawById.get(id)!
      const y = startY + order * (NODE_HEIGHT + NODE_GAP_Y)
      const placed: LayoutNode<TMeta> = {
        id,
        label: raw.label,
        subtitle: raw.subtitle,
        rank,
        order,
        x,
        y,
        width: NODE_WIDTH,
        height: NODE_HEIGHT,
        meta: raw.meta,
      }
      layoutNodes.push(placed)
      nodePos.set(id, placed)
    })
  })

  const layoutEdges: LayoutEdge[] = []
  rawEdges.forEach((edge, index) => {
    const src = nodePos.get(edge.from)
    const dst = nodePos.get(edge.to)
    if (!src || !dst) return
    const x1 = src.x + src.width
    const y1 = src.y + src.height / 2
    const x2 = dst.x
    const y2 = dst.y + dst.height / 2
    layoutEdges.push({
      index,
      from: edge.from,
      to: edge.to,
      label: edge.label,
      broken: edge.broken,
      stale: edge.stale,
      path: buildCubicPath(x1, y1, x2, y2),
    })
  })

  return {
    nodes: layoutNodes,
    edges: layoutEdges,
    width: Math.max(480, totalWidth),
    height: Math.max(240, totalHeight),
  }
}

export function layoutDependencyGraph(
  nodes: readonly AssetGraphNode[],
  edges: readonly AssetGraphEdge[],
): GraphLayoutResult<AssetGraphNode> {
  return computeLayeredLayout(
    nodes.map((node) => ({
      id: node.id,
      label: node.name || node.id,
      subtitle: `${node.domain} · ${node.kind}`,
      meta: node,
    })),
    edges.map((edge) => ({
      from: edge.from,
      to: edge.to,
      label: edge.relation,
      broken: edge.broken,
      stale: edge.stale,
    })),
  )
}

export function layoutBuildDag(steps: readonly BuildPlanStep[]): GraphLayoutResult<BuildPlanStep> {
  const edges: RawLayoutEdge[] = []
  for (const item of steps) {
    for (const dep of item.step.dependsOn ?? []) {
      edges.push({ from: dep, to: item.step.id, label: 'depends' })
    }
  }
  return computeLayeredLayout(
    steps.map((item) => ({
      id: item.step.id,
      label: item.step.id,
      subtitle: `${item.step.domain}:${item.step.action}`,
      meta: item,
    })),
    edges,
  )
}

export function layoutRecipeGraph(
  nodes: readonly RecipeNode[],
  edges: readonly RecipeEdge[],
): GraphLayoutResult<RecipeNode> {
  return computeLayeredLayout(
    nodes.map((node) => ({
      id: node.id,
      label: node.label || node.id,
      subtitle: node.op,
      meta: node,
    })),
    edges.map((edge) => ({
      from: edge.from,
      to: edge.to,
      label: edge.toPort && edge.toPort !== 'in' ? edge.toPort : undefined,
    })),
  )
}
