import { useState } from 'react'
import { AppSelect, Badge, Button, Input, NumberScrubberInput, Switch } from '@gewuyou/gkit-ui'
import { Link2, Plus, Trash2 } from 'lucide-react'
import type { RecipeEdge, RecipeNode, RecipeOp } from '@/api/client'
import { useI18n } from '@/locales'

export const ALL_RECIPE_OPS: readonly RecipeOp[] = [
  'source_image',
  'chroma_key',
  'crop_trim',
  'resize_nearest',
  'resize_bilinear',
  'outline',
  'palette_remap',
  'color_adjust',
  'composite',
  'flip_mirror',
  'spritesheet_grid',
  'audit_layers',
] as const

export interface RecipeNodeInspectorProps {
  node: RecipeNode
  allNodes: readonly RecipeNode[]
  edges: readonly RecipeEdge[]
  onUpdateNode: (next: RecipeNode) => void
  onRemoveNode: (nodeId: string) => void
  onAddEdge: (edge: RecipeEdge) => void
  onRemoveEdge: (index: number) => void
}

function getStr(params: Record<string, unknown> | undefined, key: string, fallback = ''): string {
  const val = params?.[key]
  return typeof val === 'string' ? val : fallback
}

function getNum(
  params: Record<string, unknown> | undefined,
  key: string,
  fallback: number,
): number {
  const val = params?.[key]
  return typeof val === 'number' && Number.isFinite(val) ? val : fallback
}

function getBool(
  params: Record<string, unknown> | undefined,
  key: string,
  fallback: boolean,
): boolean {
  const val = params?.[key]
  return typeof val === 'boolean' ? val : fallback
}

