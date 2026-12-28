import { useEffect, useMemo, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { skipToken, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Plus, RotateCcw, Save, Sparkles, Trash2 } from 'lucide-react'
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
import { AppCard, AppCardContent } from '@/components/AppCard'
import { AppScrollArea } from '@/components/AppScrollArea'
import { AppSelect } from '@/components/AppSelect'
import { AppTabs, AppTabsContent, AppTabsList, AppTabsTrigger } from '@/components/AppTabs'
import { ConflictBanner } from '@/components/ConflictBanner'
import { QueryErrorBanner } from '@/components/ErrorBoundary'
import { useObservedDomainTable } from '@/components/table/useObservedDomainTable'
import { cn } from '@/components/cn'
import { useMediaQuery } from '@/components/useMediaQuery'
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

  const isLg = useMediaQuery('(min-width: 1024px)', true)
  const is2xl = useMediaQuery('(min-width: 1440px)', true)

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

  const createSampleMutation = useMutation({
    mutationFn: () => {
      const id = `portrait-${Date.now().toString(36).slice(-4)}`
      const spec = buildSamplePortraitRig(id, 'Starter Live Portrait')
      return savePortrait(slug, id, spec)
    },
    onSuccess: (created) => {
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

  const modeSwitcher =
    observed.observedCount > 0 ? (
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2 rounded-[var(--app-radius-surface)] border border-[var(--app-border)] bg-[var(--app-surface)] px-3 py-2">
        <div className="inline-flex rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-0.5">
          {(['observed', 'managed'] as const).map((m) => (
            <button
              key={m}
              type="button"
              onClick={() => setViewMode(m)}
              className={cn(
                'cursor-pointer rounded-md px-2.5 py-1 text-xs font-medium',
                effectiveView === m
                  ? 'bg-[var(--app-primary)] text-[var(--app-on-primary)]'
                  : 'text-[var(--app-fg-muted)] hover:text-[var(--app-fg)]',
              )}
            >
              {m === 'observed'
                ? `${t.observed.modeObserved} (${observed.observedCount})`
                : `${t.observed.modeManaged} (${portraits.length})`}
            </button>
          ))}
        </div>
      </div>
    ) : null

  if (effectiveView === 'observed') {
    return (
      <AppScrollArea className="h-full w-full bg-[var(--app-bg)]">
        <div className="mx-auto max-w-7xl space-y-3 p-4 sm:p-6">
          {modeSwitcher}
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
        </div>
      </AppScrollArea>
    )
  }

  const toolbar = draftSpec ? (
    <div className="space-y-2">
      {modeSwitcher}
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
        <div className="flex items-center justify-between gap-1">
          <span className="text-xs font-semibold text-[var(--app-fg-muted)]">
            {t.portrait.selectRig}
          </span>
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
        ) : (
          <div className="rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3 text-xs text-[var(--app-fg-muted)]">
            {t.portrait.noRigs}
          </div>
        )}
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
  ) : (
    <AppCard>
      <AppCardContent className="py-12 text-center text-sm text-[var(--app-fg-muted)]">
        {portraitsQuery.isLoading || detailQuery.isLoading ? t.app.loading : t.portrait.noRigs}
      </AppCardContent>
    </AppCard>
  )

  const editorSection = activeLayer ? (
    <PortraitLayerEditor layer={activeLayer} onUpdateLayer={updateActiveLayer} />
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

  if (!isLg) {
    return (
      <AppScrollArea className="h-full w-full bg-[var(--app-bg)]">
        <div className="space-y-4 p-3 sm:p-4">
          <AppCard>
            <AppCardContent className="p-3">{layerSidebar}</AppCardContent>
          </AppCard>
          {toolbar}
          {stageSection}
          {draftSpec && activeLayer ? (
            <AppTabs value={mobileTab} onValueChange={setMobileTab} className="space-y-3">
              <AppTabsList className="grid w-full grid-cols-2">
                <AppTabsTrigger value="editor">{t.portrait.tabEditor}</AppTabsTrigger>
                <AppTabsTrigger value="gates">{t.portrait.tabGates}</AppTabsTrigger>
              </AppTabsList>
              <AppTabsContent value="editor">{editorSection}</AppTabsContent>
              <AppTabsContent value="gates">{gateSection}</AppTabsContent>
            </AppTabs>
          ) : null}
        </div>
      </AppScrollArea>
    )
  }

  if (!is2xl) {
    return (
      <div className="grid h-full w-full grid-cols-[minmax(0,1fr)_360px] overflow-hidden">
        <AppScrollArea className="h-full bg-[var(--app-bg)]">
          <div className="space-y-4 p-4">{stageSection}</div>
        </AppScrollArea>
        <AppScrollArea className="h-full border-l border-[var(--app-border)] bg-[var(--app-surface)]">
          <div className="space-y-4 p-4">
            {toolbar}
            <AppTabs value={compactTab} onValueChange={setCompactTab} className="space-y-3">
              <AppTabsList className="grid w-full grid-cols-3">
                <AppTabsTrigger value="layers">{t.portrait.tabLayers}</AppTabsTrigger>
                <AppTabsTrigger value="editor">{t.portrait.tabEditor}</AppTabsTrigger>
                <AppTabsTrigger value="gates">{t.portrait.tabGates}</AppTabsTrigger>
              </AppTabsList>
              <AppTabsContent value="layers">{layerSidebar}</AppTabsContent>
              <AppTabsContent value="editor">{editorSection}</AppTabsContent>
              <AppTabsContent value="gates">{gateSection}</AppTabsContent>
            </AppTabs>
          </div>
        </AppScrollArea>
      </div>
    )
  }

  return (
    <div className="grid h-full w-full grid-cols-[260px_minmax(520px,1fr)_372px] overflow-hidden">
      <AppScrollArea className="h-full border-r border-[var(--app-border)] bg-[var(--app-surface)]">
        <div className="p-4">{layerSidebar}</div>
      </AppScrollArea>
      <AppScrollArea className="h-full bg-[var(--app-bg)]">
        <div className="space-y-4 p-4">{stageSection}</div>
      </AppScrollArea>
      <AppScrollArea className="h-full border-l border-[var(--app-border)] bg-[var(--app-surface)]">
        <div className="space-y-4 p-4">
          {toolbar}
          <AppTabs value={wideTab} onValueChange={setWideTab} className="space-y-3">
            <AppTabsList className="grid w-full grid-cols-2">
              <AppTabsTrigger value="editor">{t.portrait.tabEditor}</AppTabsTrigger>
              <AppTabsTrigger value="gates">{t.portrait.tabGates}</AppTabsTrigger>
            </AppTabsList>
            <AppTabsContent value="editor">{editorSection}</AppTabsContent>
            <AppTabsContent value="gates">{gateSection}</AppTabsContent>
          </AppTabs>
        </div>
      </AppScrollArea>
    </div>
  )
}
