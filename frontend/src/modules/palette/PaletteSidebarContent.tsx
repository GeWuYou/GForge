import { useRef, useState, type DragEvent } from 'react'
import { Tooltip, TooltipProvider } from '@gewuyou/gkit-ui'
import { Copy, ImagePlus, Plus, Sparkles, Trash2 } from 'lucide-react'
import type { BiomeSpec, BiomeThemeSpec, ColorCluster, PaletteSummary } from '@/api/client'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppSelect } from '@/components/AppSelect'
import { cn } from '@/components/cn'
import { useI18n } from '@/locales'

export interface PaletteSidebarContentProps {
  palettes: readonly PaletteSummary[]
  selectedPaletteId: string
  onSelectPalette: (id: string) => void
  onCreateSample: () => void
  creatingSample: boolean
  canCreateSample: boolean
  draftSpec: BiomeThemeSpec | null
  activeBiome: BiomeSpec | null
  isDirty: boolean
  onSelectBiome: (id: string) => void
  onAddBiome: () => void
  onDuplicateBiome: () => void
  onRenameBiome: (id: string, name: string) => void
  onDeleteBiome: (id: string) => void
  extracting: boolean
  extractedClusters: readonly ColorCluster[]
  onExtractFile: (file: File) => void
  onApplySuggestedBiome: () => void
  hidePaletteHeader?: boolean
}

