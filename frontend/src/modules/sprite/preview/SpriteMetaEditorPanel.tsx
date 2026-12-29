import { useMemo, useState } from 'react'
import {
  AppSelect,
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  Input,
  NumberScrubberInput,
  cn,
} from '@gewuyou/gkit-ui'
import { BoxSelect, Crosshair, Hand, Plus, Sparkles, Trash2 } from 'lucide-react'
import type { SpriteAnchorMode, SpriteBoxRegion } from '@/api/client'
import { useI18n } from '@/locales'
import {
  clampBoxToCell,
  getBoxesByKind,
  makeBoxKey,
  parseBoxKey,
  withBoxesByKind,
  type BoxKind,
  type SpriteCanvasTool,
  type SpriteMetaDraft,
} from './spriteBoxGeometry'

const EVENT_PRESETS = ['hit_start', 'footstep', 'sfx_cue', 'vfx_spawn'] as const
const ANCHOR_MODES: readonly SpriteAnchorMode[] = ['foot', 'center']

export interface SpriteMetaEditorPanelProps {
  metaDraft: SpriteMetaDraft
  cellWidth: number
  cellHeight: number
  activeRow: number
  activeFrame: number
  activeTool: SpriteCanvasTool
  selectedBoxKey: string | null
  onActiveToolChange: (tool: SpriteCanvasTool) => void
  onSelectBoxKey: (key: string | null) => void
  onMutateMeta: (
    updater: (prev: SpriteMetaDraft) => SpriteMetaDraft,
    opts?: { label?: string; immediate?: boolean },
  ) => void
}

