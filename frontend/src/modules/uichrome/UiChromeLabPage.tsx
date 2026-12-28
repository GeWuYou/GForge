import { useEffect, useMemo, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { skipToken, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Copy, Plus, RotateCcw, Save, Sparkles, Trash2 } from 'lucide-react'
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
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppCard, AppCardContent } from '@/components/AppCard'
import { AppScrollArea } from '@/components/AppScrollArea'
import { AppSelect } from '@/components/AppSelect'
import { AppTabs, AppTabsContent, AppTabsList, AppTabsTrigger } from '@/components/AppTabs'
import { ConflictBanner } from '@/components/ConflictBanner'
import { QueryErrorBanner } from '@/components/ErrorBoundary'
import { ObservedModeSwitch } from '@/components/table/ObservedModeSwitch'
import { useObservedDomainTable } from '@/components/table/useObservedDomainTable'
import { cn } from '@/components/cn'
import { useMediaQuery } from '@/components/useMediaQuery'
import { useI18n } from '@/locales'
import { ChromeAuditExportPanel } from './ChromeAuditExportPanel'
import { ChromePlateEditor } from './ChromePlateEditor'
import { ObservedNineSlicePanel } from './ObservedNineSlicePanel'
import { ChromePreviewCanvas } from './preview/ChromePreviewCanvas'
import { buildNewChromePlate, buildSampleUiChromeSpec } from './preview/chromeDefaults'

