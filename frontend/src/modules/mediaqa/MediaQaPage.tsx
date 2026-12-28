import { useEffect, useMemo, useRef, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { skipToken, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AppResponsivePage,
  AppSegmentedControl,
  AppSkeletonSection,
  Skeleton,
  Textarea,
} from '@gewuyou/gkit-ui'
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
import { AppSelect } from '@/components/AppSelect'
import { QueryErrorBanner } from '@/components/ErrorBoundary'
import { AssetDataTable } from '@/components/table/AssetDataTable'
import { useObservedDomainTable } from '@/components/table/useObservedDomainTable'
import { useI18n } from '@/locales'
import { MediaQaEmptyState } from './MediaQaEmptyState'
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
  const autoSwitchedSlugRef = useRef<string | null>(null)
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

  useEffect(() => {
    autoSwitchedSlugRef.current = null
  }, [slug])

  // Sync mode from explicit route params, or auto-select observed ONCE per workspace when manifests are empty.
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
      return
    }
    if (
      slug &&
      !listQuery.isLoading &&
      vfxList.length === 0 &&
      trailerList.length === 0 &&
      contextObservedCount > 0 &&
      autoSwitchedSlugRef.current !== slug
    ) {
      autoSwitchedSlugRef.current = slug
      setMode('observed')
    }
  }, [routeKind, routeId, slug, listQuery.isLoading, vfxList, trailerList, contextObservedCount])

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
  const activeTargetId =
    mode === 'vfx' ? selectedVfxId : mode === 'trailer' ? selectedTrailerId : ''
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

  const handleModeChange = (next: QaMode) => {
    setMode(next)
    if (next === 'observed') return
    const nextId = next === 'vfx' ? vfxList[0]?.id : trailerList[0]?.id
    if (nextId) {
      navigate(`/w/${encodeURIComponent(slug)}/media-qa/${next}/${encodeURIComponent(nextId)}`)
    } else if (routeKind || routeId) {
      navigate(`/w/${encodeURIComponent(slug)}/media-qa`)
    }
  }

  const isDetailLoading =
    listQuery.isLoading ||
    (mode === 'vfx' && Boolean(selectedVfxId) && vfxDetailQuery.isLoading) ||
    (mode === 'trailer' && Boolean(selectedTrailerId) && trailerDetailQuery.isLoading)

  return (
    <AppResponsivePage measure="wide">
      {/* Top Mode Switcher & Manifest Selector */}
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-[var(--app-radius-surface)] border border-[var(--app-border)] bg-[var(--app-surface)] p-3.5 shadow-[var(--app-shadow-card)]">
        <div className="flex min-w-0 flex-wrap items-center gap-2.5">
          <span className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border border-[var(--app-primary-border)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]">
            <Clapperboard className="h-4 w-4" aria-hidden="true" />
          </span>
          <h1 className="text-base font-semibold tracking-tight text-[var(--app-fg)]">
            {t.mediaQa.title}
          </h1>
          <AppSegmentedControl
            size="xs"
            scrollable
            value={mode}
            onValueChange={handleModeChange}
            ariaLabel={t.mediaQa.title}
            options={[
              { value: 'vfx', label: t.mediaQa.modeVfx, count: vfxList.length },
              { value: 'trailer', label: t.mediaQa.modeTrailer, count: trailerList.length },
              { value: 'observed', label: t.observed.modeObserved, count: observed.observedCount },
            ]}
          />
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
          ) : mode === 'trailer' && trailerList.length > 0 ? (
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

      {/* Main Content */}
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
      ) : isDetailLoading ? (
        <AppSkeletonSection className="space-y-4" minHeight="18rem">
          <Skeleton className="h-12 w-full rounded-xl" />
          <div className="grid gap-4 md:grid-cols-2">
            <Skeleton className="h-56 w-full rounded-xl" />
            <Skeleton className="h-56 w-full rounded-xl" />
          </div>
        </AppSkeletonSection>
      ) : !activeTargetId ? (
        <MediaQaEmptyState
          mode={mode}
          slug={slug}
          observedCount={observed.observedCount}
          creatingSample={sampleVfxMutation.isPending}
          onCreateSample={() => sampleVfxMutation.mutate()}
          onSwitchObserved={() => setMode('observed')}
          onCopied={() => showToast('success', t.app.copied)}
        />
      ) : (
        <div className="grid gap-5 xl:grid-cols-[minmax(0,1fr)_340px]">
          <div className="min-w-0">
            {mode === 'vfx' && vfxDetailQuery.data && liveVfxAudit ? (
              <VfxSpecimenGrid specimens={vfxDetailQuery.data.specimens} audit={liveVfxAudit} />
            ) : mode === 'trailer' && trailerDetailQuery.data ? (
              <TrailerAuditPanel
                manifest={trailerDetailQuery.data.manifest}
                audit={liveTrailerAudit}
                auditing={runTrailerAuditMutation.isPending}
                onRunAudit={() => runTrailerAuditMutation.mutate()}
              />
            ) : null}
          </div>

          {/* Review Feedback Sidebar */}
          <div className="min-w-0 space-y-4">
            <AppCard>
              <AppCardHeader>
                <div className="flex items-center gap-2">
                  <MessageSquare className="h-4 w-4 text-[var(--app-primary)]" />
                  <AppCardTitle as="h2">{t.mediaQa.feedbackTitle}</AppCardTitle>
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
                <Textarea
                  rows={4}
                  aria-label={t.palette.feedbackNotes}
                  value={fbNotes}
                  onChange={(e) => setFbNotes(e.target.value)}
                  placeholder={t.mediaQa.feedbackNotesPlaceholder}
                  className="text-xs"
                />
                <AppButton
                  variant="soft"
                  className="w-full"
                  disabled={feedbackMutation.isPending}
                  onClick={() => feedbackMutation.mutate()}
                >
                  {feedbackMutation.isPending ? t.palette.feedbackSaving : t.palette.feedbackSave}
                </AppButton>
              </AppCardContent>
            </AppCard>
          </div>
        </div>
      )}
    </AppResponsivePage>
  )
}
