import { formatApiError } from '@/api/formatError'
import { useEffect, useMemo, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AppConflictBanner,
  AppErrorFeedback,
  Button,
  Card,
  CardContent,
  EmptyState,
} from '@gewuyou/gkit-ui'
import { Palette, Plus } from 'lucide-react'
import {
  extractPalette,
  getPalette,
  listPalettes,
  savePalette,
  type BiomeThemeSpec,
  type ExtractPaletteResponse,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { nextSequentialId } from '@/app/slugHelper'
import { AssetCrudActions } from '@/components/AssetCrudActions'
import { ReviewVerdictBar } from '@/components/ReviewVerdictBar'
import { DraftHistoryDrawer } from '@/components/layout/StudioDrawers'
import { StudioLabShell } from '@/components/layout/StudioLabShell'
import { useI18n } from '@/locales'
import { AnchorControls } from './AnchorControls'
import { BiomeAtmosphereEditor } from './BiomeAtmosphereEditor'
import { ExportFeedbackPanel } from './ExportFeedbackPanel'
import { PaletteSwapLutPanel } from './PaletteSwapLutPanel'
import {
  CompactPaletteSelectorStrip,
  ExtractedClustersCard,
  PaletteActionToolbar,
} from './PaletteLabPanels'
import { PaletteSidebarContent } from './PaletteSidebarContent'
import { DioramaPreview } from './preview/DioramaPreview'
import { OklchGamutInspector } from './preview/OklchGamutInspector'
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

  const [extracted, setExtracted] = useState<ExtractPaletteResponse | null>(null)
  const [historyOpen, setHistoryOpen] = useState(false)
  const [mobileTab, setMobileTab] = useState('anchors')
  const [compactTab, setCompactTab] = useState('anchors')
  const [wideTab, setWideTab] = useState('edit')

  useEffect(() => {
    setExtracted(null)
  }, [slug])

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
    workspaceSlug: slug,
    sourceSpec: detailQuery.data?.spec,
    newBiomeDefaultName: t.palette.newBiomeDefaultName,
    copySuffix: t.palette.copySuffix,
    onSave: (spec) => saveMutation.mutate(spec),
  })

  const createSampleMutation = useMutation({
    mutationFn: () => {
      const id = nextSequentialId(
        'sample-theme',
        palettes.map((p) => p.id),
      )
      const spec = buildDefaultSamplePalette(id, 'Sample Stylized Biomes')
      return savePalette(slug, id, spec)
    },
    onSuccess: (created) => {
      void queryClient.invalidateQueries({ queryKey: ['palettes', slug] })
      navigate(`/w/${encodeURIComponent(slug)}/palette/${encodeURIComponent(created.spec.id)}`)
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const saveMutation = useMutation({
    mutationFn: (spec: BiomeThemeSpec) => savePalette(slug, spec.id, spec),
    onSuccess: (saved) => {
      draft.syncSavedSpec(saved.spec)
      showToast('success', t.palette.savedToDisk)
      void queryClient.invalidateQueries({ queryKey: ['palettes', slug] })
      void queryClient.invalidateQueries({ queryKey: ['palette', slug, saved.spec.id] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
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
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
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

  const errorBanner =
    palettesQuery.isError || detailQuery.isError ? (
      <AppErrorFeedback
        tone="error"
        title={t.errorBoundary.queryFailed}
        message={formatApiError(
          palettesQuery.error ?? detailQuery.error,
          t.errorBoundary.queryFailed,
        )}
        retryLabel={t.errorBoundary.queryRetry}
        onRetry={() => {
          void palettesQuery.refetch()
          void detailQuery.refetch()
        }}
      />
    ) : null

  const toolbar = draft.draftSpec ? (
    <div className="space-y-2">
      {draft.hasExternalConflict ? (
        <AppConflictBanner
          onKeepLocal={draft.keepLocalDraft}
          onReloadSource={draft.reloadDiskSpec}
          title={t.conflict.bannerTitle}
          description={t.conflict.bannerBody}
          keepLocalLabel={t.conflict.keepLocal}
          reloadLabel={t.conflict.reloadDisk}
        />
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
        onOpenHistory={() => setHistoryOpen(true)}
        historyCount={draft.historyEntries.length}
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

  const hasContent = Boolean(draft.activeBiome && draft.draftSpec)

  const stage =
    draft.activeBiome && draft.draftSpec ? (
      <>
        <DioramaPreview biome={draft.activeBiome} baselineBiome={draft.baselineBiome} />
        <OklchGamutInspector
          biome={draft.activeBiome}
          onAnchorChange={draft.updateAnchor}
          onDragStart={draft.beginTransaction}
          onDragEnd={draft.commitTransaction}
        />
        <ExtractedClustersCard clusters={extractedClusters} />
      </>
    ) : null

  const exportPanelAll =
    effectiveAudit && detailQuery.data && draft.draftSpec && draft.activeBiome ? (
      <ExportFeedbackPanel
        workspaceSlug={slug}
        paletteId={draft.draftSpec.id}
        audit={effectiveAudit}
        feedback={detailQuery.data.feedback}
        activeBiomeId={draft.activeBiome.id}
        isLivePreview={draft.isDirty}
      />
    ) : null

  const swapLutPanel = draft.draftSpec ? (
    <PaletteSwapLutPanel workspaceSlug={slug} spec={draft.draftSpec} />
  ) : null

  return (
    <>
      <StudioLabShell
        title={t.palette.title}
        icon={Palette}
        storageKey="gforge.split.palette"
        headerActions={
          <div className="flex items-center gap-1.5">
            {draft.draftSpec ? (
              <AssetCrudActions
                workspaceSlug={slug}
                domain="palette"
                assetId={draft.draftSpec.id}
                assetName={draft.draftSpec.name}
                invalidateKeys={[['palettes', slug]]}
                onRenamed={handleSelectPalette}
                onDuplicated={handleSelectPalette}
                onDeleted={() => navigate(`/w/${encodeURIComponent(slug)}/palette`)}
              />
            ) : null}
            <Button
              variant="soft"
              size="sm"
              disabled={createSampleMutation.isPending || !slug}
              onClick={() => createSampleMutation.mutate()}
            >
              <Plus className="h-3.5 w-3.5" />
              {createSampleMutation.isPending
                ? t.palette.creatingSample
                : t.palette.newSamplePalette}
            </Button>
          </div>
        }
        errorBanner={errorBanner}
        isLoading={palettesQuery.isLoading || (Boolean(selectedPaletteId) && detailQuery.isLoading)}
        isEmpty={!hasContent}
        emptyState={
          <EmptyState
            size="lg"
            tone="primary"
            reserve
            icon={Palette}
            title={t.palette.noPalettes}
            description={t.palette.noPalettesDesc}
            action={
              <Button
                variant="default"
                size="sm"
                disabled={createSampleMutation.isPending || !slug}
                onClick={() => createSampleMutation.mutate()}
              >
                <Plus className="h-3.5 w-3.5" />
                {createSampleMutation.isPending
                  ? t.palette.creatingSample
                  : t.palette.newSamplePalette}
              </Button>
            }
          />
        }
        compactHeaderStrip={selectorStrip}
        sidebar={<PaletteSidebarContent {...sidebarProps} />}
        stage={stage}
        toolbar={toolbar}
        mobileTabValue={mobileTab}
        onMobileTabChange={setMobileTab}
        mobileTabs={
          draft.activeBiome && draft.draftSpec
            ? [
                {
                  value: 'anchors',
                  label: t.palette.tabAnchors,
                  content: (
                    <AnchorControls biome={draft.activeBiome} onAnchorChange={draft.updateAnchor} />
                  ),
                },
                {
                  value: 'atmosphere',
                  label: t.palette.tabAtmosphere,
                  content: (
                    <BiomeAtmosphereEditor
                      styleProfile={draft.draftSpec.styleProfile}
                      biome={draft.activeBiome}
                      onStyleProfileChange={draft.updateStyleProfile}
                      onAtmosphereChange={draft.updateAtmosphere}
                      onLutChange={draft.updateLut}
                    />
                  ),
                },
                {
                  value: 'biomes',
                  label: t.palette.tabBiomesExtract,
                  content: (
                    <Card>
                      <CardContent className="p-4">
                        <PaletteSidebarContent {...sidebarProps} hidePaletteHeader />
                      </CardContent>
                    </Card>
                  ),
                },
                {
                  value: 'export',
                  label: t.palette.tabExport,
                  content:
                    effectiveAudit && detailQuery.data ? (
                      <ExportFeedbackPanel
                        workspaceSlug={slug}
                        paletteId={draft.draftSpec.id}
                        audit={effectiveAudit}
                        feedback={detailQuery.data.feedback}
                        activeBiomeId={draft.activeBiome.id}
                        isLivePreview={draft.isDirty}
                        section="gates-export"
                      />
                    ) : null,
                },
                {
                  value: 'feedback',
                  label: t.palette.tabFeedback,
                  content:
                    effectiveAudit && detailQuery.data ? (
                      <ExportFeedbackPanel
                        workspaceSlug={slug}
                        paletteId={draft.draftSpec.id}
                        audit={effectiveAudit}
                        feedback={detailQuery.data.feedback}
                        activeBiomeId={draft.activeBiome.id}
                        isLivePreview={draft.isDirty}
                        section="feedback"
                      />
                    ) : null,
                },
                { value: 'swapLut', label: t.wave4.swapLutTab, content: swapLutPanel },
              ]
            : undefined
        }
        compactTabValue={compactTab}
        onCompactTabChange={setCompactTab}
        compactTabs={
          draft.activeBiome && draft.draftSpec
            ? [
                {
                  value: 'anchors',
                  label: t.palette.tabAnchors,
                  content: (
                    <AnchorControls biome={draft.activeBiome} onAnchorChange={draft.updateAnchor} />
                  ),
                },
                {
                  value: 'atmosphere',
                  label: t.palette.tabAtmosphere,
                  content: (
                    <BiomeAtmosphereEditor
                      styleProfile={draft.draftSpec.styleProfile}
                      biome={draft.activeBiome}
                      onStyleProfileChange={draft.updateStyleProfile}
                      onAtmosphereChange={draft.updateAtmosphere}
                      onLutChange={draft.updateLut}
                    />
                  ),
                },
                {
                  value: 'biomes',
                  label: t.palette.tabBiomes,
                  content: <PaletteSidebarContent {...sidebarProps} hidePaletteHeader />,
                },
                { value: 'export', label: t.palette.tabExport, content: exportPanelAll },
                { value: 'swapLut', label: t.wave4.swapLutTab, content: swapLutPanel },
              ]
            : undefined
        }
        wideTabValue={wideTab}
        onWideTabChange={setWideTab}
        wideTabs={
          draft.activeBiome && draft.draftSpec
            ? [
                {
                  value: 'edit',
                  label: t.palette.tabAnchorsAtmosphere,
                  content: (
                    <>
                      <AnchorControls
                        biome={draft.activeBiome}
                        onAnchorChange={draft.updateAnchor}
                      />
                      <BiomeAtmosphereEditor
                        styleProfile={draft.draftSpec.styleProfile}
                        biome={draft.activeBiome}
                        onStyleProfileChange={draft.updateStyleProfile}
                        onAtmosphereChange={draft.updateAtmosphere}
                        onLutChange={draft.updateLut}
                      />
                    </>
                  ),
                },
                { value: 'export', label: t.palette.tabExport, content: exportPanelAll },
                { value: 'swapLut', label: t.wave4.swapLutTab, content: swapLutPanel },
              ]
            : undefined
        }
      />

      <DraftHistoryDrawer
        open={historyOpen}
        onOpenChange={setHistoryOpen}
        entries={draft.historyEntries}
        onRestore={draft.restoreHistoryEntry}
      />
    </>
  )
}
