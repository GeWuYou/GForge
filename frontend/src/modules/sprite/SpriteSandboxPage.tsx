import { formatApiError } from '@/api/formatError'
import { useEffect, useMemo, useState } from 'react'
import { useLocation, useNavigate, useParams } from 'react-router-dom'
import { skipToken, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { AppErrorFeedback, AppResponsivePage, Button, EmptyState } from '@gewuyou/gkit-ui'
import { Film, Package, Sparkles, Table2, Upload } from 'lucide-react'
import {
  adjustSprite,
  getSprite,
  importSprite,
  listSprites,
  updateSpriteMeta,
  type SpriteDetailResponse,
  type WorkspaceContextResponse,
} from '@/api/client'
import { nextSequentialId } from '@/app/slugHelper'
import { useAppStore } from '@/app/store'
import { AssetCrudActions } from '@/components/AssetCrudActions'
import { LabDraftToolbar } from '@/components/layout/LabDraftToolbar'
import { DraftHistoryDrawer } from '@/components/layout/StudioDrawers'
import { StudioLabHeader } from '@/components/layout/StudioLabHeader'
import { StudioLabShell } from '@/components/layout/StudioLabShell'
import { AssetDataTable } from '@/components/table/AssetDataTable'
import { ObservedModeSwitch } from '@/components/table/ObservedModeSwitch'
import { useObservedDomainTable } from '@/components/table/useObservedDomainTable'
import { useStudioDraft } from '@/components/useStudioDraft'
import { useI18n } from '@/locales'
import { SpriteAtlasPackerModal } from './SpriteAtlasPackerModal'
import { SpriteAuditPanel } from './SpriteAuditPanel'
import { SpriteImportModal } from './SpriteImportModal'
import { SpriteListSidebar } from './SpriteListSidebar'
import { SpriteSandboxCanvas } from './preview/SpriteSandboxCanvas'
import { extractSpriteMetaDraft, type SpriteMetaDraft } from './preview/spriteBoxGeometry'

export function SpriteSandboxPage() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const location = useLocation()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)
  const { slug = '', spriteId: routeSpriteId } = useParams<{ slug: string; spriteId?: string }>()

  const [importOpen, setImportOpen] = useState(false)
  const [atlasOpen, setAtlasOpen] = useState(false)
  const [historyOpen, setHistoryOpen] = useState(false)
  const [viewMode, setViewMode] = useState<'auto' | 'observed' | 'managed'>('auto')
  const [activeRow, setActiveRow] = useState(0)
  const [offsets, setOffsets] = useState<Record<string, [number, number]>>({})
  const [excluded, setExcluded] = useState<string[]>([])
  const [mobileTab, setMobileTab] = useState('audit')
  const [compactTab, setCompactTab] = useState('audit')

  const spritesQuery = useQuery({
    queryKey: ['sprites', slug],
    queryFn: ({ signal }) => listSprites(slug, signal),
    enabled: Boolean(slug),
  })

  const workspaceContextQuery = useQuery<WorkspaceContextResponse | undefined>({
    queryKey: ['workspace-context', slug],
    queryFn: skipToken,
  })
  const contextObservedCount = workspaceContextQuery.data?.countsByDomain?.sprite ?? 0

  const sprites = spritesQuery.data?.sprites ?? []
  const effectiveView =
    viewMode === 'auto'
      ? sprites.length === 0 && contextObservedCount > 0
        ? 'observed'
        : 'managed'
      : viewMode
  const observed = useObservedDomainTable(slug, 'sprite', {
    enabled: effectiveView === 'observed',
  })
  const selectedSpriteId = routeSpriteId ?? sprites[0]?.id ?? ''

  const detailQuery = useQuery({
    queryKey: ['sprite', slug, selectedSpriteId],
    queryFn: ({ signal }) => getSprite(slug, selectedSpriteId, signal),
    enabled: Boolean(slug && selectedSpriteId),
  })

  const detail = detailQuery.data

  const sourceMetaDraft = useMemo<SpriteMetaDraft | undefined>(
    () => (detail ? extractSpriteMetaDraft(detail.meta) : undefined),
    [detail],
  )

  const saveMetaMutation = useMutation({
    mutationFn: (draft: SpriteMetaDraft) => {
      if (!detail) throw new Error('No sprite selected')
      return updateSpriteMeta(slug, detail.id, draft)
    },
    onSuccess: (updated) => {
      queryClient.setQueryData(['sprite', slug, updated.id], updated)
      syncSaved(extractSpriteMetaDraft(updated.meta), updated.id)
      showToast('success', t.wave3.spriteMetaSavedToast)
      void queryClient.invalidateQueries({ queryKey: ['sprites', slug] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const {
    draftSpec: metaDraft,
    isDirty,
    hasConflict,
    canUndo,
    canRedo,
    historyEntries,
    mutateSpec: mutateMeta,
    undo,
    redo,
    restoreHistoryEntry,
    syncSaved,
    keepLocal,
    reloadDisk,
  } = useStudioDraft<SpriteMetaDraft>({
    workspaceSlug: slug,
    specId: detail?.id ?? selectedSpriteId,
    sourceSpec: sourceMetaDraft,
    tabPath: location.pathname,
    label: detail?.id ? `Sprite ${detail.id}` : undefined,
    onSave: (draft) => saveMetaMutation.mutate(draft),
  })

  useEffect(() => {
    setViewMode('auto')
  }, [slug])

  useEffect(() => {
    setActiveRow(0)
    setOffsets({})
    setExcluded([])
  }, [slug, detail?.id])

  const createSampleMutation = useMutation({
    mutationFn: () =>
      importSprite(slug, {
        mode: 'sample',
        id: nextSequentialId(
          'sample-hero',
          sprites.map((sp) => sp.id),
        ),
      }),
    onSuccess: (created) => {
      setViewMode('managed')
      void queryClient.invalidateQueries({ queryKey: ['sprites', slug] })
      void queryClient.invalidateQueries({ queryKey: ['reviews', slug] })
      navigate(`/w/${encodeURIComponent(slug)}/sprites/${encodeURIComponent(created.id)}`)
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const adjustMutation = useMutation({
    mutationFn: () => {
      if (!detail) throw new Error('No sprite selected')
      const cleanOffsets: Record<string, number[]> = {}
      for (const [k, [dx, dy]] of Object.entries(offsets)) {
        if (dx !== 0 || dy !== 0) cleanOffsets[k] = [dx, dy]
      }
      return adjustSprite(slug, detail.id, { offsets: cleanOffsets, excluded })
    },
    onSuccess: (updated) => {
      setOffsets({})
      setExcluded([])
      queryClient.setQueryData(['sprite', slug, updated.id], updated)
      showToast('success', t.sprite.adjustmentsSaved)
      void queryClient.invalidateQueries({ queryKey: ['sprites', slug] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const handleNudge = (row: number, col: number, dx: number, dy: number) => {
    const key = `${row}:${col}`
    setOffsets((prev) => {
      const [cx, cy] = prev[key] ?? [0, 0]
      return { ...prev, [key]: [cx + dx, cy + dy] }
    })
  }

  const handleToggleExclude = (row: number, col: number) => {
    const key = `${row}:${col}`
    setExcluded((prev) => (prev.includes(key) ? prev.filter((k) => k !== key) : [...prev, key]))
  }

  const hasPendingEdits =
    excluded.length > 0 || Object.values(offsets).some(([dx, dy]) => dx !== 0 || dy !== 0)

  const handleDetailUpdated = (next: SpriteDetailResponse) => {
    queryClient.setQueryData(['sprite', slug, next.id], next)
  }

  const handleSelectSprite = (id: string) =>
    navigate(`/w/${encodeURIComponent(slug)}/sprites/${encodeURIComponent(id)}`)

  const modeSwitcher = (
    <ObservedModeSwitch
      inline
      effectiveView={effectiveView}
      observedCount={observed.observedCount}
      managedCount={sprites.length}
      onChange={setViewMode}
    />
  )

  const headerActions = (
    <>
      {detail ? (
        <AssetCrudActions
          workspaceSlug={slug}
          domain="sprite"
          assetId={detail.id}
          invalidateKeys={[['sprites', slug]]}
          onRenamed={handleSelectSprite}
          onDuplicated={handleSelectSprite}
          onDeleted={() => navigate(`/w/${encodeURIComponent(slug)}/sprites`)}
        />
      ) : null}
      <Button
        size="sm"
        variant="secondary"
        data-testid="sprite-open-atlas-packer"
        disabled={!slug || sprites.length === 0}
        onClick={() => setAtlasOpen(true)}
      >
        <Package className="h-3.5 w-3.5" />
        {t.wave3.atlasPackerButton}
      </Button>
      <Button
        size="sm"
        variant="soft"
        disabled={!slug || createSampleMutation.isPending}
        onClick={() => createSampleMutation.mutate()}
      >
        <Sparkles className="h-3.5 w-3.5" />
        {createSampleMutation.isPending ? t.sprite.creatingSample : t.sprite.newSample}
      </Button>
      <Button size="sm" variant="secondary" disabled={!slug} onClick={() => setImportOpen(true)}>
        <Upload className="h-3.5 w-3.5" />
        {t.sprite.importButton}
      </Button>
    </>
  )

  const modals = (
    <>
      <SpriteImportModal
        workspaceSlug={slug}
        open={importOpen}
        onOpenChange={setImportOpen}
        onImported={(created) => {
          setViewMode('managed')
          void queryClient.invalidateQueries({ queryKey: ['sprites', slug] })
          void queryClient.invalidateQueries({ queryKey: ['reviews', slug] })
          navigate(`/w/${encodeURIComponent(slug)}/sprites/${encodeURIComponent(created.id)}`)
        }}
      />
      <SpriteAtlasPackerModal
        workspaceSlug={slug}
        sprites={sprites}
        defaultSpriteId={selectedSpriteId}
        open={atlasOpen}
        onOpenChange={setAtlasOpen}
      />
      <DraftHistoryDrawer
        open={historyOpen}
        onOpenChange={setHistoryOpen}
        entries={historyEntries}
        onRestore={restoreHistoryEntry}
      />
    </>
  )

  if (effectiveView === 'observed') {
    return (
      <>
        <AppResponsivePage measure="wide">
          <StudioLabHeader
            icon={Film}
            title={t.sprite.title}
            modeSwitcher={modeSwitcher}
            primaryAction={{
              key: 'new-sample',
              label: createSampleMutation.isPending ? t.sprite.creatingSample : t.sprite.newSample,
              icon: <Sparkles className="h-3.5 w-3.5" />,
              disabled: !slug || createSampleMutation.isPending,
              onClick: () => createSampleMutation.mutate(),
            }}
            secondaryActions={[
              {
                key: 'import-sprite',
                label: t.sprite.importButton,
                icon: <Upload className="h-3.5 w-3.5" />,
                disabled: !slug,
                onClick: () => setImportOpen(true),
              },
            ]}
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

          <AssetDataTable
            workspaceSlug={slug}
            tableId="sprite-observed-table"
            rows={observed.rows}
            loading={observed.isLoading}
            serverMode={observed.serverMode}
            onUpdateRow={observed.onUpdateRow}
            onBatchUpdate={observed.onBatchUpdate}
            onCopySuccess={observed.onCopySuccess}
          />
        </AppResponsivePage>
        {modals}
      </>
    )
  }

  const sidebarContent = (
    <SpriteListSidebar
      sprites={sprites}
      selectedSpriteId={selectedSpriteId}
      onSelect={handleSelectSprite}
    />
  )

  const draftToolbar =
    detail && metaDraft ? (
      <LabDraftToolbar
        isDirty={isDirty}
        hasConflict={hasConflict}
        canUndo={canUndo}
        canRedo={canRedo}
        canReset={isDirty}
        saving={saveMetaMutation.isPending}
        historyCount={historyEntries.length}
        unsavedLabel={t.p1.draftUnsaved}
        savedLabel={t.p1.draftSaved}
        resetLabel={t.p1.draftReset}
        saveLabel={t.p1.draftSave}
        savingLabel={t.p1.draftSaving}
        onKeepLocal={keepLocal}
        onReloadDisk={reloadDisk}
        onUndo={undo}
        onRedo={redo}
        onOpenHistory={() => setHistoryOpen(true)}
        onSave={() => saveMetaMutation.mutate(metaDraft)}
      />
    ) : null

  const mainStage =
    detail && metaDraft ? (
      <SpriteSandboxCanvas
        detail={detail}
        metaDraft={metaDraft}
        activeRow={activeRow}
        onActiveRowChange={setActiveRow}
        offsets={offsets}
        excluded={excluded}
        hasPendingEdits={hasPendingEdits}
        savingAdjustments={adjustMutation.isPending}
        onNudge={handleNudge}
        onToggleExclude={handleToggleExclude}
        onResetEdits={() => {
          setOffsets({})
          setExcluded([])
        }}
        onSaveAdjustments={() => adjustMutation.mutate()}
        onMutateMeta={mutateMeta}
      />
    ) : null

  const auditPanel = detail ? (
    <SpriteAuditPanel
      workspaceSlug={slug}
      detail={detail}
      activeRow={activeRow}
      onDetailUpdated={handleDetailUpdated}
    />
  ) : null

  const errorBanner =
    spritesQuery.isError || detailQuery.isError ? (
      <AppErrorFeedback
        tone="error"
        title={t.errorBoundary.queryFailed}
        message={formatApiError(
          spritesQuery.error ?? detailQuery.error,
          t.errorBoundary.queryFailed,
        )}
        retryLabel={t.errorBoundary.queryRetry}
        onRetry={() => {
          void spritesQuery.refetch()
          void detailQuery.refetch()
        }}
      />
    ) : null

  const auditSection = (sec: 'audit' | 'feedback') =>
    detail ? (
      <SpriteAuditPanel
        workspaceSlug={slug}
        detail={detail}
        activeRow={activeRow}
        onDetailUpdated={handleDetailUpdated}
        section={sec}
      />
    ) : null

  return (
    <>
      <StudioLabShell
        title={t.sprite.title}
        icon={Film}
        storageKey="gforge.split.sprite"
        headerControls={modeSwitcher}
        headerActions={headerActions}
        toolbar={draftToolbar}
        errorBanner={errorBanner}
        isLoading={spritesQuery.isLoading || (Boolean(selectedSpriteId) && detailQuery.isLoading)}
        isEmpty={!detail}
        emptyState={
          <EmptyState
            size="lg"
            tone="primary"
            reserve
            icon={Film}
            title={t.sprite.noSprites}
            description={t.sprite.noSpritesDesc}
            action={
              <div className="flex flex-wrap items-center justify-center gap-2">
                <Button
                  size="sm"
                  variant="default"
                  disabled={!slug || createSampleMutation.isPending}
                  onClick={() => createSampleMutation.mutate()}
                >
                  <Sparkles className="h-3.5 w-3.5" />
                  {createSampleMutation.isPending ? t.sprite.creatingSample : t.sprite.newSample}
                </Button>
                <Button
                  size="sm"
                  variant="secondary"
                  disabled={!slug}
                  onClick={() => setImportOpen(true)}
                >
                  <Upload className="h-3.5 w-3.5" />
                  {t.sprite.importButton}
                </Button>
              </div>
            }
            secondaryAction={
              observed.observedCount > 0 ? (
                <Button size="sm" variant="ghost" onClick={() => setViewMode('observed')}>
                  <Table2 className="h-3.5 w-3.5" />
                  {`${t.observed.switchToObserved} (${observed.observedCount})`}
                </Button>
              ) : undefined
            }
          />
        }
        sidebar={sidebarContent}
        stage={mainStage}
        wideInspector={auditPanel}
        mobileTabValue={mobileTab}
        onMobileTabChange={setMobileTab}
        mobileTabs={
          detail
            ? [
                { value: 'audit', label: t.sprite.tabAudit, content: auditSection('audit') },
                {
                  value: 'feedback',
                  label: t.sprite.tabFeedback,
                  content: auditSection('feedback'),
                },
              ]
            : undefined
        }
        compactTabValue={compactTab}
        onCompactTabChange={setCompactTab}
        compactTabs={[
          { value: 'sprites', label: t.sprite.selectSprite, content: sidebarContent },
          { value: 'audit', label: t.sprite.tabAudit, content: auditPanel },
        ]}
      />
      {modals}
    </>
  )
}