export function PaletteSidebarContent({
  palettes,
  selectedPaletteId,
  onSelectPalette,
  onCreateSample,
  creatingSample,
  canCreateSample,
  draftSpec,
  activeBiome,
  isDirty,
  onSelectBiome,
  onAddBiome,
  onDuplicateBiome,
  onRenameBiome,
  onDeleteBiome,
  extracting,
  extractedClusters,
  onExtractFile,
  onApplySuggestedBiome,
  hidePaletteHeader = false,
}: PaletteSidebarContentProps) {
  const { t } = useI18n()
  const fileInputRef = useRef<HTMLInputElement | null>(null)
  const [dragOver, setDragOver] = useState(false)

  const handleFiles = (files: FileList | null) => {
    const file = files?.[0]
    if (!file) return
    onExtractFile(file)
  }

  const handleDrop = (event: DragEvent<HTMLDivElement>) => {
    event.preventDefault()
    setDragOver(false)
    handleFiles(event.dataTransfer.files)
  }

  const canDeleteBiome = Boolean(draftSpec && draftSpec.biomes.length > 1)

  return (
    <TooltipProvider delayDuration={200}>
      <div className="space-y-4">
        {!hidePaletteHeader ? (
          <div className="space-y-2">
            <div className="flex items-center justify-between gap-2">
              <h1 className="text-sm font-semibold text-[var(--app-fg)]">{t.palette.title}</h1>
              <AppBadge tone={isDirty ? 'warning' : 'success'}>
                {isDirty ? t.palette.unsavedChanges : t.palette.savedToDisk}
              </AppBadge>
            </div>

            {palettes.length > 0 ? (
              <AppSelect
                layout="field"
                value={selectedPaletteId}
                onValueChange={onSelectPalette}
                ariaLabel={t.palette.selectPalette}
                options={palettes.map((p) => ({
                  value: p.id,
                  label: p.name,
                  hint: `${p.biomeCount}b`,
                }))}
              />
            ) : (
              <p className="text-xs text-[var(--app-fg-muted)]">{t.palette.noPalettes}</p>
            )}

            <AppButton
              variant="soft"
              size="sm"
              className="w-full"
              disabled={creatingSample || !canCreateSample}
              onClick={onCreateSample}
            >
              <Plus className="h-3.5 w-3.5" />
              {creatingSample ? t.palette.creatingSample : t.palette.newSamplePalette}
            </AppButton>
          </div>
        ) : null}

        {/* Biome Management List */}
        {draftSpec ? (
          <div
            className={cn(
              'space-y-2.5',
              !hidePaletteHeader && 'border-t border-[var(--app-border)] pt-3',
            )}
          >
            <div className="flex items-center justify-between gap-2">
              <span className="text-xs font-semibold text-[var(--app-fg-muted)]">
                {t.palette.biomesTitle} ({draftSpec.biomes.length})
              </span>
              <div className="flex items-center gap-1">
                <AppButton
                  size="sm"
                  variant="secondary"
                  className="h-7 px-2 text-[11px]"
                  onClick={onAddBiome}
                >
                  <Plus className="h-3 w-3" />
                  {t.palette.addBiome}
                </AppButton>
                <Tooltip content={t.palette.duplicateBiome}>
                  <AppButton
                    size="icon"
                    variant="ghost"
                    className="h-7 w-7 sm:h-7 sm:w-7"
                    disabled={!activeBiome}
                    aria-label={t.palette.duplicateBiome}
                    onClick={onDuplicateBiome}
                  >
                    <Copy className="h-3.5 w-3.5" />
                  </AppButton>
                </Tooltip>
              </div>
            </div>

            <div className="space-y-1">
              {draftSpec.biomes.map((biome) => {
                const selected = biome.id === activeBiome?.id
                return (
                  <div
                    key={biome.id}
                    className={cn(
                      'flex items-center gap-1 rounded-[var(--app-radius-control)] border px-2 py-1.5 transition-colors',
                      selected
                        ? 'border-[var(--app-primary-border)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]'
                        : 'border-[var(--app-border)] bg-[var(--app-surface-muted)] text-[var(--app-fg)] hover:bg-[var(--app-surface-hover)]',
                    )}
                  >
                    <button
                      type="button"
                      onClick={() => onSelectBiome(biome.id)}
                      className="flex min-w-0 flex-1 cursor-pointer items-center justify-between gap-1.5 text-left"
                    >
                      <span className="truncate text-xs font-medium">{biome.name}</span>
                      <span className="shrink-0 font-mono text-[10px] text-[var(--app-fg-faint)]">
                        {biome.id}
                      </span>
                    </button>
                    <button
                      type="button"
                      disabled={!canDeleteBiome}
                      aria-label={`${t.palette.deleteBiome} ${biome.name}`}
                      onClick={() => onDeleteBiome(biome.id)}
                      className="inline-flex h-6 w-6 shrink-0 cursor-pointer items-center justify-center rounded-md text-[var(--app-fg-muted)] transition-colors hover:bg-[var(--app-danger-soft)] hover:text-[var(--app-danger)] disabled:pointer-events-none disabled:opacity-35"
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  </div>
                )
              })}
            </div>

            {activeBiome ? (
              <div className="space-y-1">
                <label
                  htmlFor="active-biome-name-input"
                  className="block text-[11px] font-medium text-[var(--app-fg-muted)]"
                >
                  {t.palette.biomeNameLabel}
                </label>
                <input
                  id="active-biome-name-input"
                  type="text"
                  value={activeBiome.name}
                  aria-label={t.palette.renameBiome}
                  onChange={(e) => onRenameBiome(activeBiome.id, e.target.value)}
                  className="h-8 w-full rounded-[var(--app-radius-control)] border border-[var(--app-border-control)] bg-[var(--app-surface)] px-2.5 text-xs text-[var(--app-fg)]"
                />
              </div>
            ) : null}
          </div>
        ) : null}

        {/* Reference Screenshot Extraction */}
        <div className="space-y-2.5 border-t border-[var(--app-border)] pt-3">
          <div className="text-xs font-semibold text-[var(--app-fg-muted)]">
            {t.palette.referenceTitle}
          </div>
          <div
            onDragOver={(e) => {
              e.preventDefault()
              setDragOver(true)
            }}
            onDragLeave={() => setDragOver(false)}
            onDrop={handleDrop}
            className={cn(
              'rounded-[var(--app-radius-control)] border border-dashed p-3 text-center transition-colors',
              dragOver
                ? 'border-[var(--app-primary)] bg-[var(--app-primary-soft)]'
                : 'border-[var(--app-border-strong)] bg-[var(--app-surface-muted)]',
            )}
          >
            <ImagePlus className="mx-auto h-5 w-5 text-[var(--app-fg-muted)]" />
            <p className="mt-1.5 text-xs text-[var(--app-fg-muted)]">{t.palette.referenceHint}</p>
            <input
              ref={fileInputRef}
              type="file"
              accept="image/png,image/jpeg,image/webp"
              className="hidden"
              onChange={(e) => handleFiles(e.target.files)}
            />
            <AppButton
              size="sm"
              variant="secondary"
              className="mt-2.5"
              disabled={extracting}
              onClick={() => fileInputRef.current?.click()}
            >
              {extracting ? t.palette.extracting : t.palette.referenceBrowse}
            </AppButton>
          </div>

          {extractedClusters.length > 0 ? (
            <div className="space-y-2">
              <div className="text-[11px] font-medium text-[var(--app-fg-muted)]">
                {t.palette.extractedClusters}
              </div>
              <div className="flex h-6 w-full overflow-hidden rounded-[var(--app-radius-control)] border border-[var(--app-border)]">
                {extractedClusters.map((cluster, idx) => (
                  <div
                    key={`${cluster.hex}-${idx}`}
                    title={`${cluster.hex} (${Math.round(cluster.ratio * 100)}%) — ${cluster.suggestedRole}`}
                    style={{
                      backgroundColor: cluster.hex,
                      width: `${Math.max(8, Math.round(cluster.ratio * 100))}%`,
                    }}
                  />
                ))}
              </div>
              <AppButton
                size="sm"
                variant="primary"
                className="w-full"
                disabled={!activeBiome}
                onClick={onApplySuggestedBiome}
              >
                <Sparkles className="h-3.5 w-3.5" />
                {t.palette.applySuggestedBiome}
              </AppButton>
            </div>
          ) : null}
        </div>
      </div>
    </TooltipProvider>
  )
}