export function SpriteMetaEditorPanel({
  metaDraft,
  cellWidth,
  cellHeight,
  activeRow,
  activeFrame,
  activeTool,
  selectedBoxKey,
  onActiveToolChange,
  onSelectBoxKey,
  onMutateMeta,
}: SpriteMetaEditorPanelProps) {
  const { t } = useI18n()
  const [newEventName, setNewEventName] = useState('')
  const [newEventTag, setNewEventTag] = useState('')

  const frameKey = `${activeRow}:${activeFrame}`

  const visibleBoxes = useMemo(() => {
    const entries: Array<{ key: string; kind: BoxKind; index: number; box: SpriteBoxRegion }> = []
    for (const kind of ['hitbox', 'hurtbox', 'collider'] as const) {
      const list = getBoxesByKind(metaDraft, kind)
      list.forEach((box, index) => {
        const scope = box.frame?.trim() ?? ''
        if (scope === '' || scope === frameKey) {
          entries.push({ key: makeBoxKey(kind, index), kind, index, box })
        }
      })
    }
    return entries
  }, [metaDraft, frameKey])

  const selectedParsed = parseBoxKey(selectedBoxKey)
  const selectedBox = selectedParsed
    ? (getBoxesByKind(metaDraft, selectedParsed.kind)[selectedParsed.index] ?? null)
    : null

  const frameEvents = useMemo(
    () =>
      metaDraft.frameEvents
        .map((ev, index) => ({ ev, index }))
        .filter(({ ev }) => ev.frame === frameKey),
    [metaDraft.frameEvents, frameKey],
  )

  const activeBoxKind: BoxKind =
    activeTool === 'hitbox' || activeTool === 'hurtbox' || activeTool === 'collider'
      ? activeTool
      : 'hitbox'

  const handleAddBox = (kind: BoxKind) => {
    const list = getBoxesByKind(metaDraft, kind)
    const defaultW = Math.max(4, Math.round(cellWidth * 0.4))
    const defaultH = Math.max(4, Math.round(cellHeight * 0.4))
    const nextBox = clampBoxToCell(
      {
        name: `${kind}_${list.length + 1}`,
        kind,
        x: Math.round((cellWidth - defaultW) / 2),
        y: Math.round((cellHeight - defaultH) / 2),
        w: defaultW,
        h: defaultH,
        frame: frameKey,
      },
      cellWidth,
      cellHeight,
    )
    const nextKey = makeBoxKey(kind, list.length)
    onMutateMeta((prev) => withBoxesByKind(prev, kind, [...getBoxesByKind(prev, kind), nextBox]), {
      label: `Add ${kind}`,
      immediate: true,
    })
    onActiveToolChange(kind)
    onSelectBoxKey(nextKey)
  }

  const updateSelectedBox = (patch: Partial<SpriteBoxRegion>) => {
    if (!selectedParsed || !selectedBox) return
    const { kind, index } = selectedParsed
    onMutateMeta(
      (prev) => {
        const list = getBoxesByKind(prev, kind)
        const nextList = list.map((b, i) =>
          i === index ? clampBoxToCell({ ...b, ...patch }, cellWidth, cellHeight) : b,
        )
        return withBoxesByKind(prev, kind, nextList)
      },
      { label: `Edit ${kind}` },
    )
  }

  const deleteBox = (kind: BoxKind, index: number) => {
    onMutateMeta(
      (prev) =>
        withBoxesByKind(
          prev,
          kind,
          getBoxesByKind(prev, kind).filter((_, i) => i !== index),
        ),
      { label: `Delete ${kind}`, immediate: true },
    )
    if (selectedBoxKey === makeBoxKey(kind, index)) {
      onSelectBoxKey(null)
    }
  }

  const addFrameEvent = (name: string, tag?: string) => {
    const trimmed = name.trim()
    if (!trimmed) return
    onMutateMeta(
      (prev) => ({
        ...prev,
        frameEvents: [
          ...prev.frameEvents,
          { frame: frameKey, name: trimmed, tag: tag?.trim() || undefined },
        ],
      }),
      { label: `Event ${trimmed}`, immediate: true },
    )
    setNewEventName('')
    setNewEventTag('')
  }

  const removeFrameEvent = (globalIndex: number) => {
    onMutateMeta(
      (prev) => ({
        ...prev,
        frameEvents: prev.frameEvents.filter((_, i) => i !== globalIndex),
      }),
      { label: 'Remove event', immediate: true },
    )
  }

  const boxKindBadgeVariant = (kind: BoxKind) =>
    kind === 'hitbox' ? 'danger' : kind === 'hurtbox' ? 'success' : 'info'

  const toolItems: Array<{ id: SpriteCanvasTool; label: string; icon: typeof Hand }> = [
    { id: 'nudge', label: t.wave3.spriteToolNudge, icon: Hand },
    { id: 'pivot', label: t.wave3.spriteToolPivot, icon: Crosshair },
    { id: 'hitbox', label: t.wave3.spriteBoxHitbox, icon: BoxSelect },
    { id: 'hurtbox', label: t.wave3.spriteBoxHurtbox, icon: BoxSelect },
    { id: 'collider', label: t.wave3.spriteBoxCollider, icon: BoxSelect },
  ]

  return (
    <Card data-testid="sprite-meta-editor">
      <CardHeader className="flex-wrap">
        <div className="flex items-center gap-2">
          <BoxSelect className="h-4 w-4 text-[var(--app-primary)]" />
          <CardTitle>{t.wave3.spriteMetaEditorTitle}</CardTitle>
          <Badge variant="neutral" className="font-mono">
            {frameKey}
          </Badge>
        </div>
        <div className="flex flex-wrap items-center gap-1">
          {toolItems.map((tool) => {
            const Icon = tool.icon
            return (
              <Button
                key={tool.id}
                size="sm"
                data-testid={`sprite-tool-${tool.id}`}
                variant={activeTool === tool.id ? 'default' : 'secondary'}
                aria-pressed={activeTool === tool.id}
                onClick={() => onActiveToolChange(tool.id)}
              >
                <Icon className="h-3.5 w-3.5" />
                {tool.label}
              </Button>
            )
          })}
        </div>
      </CardHeader>

      <CardContent className="space-y-4 text-xs">
        {/* Pivot & Anchor */}
        <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
          <NumberScrubberInput
            label={t.wave3.spritePivotX}
            min={0}
            max={1}
            step={0.01}
            precision={2}
            value={metaDraft.anchorXRatio}
            ariaLabel={t.wave3.spritePivotX}
            onChange={(v) =>
              onMutateMeta(
                (prev) => ({
                  ...prev,
                  anchorXRatio: Math.max(0, Math.min(1, Number(v.toFixed(3)))),
                }),
                { label: 'Pivot X' },
              )
            }
          />
          <NumberScrubberInput
            label={t.wave3.spritePivotBottomPad}
            min={0}
            max={0.5}
            step={0.01}
            precision={2}
            value={metaDraft.bottomPadRatio}
            ariaLabel={t.wave3.spritePivotBottomPad}
            onChange={(v) =>
              onMutateMeta(
                (prev) => ({
                  ...prev,
                  bottomPadRatio: Math.max(0, Math.min(0.5, Number(v.toFixed(3)))),
                }),
                { label: 'Pivot Y' },
              )
            }
          />
          <AppSelect
            layout="field"
            value={metaDraft.anchorMode}
            onValueChange={(v) =>
              onMutateMeta((prev) => ({ ...prev, anchorMode: v as SpriteAnchorMode }), {
                label: 'Anchor mode',
                immediate: true,
              })
            }
            ariaLabel={t.sprite.importAnchorMode}
            options={ANCHOR_MODES.map((m) => ({ value: m, label: t.sprite.anchorModes[m] }))}
          />
        </div>

        {/* Hitbox / Hurtbox / Collider Regions */}
        <div className="space-y-2 border-t border-[var(--app-border)] pt-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="font-semibold text-[var(--app-fg)]">
              {t.wave3.spriteBoxesSectionTitle} ({visibleBoxes.length})
            </span>
            <Button
              size="sm"
              variant="soft"
              data-testid="sprite-add-box-btn"
              onClick={() => handleAddBox(activeBoxKind)}
            >
              <Plus className="h-3.5 w-3.5" />
              {t.wave3.spriteAddBox.replace('{kind}', activeBoxKind)}
            </Button>
          </div>

          {visibleBoxes.length === 0 ? (
            <p className="text-[11px] text-[var(--app-fg-muted)]">{t.wave3.spriteBoxesEmpty}</p>
          ) : (
            <div className="flex flex-wrap gap-1.5">
              {visibleBoxes.map(({ key, kind, index, box }) => (
                <div
                  key={key}
                  className={cn(
                    'inline-flex items-center gap-1 rounded-lg border px-2 py-1',
                    selectedBoxKey === key
                      ? 'border-[var(--app-primary-border)] bg-[var(--app-primary-soft)]'
                      : 'border-[var(--app-border)] bg-[var(--app-surface-muted)]',
                  )}
                >
                  <button
                    type="button"
                    className="inline-flex cursor-pointer items-center gap-1.5 text-left"
                    onClick={() => {
                      onSelectBoxKey(key)
                      onActiveToolChange(kind)
                    }}
                  >
                    <Badge variant={boxKindBadgeVariant(kind)} className="font-mono text-[10px]">
                      {kind}
                    </Badge>
                    <span className="font-mono text-[11px] font-medium text-[var(--app-fg)]">
                      {box.name}
                    </span>
                    <span className="font-mono text-[10px] text-[var(--app-fg-muted)]">
                      {box.x},{box.y} {box.w}×{box.h}
                    </span>
                  </button>
                  <Button
                    size="iconSm"
                    variant="ghost"
                    className="h-5 w-5"
                    aria-label={`${t.app.delete} ${box.name}`}
                    onClick={() => deleteBox(kind, index)}
                  >
                    <Trash2 className="h-3 w-3" />
                  </Button>
                </div>
              ))}
            </div>
          )}

          {selectedBox && selectedParsed ? (
            <div className="space-y-2 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2.5">
              <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                <Input
                  value={selectedBox.name}
                  onChange={(e) => updateSelectedBox({ name: e.target.value })}
                  aria-label={t.wave3.spriteBoxNameLabel}
                  className="h-8 font-mono text-xs"
                />
                <AppSelect
                  layout="field"
                  value={selectedBox.frame?.trim() ? 'frame' : 'global'}
                  onValueChange={(v) =>
                    updateSelectedBox({ frame: v === 'global' ? undefined : frameKey })
                  }
                  ariaLabel={t.wave3.spriteBoxScopeLabel}
                  options={[
                    { value: 'frame', label: `${t.wave3.spriteBoxScopeFrame} (${frameKey})` },
                    { value: 'global', label: t.wave3.spriteBoxScopeGlobal },
                  ]}
                />
              </div>
              <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
                <NumberScrubberInput
                  label="X"
                  unit="px"
                  min={0}
                  max={cellWidth}
                  step={1}
                  value={selectedBox.x}
                  ariaLabel="Box X"
                  onChange={(v) => updateSelectedBox({ x: Math.round(v) })}
                />
                <NumberScrubberInput
                  label="Y"
                  unit="px"
                  min={0}
                  max={cellHeight}
                  step={1}
                  value={selectedBox.y}
                  ariaLabel="Box Y"
                  onChange={(v) => updateSelectedBox({ y: Math.round(v) })}
                />
                <NumberScrubberInput
                  label="W"
                  unit="px"
                  min={1}
                  max={cellWidth}
                  step={1}
                  value={selectedBox.w}
                  ariaLabel="Box W"
                  onChange={(v) => updateSelectedBox({ w: Math.max(1, Math.round(v)) })}
                />
                <NumberScrubberInput
                  label="H"
                  unit="px"
                  min={1}
                  max={cellHeight}
                  step={1}
                  value={selectedBox.h}
                  ariaLabel="Box H"
                  onChange={(v) => updateSelectedBox({ h: Math.max(1, Math.round(v)) })}
                />
              </div>
            </div>
          ) : null}
        </div>

        {/* Per-Frame Events */}
        <div className="space-y-2 border-t border-[var(--app-border)] pt-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="flex items-center gap-1.5 font-semibold text-[var(--app-fg)]">
              <Sparkles className="h-3.5 w-3.5 text-[var(--app-primary)]" />
              {t.wave3.spriteFrameEventsTitle} ({frameEvents.length})
            </span>
            <div className="flex flex-wrap items-center gap-1">
              {EVENT_PRESETS.map((preset) => (
                <Button
                  key={preset}
                  size="sm"
                  variant="ghost"
                  className="h-6 px-2 font-mono text-[10px]"
                  onClick={() => addFrameEvent(preset)}
                >
                  +{preset}
                </Button>
              ))}
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-1.5">
            <Input
              value={newEventName}
              onChange={(e) => setNewEventName(e.target.value)}
              placeholder={t.wave3.spriteEventNamePlaceholder}
              aria-label={t.wave3.spriteEventNamePlaceholder}
              className="h-8 min-w-[140px] flex-1 font-mono text-xs"
            />
            <Input
              value={newEventTag}
              onChange={(e) => setNewEventTag(e.target.value)}
              placeholder={t.wave3.spriteEventTagPlaceholder}
              aria-label={t.wave3.spriteEventTagPlaceholder}
              className="h-8 w-28 font-mono text-xs"
            />
            <Button
              size="sm"
              variant="secondary"
              disabled={!newEventName.trim()}
              onClick={() => addFrameEvent(newEventName, newEventTag)}
            >
              <Plus className="h-3.5 w-3.5" />
              {t.wave3.spriteAddEvent}
            </Button>
          </div>

          {frameEvents.length > 0 ? (
            <div className="flex flex-wrap gap-1.5">
              {frameEvents.map(({ ev, index }) => (
                <div
                  key={`${ev.frame}-${ev.name}-${index}`}
                  className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] px-2 py-1"
                >
                  <Badge variant="primary" className="font-mono text-[10px]">
                    {ev.name}
                  </Badge>
                  {ev.tag ? (
                    <span className="font-mono text-[10px] text-[var(--app-fg-muted)]">
                      #{ev.tag}
                    </span>
                  ) : null}
                  <Button
                    size="iconSm"
                    variant="ghost"
                    className="h-5 w-5"
                    aria-label={`${t.app.delete} ${ev.name}`}
                    onClick={() => removeFrameEvent(index)}
                  >
                    <Trash2 className="h-3 w-3" />
                  </Button>
                </div>
              ))}
            </div>
          ) : null}
        </div>
      </CardContent>
    </Card>
  )
}
