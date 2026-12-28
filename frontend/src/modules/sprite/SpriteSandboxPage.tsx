import { useEffect, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { skipToken, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Sparkles, Upload } from 'lucide-react'
import {
  adjustSprite,
  getSprite,
  importSprite,
  listSprites,
  type SpriteDetailResponse,
  type WorkspaceContextResponse,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppCard, AppCardContent } from '@/components/AppCard'
import { AppScrollArea } from '@/components/AppScrollArea'
import { AppTabs, AppTabsContent, AppTabsList, AppTabsTrigger } from '@/components/AppTabs'
import { QueryErrorBanner } from '@/components/ErrorBoundary'
import { AssetDataTable } from '@/components/table/AssetDataTable'
import { ObservedModeSwitch } from '@/components/table/ObservedModeSwitch'
import { useObservedDomainTable } from '@/components/table/useObservedDomainTable'
import { cn } from '@/components/cn'
import { useMediaQuery } from '@/components/useMediaQuery'
import { useI18n } from '@/locales'
import { SpriteAuditPanel } from './SpriteAuditPanel'
import { SpriteImportModal } from './SpriteImportModal'
import { SpriteSandboxCanvas } from './preview/SpriteSandboxCanvas'

export function SpriteSandboxPage() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)
  const { slug = '', spriteId: routeSpriteId } = useParams<{ slug: string; spriteId?: string }>()

  const isLg = useMediaQuery('(min-width: 1024px)', true)
  const is2xl = useMediaQuery('(min-width: 1440px)', true)

  const [importOpen, setImportOpen] = useState(false)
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

  useEffect(() => {
    setActiveRow(0)
    setOffsets({})
    setExcluded([])
  }, [detail?.id])

  const createSampleMutation = useMutation({
    mutationFn: () =>
      importSprite(slug, {
        mode: 'sample',
        id: `sample-hero-${Date.now().toString(36).slice(-4)}`,
      }),
    onSuccess: (created) => {
      void queryClient.invalidateQueries({ queryKey: ['sprites', slug] })
      void queryClient.invalidateQueries({ queryKey: ['reviews', slug] })
      navigate(`/w/${encodeURIComponent(slug)}/sprites/${encodeURIComponent(created.id)}`)
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const adjustMutation = useMutation({
    mutationFn: () => {
      if (!detail) throw new Error('No sprite selected')
      const cleanOffsets: Record<string, number[]> = {}
      for (const [k, [dx, dy]] of Object.entries(offsets)) {
        if (dx !== 0 || dy !== 0) {
          cleanOffsets[k] = [dx, dy]
        }
      }
      return adjustSprite(slug, detail.id, {
        offsets: cleanOffsets,
        excluded,
      })
    },
    onSuccess: (updated) => {
      setOffsets({})
      setExcluded([])
      queryClient.setQueryData(['sprite', slug, updated.id], updated)
      showToast('success', t.sprite.adjustmentsSaved)
      void queryClient.invalidateQueries({ queryKey: ['sprites', slug] })
    },
    onError: (err: Error) => showToast('error', err.message),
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
      effectiveView={effectiveView}
      observedCount={observed.observedCount}
      managedCount={sprites.length}
      onChange={setViewMode}
    />
  )

  const sidebarContent = (
    <div className="space-y-3">
      {modeSwitcher}
      <div className="flex flex-wrap items-center gap-1.5">
        <AppButton
          size="sm"
          variant="soft"
          className="flex-1"
          disabled={!slug || createSampleMutation.isPending}
          onClick={() => createSampleMutation.mutate()}
        >
          <Sparkles className="h-3.5 w-3.5" />
          {createSampleMutation.isPending ? t.sprite.creatingSample : t.sprite.newSample}
        </AppButton>
        <AppButton
          size="sm"
          variant="secondary"
          className="flex-1"
          disabled={!slug}
          onClick={() => setImportOpen(true)}
        >
          <Upload className="h-3.5 w-3.5" />
          {t.sprite.importButton}
        </AppButton>
      </div>

      <div className="space-y-1.5">
        <div className="text-xs font-semibold text-[var(--app-fg-muted)]">
          {t.sprite.selectSprite} ({sprites.length})
        </div>
        {sprites.length === 0 ? (
          <div className="rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3 text-xs text-[var(--app-fg-muted)]">
            {t.sprite.noSprites}
          </div>
        ) : (
          <div className="space-y-1">
            {sprites.map((sp) => {
              const selected = sp.id === selectedSpriteId
              return (
                <button
                  key={sp.id}
                  type="button"
                  onClick={() => handleSelectSprite(sp.id)}
                  className={cn(
                    'flex w-full cursor-pointer items-center justify-between gap-2 rounded-lg border px-2.5 py-2 text-left text-xs transition-colors',
                    selected
                      ? 'border-[var(--app-primary-border)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]'
                      : 'border-[var(--app-border)] bg-[var(--app-surface-muted)] text-[var(--app-fg)] hover:bg-[var(--app-surface-hover)]',
                  )}
                >
                  <div className="min-w-0 flex-1">
                    <div className="truncate font-medium">{sp.id}</div>
                    <div className="truncate font-mono text-[10px] text-[var(--app-fg-muted)]">
                      {sp.cols}×{sp.rows} · {sp.cellWidth}×{sp.cellHeight}
                    </div>
                  </div>
                  <AppBadge tone={sp.layerAuditPassed ? 'success' : 'danger'}>
                    {sp.layerAuditPassed ? 'OK' : 'FAIL'}
                  </AppBadge>
                </button>
              )
            })}
          </div>
        )}
      </div>
    </div>
  )

  const mainStage = detail ? (
    <SpriteSandboxCanvas
      detail={detail}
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
    />
  ) : (
    <AppCard>
      <AppCardContent className="py-12 text-center text-sm text-[var(--app-fg-muted)]">
        {spritesQuery.isLoading || detailQuery.isLoading ? t.app.loading : t.sprite.noSprites}
      </AppCardContent>
    </AppCard>
  )

  const auditPanel = detail ? (
    <SpriteAuditPanel
      workspaceSlug={slug}
      detail={detail}
      activeRow={activeRow}
      onDetailUpdated={handleDetailUpdated}
    />
  ) : null

  const importModal = (
    <SpriteImportModal
      workspaceSlug={slug}
      open={importOpen}
      onOpenChange={setImportOpen}
      onImported={(created) => {
        void queryClient.invalidateQueries({ queryKey: ['sprites', slug] })
        void queryClient.invalidateQueries({ queryKey: ['reviews', slug] })
        navigate(`/w/${encodeURIComponent(slug)}/sprites/${encodeURIComponent(created.id)}`)
      }}
    />
  )

  if (effectiveView === 'observed') {
    return (
      <>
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
          </div>
        </AppScrollArea>
        {importModal}
      </>
    )
  }

  if (!isLg) {
    return (
      <>
        <AppScrollArea className="h-full w-full bg-[var(--app-bg)]">
          <div className="space-y-4 p-3 sm:p-4">
            <AppCard>
              <AppCardContent className="p-3">{sidebarContent}</AppCardContent>
            </AppCard>
            {mainStage}
            {detail ? (
              <AppTabs value={mobileTab} onValueChange={setMobileTab} className="space-y-3">
                <AppTabsList className="grid w-full grid-cols-2">
                  <AppTabsTrigger value="audit">{t.sprite.tabAudit}</AppTabsTrigger>
                  <AppTabsTrigger value="feedback">{t.sprite.tabFeedback}</AppTabsTrigger>
                </AppTabsList>
                <AppTabsContent value="audit">
                  <SpriteAuditPanel
                    workspaceSlug={slug}
                    detail={detail}
                    activeRow={activeRow}
                    onDetailUpdated={handleDetailUpdated}
                    section="audit"
                  />
                </AppTabsContent>
                <AppTabsContent value="feedback">
                  <SpriteAuditPanel
                    workspaceSlug={slug}
                    detail={detail}
                    activeRow={activeRow}
                    onDetailUpdated={handleDetailUpdated}
                    section="feedback"
                  />
                </AppTabsContent>
              </AppTabs>
            ) : null}
          </div>
        </AppScrollArea>
        {importModal}
      </>
    )
  }

  if (!is2xl) {
    return (
      <>
        <div className="grid h-full w-full grid-cols-[minmax(0,1fr)_360px] overflow-hidden">
          <AppScrollArea className="h-full bg-[var(--app-bg)]">
            <div className="space-y-4 p-4">{mainStage}</div>
          </AppScrollArea>
          <AppScrollArea className="h-full border-l border-[var(--app-border)] bg-[var(--app-surface)]">
            <div className="space-y-4 p-4">
              <AppTabs value={compactTab} onValueChange={setCompactTab} className="space-y-3">
                <AppTabsList className="grid w-full grid-cols-2">
                  <AppTabsTrigger value="sprites">{t.sprite.selectSprite}</AppTabsTrigger>
                  <AppTabsTrigger value="audit">{t.sprite.tabAudit}</AppTabsTrigger>
                </AppTabsList>
                <AppTabsContent value="sprites">{sidebarContent}</AppTabsContent>
                <AppTabsContent value="audit">{auditPanel}</AppTabsContent>
              </AppTabs>
            </div>
          </AppScrollArea>
        </div>
        {importModal}
      </>
    )
  }

  return (
    <>
      <div className="grid h-full w-full grid-cols-[260px_minmax(520px,1fr)_372px] overflow-hidden">
        <AppScrollArea className="h-full border-r border-[var(--app-border)] bg-[var(--app-surface)]">
          <div className="p-4">{sidebarContent}</div>
        </AppScrollArea>
        <AppScrollArea className="h-full bg-[var(--app-bg)]">
          <div className="space-y-4 p-4">{mainStage}</div>
        </AppScrollArea>
        <AppScrollArea className="h-full border-l border-[var(--app-border)] bg-[var(--app-surface)]">
          <div className="p-4">{auditPanel}</div>
        </AppScrollArea>
      </div>
      {importModal}
    </>
  )
}
