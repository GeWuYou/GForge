import { useEffect, useMemo, useRef, useState, type DragEvent } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ImagePlus, Plus, Save, Sparkles } from 'lucide-react'
import {
  extractPalette,
  getPalette,
  listPalettes,
  savePalette,
  type AnchorRole,
  type BiomeThemeSpec,
  type ExtractPaletteResponse,
  type OklchAnchor,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { AppScrollArea } from '@/components/AppScrollArea'
import { AppSelect } from '@/components/AppSelect'
import { AppTabs, AppTabsList, AppTabsTrigger } from '@/components/AppTabs'
import { useI18n } from '@/locales'
import { AnchorControls } from './AnchorControls'
import { ExportFeedbackPanel } from './ExportFeedbackPanel'
import { DioramaPreview } from './preview/DioramaPreview'
import { buildDefaultSamplePalette } from './preview/colorMath'

function readFileAsBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => {
      const result = typeof reader.result === 'string' ? reader.result : ''
      const commaIdx = result.indexOf(',')
      resolve(commaIdx >= 0 ? result.slice(commaIdx + 1) : result)
    }
    reader.onerror = () => reject(reader.error ?? new Error('Failed to read image'))
    reader.readAsDataURL(file)
  })
}

export function PaletteLabPage() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)
  const { slug = '', paletteId: routePaletteId } = useParams<{ slug: string; paletteId?: string }>()
  const fileInputRef = useRef<HTMLInputElement | null>(null)

  const [draftSpec, setDraftSpec] = useState<BiomeThemeSpec | null>(null)
  const [activeBiomeId, setActiveBiomeId] = useState<string>('')
  const [isDirty, setIsDirty] = useState(false)
  const [extracted, setExtracted] = useState<ExtractPaletteResponse | null>(null)
  const [dragOver, setDragOver] = useState(false)

  const palettesQuery = useQuery({
    queryKey: ['palettes', slug],
    queryFn: ({ signal }) => listPalettes(slug, signal),
    enabled: Boolean(slug),
  })

  const palettes = palettesQuery.data?.palettes ?? []
  const selectedPaletteId = routePaletteId ?? palettes[0]?.id ?? ''

  const detailQuery = useQuery({
    queryKey: ['palette', slug, selectedPaletteId],
    queryFn: ({ signal }) => getPalette(slug, selectedPaletteId, signal),
    enabled: Boolean(slug && selectedPaletteId),
  })

  useEffect(() => {
    if (detailQuery.data) {
      setDraftSpec(structuredClone(detailQuery.data.spec))
      setIsDirty(false)
      setActiveBiomeId((prev) => {
        const exists = detailQuery.data.spec.biomes.some((b) => b.id === prev)
        return exists ? prev : (detailQuery.data.spec.biomes[0]?.id ?? '')
      })
    }
  }, [detailQuery.data])

  const createSampleMutation = useMutation({
    mutationFn: () => {
      const id = `sample-theme-${Date.now().toString(36).slice(-4)}`
      const spec = buildDefaultSamplePalette(id, 'Sample Stylized Biomes')
      return savePalette(slug, id, spec)
    },
    onSuccess: (created) => {
      void queryClient.invalidateQueries({ queryKey: ['palettes', slug] })
      navigate(`/w/${encodeURIComponent(slug)}/palette/${encodeURIComponent(created.spec.id)}`)
    },
  })

  const saveMutation = useMutation({
    mutationFn: (spec: BiomeThemeSpec) => savePalette(slug, spec.id, spec),
    onSuccess: (saved) => {
      setDraftSpec(structuredClone(saved.spec))
      setIsDirty(false)
      showToast('success', t.palette.savedToDisk)
      void queryClient.invalidateQueries({ queryKey: ['palettes', slug] })
      void queryClient.invalidateQueries({ queryKey: ['palette', slug, saved.spec.id] })
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const extractMutation = useMutation({
    mutationFn: async (file: File) => {
      const dataBase64 = await readFileAsBase64(file)
      return extractPalette(slug, {
        paletteId: selectedPaletteId || undefined,
        clusterCount: 6,
        images: [
          {
            biomeId: activeBiomeId || 'extracted-biome',
            biomeName: file.name.replace(/\.[^.]+$/, ''),
            filename: file.name,
            dataBase64,
          },
        ],
      })
    },
    onSuccess: (res) => {
      setExtracted(res)
    },
  })

  const activeBiome = useMemo(() => {
    if (!draftSpec) return null
    return draftSpec.biomes.find((b) => b.id === activeBiomeId) ?? draftSpec.biomes[0] ?? null
  }, [draftSpec, activeBiomeId])

  const baselineBiome = useMemo(() => {
    const baseSpec = detailQuery.data?.spec
    if (!baseSpec || !activeBiome) return null
    return baseSpec.biomes.find((b) => b.id === activeBiome.id) ?? baseSpec.biomes[0] ?? null
  }, [detailQuery.data, activeBiome])

  const handleAnchorChange = (role: AnchorRole, next: OklchAnchor) => {
    if (!draftSpec || !activeBiome) return
    setDraftSpec({
      ...draftSpec,
      biomes: draftSpec.biomes.map((b) =>
        b.id === activeBiome.id
          ? {
              ...b,
              anchors: {
                ...b.anchors,
                [role]: next,
              },
            }
          : b,
      ),
    })
    setIsDirty(true)
  }

  const handleApplySuggestedBiome = () => {
    const suggested = extracted?.suggestedSpec.biomes[0]
    if (!draftSpec || !activeBiome || !suggested) return
    setDraftSpec({
      ...draftSpec,
      biomes: draftSpec.biomes.map((b) =>
        b.id === activeBiome.id
          ? {
              ...b,
              anchors: structuredClone(suggested.anchors),
              atmosphere: structuredClone(suggested.atmosphere),
            }
          : b,
      ),
    })
    setIsDirty(true)
  }

  const handleFiles = (files: FileList | null) => {
    const file = files?.[0]
    if (!file) return
    extractMutation.mutate(file)
  }

  const handleDrop = (event: DragEvent<HTMLDivElement>) => {
    event.preventDefault()
    setDragOver(false)
    handleFiles(event.dataTransfer.files)
  }

  const extractedClusters = extracted?.results[0]?.clusters ?? []

  return (
    <div className="grid h-full w-full grid-cols-1 overflow-hidden lg:grid-cols-[270px_minmax(0,1fr)_350px]">
      {/* Left Panel: Palette Selector, Biomes & Screenshot Extraction */}
      <AppScrollArea className="h-full border-b border-[var(--app-border)] bg-[var(--app-surface)] lg:border-r lg:border-b-0">
        <div className="space-y-4 p-4">
          <div className="space-y-2">
            <div className="flex items-center justify-between gap-2">
              <h1 className="text-sm font-semibold text-[var(--app-fg)]">{t.palette.title}</h1>
              <AppBadge tone={isDirty ? 'warning' : 'success'}>
                {isDirty ? t.palette.unsavedChanges : t.palette.savedToDisk}
              </AppBadge>
            </div>

            {palettes.length > 0 ? (
              <AppSelect
                value={selectedPaletteId}
                onValueChange={(id) =>
                  navigate(`/w/${encodeURIComponent(slug)}/palette/${encodeURIComponent(id)}`)
                }
                ariaLabel={t.palette.selectPalette}
                className="w-full"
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
              disabled={createSampleMutation.isPending || !slug}
              onClick={() => createSampleMutation.mutate()}
            >
              <Plus className="h-3.5 w-3.5" />
              {createSampleMutation.isPending
                ? t.palette.creatingSample
                : t.palette.newSamplePalette}
            </AppButton>
          </div>

          {/* Biome Tabs/List */}
          {draftSpec ? (
            <div className="space-y-2 border-t border-[var(--app-border)] pt-3">
              <div className="text-xs font-semibold text-[var(--app-fg-muted)]">
                {t.palette.biomesTitle}
              </div>
              <AppTabs value={activeBiome?.id ?? ''} onValueChange={setActiveBiomeId}>
                <AppTabsList className="flex w-full flex-col items-stretch">
                  {draftSpec.biomes.map((biome) => (
                    <AppTabsTrigger
                      key={biome.id}
                      value={biome.id}
                      className="justify-between px-2.5 py-1.5 text-left"
                    >
                      <span className="truncate">{biome.name}</span>
                      <span className="font-mono text-[10px] text-[var(--app-fg-faint)]">
                        {biome.id}
                      </span>
                    </AppTabsTrigger>
                  ))}
                </AppTabsList>
              </AppTabs>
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
              className={`rounded-[var(--app-radius-control)] border border-dashed p-3 text-center transition-colors ${
                dragOver
                  ? 'border-[var(--app-primary)] bg-[var(--app-primary-soft)]'
                  : 'border-[var(--app-border-strong)] bg-[var(--app-surface-muted)]'
              }`}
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
                disabled={extractMutation.isPending}
                onClick={() => fileInputRef.current?.click()}
              >
                {extractMutation.isPending ? t.palette.extracting : t.palette.referenceBrowse}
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
                  onClick={handleApplySuggestedBiome}
                >
                  <Sparkles className="h-3.5 w-3.5" />
                  {t.palette.applySuggestedBiome}
                </AppButton>
              </div>
            ) : null}
          </div>
        </div>
      </AppScrollArea>

      {/* Center Panel: Interactive Diorama Preview & Reference Clusters */}
      <AppScrollArea className="h-full bg-[var(--app-bg)]">
        <div className="space-y-4 p-4">
          {activeBiome && draftSpec ? (
            <>
              <DioramaPreview biome={activeBiome} baselineBiome={baselineBiome} />

              {extractedClusters.length > 0 ? (
                <AppCard>
                  <AppCardHeader>
                    <AppCardTitle>{t.palette.extractedClusters}</AppCardTitle>
                  </AppCardHeader>
                  <AppCardContent className="grid grid-cols-2 gap-2 sm:grid-cols-3">
                    {extractedClusters.map((cluster, idx) => (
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
              ) : null}

              <AppCard>
                <AppCardHeader>
                  <AppCardTitle>{t.palette.atmosphereTitle}</AppCardTitle>
                  <AppBadge tone="neutral">{draftSpec.styleProfile}</AppBadge>
                </AppCardHeader>
                <AppCardContent className="grid grid-cols-2 gap-3 text-xs sm:grid-cols-4">
                  <div className="rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2">
                    <div className="text-[var(--app-fg-muted)]">{t.palette.lutSize}</div>
                    <div className="mt-1 font-mono font-semibold text-[var(--app-fg)]">
                      {activeBiome.lut.size}³
                    </div>
                  </div>
                  <div className="rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2">
                    <div className="text-[var(--app-fg-muted)]">Key / Fog</div>
                    <div className="mt-1 flex items-center gap-1.5">
                      <span
                        className="h-4 w-4 rounded-xs border border-[var(--app-border)]"
                        style={{ backgroundColor: activeBiome.atmosphere.keyLight }}
                      />
                      <span
                        className="h-4 w-4 rounded-xs border border-[var(--app-border)]"
                        style={{ backgroundColor: activeBiome.atmosphere.fogColor }}
                      />
                    </div>
                  </div>
                  <div className="rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2">
                    <div className="text-[var(--app-fg-muted)]">Shadow / Rim</div>
                    <div className="mt-1 flex items-center gap-1.5">
                      <span
                        className="h-4 w-4 rounded-xs border border-[var(--app-border)]"
                        style={{ backgroundColor: activeBiome.atmosphere.shadowTint }}
                      />
                      <span
                        className="h-4 w-4 rounded-xs border border-[var(--app-border)]"
                        style={{ backgroundColor: activeBiome.atmosphere.rimColor }}
                      />
                    </div>
                  </div>
                  <div className="rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2">
                    <div className="text-[var(--app-fg-muted)]">{t.palette.styleProfile}</div>
                    <div className="mt-1 truncate font-mono text-[11px] text-[var(--app-fg)]">
                      {draftSpec.styleProfile}
                    </div>
                  </div>
                </AppCardContent>
              </AppCard>
            </>
          ) : (
            <AppCard>
              <AppCardContent className="py-12 text-center text-sm text-[var(--app-fg-muted)]">
                {palettesQuery.isLoading || detailQuery.isLoading
                  ? t.app.loading
                  : t.palette.noPalettes}
              </AppCardContent>
            </AppCard>
          )}
        </div>
      </AppScrollArea>

      {/* Right Panel: Anchors, Save, Gates, Export & Feedback */}
      <AppScrollArea className="h-full border-t border-[var(--app-border)] bg-[var(--app-surface)] lg:border-t-0 lg:border-l">
        <div className="space-y-4 p-4">
          {draftSpec && activeBiome ? (
            <>
              <AppButton
                variant="primary"
                className="w-full"
                disabled={saveMutation.isPending}
                onClick={() => saveMutation.mutate(draftSpec)}
              >
                <Save className="h-4 w-4" />
                {saveMutation.isPending ? t.palette.saving : t.palette.saveToDisk}
              </AppButton>

              {saveMutation.error instanceof Error ? (
                <div className="rounded-[var(--app-radius-control)] border border-[var(--app-danger-border)] bg-[var(--app-danger-soft)] p-2.5 text-xs text-[var(--app-danger)]">
                  {saveMutation.error.message}
                </div>
              ) : null}

              <AnchorControls biome={activeBiome} onAnchorChange={handleAnchorChange} />

              {detailQuery.data ? (
                <ExportFeedbackPanel
                  workspaceSlug={slug}
                  paletteId={draftSpec.id}
                  audit={detailQuery.data.audit}
                  feedback={detailQuery.data.feedback}
                  activeBiomeId={activeBiome.id}
                />
              ) : null}
            </>
          ) : null}
        </div>
      </AppScrollArea>
    </div>
  )
}
