import { useEffect, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { AppSelect, EmptyState, NumberScrubberInput } from '@gewuyou/gkit-ui'
import { Grid3x3, Plus, Save } from 'lucide-react'
import {
  createSampleTileset,
  getTileset,
  listTilesets,
  saveTileset,
  type TilesetSpec,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { AssetCrudActions } from '@/components/AssetCrudActions'
import { QueryErrorBanner } from '@/components/ErrorBoundary'
import { StudioLabShell } from '@/components/layout/StudioLabShell'
import { useI18n } from '@/locales'
import { TilesetAuditExportPanel } from './TilesetAuditExportPanel'
import { TilesetPreviewCanvas } from './preview/TilesetPreviewCanvas'

export function TilesetLabPage() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)
  const { slug = '', tilesetId = '' } = useParams<{ slug: string; tilesetId?: string }>()

  const [draft, setDraft] = useState<TilesetSpec | null>(null)
  const [dirty, setDirty] = useState(false)
  const [mobileTab, setMobileTab] = useState('preview')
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

  useEffect(() => {
    if (detailQuery.data?.spec) {
      setDraft(detailQuery.data.spec)
      setDirty(false)
    }
  }, [detailQuery.data?.spec])

  const sampleMutation = useMutation({
    mutationFn: () => createSampleTileset(slug),
    onSuccess: (created) => {
      showToast('success', t.p2.tileset.savedToast)
      void queryClient.invalidateQueries({ queryKey: ['tilesets', slug] })
      navigate(`/w/${encodeURIComponent(slug)}/tilesets/${encodeURIComponent(created.spec.id)}`)
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const saveMutation = useMutation({
    mutationFn: (nextSpec: TilesetSpec) => saveTileset(slug, activeId, nextSpec),
    onSuccess: (updated) => {
      setDraft(updated.spec)
      setDirty(false)
      showToast('success', t.p2.tileset.savedToast)
      void queryClient.invalidateQueries({ queryKey: ['tilesets', slug] })
      void queryClient.invalidateQueries({ queryKey: ['tileset', slug, activeId] })
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const updateDraft = (fn: (prev: TilesetSpec) => TilesetSpec) => {
    setDraft((prev) => {
      if (!prev) return prev
      setDirty(true)
      return fn(prev)
    })
  }

  const toggleSlotPresent = (bitmask: number) => {
    updateDraft((prev) => ({
      ...prev,
      tiles: prev.tiles.map((slot) =>
        slot.bitmask === bitmask ? { ...slot, present: !slot.present } : slot,
      ),
    }))
  }

  const detail = detailQuery.data

  const seamInspector = draft ? (
    <AppCard>
      <AppCardHeader>
        <AppCardTitle>{t.p2.tileset.seamInspectorTitle}</AppCardTitle>
        {detail?.audit.atlasIsPot ? (
          <AppBadge tone="success" className="font-mono">
            POT
          </AppBadge>
        ) : (
          <AppBadge tone="danger" className="font-mono">
            Non-POT
          </AppBadge>
        )}
      </AppCardHeader>
      <AppCardContent className="space-y-3 text-xs">
        <div className="space-y-1">
          <span className="text-[11px] font-medium text-[var(--app-fg-muted)]">Mode</span>
          <AppSelect
            layout="field"
            value={draft.autotileMode}
            onValueChange={(v) =>
              updateDraft((p) => ({ ...p, autotileMode: v as 'blob47' | 'wang16' }))
            }
            ariaLabel={t.p2.tileset.selectLabel}
            options={[
              { value: 'blob47', label: t.p2.tileset.modeBlob47 },
              { value: 'wang16', label: t.p2.tileset.modeWang16 },
            ]}
          />
        </div>
        <div className="grid grid-cols-2 gap-2">
          <NumberScrubberInput
            label="Tile W"
            min={8}
            max={256}
            step={8}
            value={draft.tileWidth}
            ariaLabel={t.p2.tileset.tileSize}
            onChange={(v) => updateDraft((p) => ({ ...p, tileWidth: Math.max(8, Math.round(v)) }))}
          />
          <NumberScrubberInput
            label="Tile H"
            min={8}
            max={256}
            step={8}
            value={draft.tileHeight}
            ariaLabel={t.p2.tileset.tileSize}
            onChange={(v) => updateDraft((p) => ({ ...p, tileHeight: Math.max(8, Math.round(v)) }))}
          />
          <NumberScrubberInput
            label="Atlas W"
            min={16}
            max={4096}
            step={16}
            value={draft.atlasWidth}
            ariaLabel={t.p2.tileset.atlasSize}
            onChange={(v) =>
              updateDraft((p) => ({ ...p, atlasWidth: Math.max(16, Math.round(v)) }))
            }
          />
          <NumberScrubberInput
            label="Atlas H"
            min={16}
            max={4096}
            step={16}
            value={draft.atlasHeight}
            ariaLabel={t.p2.tileset.atlasSize}
            onChange={(v) =>
              updateDraft((p) => ({ ...p, atlasHeight: Math.max(16, Math.round(v)) }))
            }
          />
          <NumberScrubberInput
            label="Extrude"
            min={0}
            max={8}
            step={1}
            value={draft.extrudePx ?? 0}
            ariaLabel={t.p2.tileset.extrudePx}
            onChange={(v) => updateDraft((p) => ({ ...p, extrudePx: Math.max(0, Math.round(v)) }))}
          />
          <NumberScrubberInput
            label="Spacing"
            min={0}
            max={16}
            step={1}
            value={draft.spacingPx ?? 0}
            ariaLabel={t.p2.tileset.spacingPx}
            onChange={(v) => updateDraft((p) => ({ ...p, spacingPx: Math.max(0, Math.round(v)) }))}
          />
        </div>
      </AppCardContent>
    </AppCard>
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
    <TilesetPreviewCanvas spec={draft} onToggleSlotPresent={toggleSlotPresent} />
  ) : null

  return (
    <StudioLabShell
      title={t.p2.tileset.title}
      icon={Grid3x3}
      storageKey="gforge-tileset-lab"
      isLoading={listQuery.isLoading || (Boolean(activeId) && detailQuery.isLoading)}
      isEmpty={!listQuery.isLoading && items.length === 0}
      errorBanner={
        listQuery.isError || detailQuery.isError ? (
          <QueryErrorBanner
            error={listQuery.error ?? detailQuery.error}
            title={t.errorBoundary.queryFailed}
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
          {draft && dirty ? (
            <AppButton
              size="sm"
              variant="primary"
              disabled={saveMutation.isPending}
              onClick={() => saveMutation.mutate(draft)}
            >
              <Save className="h-3.5 w-3.5" />
              {t.app.save}
            </AppButton>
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
          <AppButton
            size="sm"
            variant="secondary"
            disabled={sampleMutation.isPending}
            onClick={() => sampleMutation.mutate()}
          >
            <Plus className="h-3.5 w-3.5" />
            {sampleMutation.isPending ? t.p2.tileset.creatingSample : t.p2.tileset.newSample}
          </AppButton>
        </div>
      }
      emptyState={
        <EmptyState
          title={t.p2.tileset.emptyTitle}
          description={t.p2.tileset.emptyDesc}
          action={
            <AppButton
              variant="primary"
              disabled={sampleMutation.isPending}
              onClick={() => sampleMutation.mutate()}
            >
              <Plus className="h-4 w-4" />
              {sampleMutation.isPending ? t.p2.tileset.creatingSample : t.p2.tileset.newSample}
            </AppButton>
          }
        />
      }
      sidebar={seamInspector}
      stage={stage}
      wideInspector={auditPanel}
      compactTabs={[
        { value: 'seam', label: t.p2.tileset.tabSeam, content: seamInspector },
        { value: 'audit', label: t.p2.tileset.tabAudit, content: auditPanel },
      ]}
      compactTabValue={compactTab}
      onCompactTabChange={setCompactTab}
      mobileTabs={[
        { value: 'preview', label: t.p2.tileset.tabPreview, content: stage },
        { value: 'seam', label: t.p2.tileset.tabSeam, content: seamInspector },
        { value: 'audit', label: t.p2.tileset.tabAudit, content: auditPanel },
      ]}
      mobileTabValue={mobileTab}
      onMobileTabChange={setMobileTab}
    />
  )
}
