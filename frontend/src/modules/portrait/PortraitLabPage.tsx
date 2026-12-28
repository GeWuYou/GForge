import { useEffect, useMemo, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { skipToken, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { AppResponsivePage, EmptyState } from '@gewuyou/gkit-ui'
import { Plus, RotateCcw, Save, ScanFace, Sparkles, Table2, Trash2 } from 'lucide-react'
import {
  getPortrait,
  listPortraits,
  savePortrait,
  type PortraitLayerSpec,
  type PortraitRigSpec,
  type WorkspaceContextResponse,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppSelect } from '@/components/AppSelect'
import { ConflictBanner } from '@/components/ConflictBanner'
import { QueryErrorBanner } from '@/components/ErrorBoundary'
import { StudioLabShell } from '@/components/layout/StudioLabShell'
import { ObservedModeSwitch } from '@/components/table/ObservedModeSwitch'
import { useObservedDomainTable } from '@/components/table/useObservedDomainTable'
import { cn } from '@/components/cn'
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

  const [draftSpec, setDraftSpec] = useState<PortraitRigSpec | null>(null)
  const [isDirty, setIsDirty] = useState(false)
  const [hasConflict, setHasConflict] = useState(false)
  const [loadedId, setLoadedId] = useState<string | null>(null)
  const [viewMode, setViewMode] = useState<'auto' | 'observed' | 'managed'>('auto')
  const [activeLayerIdx, setActiveLayerIdx] = useState(1)
  const [mobileTab, setMobileTab] = useState('editor')
  const [compactTab, setCompactTab] = useState('editor')
  const [wideTab, setWideTab] = useState('editor')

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

  useEffect(() => {
    if (!detailQuery.data?.spec) return
    const nextId = detailQuery.data.spec.id || selectedPortraitId
    if (loadedId === nextId && isDirty) {
      setHasConflict(true)
      return
    }
    const cloned = structuredClone(detailQuery.data.spec)
    setDraftSpec(cloned)
    setIsDirty(false)
    setHasConflict(false)
    setLoadedId(nextId)
    setActiveLayerIdx((prev) => {
      if (prev < cloned.layers.length) return prev
      const firstPart = cloned.layers.findIndex((l) => l.kind !== 'background')
      return firstPart >= 0 ? firstPart : 0
    })
  }, [detailQuery.data?.spec, selectedPortraitId, isDirty, loadedId])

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
    onError: (err: Error) => showToast('error', err.message),
  })

  const saveMutation = useMutation({
    mutationFn: (spec: PortraitRigSpec) => savePortrait(slug, spec.id || selectedPortraitId, spec),
    onSuccess: (saved) => {
      const savedId = saved.spec.id || selectedPortraitId
      setDraftSpec(structuredClone(saved.spec))
      setIsDirty(false)
      queryClient.setQueryData(['portrait', slug, savedId], saved)
      showToast('success', t.portrait.savedToDisk)
      void queryClient.invalidateQueries({ queryKey: ['portraits', slug] })
      void queryClient.invalidateQueries({ queryKey: ['reviews', slug] })
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const mutateSpec = (updater: (prev: PortraitRigSpec) => PortraitRigSpec) => {
    setDraftSpec((prev) => {
      if (!prev) return prev
      setIsDirty(true)
      return updater(prev)
    })
  }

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
        <div className="flex flex-wrap items-center justify-between gap-2.5 rounded-[var(--app-radius-surface)] border border-[var(--app-border)] bg-[var(--app-surface)] px-3.5 py-2.5 shadow-[var(--app-shadow-card)]">
          <div className="flex min-w-0 flex-wrap items-center gap-2.5">
            <span className="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border border-[var(--app-primary-border)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]">
              <ScanFace className="h-4 w-4" aria-hidden="true" />
            </span>
            <h1 className="text-base font-semibold tracking-tight text-[var(--app-fg)]">
              {t.portrait.title}
            </h1>
            {modeSwitcher}
          </div>
          <AppButton
            size="sm"
            variant="soft"
            disabled={!slug || createSampleMutation.isPending}
            onClick={() => createSampleMutation.mutate()}
          >
            <Sparkles className="h-3.5 w-3.5" />
            {createSampleMutation.isPending ? t.portrait.creatingSample : t.portrait.newSample}
          </AppButton>
        </div>

        {observed.isError ? (
          <QueryErrorBanner
            error={observed.error}
            title={t.errorBoundary.queryFailed}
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

  const toolbar = draftSpec ? (
    <div className="space-y-2">
      {hasConflict ? (
        <ConflictBanner
          onKeepLocal={() => setHasConflict(false)}
          onReloadDisk={() => {
            if (!detailQuery.data?.spec) return
            setDraftSpec(structuredClone(detailQuery.data.spec))
            setIsDirty(false)
            setHasConflict(false)
          }}
        />
      ) : null}
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--app-radius-surface)] border border-[var(--app-border)] bg-[var(--app-surface)] p-2.5">
        <AppBadge tone={isDirty ? 'warning' : 'success'}>
          {isDirty ? t.portrait.unsavedChanges : t.portrait.savedToDisk}
        </AppBadge>
        <div className="flex items-center gap-1.5">
          <AppButton
            size="sm"
            variant="ghost"
            disabled={!isDirty || !detailQuery.data}
            onClick={() => {
              if (!detailQuery.data) return
              setDraftSpec(structuredClone(detailQuery.data.spec))
              setIsDirty(false)
            }}
          >
            <RotateCcw className="h-3.5 w-3.5" />
            {t.portrait.resetDraft}
          </AppButton>
          <AppButton
            size="sm"
            variant="primary"
            disabled={saveMutation.isPending}
            onClick={() => saveMutation.mutate(draftSpec)}
          >
            <Save className="h-3.5 w-3.5" />
            {saveMutation.isPending ? t.portrait.saving : t.portrait.saveToDisk}
          </AppButton>
        </div>
      </div>
    </div>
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
            <AppButton size="sm" variant="secondary" onClick={addLayer}>
              <Plus className="h-3 w-3" />
              {t.portrait.addLayer}
            </AppButton>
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
    <PortraitRigCanvas rig={draftSpec} activeLayerId={activeLayer?.id ?? ''} />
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
    <StudioLabShell
      title={t.portrait.title}
      icon={ScanFace}
      headerControls={modeSwitcher}
      headerActions={
        <AppButton
          size="sm"
          variant="soft"
          disabled={!slug || createSampleMutation.isPending}
          onClick={() => createSampleMutation.mutate()}
        >
          <Sparkles className="h-3.5 w-3.5" />
          {createSampleMutation.isPending ? t.portrait.creatingSample : t.portrait.newSample}
        </AppButton>
      }
      isLoading={portraitsQuery.isLoading || (Boolean(selectedPortraitId) && detailQuery.isLoading)}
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
            <AppButton
              size="sm"
              variant="primary"
              disabled={!slug || createSampleMutation.isPending}
              onClick={() => createSampleMutation.mutate()}
            >
              <Sparkles className="h-3.5 w-3.5" />
              {createSampleMutation.isPending ? t.portrait.creatingSample : t.portrait.newSample}
            </AppButton>
          }
          secondaryAction={
            observed.observedCount > 0 ? (
              <AppButton size="sm" variant="secondary" onClick={() => setViewMode('observed')}>
                <Table2 className="h-3.5 w-3.5" />
                {`${t.observed.switchToObserved} (${observed.observedCount})`}
              </AppButton>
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
  )
}
