import { useEffect, useMemo, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { skipToken, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CheckCircle2, Clapperboard, Link2, MessageSquare, RefreshCw, Sparkles } from 'lucide-react'
import {
  auditTrailerManifest,
  auditVfxManifest,
  createDelivery,
  createSampleVfx,
  getTrailerManifest,
  getVfxManifest,
  listMediaQa,
  saveAssetFeedback,
  type FeedbackStatus,
  type TrailerAuditReport,
  type VfxAuditReport,
  type WorkspaceContextResponse,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { AppScrollArea } from '@/components/AppScrollArea'
import { AppSelect } from '@/components/AppSelect'
import { QueryErrorBanner } from '@/components/ErrorBoundary'
import { AssetDataTable } from '@/components/table/AssetDataTable'
import { useObservedDomainTable } from '@/components/table/useObservedDomainTable'
import { cn } from '@/components/cn'
import { useI18n } from '@/locales'
import { TrailerAuditPanel } from './TrailerAuditPanel'
import { VfxSpecimenGrid } from './preview/VfxSpecimenGrid'

type QaMode = 'vfx' | 'trailer' | 'observed'
const FEEDBACK_STATUSES: readonly FeedbackStatus[] = ['pending', 'approved', 'revise', 'dropped']

export function MediaQaPage() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)
  const {
    slug = '',
    kind: routeKind,
    id: routeId,
  } = useParams<{ slug: string; kind?: string; id?: string }>()

  const [mode, setMode] = useState<QaMode>(
    routeKind === 'trailer' || routeKind === 'trailers' ? 'trailer' : 'vfx',
  )
  const [liveVfxAudit, setLiveVfxAudit] = useState<VfxAuditReport | null>(null)
  const [liveTrailerAudit, setLiveTrailerAudit] = useState<TrailerAuditReport | undefined>(
    undefined,
  )
  const [fbStatus, setFbStatus] = useState<FeedbackStatus>('pending')
  const [fbNotes, setFbNotes] = useState('')
  const [fbSavedTick, setFbSavedTick] = useState(false)

  const workspaceContextQuery = useQuery<WorkspaceContextResponse | undefined>({
    queryKey: ['workspace-context', slug],
    queryFn: skipToken,
  })
  const contextObservedCount = workspaceContextQuery.data?.countsByDomain?.mediaqa ?? 0

  const observed = useObservedDomainTable(slug, 'mediaqa', {
    enabled: mode === 'observed',
  })

  const listQuery = useQuery({
    queryKey: ['media-qa', slug],
    queryFn: ({ signal }) => listMediaQa(slug, signal),
    enabled: Boolean(slug),
  })

  const vfxList = useMemo(() => listQuery.data?.vfxManifests ?? [], [listQuery.data?.vfxManifests])
  const trailerList = useMemo(
    () => listQuery.data?.trailerManifests ?? [],
    [listQuery.data?.trailerManifests],
  )

  // Sync mode from route params or auto-detect when navigated via /media-qa/:id
  useEffect(() => {
    if (routeKind === 'trailer' || routeKind === 'trailers') {
      setMode('trailer')
      return
    }
    if (routeKind === 'vfx') {
      setMode('vfx')
      return
    }
    if (routeId) {
      if (trailerList.some((m) => m.id === routeId) && !vfxList.some((m) => m.id === routeId)) {
        setMode('trailer')
      } else if (vfxList.some((m) => m.id === routeId)) {
        setMode('vfx')
      }
    } else if (
      vfxList.length === 0 &&
      trailerList.length === 0 &&
      contextObservedCount > 0 &&
      mode === 'vfx'
    ) {
      setMode('observed')
    }
  }, [routeKind, routeId, vfxList, trailerList, contextObservedCount, mode])

  const selectedVfxId =
    mode === 'vfx'
      ? routeId && vfxList.some((m) => m.id === routeId)
        ? routeId
        : (vfxList[0]?.id ?? '')
      : ''
  const selectedTrailerId =
    mode === 'trailer'
      ? routeId && trailerList.some((m) => m.id === routeId)
        ? routeId
        : (trailerList[0]?.id ?? '')
      : ''

  const vfxDetailQuery = useQuery({
    queryKey: ['vfx-manifest', slug, selectedVfxId],
    queryFn: ({ signal }) => getVfxManifest(slug, selectedVfxId, signal),
    enabled: Boolean(slug && mode === 'vfx' && selectedVfxId),
  })

  const trailerDetailQuery = useQuery({
    queryKey: ['trailer-manifest', slug, selectedTrailerId],
    queryFn: ({ signal }) => getTrailerManifest(slug, selectedTrailerId, signal),
    enabled: Boolean(slug && mode === 'trailer' && selectedTrailerId),
  })

  useEffect(() => {
    setLiveVfxAudit(vfxDetailQuery.data?.audit ?? null)
  }, [vfxDetailQuery.data?.audit])

  useEffect(() => {
    setLiveTrailerAudit(trailerDetailQuery.data?.latestAudit)
  }, [trailerDetailQuery.data?.latestAudit])

  const activeFeedback =
    mode === 'vfx' ? vfxDetailQuery.data?.feedback : trailerDetailQuery.data?.feedback
  const activeTargetId = mode === 'vfx' ? selectedVfxId : selectedTrailerId
  const activeTitle =
    mode === 'vfx'
      ? (vfxDetailQuery.data?.manifest.name ?? activeTargetId)
      : (trailerDetailQuery.data?.manifest.name ?? activeTargetId)

  useEffect(() => {
    if (!activeFeedback) return
    setFbStatus(activeFeedback.status)
    setFbNotes(activeFeedback.notes ?? '')
  }, [activeFeedback])

  const sampleVfxMutation = useMutation({
    mutationFn: () =>
      createSampleVfx(slug, {
        id: `vfx-${Date.now().toString(36).slice(-4)}`,
        name: 'Starter VFX Craft Specimens',
      }),
    onSuccess: (created) => {
      setMode('vfx')
      void queryClient.invalidateQueries({ queryKey: ['media-qa', slug] })
      void queryClient.invalidateQueries({ queryKey: ['reviews', slug] })
      navigate(
        `/w/${encodeURIComponent(slug)}/media-qa/vfx/${encodeURIComponent(created.manifest.id)}`,
      )
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const reAuditVfxMutation = useMutation({
    mutationFn: () => auditVfxManifest(slug, selectedVfxId),
    onSuccess: (report) => {
      setLiveVfxAudit(report)
      void queryClient.invalidateQueries({ queryKey: ['media-qa', slug] })
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const runTrailerAuditMutation = useMutation({
    mutationFn: () => auditTrailerManifest(slug, selectedTrailerId, { checkVolume: true }),
    onSuccess: (report) => {
      setLiveTrailerAudit(report)
      void queryClient.invalidateQueries({ queryKey: ['media-qa', slug] })
      void queryClient.invalidateQueries({
        queryKey: ['trailer-manifest', slug, selectedTrailerId],
      })
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const deliveryMutation = useMutation({
    mutationFn: () =>
      createDelivery({
        workspaceSlug: slug,
        domain: 'mediaqa',
        targetId: activeTargetId,
        title: `Media QA ${activeTitle}`,
      }),
    onSuccess: () => {
      showToast('success', t.mediaQa.deliveryCreated)
      void queryClient.invalidateQueries({ queryKey: ['deliveries'] })
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const feedbackMutation = useMutation({
    mutationFn: () =>
      saveAssetFeedback(slug, 'mediaqa', activeTargetId, {
        status: fbStatus,
        notes: fbNotes.trim() || undefined,
      }),
    onSuccess: () => {
      setFbSavedTick(true)
      setTimeout(() => setFbSavedTick(false), 2000)
      showToast('success', t.palette.feedbackSaved)
      void queryClient.invalidateQueries({ queryKey: ['media-qa', slug] })
      void queryClient.invalidateQueries({ queryKey: ['reviews', slug] })
      if (mode === 'vfx') {
        void queryClient.invalidateQueries({ queryKey: ['vfx-manifest', slug, selectedVfxId] })
      } else {
        void queryClient.invalidateQueries({
          queryKey: ['trailer-manifest', slug, selectedTrailerId],
        })
      }
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const handleSelectVfx = (id: string) =>
    navigate(`/w/${encodeURIComponent(slug)}/media-qa/vfx/${encodeURIComponent(id)}`)

  const handleSelectTrailer = (id: string) =>
    navigate(`/w/${encodeURIComponent(slug)}/media-qa/trailer/${encodeURIComponent(id)}`)

  return (
    <AppScrollArea className="h-full w-full bg-[var(--app-bg)]">
      <div className="mx-auto max-w-7xl space-y-5 p-4 sm:p-6">
        {/* Top Mode Switcher & Manifest Selector */}
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-[var(--app-radius-surface)] border border-[var(--app-border)] bg-[var(--app-surface)] p-3.5">
          <div className="flex flex-wrap items-center gap-2">
            <Clapperboard className="h-5 w-5 text-[var(--app-primary)]" />
            <h1 className="text-base font-semibold text-[var(--app-fg)]">{t.mediaQa.title}</h1>
            <div className="ml-2 flex items-center rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-0.5">
              {(['vfx', 'trailer', 'observed'] as const).map((m) => (
                <button
                  key={m}
                  type="button"
                  aria-pressed={mode === m}
                  onClick={() => {
                    setMode(m)
                    if (m === 'observed') return
                    const nextId = m === 'vfx' ? vfxList[0]?.id : trailerList[0]?.id
                    if (nextId) {
                      navigate(
                        `/w/${encodeURIComponent(slug)}/media-qa/${m}/${encodeURIComponent(nextId)}`,
                      )
                    }
                  }}
                  className={cn(
                    'cursor-pointer rounded-md px-3 py-1 text-xs font-medium transition-colors',
                    mode === m
                      ? 'bg-[var(--app-primary)] text-[var(--app-on-primary)]'
                      : 'text-[var(--app-fg-muted)] hover:text-[var(--app-fg)]',
                  )}
                >
                  {m === 'vfx'
                    ? t.mediaQa.modeVfx
                    : m === 'trailer'
                      ? t.mediaQa.modeTrailer
                      : `${t.observed.modeObserved} (${observed.observedCount})`}
                </button>
              ))}
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {mode === 'vfx' ? (
              <>
                {vfxList.length > 0 ? (
                  <AppSelect
                    layout="compact"
                    value={selectedVfxId}
                    onValueChange={handleSelectVfx}
                    ariaLabel={t.mediaQa.selectVfx}
                    options={vfxList.map((m) => ({
                      value: m.id,
                      label: m.name,
                      hint: `${m.specimenCount}`,
                    }))}
                  />
                ) : null}
                <AppButton
                  size="sm"
                  variant="soft"
                  disabled={!slug || sampleVfxMutation.isPending}
                  onClick={() => sampleVfxMutation.mutate()}
                >
                  <Sparkles className="h-3.5 w-3.5" />
                  {sampleVfxMutation.isPending ? t.mediaQa.creatingSample : t.mediaQa.newSampleVfx}
                </AppButton>
                {selectedVfxId ? (
                  <AppButton
                    size="sm"
                    variant="secondary"
                    disabled={reAuditVfxMutation.isPending}
                    onClick={() => reAuditVfxMutation.mutate()}
                  >
                    <RefreshCw className="h-3.5 w-3.5" />
                    {reAuditVfxMutation.isPending ? t.mediaQa.auditing : t.mediaQa.reAudit}
                  </AppButton>
                ) : null}
              </>
            ) : trailerList.length > 0 ? (
              <AppSelect
                layout="compact"
                value={selectedTrailerId}
                onValueChange={handleSelectTrailer}
                ariaLabel={t.mediaQa.selectTrailer}
                options={trailerList.map((m) => ({
                  value: m.id,
                  label: m.name,
                  hint: `${m.deliverableCount}`,
                }))}
              />
            ) : null}

            {activeTargetId ? (
              <AppButton
                size="sm"
                variant="secondary"
                disabled={deliveryMutation.isPending}
                onClick={() => deliveryMutation.mutate()}
              >
                <Link2 className="h-3.5 w-3.5" />
                {deliveryMutation.isPending ? t.mediaQa.creatingDelivery : t.mediaQa.createDelivery}
              </AppButton>
            ) : null}
          </div>
        </div>

        {listQuery.isError || observed.isError ? (
          <QueryErrorBanner
            error={listQuery.error ?? observed.error}
            title={t.errorBoundary.queryFailed}
            retryLabel={t.errorBoundary.queryRetry}
            onRetry={() => {
              void listQuery.refetch()
              observed.refetch()
            }}
          />
        ) : null}

        {/* Main Content Grid */}
        {mode === 'observed' ? (
          <AssetDataTable
            workspaceSlug={slug}
            tableId="mediaqa-observed-table"
            rows={observed.rows}
            loading={observed.isLoading}
            serverMode={observed.serverMode}
            onUpdateRow={observed.onUpdateRow}
            onBatchUpdate={observed.onBatchUpdate}
            onCopySuccess={observed.onCopySuccess}
          />
        ) : (
          <div className="grid gap-5 xl:grid-cols-[minmax(0,1fr)_340px]">
            <div>
              {mode === 'vfx' ? (
                vfxDetailQuery.data && liveVfxAudit ? (
                  <VfxSpecimenGrid specimens={vfxDetailQuery.data.specimens} audit={liveVfxAudit} />
                ) : (
                  <AppCard>
                    <AppCardContent className="py-12 text-center text-sm text-[var(--app-fg-muted)]">
                      {listQuery.isLoading || vfxDetailQuery.isLoading
                        ? t.app.loading
                        : t.mediaQa.noVfxManifests}
                    </AppCardContent>
                  </AppCard>
                )
              ) : trailerDetailQuery.data ? (
                <TrailerAuditPanel
                  manifest={trailerDetailQuery.data.manifest}
                  audit={liveTrailerAudit}
                  auditing={runTrailerAuditMutation.isPending}
                  onRunAudit={() => runTrailerAuditMutation.mutate()}
                />
              ) : (
                <AppCard>
                  <AppCardContent className="py-12 text-center text-sm text-[var(--app-fg-muted)]">
                    {listQuery.isLoading || trailerDetailQuery.isLoading
                      ? t.app.loading
                      : t.mediaQa.noTrailerManifests}
                  </AppCardContent>
                </AppCard>
              )}
            </div>

            {/* Review Feedback Sidebar */}
            {activeTargetId ? (
              <div className="space-y-4">
                <AppCard>
                  <AppCardHeader>
                    <div className="flex items-center gap-2">
                      <MessageSquare className="h-4 w-4 text-[var(--app-primary)]" />
                      <AppCardTitle>{t.mediaQa.feedbackTitle}</AppCardTitle>
                    </div>
                    {fbSavedTick ? (
                      <AppBadge tone="success">
                        <CheckCircle2 className="h-3 w-3" />
                        {t.palette.feedbackSaved}
                      </AppBadge>
                    ) : null}
                  </AppCardHeader>
                  <AppCardContent className="space-y-3">
                    <AppSelect
                      layout="field"
                      value={fbStatus}
                      onValueChange={(val) => setFbStatus(val as FeedbackStatus)}
                      ariaLabel={t.palette.feedbackStatus}
                      options={FEEDBACK_STATUSES.map((status) => ({
                        value: status,
                        label: t.palette.feedbackStatuses[status],
                      }))}
                    />
                    <textarea
                      rows={4}
                      aria-label={t.palette.feedbackNotes}
                      value={fbNotes}
                      onChange={(e) => setFbNotes(e.target.value)}
                      placeholder={t.mediaQa.feedbackNotesPlaceholder}
                      className="w-full rounded-[var(--app-radius-control)] border border-[var(--app-border-control)] bg-[var(--app-surface)] p-2.5 text-xs text-[var(--app-fg)] placeholder:text-[var(--app-fg-faint)]"
                    />
                    <AppButton
                      variant="soft"
                      className="w-full"
                      disabled={feedbackMutation.isPending}
                      onClick={() => feedbackMutation.mutate()}
                    >
                      {feedbackMutation.isPending
                        ? t.palette.feedbackSaving
                        : t.palette.feedbackSave}
                    </AppButton>
                  </AppCardContent>
                </AppCard>
              </div>
            ) : null}
          </div>
        )}
      </div>
    </AppScrollArea>
  )
}
