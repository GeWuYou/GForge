import { formatApiError } from '@/api/formatError'
import { useEffect, useMemo, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { skipToken, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { AppErrorFeedback, AppResponsivePage, Button, EmptyState } from '@gewuyou/gkit-ui'
import { Layers, Sparkles, Table2 } from 'lucide-react'
import {
  getPalette,
  getUiChrome,
  listPalettes,
  listUiChromes,
  saveUiChrome,
  type UiChromePlateSpec,
  type UiChromePlateState,
  type UiChromeSpec,
  type WorkspaceContextResponse,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { nextSequentialId } from '@/app/slugHelper'
import { AssetCrudActions } from '@/components/AssetCrudActions'
import { LabDraftToolbar } from '@/components/layout/LabDraftToolbar'
import { DraftHistoryDrawer } from '@/components/layout/StudioDrawers'
import { StudioLabHeader } from '@/components/layout/StudioLabHeader'
import { StudioLabShell } from '@/components/layout/StudioLabShell'
import { ObservedModeSwitch } from '@/components/table/ObservedModeSwitch'
import { useObservedDomainTable } from '@/components/table/useObservedDomainTable'
import { useSpecDraft } from '@/components/useSpecDraft'
import { useI18n } from '@/locales'
import { ChromeAuditExportPanel } from './ChromeAuditExportPanel'
import { ChromePlateEditor } from './ChromePlateEditor'
import { ObservedNineSlicePanel } from './ObservedNineSlicePanel'
import { UiChromeSidebar } from './UiChromeSidebar'
import { ChromePreviewCanvas } from './preview/ChromePreviewCanvas'
import { buildNewChromePlate, buildSampleUiChromeSpec } from './preview/chromeDefaults'

export function UiChromeLabPage() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)
  const { slug = '', chromeId: routeChromeId } = useParams<{ slug: string; chromeId?: string }>()
  const [viewMode, setViewMode] = useState<'auto' | 'observed' | 'managed'>('auto')
  const [activePlateId, setActivePlateId] = useState('')
  const [activeState, setActiveState] = useState<UiChromePlateState>('normal')
  const [historyOpen, setHistoryOpen] = useState(false)
  const [mobileTab, setMobileTab] = useState('props')
  const [compactTab, setCompactTab] = useState('props')
  const [wideTab, setWideTab] = useState('props')

  useEffect(() => {
    setViewMode('auto')
    setActivePlateId('')
  }, [slug])

  const chromesQuery = useQuery({
    queryKey: ['ui-chromes', slug],
    queryFn: ({ signal }) => listUiChromes(slug, signal),
    enabled: Boolean(slug),
  })

  const palettesQuery = useQuery({
    queryKey: ['palettes', slug],
    queryFn: ({ signal }) => listPalettes(slug, signal),
    enabled: Boolean(slug),
  })

  const workspaceContextQuery = useQuery<WorkspaceContextResponse | undefined>({
    queryKey: ['workspace-context', slug],
    queryFn: skipToken,
  })
  const contextObservedCount = workspaceContextQuery.data?.countsByDomain?.uichrome ?? 0

  const chromes = chromesQuery.data?.uiChromes ?? []
  const effectiveView =
    viewMode === 'auto'
      ? chromes.length === 0 && contextObservedCount > 0
        ? 'observed'
        : 'managed'
      : viewMode
  const observed = useObservedDomainTable(slug, 'uichrome', {
    enabled: effectiveView === 'observed',
  })
  const palettes = palettesQuery.data?.palettes ?? []
  const selectedChromeId = routeChromeId ?? chromes[0]?.id ?? ''
  const detailQuery = useQuery({
    queryKey: ['ui-chrome', slug, selectedChromeId],
    queryFn: ({ signal }) => getUiChrome(slug, selectedChromeId, signal),
    enabled: Boolean(slug && selectedChromeId),
  })

  const {
    draftSpec,
    isDirty,
    hasConflict,
    canUndo,
    canRedo,
    historyEntries,
    beginTransaction,
    commitTransaction,
    undo,
    redo,
    restoreHistoryEntry,
    mutateSpec,
    syncSaved,
    keepLocal,
    reloadDisk,
  } = useSpecDraft<UiChromeSpec>({
    workspaceSlug: slug,
    specId: detailQuery.data?.spec.id ?? selectedChromeId,
    sourceSpec: detailQuery.data?.spec,
    onSave: (spec) => saveMutation.mutate(spec),
    onSync: (cloned) =>
      setActivePlateId((prev) =>
        cloned.plates.some((p) => p.id === prev) ? prev : (cloned.plates[0]?.id ?? ''),
      ),
    onClear: () => setActivePlateId(''),
  })

  const linkedPaletteId = draftSpec?.paletteRef?.paletteId ?? palettes[0]?.id ?? ''
  const linkedPaletteQuery = useQuery({
    queryKey: ['palette', slug, linkedPaletteId],
    queryFn: ({ signal }) => getPalette(slug, linkedPaletteId, signal),
    enabled: Boolean(slug && linkedPaletteId),
  })

  const activePlate = useMemo(
    () => draftSpec?.plates.find((p) => p.id === activePlateId) ?? draftSpec?.plates[0] ?? null,
    [draftSpec, activePlateId],
  )

  const linkedBiomes = useMemo(
    () => (linkedPaletteQuery.data?.spec.biomes ?? []).map((b) => ({ id: b.id, name: b.name })),
    [linkedPaletteQuery.data?.spec.biomes],
  )

  // Reconcile stale biomeId whenever the linked palette changes and its biomes finish loading.
  useEffect(() => {
    const ref = draftSpec?.paletteRef
    if (!ref || linkedBiomes.length === 0) return
    if (linkedPaletteQuery.data?.spec.id !== ref.paletteId) return
    if (!ref.biomeId || !linkedBiomes.some((b) => b.id === ref.biomeId)) {
      mutateSpec((prev) => ({
        ...prev,
        paletteRef: prev.paletteRef
          ? { ...prev.paletteRef, biomeId: linkedBiomes[0]!.id }
          : undefined,
      }))
    }
  }, [draftSpec?.paletteRef, linkedBiomes, linkedPaletteQuery.data?.spec.id, mutateSpec])

  const createSampleMutation = useMutation({
    mutationFn: () => {
      const id = nextSequentialId(
        'chrome',
        chromes.map((c) => c.id),
      )
      const firstPalette = palettes[0]
      const firstBiomeId = linkedPaletteQuery.data?.spec.biomes[0]?.id
      const paletteRef =
        firstPalette && firstBiomeId
          ? { paletteId: firstPalette.id, biomeId: firstBiomeId }
          : undefined
      const spec = buildSampleUiChromeSpec(id, 'Studio HUD Chrome', paletteRef)
      return saveUiChrome(slug, id, spec)
    },
    onSuccess: (created) => {
      setViewMode('managed')
      void queryClient.invalidateQueries({ queryKey: ['ui-chromes', slug] })
      void queryClient.invalidateQueries({ queryKey: ['reviews', slug] })
      navigate(`/w/${encodeURIComponent(slug)}/ui-chrome/${encodeURIComponent(created.spec.id)}`)
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const saveMutation = useMutation({
    mutationFn: (spec: UiChromeSpec) => saveUiChrome(slug, spec.id, spec),
    onSuccess: (saved) => {
      syncSaved(saved.spec, saved.spec.id)
      showToast('success', t.uiChrome.savedToDisk)
      void queryClient.invalidateQueries({ queryKey: ['ui-chromes', slug] })
      void queryClient.invalidateQueries({ queryKey: ['ui-chrome', slug, saved.spec.id] })
      void queryClient.invalidateQueries({ queryKey: ['reviews', slug] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const updateActivePlate = (patch: Partial<UiChromePlateSpec>) => {
    if (!activePlate) return
    mutateSpec((prev) => ({
      ...prev,
      plates: prev.plates.map((p) => (p.id === activePlate.id ? { ...p, ...patch } : p)),
    }))
  }

  const addPlate = () => {
    const id = nextSequentialId(
      'plate',
      (draftSpec?.plates ?? []).map((p) => p.id),
    )
    mutateSpec((prev) => ({
      ...prev,
      plates: [...prev.plates, buildNewChromePlate(id, t.uiChrome.newPlateDefaultName)],
    }))
    setActivePlateId(id)
  }

  const duplicatePlate = () => {
    if (!activePlate) return
    const id = nextSequentialId(
      activePlate.id,
      (draftSpec?.plates ?? []).map((p) => p.id),
    )
    mutateSpec((prev) => ({
      ...prev,
      plates: [
        ...prev.plates,
        {
          ...structuredClone(activePlate),
          id,
          name: `${activePlate.name} (${t.uiChrome.copySuffix})`,
        },
      ],
    }))
    setActivePlateId(id)
  }

  const deletePlate = (plateId: string) => {
    if (!draftSpec || draftSpec.plates.length <= 1) return
    const remaining = draftSpec.plates.filter((p) => p.id !== plateId)
    mutateSpec((prev) => ({ ...prev, plates: remaining }))
    if (activePlateId === plateId) setActivePlateId(remaining[0]?.id ?? '')
  }

  const handleSelectChrome = (id: string) =>
    navigate(`/w/${encodeURIComponent(slug)}/ui-chrome/${encodeURIComponent(id)}`)

  const modeSwitcher = (
    <ObservedModeSwitch
      inline
      effectiveView={effectiveView}
      observedCount={observed.observedCount}
      managedCount={chromes.length}
      onChange={setViewMode}
    />
  )

  if (effectiveView === 'observed') {
    return (
      <AppResponsivePage measure="wide">
        <StudioLabHeader
          icon={Layers}
          title={t.uiChrome.title}
          modeSwitcher={modeSwitcher}
          primaryAction={{
            key: 'new-sample',
            label: createSampleMutation.isPending
              ? t.uiChrome.creatingSample
              : t.uiChrome.newSample,
            icon: <Sparkles className="h-3.5 w-3.5" />,
            disabled: !slug || createSampleMutation.isPending,
            onClick: () => createSampleMutation.mutate(),
          }}
        />

        {observed.isError ? (
          <AppErrorFeedback
            tone="error"
            title={t.errorBoundary.queryFailed}
            message={formatApiError(observed.error, t.errorBoundary.queryFailed)}
            retryLabel={t.errorBoundary.queryRetry}
            onRetry={observed.refetch}
          />
        ) : null}

        <ObservedNineSlicePanel
          workspaceSlug={slug}
          rows={observed.rows}
          loading={observed.isLoading}
          serverMode={observed.serverMode}
          onUpdateRow={observed.onUpdateRow}
          onBatchUpdate={observed.onBatchUpdate}
          onCopySuccess={observed.onCopySuccess}
        />
      </AppResponsivePage>
    )
  }

  const errorBanner =
    chromesQuery.isError || detailQuery.isError ? (
      <AppErrorFeedback
        tone="error"
        title={t.errorBoundary.queryFailed}
        message={formatApiError(
          chromesQuery.error ?? detailQuery.error,
          t.errorBoundary.queryFailed,
        )}
        retryLabel={t.errorBoundary.queryRetry}
        onRetry={() => {
          void chromesQuery.refetch()
          void detailQuery.refetch()
        }}
      />
    ) : null

  const toolbar = draftSpec ? (
    <LabDraftToolbar
      isDirty={isDirty}
      hasConflict={hasConflict}
      canUndo={canUndo}
      canRedo={canRedo}
      canReset={isDirty && Boolean(detailQuery.data)}
      saving={saveMutation.isPending}
      historyCount={historyEntries.length}
      unsavedLabel={t.uiChrome.unsavedChanges}
      savedLabel={t.uiChrome.savedToDisk}
      resetLabel={t.uiChrome.resetDraft}
      saveLabel={t.uiChrome.saveToDisk}
      savingLabel={t.uiChrome.saving}
      onKeepLocal={keepLocal}
      onReloadDisk={reloadDisk}
      onUndo={undo}
      onRedo={redo}
      onOpenHistory={() => setHistoryOpen(true)}
      onSave={() => saveMutation.mutate(draftSpec)}
    />
  ) : null

  const plateSidebar = (
    <UiChromeSidebar
      chromes={chromes}
      selectedChromeId={selectedChromeId}
      draftSpec={draftSpec}
      activePlate={activePlate}
      onSelectChrome={handleSelectChrome}
      onSelectPlate={setActivePlateId}
      onAddPlate={addPlate}
      onDuplicatePlate={duplicatePlate}
      onDeletePlate={deletePlate}
    />
  )

  const previewSection =
    draftSpec && activePlate ? (
      <ChromePreviewCanvas
        plate={activePlate}
        backdropHex={draftSpec.backdropHex}
        bakedPlates={detailQuery.data?.bakedPlates ?? []}
        activeState={activeState}
        onActiveStateChange={setActiveState}
        onDragStart={beginTransaction}
        onDragEnd={commitTransaction}
        onUpdateMargins={(margins) => updateActivePlate({ margins })}
      />
    ) : null

  const editorSection =
    draftSpec && activePlate ? (
      <ChromePlateEditor
        spec={draftSpec}
        plate={activePlate}
        resolvedRamp={detailQuery.data?.resolvedRamp ?? draftSpec.rampHex}
        palettes={palettes}
        linkedBiomes={linkedBiomes}
        onUpdatePaletteRef={(paletteRef) => mutateSpec((prev) => ({ ...prev, paletteRef }))}
        onUpdateBackdropHex={(backdropHex) => mutateSpec((prev) => ({ ...prev, backdropHex }))}
        onUpdatePlate={updateActivePlate}
      />
    ) : null

  const auditExportSection =
    draftSpec && activePlate && detailQuery.data ? (
      <ChromeAuditExportPanel
        workspaceSlug={slug}
        chromeId={draftSpec.id}
        activePlateId={activePlate.id}
        audit={detailQuery.data.audit}
        feedback={detailQuery.data.feedback}
      />
    ) : null

  return (
    <>
      <StudioLabShell
        title={t.uiChrome.title}
        icon={Layers}
        storageKey="gforge.split.uichrome"
        headerControls={modeSwitcher}
        headerActions={
          <div className="flex items-center gap-1.5">
            {draftSpec ? (
              <AssetCrudActions
                workspaceSlug={slug}
                domain="uichrome"
                assetId={draftSpec.id}
                assetName={draftSpec.name}
                invalidateKeys={[['ui-chromes', slug]]}
                onRenamed={handleSelectChrome}
                onDuplicated={handleSelectChrome}
                onDeleted={() => navigate(`/w/${encodeURIComponent(slug)}/ui-chrome`)}
              />
            ) : null}
            <Button
              size="sm"
              variant="soft"
              disabled={!slug || createSampleMutation.isPending}
              onClick={() => createSampleMutation.mutate()}
            >
              <Sparkles className="h-3.5 w-3.5" />
              {createSampleMutation.isPending ? t.uiChrome.creatingSample : t.uiChrome.newSample}
            </Button>
          </div>
        }
        errorBanner={errorBanner}
        isLoading={chromesQuery.isLoading || (Boolean(selectedChromeId) && detailQuery.isLoading)}
        isEmpty={!draftSpec || !activePlate}
        emptyState={
          <EmptyState
            size="lg"
            tone="primary"
            reserve
            icon={Layers}
            title={t.uiChrome.noChromes}
            description={t.uiChrome.noChromesDesc}
            action={
              <Button
                size="sm"
                variant="default"
                disabled={!slug || createSampleMutation.isPending}
                onClick={() => createSampleMutation.mutate()}
              >
                <Sparkles className="h-3.5 w-3.5" />
                {createSampleMutation.isPending ? t.uiChrome.creatingSample : t.uiChrome.newSample}
              </Button>
            }
            secondaryAction={
              observed.observedCount > 0 ? (
                <Button size="sm" variant="secondary" onClick={() => setViewMode('observed')}>
                  <Table2 className="h-3.5 w-3.5" />
                  {`${t.observed.switchToObserved} (${observed.observedCount})`}
                </Button>
              ) : undefined
            }
          />
        }
        sidebar={plateSidebar}
        stage={previewSection}
        toolbar={toolbar}
        mobileTabValue={mobileTab}
        onMobileTabChange={setMobileTab}
        mobileTabs={[
          { value: 'props', label: t.uiChrome.tabProps, content: editorSection },
          { value: 'audit', label: t.uiChrome.tabAuditExport, content: auditExportSection },
        ]}
        compactTabValue={compactTab}
        onCompactTabChange={setCompactTab}
        compactTabs={[
          { value: 'plates', label: t.uiChrome.tabPlates, content: plateSidebar },
          { value: 'props', label: t.uiChrome.tabProps, content: editorSection },
          { value: 'audit', label: t.uiChrome.tabAuditExport, content: auditExportSection },
        ]}
        wideTabValue={wideTab}
        onWideTabChange={setWideTab}
        wideTabs={[
          { value: 'props', label: t.uiChrome.tabProps, content: editorSection },
          { value: 'audit', label: t.uiChrome.tabAuditExport, content: auditExportSection },
        ]}
      />
      <DraftHistoryDrawer
        open={historyOpen}
        onOpenChange={setHistoryOpen}
        entries={historyEntries}
        onRestore={restoreHistoryEntry}
      />
    </>
  )
}
