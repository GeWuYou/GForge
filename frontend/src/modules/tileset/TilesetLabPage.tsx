import { formatApiError } from '@/api/formatError'
import { useState } from 'react'
import { useLocation, useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AppErrorFeedback,
  AppSelect,
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  EmptyState,
  NumberScrubberInput,
} from '@gewuyou/gkit-ui'
import { Code2, Grid3x3, Plus } from 'lucide-react'
import {
  createSampleTileset,
  getTileset,
  listTilesets,
  saveTileset,
  type TilesetSpec,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { AssetCrudActions } from '@/components/AssetCrudActions'
import { StagedUploadTrigger } from '@/components/StagedUploadDialog'
import { RawJsonSpecModal } from '@/components/RawJsonSpecModal'
import { LabDraftToolbar } from '@/components/layout/LabDraftToolbar'
import { DraftHistoryDrawer } from '@/components/layout/StudioDrawers'
import { StudioLabShell } from '@/components/layout/StudioLabShell'
import { useSpecDraft } from '@/components/useSpecDraft'
import { useI18n } from '@/locales'
import { TilesetAuditExportPanel } from './TilesetAuditExportPanel'
import { TilesetPreviewCanvas } from './preview/TilesetPreviewCanvas'

function isPowerOfTwo(n: number): boolean {
  return Number.isInteger(n) && n > 0 && (n & (n - 1)) === 0
}

export function TilesetLabPage() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const location = useLocation()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)
  const { slug = '', tilesetId = '' } = useParams<{ slug: string; tilesetId?: string }>()

  const [historyOpen, setHistoryOpen] = useState(false)
  const [rawJsonOpen, setRawJsonOpen] = useState(false)
  const [mobileTab, setMobileTab] = useState('seam')
  const [compactTab, setCompactTab] = useState('seam')

  const listQuery = useQuery({
    queryKey: ['tilesets', slug],
    queryFn: ({ signal }) => listTilesets(slug, signal),
    enabled: Boolean(slug),
  })

  const items = listQuery.data?.tilesets ?? []
  const activeId = tilesetId || items[0]?.id || ''

  const detailQuery = useQuery({
    queryKey: ['tileset', slug, activeId],
    queryFn: ({ signal }) => getTileset(slug, activeId, signal),
    enabled: Boolean(slug && activeId),
  })

  const {
    draftSpec: draft,
    isDirty,
    hasConflict,
    canUndo,
    canRedo,
    historyEntries,
    undo,
    redo,
    restoreHistoryEntry,
    mutateSpec,
    syncSaved,
    keepLocal,
    reloadDisk,
  } = useSpecDraft<TilesetSpec>({
    workspaceSlug: slug,
    specId: detailQuery.data?.spec.id ?? activeId,
    sourceSpec: detailQuery.data?.spec,
    tabPath: location.pathname,
    onSave: (spec) => saveMutation.mutate(spec),
  })

  const sampleMutation = useMutation({
    mutationFn: () => createSampleTileset(slug),
    onSuccess: (created) => {
      showToast('success', t.p2.tileset.savedToast)
      void queryClient.invalidateQueries({ queryKey: ['tilesets', slug] })
      navigate(`/w/${encodeURIComponent(slug)}/tilesets/${encodeURIComponent(created.spec.id)}`)
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const saveMutation = useMutation({
    mutationFn: (nextSpec: TilesetSpec) => saveTileset(slug, activeId, nextSpec),
    onSuccess: (updated) => {
      syncSaved(updated.spec, updated.spec.id)
      showToast('success', t.p2.tileset.savedToast)
      void queryClient.invalidateQueries({ queryKey: ['tilesets', slug] })
      void queryClient.invalidateQueries({ queryKey: ['tileset', slug, activeId] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const toggleSlotPresent = (bitmask: number) => {
    mutateSpec(
      (prev) => ({
        ...prev,
        tiles: prev.tiles.map((slot) =>
          slot.bitmask === bitmask ? { ...slot, present: !slot.present } : slot,
        ),
      }),
      { label: `Slot #${bitmask}`, immediate: true },
    )
  }

  const detail = detailQuery.data

  const toolbar = draft ? (
    <LabDraftToolbar
      isDirty={isDirty}
      hasConflict={hasConflict}
      canUndo={canUndo}
      canRedo={canRedo}
      canReset={isDirty && Boolean(detail)}
      saving={saveMutation.isPending}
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
      onSave={() => saveMutation.mutate(draft)}
    />
  ) : null

  const liveAtlasIsPot = draft
    ? isPowerOfTwo(draft.atlasWidth) && isPowerOfTwo(draft.atlasHeight)
    : Boolean(detail?.audit.atlasIsPot)

  const seamInspector = draft ? (
    <Card>
      <CardHeader>
        <CardTitle>{t.p2.tileset.seamInspectorTitle}</CardTitle>
        {liveAtlasIsPot ? (
          <Badge variant="success" className="font-mono">
            {t.p2.tileset.potBadge}
          </Badge>
        ) : (
          <Badge variant="danger" className="font-mono">
            {t.p2.tileset.nonPotBadge}
          </Badge>
        )}
      </CardHeader>
      <CardContent className="space-y-3 text-xs">
        <div className="space-y-1">
          <span className="text-[11px] font-medium text-[var(--app-fg-muted)]">
            {t.p2.tileset.modeLabel}
          </span>
          <AppSelect
            layout="field"
            value={draft.autotileMode}
            onValueChange={(v) =>
              mutateSpec((p) => ({ ...p, autotileMode: v as 'blob47' | 'wang16' }), {
                label: `Mode ${v}`,
                immediate: true,
              })
            }
            ariaLabel={t.p2.tileset.modeLabel}
            options={[
              { value: 'blob47', label: t.p2.tileset.modeBlob47 },
              { value: 'wang16', label: t.p2.tileset.modeWang16 },
            ]}
          />
        </div>
        <div className="grid grid-cols-2 gap-2">
          <NumberScrubberInput
            label={t.p2.tileset.tileW}
            min={8}
            max={256}
            step={8}
            value={draft.tileWidth}
            ariaLabel={t.p2.tileset.tileSize}
            onChange={(v) =>
              mutateSpec((p) => ({ ...p, tileWidth: Math.max(8, Math.round(v)) }), {
                label: 'Tile Width',
              })
            }
          />
          <NumberScrubberInput
            label={t.p2.tileset.tileH}
            min={8}
            max={256}
            step={8}
            value={draft.tileHeight}
            ariaLabel={t.p2.tileset.tileSize}
            onChange={(v) =>
              mutateSpec((p) => ({ ...p, tileHeight: Math.max(8, Math.round(v)) }), {
                label: 'Tile Height',
              })
            }
          />
          <NumberScrubberInput
            label={t.p2.tileset.atlasW}
            min={16}
            max={4096}
            step={16}
            value={draft.atlasWidth}
            ariaLabel={t.p2.tileset.atlasSize}
            onChange={(v) =>
              mutateSpec((p) => ({ ...p, atlasWidth: Math.max(16, Math.round(v)) }), {
                label: 'Atlas Width',
              })
            }
          />
          <NumberScrubberInput
            label={t.p2.tileset.atlasH}
            min={16}
            max={4096}
            step={16}
            value={draft.atlasHeight}
            ariaLabel={t.p2.tileset.atlasSize}
            onChange={(v) =>
              mutateSpec((p) => ({ ...p, atlasHeight: Math.max(16, Math.round(v)) }), {
                label: 'Atlas Height',
              })
            }
          />
          <NumberScrubberInput
            label={t.p2.tileset.extrudeShort}
            min={0}
            max={8}
            step={1}
            value={draft.extrudePx ?? 0}
            ariaLabel={t.p2.tileset.extrudePx}
            onChange={(v) =>
              mutateSpec((p) => ({ ...p, extrudePx: Math.max(0, Math.round(v)) }), {
                label: 'Extrude',
              })
            }
          />
          <NumberScrubberInput
            label={t.p2.tileset.spacingShort}
            min={0}
            max={16}
            step={1}
            value={draft.spacingPx ?? 0}
            ariaLabel={t.p2.tileset.spacingPx}
            onChange={(v) =>
              mutateSpec((p) => ({ ...p, spacingPx: Math.max(0, Math.round(v)) }), {
                label: 'Spacing',
              })
            }
          />
        </div>
      </CardContent>
    </Card>
  ) : null

  const auditPanel = detail ? (
    <TilesetAuditExportPanel
      workspaceSlug={slug}
      tilesetId={detail.spec.id}
      audit={detail.audit}
      feedback={detail.feedback}
    />
  ) : null

  const stage = draft ? (
    <TilesetPreviewCanvas
      spec={draft}
      texturePreviewUrl={detail?.texturePreviewUrl}
      onToggleSlotPresent={toggleSlotPresent}
    />
  ) : null

  return (
    <>
      <StudioLabShell
        title={t.p2.tileset.title}
        icon={Grid3x3}
        storageKey="gforge-tileset-lab"
        isLoading={listQuery.isLoading || (Boolean(activeId) && detailQuery.isLoading)}
        isEmpty={!listQuery.isLoading && items.length === 0}
        errorBanner={
          listQuery.isError || detailQuery.isError ? (
            <AppErrorFeedback
              tone="error"
              title={t.errorBoundary.queryFailed}
              message={formatApiError(
                listQuery.error ?? detailQuery.error,
                t.errorBoundary.queryFailed,
              )}
              retryLabel={t.errorBoundary.queryRetry}
              onRetry={() => {
                void listQuery.refetch()
                void detailQuery.refetch()
              }}
            />
          ) : null
        }
        headerControls={
          items.length > 0 ? (
            <AppSelect
              layout="compact"
              value={activeId}
              onValueChange={(id) =>
                navigate(`/w/${encodeURIComponent(slug)}/tilesets/${encodeURIComponent(id)}`)
              }
              ariaLabel={t.p2.tileset.selectLabel}
              options={items.map((it) => ({ value: it.id, label: `${it.name} (${it.id})` }))}
            />
          ) : null
        }
        headerActions={
          <div className="flex items-center gap-1.5">
            <StagedUploadTrigger
              workspaceSlug={slug}
              domain="tileset"
              accept="image/png,image/webp,.png,.webp,.tmx,.tsx,.json"
            />
            {draft ? (
              <Button size="sm" variant="secondary" onClick={() => setRawJsonOpen(true)}>
                <Code2 className="h-3.5 w-3.5" />
                {t.wave3.rawJsonButton}
              </Button>
            ) : null}
            {activeId ? (
              <AssetCrudActions
                workspaceSlug={slug}
                domain="tileset"
                assetId={activeId}
                assetName={draft?.name}
                invalidateKeys={[
                  ['tilesets', slug],
                  ['tileset', slug, activeId],
                ]}
                onRenamed={(newId) =>
                  navigate(`/w/${encodeURIComponent(slug)}/tilesets/${encodeURIComponent(newId)}`)
                }
                onDuplicated={(newId) =>
                  navigate(`/w/${encodeURIComponent(slug)}/tilesets/${encodeURIComponent(newId)}`)
                }
                onDeleted={() => navigate(`/w/${encodeURIComponent(slug)}/tilesets`)}
              />
            ) : null}
            <Button
              size="sm"
              variant="secondary"
              disabled={sampleMutation.isPending}
              onClick={() => sampleMutation.mutate()}
            >
              <Plus className="h-3.5 w-3.5" />
              {sampleMutation.isPending ? t.p2.tileset.creatingSample : t.p2.tileset.newSample}
            </Button>
          </div>
        }
        emptyState={
          <EmptyState
            title={t.p2.tileset.emptyTitle}
            description={t.p2.tileset.emptyDesc}
            action={
              <Button
                variant="default"
                disabled={sampleMutation.isPending}
                onClick={() => sampleMutation.mutate()}
              >
                <Plus className="h-4 w-4" />
                {sampleMutation.isPending ? t.p2.tileset.creatingSample : t.p2.tileset.newSample}
              </Button>
            }
          />
        }
        sidebar={seamInspector}
        stage={stage}
        toolbar={toolbar}
        wideInspector={auditPanel}
        compactTabs={[
          { value: 'seam', label: t.p2.tileset.tabSeam, content: seamInspector },
          { value: 'audit', label: t.p2.tileset.tabAudit, content: auditPanel },
        ]}
        compactTabValue={compactTab}
        onCompactTabChange={setCompactTab}
        mobileTabs={[
          { value: 'seam', label: t.p2.tileset.tabSeam, content: seamInspector },
          { value: 'audit', label: t.p2.tileset.tabAudit, content: auditPanel },
        ]}
        mobileTabValue={mobileTab}
        onMobileTabChange={setMobileTab}
      />
      <DraftHistoryDrawer
        open={historyOpen}
        onOpenChange={setHistoryOpen}
        entries={historyEntries}
        onRestore={restoreHistoryEntry}
      />
      {draft ? (
        <RawJsonSpecModal
          open={rawJsonOpen}
          onOpenChange={setRawJsonOpen}
          title={`${t.wave3.rawJsonTitle} · ${draft.id}`}
          spec={draft}
          onApply={(nextSpec) => {
            mutateSpec(() => nextSpec, { label: t.wave3.rawJsonButton, immediate: true })
            showToast('success', t.wave3.rawJsonAppliedToast)
          }}
        />
      ) : null}
    </>
  )
}
