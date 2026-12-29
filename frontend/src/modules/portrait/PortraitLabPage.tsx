import { formatApiError } from '@/api/formatError'
import { useEffect, useMemo, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { skipToken, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AppErrorFeedback,
  AppResponsivePage,
  AppSelect,
  Button,
  cn,
  EmptyState,
} from '@gewuyou/gkit-ui'
import { Plus, ScanFace, Sparkles, Table2, Trash2 } from 'lucide-react'
import {
  getPortrait,
  listPortraits,
  savePortrait,
  type PortraitLayerSpec,
  type PortraitRigSpec,
  type WorkspaceContextResponse,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { AssetCrudActions } from '@/components/AssetCrudActions'
import { LabDraftToolbar } from '@/components/layout/LabDraftToolbar'
import { DraftHistoryDrawer } from '@/components/layout/StudioDrawers'
import { StudioLabHeader } from '@/components/layout/StudioLabHeader'
import { StudioLabShell } from '@/components/layout/StudioLabShell'
import { ObservedModeSwitch } from '@/components/table/ObservedModeSwitch'
import { useObservedDomainTable } from '@/components/table/useObservedDomainTable'
import { useSpecDraft } from '@/components/useSpecDraft'
import { useI18n } from '@/locales'
import { ObservedCelStripPanel } from './ObservedCelStripPanel'
import { PortraitGatePanel } from './PortraitGatePanel'
import { PortraitLayerEditor } from './PortraitLayerEditor'
import { PortraitRigCanvas } from './preview/PortraitRigCanvas'
import { buildNewPortraitLayer, buildSamplePortraitRig } from './preview/portraitDefaults'

export function PortraitLabPage() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)
  const { slug = '', portraitId: routePortraitId } = useParams<{
    slug: string
    portraitId?: string
  }>()
  const [viewMode, setViewMode] = useState<'auto' | 'observed' | 'managed'>('auto')
  const [activeLayerIdx, setActiveLayerIdx] = useState(1)
  const [historyOpen, setHistoryOpen] = useState(false)
  const [mobileTab, setMobileTab] = useState('editor')
  const [compactTab, setCompactTab] = useState('editor')
  const [wideTab, setWideTab] = useState('editor')

  useEffect(() => {
    setViewMode('auto')
    setActiveLayerIdx(1)
  }, [slug])

  const portraitsQuery = useQuery({
    queryKey: ['portraits', slug],
    queryFn: ({ signal }) => listPortraits(slug, signal),
    enabled: Boolean(slug),
  })
  const workspaceContextQuery = useQuery<WorkspaceContextResponse | undefined>({
    queryKey: ['workspace-context', slug],
    queryFn: skipToken,
  })
  const contextObservedCount = workspaceContextQuery.data?.countsByDomain?.portrait ?? 0
  const portraits = portraitsQuery.data?.portraits ?? []
  const effectiveView =
    viewMode === 'auto'
      ? portraits.length === 0 && contextObservedCount > 0
        ? 'observed'
        : 'managed'
      : viewMode
  const observed = useObservedDomainTable(slug, 'portrait', {
    enabled: effectiveView === 'observed',
  })
  const selectedPortraitId = routePortraitId ?? portraits[0]?.id ?? ''
  const detailQuery = useQuery({
    queryKey: ['portrait', slug, selectedPortraitId],
    queryFn: ({ signal }) => getPortrait(slug, selectedPortraitId, signal),
    enabled: Boolean(slug && selectedPortraitId),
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
  } = useSpecDraft<PortraitRigSpec>({
    workspaceSlug: slug,
    specId: detailQuery.data?.spec.id || selectedPortraitId,
    sourceSpec: detailQuery.data?.spec,
    onSave: (spec) => saveMutation.mutate(spec),
    onSync: (cloned) =>
      setActiveLayerIdx((prev) => {
        if (prev > 0 && prev < cloned.layers.length) return prev
        const firstPart = cloned.layers.findIndex((l) => l.kind !== 'background')
        return firstPart >= 0 ? firstPart : 0
      }),
    onClear: () => setActiveLayerIdx(0),
  })

  const layerTextures = useMemo(() => {
    const map: Record<string, string> = {}
    for (const layer of detailQuery.data?.spec.layers ?? []) {
      if (layer.previewUrl) map[layer.id] = layer.previewUrl
    }
    return map
  }, [detailQuery.data?.spec.layers])

  const activeLayer = useMemo(
    () => draftSpec?.layers[activeLayerIdx] ?? draftSpec?.layers[0] ?? null,
    [draftSpec, activeLayerIdx],
  )

  const siblingLayerIds = useMemo(
    () => (draftSpec?.layers ?? []).map((l) => l.id).filter((id) => id && id !== activeLayer?.id),
    [draftSpec?.layers, activeLayer?.id],
  )

  const createSampleMutation = useMutation({
    mutationFn: () => {
      const id = `portrait-${Date.now().toString(36).slice(-4)}`
      const spec = buildSamplePortraitRig(id, 'Starter Live Portrait')
      return savePortrait(slug, id, spec)
    },
    onSuccess: (created) => {
      setViewMode('managed')
      const nextId = created.spec.id ?? 'starter-portrait'
      void queryClient.invalidateQueries({ queryKey: ['portraits', slug] })
      void queryClient.invalidateQueries({ queryKey: ['reviews', slug] })
      navigate(`/w/${encodeURIComponent(slug)}/portraits/${encodeURIComponent(nextId)}`)
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const saveMutation = useMutation({
    mutationFn: (spec: PortraitRigSpec) => savePortrait(slug, spec.id || selectedPortraitId, spec),
    onSuccess: (saved) => {
      const savedId = saved.spec.id || selectedPortraitId
      syncSaved(saved.spec, savedId)
      queryClient.setQueryData(['portrait', slug, savedId], saved)
      showToast('success', t.portrait.savedToDisk)
      void queryClient.invalidateQueries({ queryKey: ['portraits', slug] })
      void queryClient.invalidateQueries({ queryKey: ['reviews', slug] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const updateActiveLayer = (patch: Partial<PortraitLayerSpec>) => {
    if (!activeLayer) return
    mutateSpec((prev) => ({
      ...prev,
      layers: prev.layers.map((layer, idx) =>
        idx === activeLayerIdx ? { ...layer, ...patch } : layer,
      ),
    }))
  }

  const addLayer = () => {
    if (!draftSpec) return
    const id = `${t.portrait.newLayerDefaultId}_${draftSpec.layers.length + 1}`
    const next = buildNewPortraitLayer(id)
    mutateSpec((prev) => ({ ...prev, layers: [...prev.layers, next] }))
    setActiveLayerIdx(draftSpec.layers.length)
  }

  const deleteLayer = (idx: number) => {
    if (!draftSpec || draftSpec.layers.length <= 1) return
    mutateSpec((prev) => ({ ...prev, layers: prev.layers.filter((_, i) => i !== idx) }))
    setActiveLayerIdx((prev) => Math.max(0, Math.min(prev, draftSpec.layers.length - 2)))
  }

  const handleSelectPortrait = (id: string) =>
    navigate(`/w/${encodeURIComponent(slug)}/portraits/${encodeURIComponent(id)}`)

  const modeSwitcher = (
    <ObservedModeSwitch
      inline
      effectiveView={effectiveView}
      observedCount={observed.observedCount}
      managedCount={portraits.length}
      onChange={setViewMode}
    />
  )

  if (effectiveView === 'observed') {
    return (
      <AppResponsivePage measure="wide">
        <StudioLabHeader
          icon={ScanFace}
          title={t.portrait.title}
          modeSwitcher={modeSwitcher}
          primaryAction={{
            key: 'new-sample',
            label: createSampleMutation.isPending
              ? t.portrait.creatingSample
              : t.portrait.newSample,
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

        <ObservedCelStripPanel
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
    portraitsQuery.isError || detailQuery.isError ? (
      <AppErrorFeedback
        tone="error"
        title={t.errorBoundary.queryFailed}
        message={formatApiError(
          portraitsQuery.error ?? detailQuery.error,
          t.errorBoundary.queryFailed,
        )}
        retryLabel={t.errorBoundary.queryRetry}
        onRetry={() => {
          void portraitsQuery.refetch()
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
      unsavedLabel={t.portrait.unsavedChanges}
      savedLabel={t.portrait.savedToDisk}
      resetLabel={t.portrait.resetDraft}
      saveLabel={t.portrait.saveToDisk}
      savingLabel={t.portrait.saving}
      onKeepLocal={keepLocal}
      onReloadDisk={reloadDisk}
      onUndo={undo}
      onRedo={redo}
      onOpenHistory={() => setHistoryOpen(true)}
      onSave={() => saveMutation.mutate(draftSpec)}
    />
  ) : null

  const layerSidebar = (
    <div className="space-y-4">
      <div className="space-y-2">
        <span className="text-xs font-semibold text-[var(--app-fg-muted)]">
          {t.portrait.selectRig}
        </span>
        {portraits.length > 0 ? (
          <AppSelect
            layout="field"
            value={selectedPortraitId}
            onValueChange={handleSelectPortrait}
            ariaLabel={t.portrait.selectRig}
            options={portraits.map((p) => ({
              value: p.id,
              label: p.name,
              hint: `${p.layerCount}L`,
            }))}
          />
        ) : null}
      </div>

      {draftSpec ? (
        <div className="space-y-2 border-t border-[var(--app-border)] pt-3">
          <div className="flex items-center justify-between">
            <span className="text-xs font-semibold text-[var(--app-fg)]">
              {t.portrait.layersTitle} ({draftSpec.layers.length})
            </span>
            <Button size="sm" variant="secondary" onClick={addLayer}>
              <Plus className="h-3 w-3" />
              {t.portrait.addLayer}
            </Button>
          </div>
          <div className="space-y-1">
            {draftSpec.layers.map((layer, idx) => {
              const selected = idx === activeLayerIdx
              return (
                <div
                  key={`${layer.id}-${idx}`}
                  className={cn(
                    'flex items-center justify-between gap-2 rounded-lg border px-2.5 py-2 text-xs transition-colors',
                    selected
                      ? 'border-[var(--app-primary-border)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]'
                      : 'border-[var(--app-border)] bg-[var(--app-surface-muted)] text-[var(--app-fg)] hover:bg-[var(--app-surface-hover)]',
                  )}
                >
                  <button
                    type="button"
                    data-action-layout="block"
                    onClick={() => setActiveLayerIdx(idx)}
                    className="min-w-0 flex-1 cursor-pointer text-left"
                  >
                    <div className="truncate font-mono font-medium">{layer.id}</div>
                    <div className="truncate font-mono text-[10px] text-[var(--app-fg-muted)]">
                      {layer.role ?? 'part'} · {layer.sway?.mode ?? 'rigid'}
                    </div>
                  </button>
                  {draftSpec.layers.length > 1 ? (
                    <button
                      type="button"
                      aria-label={`${t.portrait.deleteLayer} ${layer.id}`}
                      onClick={() => deleteLayer(idx)}
                      className="cursor-pointer rounded p-1 text-[var(--app-fg-muted)] hover:text-[var(--app-danger)]"
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  ) : null}
                </div>
              )
            })}
          </div>
        </div>
      ) : null}
    </div>
  )

  const stageSection = draftSpec ? (
    <PortraitRigCanvas
      rig={draftSpec}
      activeLayerId={activeLayer?.id ?? ''}
      layerTextures={layerTextures}
      onDragStart={beginTransaction}
      onDragEnd={commitTransaction}
      onUpdateLayerPin={(layerId, pin) =>
        mutateSpec((prev) => ({
          ...prev,
          layers: prev.layers.map((l) => (l.id === layerId ? { ...l, pin } : l)),
        }))
      }
      onUpdateProtectedPoint={(index, x, y) =>
        mutateSpec((prev) => ({
          ...prev,
          qa: {
            ...prev.qa,
            protectedPoints: (prev.qa?.protectedPoints ?? []).map((pp, idx) =>
              idx === index ? { ...pp, x, y } : pp,
            ),
          },
        }))
      }
    />
  ) : null

  const editorSection = activeLayer ? (
    <PortraitLayerEditor
      layer={activeLayer}
      siblingLayerIds={siblingLayerIds}
      onUpdateLayer={updateActiveLayer}
    />
  ) : null

  const gateSection =
    draftSpec && detailQuery.data ? (
      <PortraitGatePanel
        workspaceSlug={slug}
        portraitId={draftSpec.id || selectedPortraitId}
        portraitName={draftSpec.name || selectedPortraitId}
        audit={detailQuery.data.audit}
        feedback={detailQuery.data.feedback}
      />
    ) : null

  return (
    <>
      <StudioLabShell
        title={t.portrait.title}
        icon={ScanFace}
        storageKey="gforge.split.portrait"
        headerControls={modeSwitcher}
        headerActions={
          <div className="flex items-center gap-1.5">
            {draftSpec ? (
              <AssetCrudActions
                workspaceSlug={slug}
                domain="portrait"
                assetId={draftSpec.id || selectedPortraitId}
                assetName={draftSpec.name}
                invalidateKeys={[['portraits', slug]]}
                onRenamed={handleSelectPortrait}
                onDuplicated={handleSelectPortrait}
                onDeleted={() => navigate(`/w/${encodeURIComponent(slug)}/portraits`)}
              />
            ) : null}
            <Button
              size="sm"
              variant="soft"
              disabled={!slug || createSampleMutation.isPending}
              onClick={() => createSampleMutation.mutate()}
            >
              <Sparkles className="h-3.5 w-3.5" />
              {createSampleMutation.isPending ? t.portrait.creatingSample : t.portrait.newSample}
            </Button>
          </div>
        }
        errorBanner={errorBanner}
        isLoading={
          portraitsQuery.isLoading || (Boolean(selectedPortraitId) && detailQuery.isLoading)
        }
        isEmpty={!draftSpec}
        emptyState={
          <EmptyState
            size="lg"
            tone="primary"
            reserve
            icon={ScanFace}
            title={t.portrait.noRigs}
            description={t.portrait.noRigsDesc}
            action={
              <Button
                size="sm"
                variant="default"
                disabled={!slug || createSampleMutation.isPending}
                onClick={() => createSampleMutation.mutate()}
              >
                <Sparkles className="h-3.5 w-3.5" />
                {createSampleMutation.isPending ? t.portrait.creatingSample : t.portrait.newSample}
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
        sidebar={layerSidebar}
        stage={stageSection}
        toolbar={toolbar}
        mobileTabValue={mobileTab}
        onMobileTabChange={setMobileTab}
        mobileTabs={[
          { value: 'editor', label: t.portrait.tabEditor, content: editorSection },
          { value: 'gates', label: t.portrait.tabGates, content: gateSection },
        ]}
        compactTabValue={compactTab}
        onCompactTabChange={setCompactTab}
        compactTabs={[
          { value: 'layers', label: t.portrait.tabLayers, content: layerSidebar },
          { value: 'editor', label: t.portrait.tabEditor, content: editorSection },
          { value: 'gates', label: t.portrait.tabGates, content: gateSection },
        ]}
        wideTabValue={wideTab}
        onWideTabChange={setWideTab}
        wideTabs={[
          { value: 'editor', label: t.portrait.tabEditor, content: editorSection },
          { value: 'gates', label: t.portrait.tabGates, content: gateSection },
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