export function UiChromeLabPage() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)
  const { slug = '', chromeId: routeChromeId } = useParams<{ slug: string; chromeId?: string }>()
  const isLg = useMediaQuery('(min-width: 1024px)', true)
  const is2xl = useMediaQuery('(min-width: 1440px)', true)
  const [draftSpec, setDraftSpec] = useState<UiChromeSpec | null>(null)
  const [isDirty, setIsDirty] = useState(false)
  const [hasConflict, setHasConflict] = useState(false)
  const [loadedId, setLoadedId] = useState<string | null>(null)
  const [viewMode, setViewMode] = useState<'auto' | 'observed' | 'managed'>('auto')
  const [activePlateId, setActivePlateId] = useState('')
  const [activeState, setActiveState] = useState<UiChromePlateState>('normal')
  const [mobileTab, setMobileTab] = useState('props')
  const [compactTab, setCompactTab] = useState('props')
  const [wideTab, setWideTab] = useState('props')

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
  const linkedPaletteId = draftSpec?.paletteRef?.paletteId ?? palettes[0]?.id ?? ''
  const linkedPaletteQuery = useQuery({
    queryKey: ['palette', slug, linkedPaletteId],
    queryFn: ({ signal }) => getPalette(slug, linkedPaletteId, signal),
    enabled: Boolean(slug && linkedPaletteId),
  })

  useEffect(() => {
    const spec = detailQuery.data?.spec
    if (!spec) return
    if (loadedId === spec.id && isDirty) return setHasConflict(true)
    const cloned = structuredClone(spec)
    setDraftSpec(cloned)
    setIsDirty(false)
    setHasConflict(false)
    setLoadedId(cloned.id)
    setActivePlateId((prev) =>
      cloned.plates.some((p) => p.id === prev) ? prev : (cloned.plates[0]?.id ?? ''),
    )
  }, [detailQuery.data?.spec, isDirty, loadedId])

  const activePlate = useMemo(
    () => draftSpec?.plates.find((p) => p.id === activePlateId) ?? draftSpec?.plates[0] ?? null,
    [draftSpec, activePlateId],
  )

  const linkedBiomes = useMemo(
    () => (linkedPaletteQuery.data?.spec.biomes ?? []).map((b) => ({ id: b.id, name: b.name })),
    [linkedPaletteQuery.data?.spec.biomes],
  )

  const createSampleMutation = useMutation({
    mutationFn: () => {
      const id = `chrome-${Date.now().toString(36).slice(-4)}`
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
      void queryClient.invalidateQueries({ queryKey: ['ui-chromes', slug] })
      void queryClient.invalidateQueries({ queryKey: ['reviews', slug] })
      navigate(`/w/${encodeURIComponent(slug)}/ui-chrome/${encodeURIComponent(created.spec.id)}`)
    },
    onError: (err: Error) => showToast('error', err.message),
  })
  const saveMutation = useMutation({
    mutationFn: (spec: UiChromeSpec) => saveUiChrome(slug, spec.id, spec),
    onSuccess: (saved) => {
      setDraftSpec(structuredClone(saved.spec))
      setIsDirty(false)
      showToast('success', t.uiChrome.savedToDisk)
      void queryClient.invalidateQueries({ queryKey: ['ui-chromes', slug] })
      void queryClient.invalidateQueries({ queryKey: ['ui-chrome', slug, saved.spec.id] })
      void queryClient.invalidateQueries({ queryKey: ['reviews', slug] })
    },
    onError: (err: Error) => showToast('error', err.message),
  })
  const mutateSpec = (updater: (prev: UiChromeSpec) => UiChromeSpec) => {
    setDraftSpec((prev) => {
      if (!prev) return prev
      setIsDirty(true)
      return updater(prev)
    })
  }
  const updateActivePlate = (patch: Partial<UiChromePlateSpec>) => {
    if (!activePlate) return
    mutateSpec((prev) => ({
      ...prev,
      plates: prev.plates.map((p) => (p.id === activePlate.id ? { ...p, ...patch } : p)),
    }))
  }

  const addPlate = () => {
    const id = `plate-${Date.now().toString(36).slice(-4)}`
    mutateSpec((prev) => ({
      ...prev,
      plates: [...prev.plates, buildNewChromePlate(id, t.uiChrome.newPlateDefaultName)],
    }))
    setActivePlateId(id)
  }

  const duplicatePlate = () => {
    if (!activePlate) return
    const id = `${activePlate.id}-${Date.now().toString(36).slice(-3)}`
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
      effectiveView={effectiveView}
      observedCount={observed.observedCount}
      managedCount={chromes.length}
      onChange={setViewMode}
    />
  )

  if (effectiveView === 'observed') {
    return (
      <AppScrollArea className="h-full w-full bg-[var(--app-bg)]">
        <div className="mx-auto max-w-7xl space-y-3 p-4 sm:p-6">
          {modeSwitcher}
          {observed.isError && (
            <QueryErrorBanner
              error={observed.error}
              title={t.errorBoundary.queryFailed}
              retryLabel={t.errorBoundary.queryRetry}
              onRetry={observed.refetch}
            />
          )}
          <ObservedNineSlicePanel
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

  const resetToDisk = () => {
    if (!detailQuery.data?.spec) return
    setDraftSpec(structuredClone(detailQuery.data.spec))
    setIsDirty(false)
    setHasConflict(false)
  }

  const toolbar = draftSpec ? (
    <div className="space-y-2">
      {modeSwitcher}
      {hasConflict ? (
        <ConflictBanner onKeepLocal={() => setHasConflict(false)} onReloadDisk={resetToDisk} />
      ) : null}
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--app-radius-surface)] border border-[var(--app-border)] bg-[var(--app-surface)] p-2.5">
        <AppBadge tone={isDirty ? 'warning' : 'success'}>
          {isDirty ? t.uiChrome.unsavedChanges : t.uiChrome.savedToDisk}
        </AppBadge>
        <div className="flex items-center gap-1.5">
          <AppButton
            size="sm"
            variant="ghost"
            disabled={!isDirty || !detailQuery.data}
            onClick={resetToDisk}
          >
            <RotateCcw className="h-3.5 w-3.5" />
            {t.uiChrome.resetDraft}
          </AppButton>
          <AppButton
            size="sm"
            variant="primary"
            disabled={saveMutation.isPending}
            onClick={() => saveMutation.mutate(draftSpec)}
          >
            <Save className="h-3.5 w-3.5" />
            {saveMutation.isPending ? t.uiChrome.saving : t.uiChrome.saveToDisk}
          </AppButton>
        </div>
      </div>
    </div>
  ) : null

  const plateSidebar = (
    <div className="space-y-4">
      <div className="space-y-2">
        <div className="flex items-center justify-between">
          <span className="text-xs font-semibold text-[var(--app-fg-muted)]">
            {t.uiChrome.selectChrome}
          </span>
          <AppButton
            size="sm"
            variant="soft"
            disabled={!slug || createSampleMutation.isPending}
            onClick={() => createSampleMutation.mutate()}
          >
            <Sparkles className="h-3.5 w-3.5" />
            {createSampleMutation.isPending ? t.uiChrome.creatingSample : t.uiChrome.newSample}
          </AppButton>
        </div>
        {chromes.length > 0 ? (
          <AppSelect
            layout="field"
            value={selectedChromeId}
            onValueChange={handleSelectChrome}
            ariaLabel={t.uiChrome.selectChrome}
            options={chromes.map((c) => ({
              value: c.id,
              label: c.name,
              hint: `${c.plateCount}`,
            }))}
          />
        ) : (
          <div className="rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3 text-xs text-[var(--app-fg-muted)]">
            {t.uiChrome.noChromes}
          </div>
        )}
      </div>

      {draftSpec ? (
        <div className="space-y-2 border-t border-[var(--app-border)] pt-3">
          <div className="flex items-center justify-between">
            <span className="text-xs font-semibold text-[var(--app-fg)]">
              {t.uiChrome.platesTitle} ({draftSpec.plates.length})
            </span>
            <div className="flex items-center gap-1">
              <AppButton size="sm" variant="secondary" onClick={addPlate}>
                <Plus className="h-3 w-3" />
                {t.uiChrome.addPlate}
              </AppButton>
              <AppButton
                size="sm"
                variant="ghost"
                disabled={!activePlate}
                onClick={duplicatePlate}
                aria-label={t.uiChrome.duplicatePlate}
              >
                <Copy className="h-3 w-3" />
              </AppButton>
            </div>
          </div>

          <div className="space-y-1">
            {draftSpec.plates.map((plate) => {
              const selected = plate.id === activePlate?.id
              return (
                <div
                  key={plate.id}
                  className={cn(
                    'flex items-center justify-between gap-2 rounded-lg border px-2.5 py-2 text-xs transition-colors',
                    selected
                      ? 'border-[var(--app-primary-border)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]'
                      : 'border-[var(--app-border)] bg-[var(--app-surface-muted)] text-[var(--app-fg)] hover:bg-[var(--app-surface-hover)]',
                  )}
                >
                  <button
                    type="button"
                    onClick={() => setActivePlateId(plate.id)}
                    className="min-w-0 flex-1 cursor-pointer text-left"
                  >
                    <div className="truncate font-medium">{plate.name}</div>
                    <div className="truncate font-mono text-[10px] text-[var(--app-fg-muted)]">
                      {t.uiChrome.kinds[plate.kind]} · {plate.width}×{plate.height}
                    </div>
                  </button>
                  {draftSpec.plates.length > 1 ? (
                    <button
                      type="button"
                      aria-label={`${t.uiChrome.deletePlate} ${plate.name}`}
                      onClick={() => deletePlate(plate.id)}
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

  const previewSection =
    draftSpec && activePlate ? (
      <ChromePreviewCanvas
        plate={activePlate}
        backdropHex={draftSpec.backdropHex}
        bakedPlates={detailQuery.data?.bakedPlates ?? []}
        activeState={activeState}
        onActiveStateChange={setActiveState}
      />
    ) : (
      <AppCard>
        <AppCardContent className="py-12 text-center text-sm text-[var(--app-fg-muted)]">
          {chromesQuery.isLoading || detailQuery.isLoading ? t.app.loading : t.uiChrome.noChromes}
        </AppCardContent>
      </AppCard>
    )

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

  if (!isLg) {
    return (
      <AppScrollArea className="h-full w-full bg-[var(--app-bg)]">
        <div className="space-y-4 p-3 sm:p-4">
          <AppCard>
            <AppCardContent className="p-3">{plateSidebar}</AppCardContent>
          </AppCard>
          {toolbar}
          {previewSection}
          {draftSpec && activePlate ? (
            <AppTabs value={mobileTab} onValueChange={setMobileTab} className="space-y-3">
              <AppTabsList className="grid w-full grid-cols-2">
                <AppTabsTrigger value="props">{t.uiChrome.tabProps}</AppTabsTrigger>
                <AppTabsTrigger value="audit">{t.uiChrome.tabAuditExport}</AppTabsTrigger>
              </AppTabsList>
              <AppTabsContent value="props">{editorSection}</AppTabsContent>
              <AppTabsContent value="audit">{auditExportSection}</AppTabsContent>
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
          <div className="space-y-4 p-4">{previewSection}</div>
        </AppScrollArea>
        <AppScrollArea className="h-full border-l border-[var(--app-border)] bg-[var(--app-surface)]">
          <div className="space-y-4 p-4">
            {toolbar}
            <AppTabs value={compactTab} onValueChange={setCompactTab} className="space-y-3">
              <AppTabsList className="grid w-full grid-cols-3">
                <AppTabsTrigger value="plates">{t.uiChrome.tabPlates}</AppTabsTrigger>
                <AppTabsTrigger value="props">{t.uiChrome.tabProps}</AppTabsTrigger>
                <AppTabsTrigger value="audit">{t.uiChrome.tabAuditExport}</AppTabsTrigger>
              </AppTabsList>
              <AppTabsContent value="plates">{plateSidebar}</AppTabsContent>
              <AppTabsContent value="props">{editorSection}</AppTabsContent>
              <AppTabsContent value="audit">{auditExportSection}</AppTabsContent>
            </AppTabs>
          </div>
        </AppScrollArea>
      </div>
    )
  }

  return (
    <div className="grid h-full w-full grid-cols-[260px_minmax(520px,1fr)_372px] overflow-hidden">
      <AppScrollArea className="h-full border-r border-[var(--app-border)] bg-[var(--app-surface)]">
        <div className="p-4">{plateSidebar}</div>
      </AppScrollArea>
      <AppScrollArea className="h-full bg-[var(--app-bg)]">
        <div className="space-y-4 p-4">{previewSection}</div>
      </AppScrollArea>
      <AppScrollArea className="h-full border-l border-[var(--app-border)] bg-[var(--app-surface)]">
        <div className="space-y-4 p-4">
          {toolbar}
          <AppTabs value={wideTab} onValueChange={setWideTab} className="space-y-3">
            <AppTabsList className="grid w-full grid-cols-2">
              <AppTabsTrigger value="props">{t.uiChrome.tabProps}</AppTabsTrigger>
              <AppTabsTrigger value="audit">{t.uiChrome.tabAuditExport}</AppTabsTrigger>
            </AppTabsList>
            <AppTabsContent value="props">{editorSection}</AppTabsContent>
            <AppTabsContent value="audit">{auditExportSection}</AppTabsContent>
          </AppTabs>
        </div>
      </AppScrollArea>
    </div>
  )
}
