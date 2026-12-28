import { useMemo, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  extractPalette,
  getPalette,
  listPalettes,
  savePalette,
  type BiomeThemeSpec,
  type ExtractPaletteResponse,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { AppCard, AppCardContent } from '@/components/AppCard'
import { AppHorizontalScroll, AppScrollArea } from '@/components/AppScrollArea'
import { AppTabs, AppTabsContent, AppTabsList, AppTabsTrigger } from '@/components/AppTabs'
import { ConflictBanner } from '@/components/ConflictBanner'
import { QueryErrorBanner } from '@/components/ErrorBoundary'
import { ReviewVerdictBar } from '@/components/ReviewVerdictBar'
import { useMediaQuery } from '@/components/useMediaQuery'
import { useI18n } from '@/locales'
import { AnchorControls } from './AnchorControls'
import { BiomeAtmosphereEditor } from './BiomeAtmosphereEditor'
import { ExportFeedbackPanel } from './ExportFeedbackPanel'
import {
  CompactPaletteSelectorStrip,
  ExtractedClustersCard,
  PaletteActionToolbar,
} from './PaletteLabPanels'
import { PaletteSidebarContent } from './PaletteSidebarContent'
import { DioramaPreview } from './preview/DioramaPreview'
import { buildDefaultSamplePalette } from './preview/colorMath'
import { auditThemeLive } from './preview/liveAudit'
import { usePaletteDraft } from './usePaletteDraft'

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

  const isLg = useMediaQuery('(min-width: 1024px)', true)
  const is2xl = useMediaQuery('(min-width: 1440px)', true)

  const [extracted, setExtracted] = useState<ExtractPaletteResponse | null>(null)
  const [mobileTab, setMobileTab] = useState('anchors')
  const [compactTab, setCompactTab] = useState('anchors')
  const [wideTab, setWideTab] = useState('edit')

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

  const draft = usePaletteDraft({
    sourceSpec: detailQuery.data?.spec,
    newBiomeDefaultName: t.palette.newBiomeDefaultName,
    copySuffix: t.palette.copySuffix,
  })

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
      draft.syncSavedSpec(saved.spec)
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
            biomeId: draft.activeBiomeId || 'extracted-biome',
            biomeName: file.name.replace(/\.[^.]+$/, ''),
            filename: file.name,
            dataBase64,
          },
        ],
      })
    },
    onSuccess: (res) => setExtracted(res),
  })

  const effectiveAudit = useMemo(
    () =>
      draft.draftSpec && draft.isDirty ? auditThemeLive(draft.draftSpec) : detailQuery.data?.audit,
    [draft.draftSpec, draft.isDirty, detailQuery.data?.audit],
  )

  const extractedClusters = extracted?.results[0]?.clusters ?? []
  const handleSelectPalette = (id: string) =>
    navigate(`/w/${encodeURIComponent(slug)}/palette/${encodeURIComponent(id)}`)

  const sidebarProps = {
    palettes,
    selectedPaletteId,
    onSelectPalette: handleSelectPalette,
    onCreateSample: () => createSampleMutation.mutate(),
    creatingSample: createSampleMutation.isPending,
    canCreateSample: Boolean(slug),
    draftSpec: draft.draftSpec,
    activeBiome: draft.activeBiome,
    isDirty: draft.isDirty,
    onSelectBiome: draft.setActiveBiomeId,
    onAddBiome: draft.addBiome,
    onDuplicateBiome: draft.duplicateBiome,
    onRenameBiome: draft.renameBiome,
    onDeleteBiome: draft.deleteBiome,
    extracting: extractMutation.isPending,
    extractedClusters,
    onExtractFile: (file: File) => extractMutation.mutate(file),
    onApplySuggestedBiome: () => draft.applySuggestedBiome(extracted),
  }

  const toolbar = draft.draftSpec ? (
    <div className="space-y-2">
      {palettesQuery.isError || detailQuery.isError ? (
        <QueryErrorBanner
          error={palettesQuery.error ?? detailQuery.error}
          title={t.errorBoundary.queryFailed}
          retryLabel={t.errorBoundary.queryRetry}
          onRetry={() => {
            void palettesQuery.refetch()
            void detailQuery.refetch()
          }}
        />
      ) : null}
      {draft.hasExternalConflict ? (
        <ConflictBanner onKeepLocal={draft.keepLocalDraft} onReloadDisk={draft.reloadDiskSpec} />
      ) : null}
      <PaletteActionToolbar
        saving={saveMutation.isPending}
        canUndo={draft.canUndo}
        canRedo={draft.canRedo}
        canReset={draft.isDirty && Boolean(detailQuery.data)}
        errorMessage={saveMutation.error instanceof Error ? saveMutation.error.message : null}
        onSave={() => draft.draftSpec && saveMutation.mutate(draft.draftSpec)}
        onUndo={draft.undo}
        onRedo={draft.redo}
        onReset={draft.reset}
      />
      {detailQuery.data ? (
        <ReviewVerdictBar
          workspaceSlug={slug}
          domain="palette"
          targetId={draft.draftSpec.id}
          initialStatus={detailQuery.data.feedback?.status}
          initialNotes={detailQuery.data.feedback?.notes}
        />
      ) : null}
    </div>
  ) : null

  const selectorStrip = (
    <CompactPaletteSelectorStrip
      palettes={palettes}
      selectedPaletteId={selectedPaletteId}
      onSelectPalette={handleSelectPalette}
      draftSpec={draft.draftSpec}
      activeBiome={draft.activeBiome}
      onSelectBiome={draft.setActiveBiomeId}
      isDirty={draft.isDirty}
      canCreateSample={Boolean(slug)}
      creatingSample={createSampleMutation.isPending}
      onCreateSample={() => createSampleMutation.mutate()}
    />
  )

  const emptyState = (
    <AppCard>
      <AppCardContent className="py-12 text-center text-sm text-[var(--app-fg-muted)]">
        {palettesQuery.isLoading || detailQuery.isLoading ? t.app.loading : t.palette.noPalettes}
      </AppCardContent>
    </AppCard>
  )

  // Tier 1: < lg (< 1024px) — single scroll column + segmented tabs
  if (!isLg) {
    return (
      <AppScrollArea className="h-full w-full bg-[var(--app-bg)]">
        <div className="space-y-4 p-3 sm:p-4">
          {selectorStrip}
          {toolbar}
          {draft.activeBiome && draft.draftSpec ? (
            <>
              <DioramaPreview biome={draft.activeBiome} baselineBiome={draft.baselineBiome} />
              <ExtractedClustersCard clusters={extractedClusters} />
              <AppTabs value={mobileTab} onValueChange={setMobileTab} className="space-y-3">
                <AppHorizontalScroll className="pb-1">
                  <AppTabsList className="w-max min-w-full">
                    <AppTabsTrigger value="anchors">{t.palette.tabAnchors}</AppTabsTrigger>
                    <AppTabsTrigger value="atmosphere">{t.palette.tabAtmosphere}</AppTabsTrigger>
                    <AppTabsTrigger value="biomes">{t.palette.tabBiomesExtract}</AppTabsTrigger>
                    <AppTabsTrigger value="export">{t.palette.tabExport}</AppTabsTrigger>
                    <AppTabsTrigger value="feedback">{t.palette.tabFeedback}</AppTabsTrigger>
                  </AppTabsList>
                </AppHorizontalScroll>
                <AppTabsContent value="anchors">
                  <AnchorControls biome={draft.activeBiome} onAnchorChange={draft.updateAnchor} />
                </AppTabsContent>
                <AppTabsContent value="atmosphere">
                  <BiomeAtmosphereEditor
                    styleProfile={draft.draftSpec.styleProfile}
                    biome={draft.activeBiome}
                    onStyleProfileChange={draft.updateStyleProfile}
                    onAtmosphereChange={draft.updateAtmosphere}
                    onLutChange={draft.updateLut}
                  />
                </AppTabsContent>
                <AppTabsContent value="biomes">
                  <AppCard>
                    <AppCardContent className="p-4">
                      <PaletteSidebarContent {...sidebarProps} hidePaletteHeader />
                    </AppCardContent>
                  </AppCard>
                </AppTabsContent>
                <AppTabsContent value="export">
                  {effectiveAudit && detailQuery.data ? (
                    <ExportFeedbackPanel
                      workspaceSlug={slug}
                      paletteId={draft.draftSpec.id}
                      audit={effectiveAudit}
                      feedback={detailQuery.data.feedback}
                      activeBiomeId={draft.activeBiome.id}
                      isLivePreview={draft.isDirty}
                      section="gates-export"
                    />
                  ) : null}
                </AppTabsContent>
                <AppTabsContent value="feedback">
                  {effectiveAudit && detailQuery.data ? (
                    <ExportFeedbackPanel
                      workspaceSlug={slug}
                      paletteId={draft.draftSpec.id}
                      audit={effectiveAudit}
                      feedback={detailQuery.data.feedback}
                      activeBiomeId={draft.activeBiome.id}
                      isLivePreview={draft.isDirty}
                      section="feedback"
                    />
                  ) : null}
                </AppTabsContent>
              </AppTabs>
            </>
          ) : (
            emptyState
          )}
        </div>
      </AppScrollArea>
    )
  }

  // Tier 2: lg..2xl (1024px–1439px) — 2-pane grid
  if (!is2xl) {
    return (
      <div className="grid h-full w-full grid-cols-[minmax(0,1fr)_360px] overflow-hidden">
        <AppScrollArea className="h-full bg-[var(--app-bg)]">
          <div className="space-y-4 p-4">
            {selectorStrip}
            {draft.activeBiome && draft.draftSpec ? (
              <>
                <DioramaPreview biome={draft.activeBiome} baselineBiome={draft.baselineBiome} />
                <ExtractedClustersCard clusters={extractedClusters} />
              </>
            ) : (
              emptyState
            )}
          </div>
        </AppScrollArea>

        <AppScrollArea className="h-full border-l border-[var(--app-border)] bg-[var(--app-surface)]">
          <div className="space-y-4 p-4">
            {toolbar}
            {draft.draftSpec && draft.activeBiome ? (
              <AppTabs value={compactTab} onValueChange={setCompactTab} className="space-y-3">
                <AppTabsList className="grid w-full grid-cols-4">
                  <AppTabsTrigger value="anchors">{t.palette.tabAnchors}</AppTabsTrigger>
                  <AppTabsTrigger value="atmosphere">{t.palette.tabAtmosphere}</AppTabsTrigger>
                  <AppTabsTrigger value="biomes">{t.palette.tabBiomes}</AppTabsTrigger>
                  <AppTabsTrigger value="export">{t.palette.tabExport}</AppTabsTrigger>
                </AppTabsList>
                <AppTabsContent value="anchors">
                  <AnchorControls biome={draft.activeBiome} onAnchorChange={draft.updateAnchor} />
                </AppTabsContent>
                <AppTabsContent value="atmosphere">
                  <BiomeAtmosphereEditor
                    styleProfile={draft.draftSpec.styleProfile}
                    biome={draft.activeBiome}
                    onStyleProfileChange={draft.updateStyleProfile}
                    onAtmosphereChange={draft.updateAtmosphere}
                    onLutChange={draft.updateLut}
                  />
                </AppTabsContent>
                <AppTabsContent value="biomes">
                  <PaletteSidebarContent {...sidebarProps} hidePaletteHeader />
                </AppTabsContent>
                <AppTabsContent value="export">
                  {effectiveAudit && detailQuery.data ? (
                    <ExportFeedbackPanel
                      workspaceSlug={slug}
                      paletteId={draft.draftSpec.id}
                      audit={effectiveAudit}
                      feedback={detailQuery.data.feedback}
                      activeBiomeId={draft.activeBiome.id}
                      isLivePreview={draft.isDirty}
                    />
                  ) : null}
                </AppTabsContent>
              </AppTabs>
            ) : null}
          </div>
        </AppScrollArea>
      </div>
    )
  }

  // Tier 3: >= 2xl (>= 1440px) — 3-pane desktop studio
  return (
    <div className="grid h-full w-full grid-cols-[256px_minmax(520px,1fr)_368px] overflow-hidden">
      <AppScrollArea className="h-full border-r border-[var(--app-border)] bg-[var(--app-surface)]">
        <div className="p-4">
          <PaletteSidebarContent {...sidebarProps} />
        </div>
      </AppScrollArea>

      <AppScrollArea className="h-full bg-[var(--app-bg)]">
        <div className="space-y-4 p-4">
          {draft.activeBiome && draft.draftSpec ? (
            <>
              <DioramaPreview biome={draft.activeBiome} baselineBiome={draft.baselineBiome} />
              <ExtractedClustersCard clusters={extractedClusters} />
            </>
          ) : (
            emptyState
          )}
        </div>
      </AppScrollArea>

      <AppScrollArea className="h-full border-l border-[var(--app-border)] bg-[var(--app-surface)]">
        <div className="space-y-4 p-4">
          {toolbar}
          {draft.draftSpec && draft.activeBiome ? (
            <AppTabs value={wideTab} onValueChange={setWideTab} className="space-y-3">
              <AppTabsList className="grid w-full grid-cols-2">
                <AppTabsTrigger value="edit">{t.palette.tabAnchorsAtmosphere}</AppTabsTrigger>
                <AppTabsTrigger value="export">{t.palette.tabExport}</AppTabsTrigger>
              </AppTabsList>
              <AppTabsContent value="edit" className="space-y-4">
                <AnchorControls biome={draft.activeBiome} onAnchorChange={draft.updateAnchor} />
                <BiomeAtmosphereEditor
                  styleProfile={draft.draftSpec.styleProfile}
                  biome={draft.activeBiome}
                  onStyleProfileChange={draft.updateStyleProfile}
                  onAtmosphereChange={draft.updateAtmosphere}
                  onLutChange={draft.updateLut}
                />
              </AppTabsContent>
              <AppTabsContent value="export">
                {effectiveAudit && detailQuery.data ? (
                  <ExportFeedbackPanel
                    workspaceSlug={slug}
                    paletteId={draft.draftSpec.id}
                    audit={effectiveAudit}
                    feedback={detailQuery.data.feedback}
                    activeBiomeId={draft.activeBiome.id}
                    isLivePreview={draft.isDirty}
                  />
                ) : null}
              </AppTabsContent>
            </AppTabs>
          ) : null}
        </div>
      </AppScrollArea>
    </div>
  )
}