export function RecipeNodeInspector({
  node,
  allNodes,
  edges,
  onUpdateNode,
  onRemoveNode,
  onAddEdge,
  onRemoveEdge,
}: RecipeNodeInspectorProps) {
  const { t } = useI18n()
  const [newSourceId, setNewSourceId] = useState('')
  const [newPort, setNewPort] = useState('in')

  const params = node.params ?? {}
  const setParam = (key: string, value: unknown) => {
    onUpdateNode({ ...node, params: { ...params, [key]: value } })
  }

  const candidateSources = allNodes.filter((n) => n.id !== node.id)
  const incomingEdges = edges
    .map((edge, index) => ({ edge, index }))
    .filter(({ edge }) => edge.to === node.id)

  return (
    <div className="space-y-3 text-xs" data-testid="recipe-node-inspector">
      <div className="flex items-center justify-between gap-2">
        <span className="font-mono font-semibold text-[var(--app-fg)]">{node.id}</span>
        <Button
          size="sm"
          variant="ghost"
          onClick={() => onRemoveNode(node.id)}
          aria-label={t.wave4.recipeRemoveNode}
        >
          <Trash2 className="h-3.5 w-3.5 text-[var(--app-danger)]" />
          {t.wave4.recipeRemoveNode}
        </Button>
      </div>

      <div className="space-y-1">
        <span className="text-[11px] text-[var(--app-fg-muted)]">
          {t.wave4.recipeNodeLabelField}
        </span>
        <Input
          value={node.label ?? ''}
          aria-label={t.wave4.recipeNodeLabelField}
          onChange={(e) => onUpdateNode({ ...node, label: e.target.value })}
          className="h-8 text-xs"
        />
      </div>

      <div className="space-y-1">
        <span className="text-[11px] text-[var(--app-fg-muted)]">{t.wave4.recipeNodeOpLabel}</span>
        <AppSelect
          layout="field"
          value={node.op}
          onValueChange={(op) => onUpdateNode({ ...node, op: op as RecipeOp })}
          ariaLabel={t.wave4.recipeNodeOpLabel}
          options={ALL_RECIPE_OPS.map((op) => ({
            value: op,
            label: `${t.wave4.recipeOps[op]} (${op})`,
          }))}
        />
      </div>

      {/* Guided Operator Parameters */}
      <div className="space-y-2 border-t border-[var(--app-border)] pt-2.5">
        <div className="font-semibold text-[var(--app-fg)]">{t.wave4.recipeNodeParamsTitle}</div>

        {node.op === 'source_image' ? (
          <Input
            value={getStr(params, 'path')}
            aria-label={t.wave4.recipeParamLabels.path}
            placeholder="assets/raw/character.png"
            onChange={(e) => setParam('path', e.target.value)}
            className="h-8 font-mono text-xs"
          />
        ) : null}

        {node.op === 'chroma_key' ? (
          <div className="grid grid-cols-2 gap-2">
            <AppSelect
              layout="field"
              value={getStr(params, 'keyColor', 'green')}
              ariaLabel="keyColor"
              onValueChange={(v) => setParam('keyColor', v)}
              options={[
                { value: 'green', label: 'green' },
                { value: 'magenta', label: 'magenta' },
                { value: 'blue', label: 'blue' },
              ]}
            />
            <NumberScrubberInput
              label="alphaBleed"
              ariaLabel="alphaBleed"
              min={0}
              max={16}
              step={1}
              value={getNum(params, 'alphaBleed', 2)}
              onChange={(v) => setParam('alphaBleed', Math.round(v))}
            />
            <NumberScrubberInput
              label="keyLow"
              ariaLabel="keyLow"
              min={0}
              max={255}
              step={1}
              value={getNum(params, 'keyLow', 24)}
              onChange={(v) => setParam('keyLow', v)}
            />
            <NumberScrubberInput
              label="keyHigh"
              ariaLabel="keyHigh"
              min={0}
              max={255}
              step={1}
              value={getNum(params, 'keyHigh', 88)}
              onChange={(v) => setParam('keyHigh', v)}
            />
          </div>
        ) : null}

        {node.op === 'crop_trim' ? (
          <div className="grid grid-cols-2 gap-2">
            <NumberScrubberInput
              label="alphaCutoff"
              ariaLabel="alphaCutoff"
              min={1}
              max={255}
              step={1}
              value={getNum(params, 'alphaCutoff', 16)}
              onChange={(v) => setParam('alphaCutoff', Math.round(v))}
            />
            <NumberScrubberInput
              label="padding"
              ariaLabel="padding"
              min={0}
              max={64}
              step={1}
              value={getNum(params, 'padding', 2)}
              onChange={(v) => setParam('padding', Math.round(v))}
            />
          </div>
        ) : null}

        {node.op === 'resize_nearest' || node.op === 'resize_bilinear' ? (
          <div className="grid grid-cols-3 gap-2">
            <NumberScrubberInput
              label="width"
              ariaLabel="width"
              min={0}
              max={4096}
              step={8}
              value={getNum(params, 'width', 0)}
              onChange={(v) => setParam('width', Math.round(v))}
            />
            <NumberScrubberInput
              label="height"
              ariaLabel="height"
              min={0}
              max={4096}
              step={8}
              value={getNum(params, 'height', 0)}
              onChange={(v) => setParam('height', Math.round(v))}
            />
            <NumberScrubberInput
              label="scale"
              ariaLabel="scale"
              min={0.1}
              max={8}
              step={0.25}
              value={getNum(params, 'scale', 1)}
              onChange={(v) => setParam('scale', Number(v.toFixed(2)))}
            />
          </div>
        ) : null}

        {node.op === 'outline' ? (
          <div className="grid grid-cols-2 gap-2">
            <Input
              value={getStr(params, 'color')}
              aria-label={t.wave4.recipeParamLabels.color}
              placeholder={t.wave4.recipeOutlineColorPlaceholder}
              onChange={(e) => setParam('color', e.target.value)}
              className="h-8 font-mono text-xs"
            />
            <NumberScrubberInput
              label="thickness"
              ariaLabel="thickness"
              min={1}
              max={16}
              step={1}
              value={getNum(params, 'thickness', 1)}
              onChange={(v) => setParam('thickness', Math.round(v))}
            />
          </div>
        ) : null}

        {node.op === 'palette_remap' ? (
          <div className="grid grid-cols-2 gap-2">
            <Input
              value={getStr(params, 'paletteId')}
              aria-label={t.wave4.recipeParamLabels.paletteId}
              placeholder="paletteId"
              onChange={(e) => setParam('paletteId', e.target.value)}
              className="h-8 font-mono text-xs"
            />
            <AppSelect
              layout="field"
              value={getStr(params, 'dither', 'none')}
              ariaLabel="dither"
              onValueChange={(v) => setParam('dither', v)}
              options={[
                { value: 'none', label: 'none' },
                { value: 'bayer4', label: 'bayer4' },
              ]}
            />
          </div>
        ) : null}

        {node.op === 'color_adjust' ? (
          <div className="grid grid-cols-2 gap-2">
            <NumberScrubberInput
              label="hueShiftDeg"
              ariaLabel="hueShiftDeg"
              min={-180}
              max={180}
              step={5}
              value={getNum(params, 'hueShiftDeg', 0)}
              onChange={(v) => setParam('hueShiftDeg', v)}
            />
            <NumberScrubberInput
              label="satMult"
              ariaLabel="satMult"
              min={0}
              max={2}
              step={0.05}
              value={getNum(params, 'satMult', 1)}
              onChange={(v) => setParam('satMult', Number(v.toFixed(2)))}
            />
            <NumberScrubberInput
              label="lightShift"
              ariaLabel="lightShift"
              min={-0.5}
              max={0.5}
              step={0.02}
              value={getNum(params, 'lightShift', 0)}
              onChange={(v) => setParam('lightShift', Number(v.toFixed(2)))}
            />
            <NumberScrubberInput
              label="contrast"
              ariaLabel="contrast"
              min={0.2}
              max={2.5}
              step={0.05}
              value={getNum(params, 'contrast', 1)}
              onChange={(v) => setParam('contrast', Number(v.toFixed(2)))}
            />
          </div>
        ) : null}

        {node.op === 'composite' ? (
          <div className="grid grid-cols-2 gap-2">
            <AppSelect
              layout="field"
              value={getStr(params, 'mode', 'over')}
              ariaLabel="mode"
              onValueChange={(v) => setParam('mode', v)}
              options={[
                { value: 'over', label: 'over' },
                { value: 'multiply', label: 'multiply' },
                { value: 'add', label: 'add' },
              ]}
            />
            <NumberScrubberInput
              label="opacity"
              ariaLabel="opacity"
              min={0}
              max={1}
              step={0.05}
              value={getNum(params, 'opacity', 1)}
              onChange={(v) => setParam('opacity', Number(v.toFixed(2)))}
            />
          </div>
        ) : null}

        {node.op === 'flip_mirror' ? (
          <div className="flex flex-wrap items-center gap-4">
            <label className="flex cursor-pointer items-center gap-2">
              <Switch
                checked={getBool(params, 'horizontal', true)}
                onCheckedChange={(v) => setParam('horizontal', v)}
                aria-label={t.wave4.recipeParamLabels.horizontal}
              />
              <span>{t.wave4.recipeParamLabels.horizontal}</span>
            </label>
            <label className="flex cursor-pointer items-center gap-2">
              <Switch
                checked={getBool(params, 'vertical', false)}
                onCheckedChange={(v) => setParam('vertical', v)}
                aria-label={t.wave4.recipeParamLabels.vertical}
              />
              <span>{t.wave4.recipeParamLabels.vertical}</span>
            </label>
          </div>
        ) : null}

        {node.op === 'spritesheet_grid' ? (
          <div className="grid grid-cols-2 gap-2">
            <NumberScrubberInput
              label="cols"
              ariaLabel="cols"
              min={1}
              max={32}
              step={1}
              value={getNum(params, 'cols', 4)}
              onChange={(v) => setParam('cols', Math.round(v))}
            />
            <NumberScrubberInput
              label="rows"
              ariaLabel="rows"
              min={1}
              max={32}
              step={1}
              value={getNum(params, 'rows', 1)}
              onChange={(v) => setParam('rows', Math.round(v))}
            />
          </div>
        ) : null}

        {node.op === 'audit_layers' ? (
          <label className="flex cursor-pointer items-center gap-2">
            <Switch
              checked={getBool(params, 'checkDarkHalo', false)}
              onCheckedChange={(v) => setParam('checkDarkHalo', v)}
              aria-label={t.wave4.recipeParamLabels.checkDarkHalo}
            />
            <span>{t.wave4.recipeParamLabels.checkDarkHalo}</span>
          </label>
        ) : null}
      </div>

      {/* Incoming Edges Manager */}
      <div className="space-y-2 border-t border-[var(--app-border)] pt-2.5">
        <div className="flex items-center gap-1.5 font-semibold text-[var(--app-fg)]">
          <Link2 className="h-3.5 w-3.5 text-[var(--app-primary)]" />
          <span>{t.wave4.recipeEdgesTitle}</span>
        </div>
        {incomingEdges.map(({ edge, index }) => (
          <div
            key={`${edge.from}->${edge.to}-${index}`}
            className="flex items-center justify-between gap-2 rounded border border-[var(--app-border)] bg-[var(--app-surface-muted)] px-2 py-1 font-mono text-[10px]"
          >
            <span className="truncate text-[var(--app-fg)]">
              {edge.from} → {edge.to}
            </span>
            <div className="flex items-center gap-1">
              {edge.toPort ? <Badge variant="neutral">{edge.toPort}</Badge> : null}
              <Button
                size="iconSm"
                variant="ghost"
                aria-label={t.app.delete}
                onClick={() => onRemoveEdge(index)}
              >
                <Trash2 className="h-3 w-3 text-[var(--app-danger)]" />
              </Button>
            </div>
          </div>
        ))}
        {candidateSources.length > 0 ? (
          <div className="flex flex-wrap items-center gap-1.5">
            <div className="min-w-28 flex-1">
              <AppSelect
                layout="field"
                value={newSourceId || candidateSources[0].id}
                onValueChange={setNewSourceId}
                ariaLabel={t.wave4.recipeEdgeAdd}
                options={candidateSources.map((n) => ({
                  value: n.id,
                  label: `${n.label || n.id} (${n.id})`,
                }))}
              />
            </div>
            <Input
              value={newPort}
              onChange={(e) => setNewPort(e.target.value)}
              placeholder={t.wave4.recipeEdgePortPlaceholder}
              aria-label={t.wave4.recipeEdgePortPlaceholder}
              className="h-8 w-24 font-mono text-xs"
            />
            <Button
              size="sm"
              variant="secondary"
              onClick={() => {
                const from = newSourceId || candidateSources[0]?.id
                if (!from) return
                onAddEdge({
                  from,
                  to: node.id,
                  toPort: newPort.trim() && newPort.trim() !== 'in' ? newPort.trim() : undefined,
                })
              }}
            >
              <Plus className="h-3.5 w-3.5" />
              {t.wave4.recipeEdgeAdd}
            </Button>
          </div>
        ) : null}
      </div>
    </div>
  )
}
