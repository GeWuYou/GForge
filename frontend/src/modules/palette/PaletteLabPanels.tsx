import { Tooltip } from '@gewuyou/gkit-ui'
import { History, Plus, Redo2, RotateCcw, Save, Undo2 } from 'lucide-react'
import type { BiomeSpec, BiomeThemeSpec, ColorCluster, PaletteSummary } from '@/api/client'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { AppSelect } from '@gewuyou/gkit-ui'
import { useI18n } from '@/locales'

export interface PaletteActionToolbarProps {
  saving: boolean
  canUndo: boolean
  canRedo: boolean
  canReset: boolean
  errorMessage: string | null
  onSave: () => void
  onUndo: () => void
  onRedo: () => void
  onReset: () => void
  onOpenHistory?: () => void
  historyCount?: number
}

export function PaletteActionToolbar({
  saving,
  canUndo,
  canRedo,
  canReset,
  errorMessage,
  onSave,
  onUndo,
  onRedo,
  onReset,
  onOpenHistory,
  historyCount = 0,
}: PaletteActionToolbarProps) {
  const { t } = useI18n()
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center gap-1.5">
        <AppButton
          variant="primary"
          size="sm"
          data-action-layout="block"
          className="min-w-0 flex-1"
          disabled={saving}
          onClick={onSave}
        >
          <Save className="h-3.5 w-3.5" />
          {saving ? t.palette.saving : t.palette.saveToDisk}
        </AppButton>
        <Tooltip content={t.palette.undo}>
          <AppButton
            size="icon"
            variant="secondary"
            disabled={!canUndo}
            aria-label={t.palette.undo}
            onClick={onUndo}
          >
            <Undo2 className="h-3.5 w-3.5" />
          </AppButton>
        </Tooltip>
        <Tooltip content={t.palette.redo}>
          <AppButton
            size="icon"
            variant="secondary"
            disabled={!canRedo}
            aria-label={t.palette.redo}
            onClick={onRedo}
          >
            <Redo2 className="h-3.5 w-3.5" />
          </AppButton>
        </Tooltip>
        {onOpenHistory ? (
          <Tooltip content={`${t.p1.historyTitle} (${historyCount})`}>
            <AppButton
              size="icon"
              variant="ghost"
              disabled={historyCount === 0}
              aria-label={t.p1.historyTitle}
              onClick={onOpenHistory}
            >
              <History className="h-3.5 w-3.5" />
            </AppButton>
          </Tooltip>
        ) : null}
        <Tooltip content={t.palette.resetDraft}>
          <AppButton
            size="icon"
            variant="ghost"
            disabled={!canReset}
            aria-label={t.palette.resetDraft}
            onClick={onReset}
          >
            <RotateCcw className="h-3.5 w-3.5" />
          </AppButton>
        </Tooltip>
      </div>
      {errorMessage ? (
        <div className="rounded-[var(--app-radius-control)] border border-[var(--app-danger-border)] bg-[var(--app-danger-soft)] p-2.5 text-xs text-[var(--app-danger)]">
          {errorMessage}
        </div>
      ) : null}
    </div>
  )
}

export function ExtractedClustersCard({ clusters }: { clusters: readonly ColorCluster[] }) {
  const { t } = useI18n()
  if (clusters.length === 0) return null
  return (
    <AppCard>
      <AppCardHeader>
        <AppCardTitle>{t.palette.extractedClusters}</AppCardTitle>
      </AppCardHeader>
      <AppCardContent className="grid grid-cols-2 gap-2 sm:grid-cols-3">
        {clusters.map((cluster, idx) => (
          <div
            key={`${cluster.hex}-detail-${idx}`}
            className="flex items-center gap-2 rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2 text-xs"
          >
            <span
              className="h-6 w-6 shrink-0 rounded-xs border border-[var(--app-border)]"
              style={{ backgroundColor: cluster.hex }}
            />
            <div className="min-w-0">
              <div className="truncate font-mono font-medium text-[var(--app-fg)]">
                {cluster.hex}
              </div>
              <div className="truncate text-[10px] text-[var(--app-fg-muted)]">
                {cluster.suggestedRole} · {Math.round(cluster.ratio * 100)}%
              </div>
            </div>
          </div>
        ))}
      </AppCardContent>
    </AppCard>
  )
}

export interface CompactPaletteSelectorStripProps {
  palettes: readonly PaletteSummary[]
  selectedPaletteId: string
  onSelectPalette: (id: string) => void
  draftSpec: BiomeThemeSpec | null
  activeBiome: BiomeSpec | null
  onSelectBiome: (id: string) => void
  isDirty: boolean
  canCreateSample: boolean
  creatingSample: boolean
  onCreateSample: () => void
}

export function CompactPaletteSelectorStrip({
  palettes,
  selectedPaletteId,
  onSelectPalette,
  draftSpec,
  activeBiome,
  onSelectBiome,
  isDirty,
  canCreateSample,
  creatingSample,
  onCreateSample,
}: CompactPaletteSelectorStripProps) {
  const { t } = useI18n()
  return (
    <div className="flex flex-wrap items-center gap-2 rounded-[var(--app-radius-surface)] border border-[var(--app-border)] bg-[var(--app-surface)] p-2.5">
      {palettes.length > 0 ? (
        <AppSelect
          layout="compact"
          value={selectedPaletteId}
          onValueChange={onSelectPalette}
          ariaLabel={t.palette.selectPalette}
          className="h-8 text-xs"
          options={palettes.map((p) => ({
            value: p.id,
            label: p.name,
            hint: `${p.biomeCount}b`,
          }))}
        />
      ) : null}
      {draftSpec && activeBiome ? (
        <AppSelect
          layout="compact"
          value={activeBiome.id}
          onValueChange={onSelectBiome}
          ariaLabel={t.palette.biomesTitle}
          className="h-8 text-xs"
          options={draftSpec.biomes.map((b) => ({
            value: b.id,
            label: b.name,
          }))}
        />
      ) : null}
      <AppButton
        variant="soft"
        size="sm"
        disabled={creatingSample || !canCreateSample}
        onClick={onCreateSample}
      >
        <Plus className="h-3.5 w-3.5" />
        {t.palette.newSamplePalette}
      </AppButton>
      <AppBadge tone={isDirty ? 'warning' : 'success'}>
        {isDirty ? t.palette.unsavedChanges : t.palette.savedToDisk}
      </AppBadge>
    </div>
  )
}
