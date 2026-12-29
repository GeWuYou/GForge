import {
  AppDraftToolbar,
  AppSelect,
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from '@gewuyou/gkit-ui'
import { History, Plus } from 'lucide-react'
import type { BiomeSpec, BiomeThemeSpec, ColorCluster, PaletteSummary } from '@/api/client'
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
      <AppDraftToolbar
        status={canReset ? 'dirty' : 'clean'}
        isDirty={canReset}
        canUndo={canUndo}
        canRedo={canRedo}
        saving={saving}
        onUndo={onUndo}
        onRedo={onRedo}
        onDiscard={canReset ? onReset : undefined}
        onSave={onSave}
        statusLabel={
          <Badge variant={canReset ? 'warning' : 'success'}>
            {canReset ? t.palette.unsavedChanges : t.palette.savedToDisk}
          </Badge>
        }
        undoLabel={t.palette.undo}
        redoLabel={t.palette.redo}
        discardLabel={t.palette.resetDraft}
        saveLabel={t.palette.saveToDisk}
        savingLabel={t.palette.saving}
        undoShortcut="⌘Z"
        redoShortcut="⇧⌘Z"
        saveShortcut="⌘S"
        trailing={
          onOpenHistory ? (
            <Button
              size="iconSm"
              variant="ghost"
              disabled={historyCount === 0}
              aria-label={t.p1.historyTitle}
              onClick={onOpenHistory}
            >
              <History className="h-3.5 w-3.5" />
            </Button>
          ) : undefined
        }
      />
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
    <Card>
      <CardHeader>
        <CardTitle>{t.palette.extractedClusters}</CardTitle>
      </CardHeader>
      <CardContent className="grid grid-cols-2 gap-2 sm:grid-cols-3">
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
      </CardContent>
    </Card>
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
      <Button
        variant="soft"
        size="sm"
        disabled={creatingSample || !canCreateSample}
        onClick={onCreateSample}
      >
        <Plus className="h-3.5 w-3.5" />
        {t.palette.newSamplePalette}
      </Button>
      <Badge variant={isDirty ? 'warning' : 'success'}>
        {isDirty ? t.palette.unsavedChanges : t.palette.savedToDisk}
      </Badge>
    </div>
  )
}
