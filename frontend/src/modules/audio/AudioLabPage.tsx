import { useEffect, useMemo, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { skipToken, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Plus, RotateCcw, Save, Sparkles, Trash2 } from 'lucide-react'
import {
  getAudioPack,
  listAudioPacks,
  saveAudioPack,
  type AudioCueSpec,
  type AudioRecipePack,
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
import { AssetDataTable } from '@/components/table/AssetDataTable'
import { useObservedDomainTable } from '@/components/table/useObservedDomainTable'
import { cn } from '@/components/cn'
import { useMediaQuery } from '@/components/useMediaQuery'
import { useI18n } from '@/locales'
import { AudioAuditExportPanel } from './AudioAuditExportPanel'
import { AudioCueEditor } from './AudioCueEditor'
import { AudioWaveformCard } from './preview/AudioWaveformCard'
import { buildNewAudioCue, buildSampleAudioPack } from './preview/audioDefaults'

export function AudioLabPage() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)
  const { slug = '', audioId: routeAudioId } = useParams<{ slug: string; audioId?: string }>()

  const isLg = useMediaQuery('(min-width: 1024px)', true)
  const is2xl = useMediaQuery('(min-width: 1440px)', true)

  const [draftSpec, setDraftSpec] = useState<AudioRecipePack | null>(null)
  const [isDirty, setIsDirty] = useState(false)
  const [hasConflict, setHasConflict] = useState(false)
  const [loadedId, setLoadedId] = useState<string | null>(null)
  const [viewMode, setViewMode] = useState<'auto' | 'observed' | 'managed'>('auto')
  const [activeCueIndex, setActiveCueIndex] = useState(0)
  const [mobileTab, setMobileTab] = useState('editor')
  const [compactTab, setCompactTab] = useState('editor')
  const [wideTab, setWideTab] = useState('editor')

  const packsQuery = useQuery({
    queryKey: ['audio-packs', slug],
    queryFn: ({ signal }) => listAudioPacks(slug, signal),
    enabled: Boolean(slug),
  })

  const workspaceContextQuery = useQuery<WorkspaceContextResponse | undefined>({
    queryKey: ['workspace-context', slug],
    queryFn: skipToken,
  })
  const contextObservedCount = workspaceContextQuery.data?.countsByDomain?.audio ?? 0

  const packs = packsQuery.data?.audioPacks ?? []
  const effectiveView =
    viewMode === 'auto'
      ? packs.length === 0 && contextObservedCount > 0
        ? 'observed'
        : 'managed'
      : viewMode
  const observed = useObservedDomainTable(slug, 'audio', {
    enabled: effectiveView === 'observed',
  })
  const selectedPackId = routeAudioId ?? packs[0]?.id ?? ''

  const detailQuery = useQuery({
    queryKey: ['audio-pack', slug, selectedPackId],
    queryFn: ({ signal }) => getAudioPack(slug, selectedPackId, signal),
    enabled: Boolean(slug && selectedPackId),
  })

  useEffect(() => {
    if (!detailQuery.data?.spec) return
    if (loadedId === detailQuery.data.spec.id && isDirty) {
      setHasConflict(true)
      return
    }
    const cloned = structuredClone(detailQuery.data.spec)
    setDraftSpec(cloned)
    setIsDirty(false)
    setHasConflict(false)
    setLoadedId(cloned.id)
    setActiveCueIndex((prev) => (prev < cloned.cues.length ? prev : 0))
  }, [detailQuery.data?.spec, isDirty, loadedId])

  const activeCue = useMemo(
    () => draftSpec?.cues[activeCueIndex] ?? draftSpec?.cues[0] ?? null,
    [draftSpec, activeCueIndex],
  )

  const createSampleMutation = useMutation({
    mutationFn: () => {
      const id = `audio-${Date.now().toString(36).slice(-4)}`
      const spec = buildSampleAudioPack(id, 'Starter SFX Pack')
      return saveAudioPack(slug, id, spec)
    },
    onSuccess: (created) => {
      void queryClient.invalidateQueries({ queryKey: ['audio-packs', slug] })
      void queryClient.invalidateQueries({ queryKey: ['reviews', slug] })
      navigate(`/w/${encodeURIComponent(slug)}/audio/${encodeURIComponent(created.spec.id)}`)
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const saveMutation = useMutation({
    mutationFn: (spec: AudioRecipePack) => saveAudioPack(slug, spec.id, spec),
    onSuccess: (saved) => {
      setDraftSpec(structuredClone(saved.spec))
      setIsDirty(false)
      queryClient.setQueryData(['audio-pack', slug, saved.spec.id], saved)
      showToast('success', t.audio.savedToDisk)
      void queryClient.invalidateQueries({ queryKey: ['audio-packs', slug] })
      void queryClient.invalidateQueries({ queryKey: ['reviews', slug] })
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const mutateSpec = (updater: (prev: AudioRecipePack) => AudioRecipePack) => {
    setDraftSpec((prev) => {
      if (!prev) return prev
      setIsDirty(true)
      return updater(prev)
    })
  }

  const updateActiveCue = (patch: Partial<AudioCueSpec>) => {
    if (!activeCue) return
    mutateSpec((prev) => ({
      ...prev,
      cues: prev.cues.map((cue, idx) => (idx === activeCueIndex ? { ...cue, ...patch } : cue)),
    }))
  }

  const addCue = () => {
    if (!draftSpec) return
    const id = `${t.audio.newCueDefaultId}_${draftSpec.cues.length + 1}`
    const nextCue = buildNewAudioCue(id)
    mutateSpec((prev) => ({ ...prev, cues: [...prev.cues, nextCue] }))
    setActiveCueIndex(draftSpec.cues.length)
  }

  const deleteCue = (idx: number) => {
    if (!draftSpec || draftSpec.cues.length <= 1) return
    mutateSpec((prev) => ({ ...prev, cues: prev.cues.filter((_, i) => i !== idx) }))
    setActiveCueIndex((prev) => Math.max(0, Math.min(prev, draftSpec.cues.length - 2)))
  }

  const handleSelectPack = (id: string) =>
    navigate(`/w/${encodeURIComponent(slug)}/audio/${encodeURIComponent(id)}`)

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
                : `${t.observed.modeManaged} (${packs.length})`}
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
          <AssetDataTable
            workspaceSlug={slug}
            tableId="audio-observed-table"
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
        <div className="flex items-center gap-2">
          <AppBadge tone={isDirty ? 'warning' : 'success'}>
            {isDirty ? t.audio.unsavedChanges : t.audio.savedToDisk}
          </AppBadge>
        </div>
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
            {t.audio.resetDraft}
          </AppButton>
          <AppButton
            size="sm"
            variant="primary"
            disabled={saveMutation.isPending}
            onClick={() => saveMutation.mutate(draftSpec)}
          >
            <Save className="h-3.5 w-3.5" />
            {saveMutation.isPending ? t.audio.saving : t.audio.saveToDisk}
          </AppButton>
        </div>
      </div>
    </div>
  ) : null

  const packSidebar = (
    <div className="space-y-4">
      <div className="space-y-2">
        <div className="flex items-center justify-between gap-1">
          <span className="text-xs font-semibold text-[var(--app-fg-muted)]">
            {t.audio.selectPack}
          </span>
          <AppButton
            size="sm"
            variant="soft"
            disabled={!slug || createSampleMutation.isPending}
            onClick={() => createSampleMutation.mutate()}
          >
            <Sparkles className="h-3.5 w-3.5" />
            {createSampleMutation.isPending ? t.audio.creatingSample : t.audio.newSample}
          </AppButton>
        </div>
        {packs.length > 0 ? (
          <AppSelect
            layout="field"
            value={selectedPackId}
            onValueChange={handleSelectPack}
            ariaLabel={t.audio.selectPack}
            options={packs.map((p) => ({
              value: p.id,
              label: p.name,
              hint: `${p.cueCount}`,
            }))}
          />
        ) : (
          <div className="rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3 text-xs text-[var(--app-fg-muted)]">
            {t.audio.noPacks}
          </div>
        )}
      </div>

      {draftSpec ? (
        <div className="space-y-2 border-t border-[var(--app-border)] pt-3">
          <div className="flex items-center justify-between">
            <span className="text-xs font-semibold text-[var(--app-fg)]">
              {t.audio.cuesTitle} ({draftSpec.cues.length})
            </span>
            <AppButton size="sm" variant="secondary" onClick={addCue}>
              <Plus className="h-3 w-3" />
              {t.audio.addCue}
            </AppButton>
          </div>
          <div className="space-y-1">
            {draftSpec.cues.map((cue, idx) => {
              const selected = idx === activeCueIndex
              return (
                <div
                  key={`${cue.id}-${idx}`}
                  className={cn(
                    'flex items-center justify-between gap-2 rounded-lg border px-2.5 py-2 text-xs transition-colors',
                    selected
                      ? 'border-[var(--app-primary-border)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]'
                      : 'border-[var(--app-border)] bg-[var(--app-surface-muted)] text-[var(--app-fg)] hover:bg-[var(--app-surface-hover)]',
                  )}
                >
                  <button
                    type="button"
                    onClick={() => setActiveCueIndex(idx)}
                    className="min-w-0 flex-1 cursor-pointer text-left"
                  >
                    <div className="truncate font-mono font-medium">{cue.id}</div>
                    <div className="truncate font-mono text-[10px] text-[var(--app-fg-muted)]">
                      {t.audio.categories[cue.category]} · {cue.durationMs}ms · {cue.variants ?? 1}v
                    </div>
                  </button>
                  {draftSpec.cues.length > 1 ? (
                    <button
                      type="button"
                      aria-label={`${t.audio.deleteCue} ${cue.id}`}
                      onClick={() => deleteCue(idx)}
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

  const auditionStage =
    draftSpec && activeCue ? (
      <div className="space-y-4">
        <div className="text-xs font-semibold text-[var(--app-fg-muted)]">
          {t.audio.auditionTitle}
        </div>
        <AudioWaveformCard
          cue={activeCue}
          variants={(detailQuery.data?.variants ?? []).filter((v) => v.cueId === activeCue.id)}
          auditMetrics={(detailQuery.data?.audit.results ?? []).filter(
            (r) => r.cueId === activeCue.id,
          )}
        />
        {draftSpec.cues
          .filter((_, idx) => idx !== activeCueIndex)
          .map((cue) => (
            <AudioWaveformCard
              key={cue.id}
              cue={cue}
              variants={(detailQuery.data?.variants ?? []).filter((v) => v.cueId === cue.id)}
              auditMetrics={(detailQuery.data?.audit.results ?? []).filter(
                (r) => r.cueId === cue.id,
              )}
            />
          ))}
      </div>
    ) : (
      <AppCard>
        <AppCardContent className="py-12 text-center text-sm text-[var(--app-fg-muted)]">
          {packsQuery.isLoading || detailQuery.isLoading ? t.app.loading : t.audio.noPacks}
        </AppCardContent>
      </AppCard>
    )

  const editorSection = activeCue ? (
    <AudioCueEditor cue={activeCue} onUpdateCue={updateActiveCue} />
  ) : null

  const auditExportSection =
    draftSpec && detailQuery.data ? (
      <AudioAuditExportPanel
        workspaceSlug={slug}
        packId={draftSpec.id}
        audit={detailQuery.data.audit}
        feedback={detailQuery.data.feedback}
      />
    ) : null

  if (!isLg) {
    return (
      <AppScrollArea className="h-full w-full bg-[var(--app-bg)]">
        <div className="space-y-4 p-3 sm:p-4">
          <AppCard>
            <AppCardContent className="p-3">{packSidebar}</AppCardContent>
          </AppCard>
          {toolbar}
          {auditionStage}
          {draftSpec && activeCue ? (
            <AppTabs value={mobileTab} onValueChange={setMobileTab} className="space-y-3">
              <AppTabsList className="grid w-full grid-cols-2">
                <AppTabsTrigger value="editor">{t.audio.tabEditor}</AppTabsTrigger>
                <AppTabsTrigger value="audit">{t.audio.tabAuditExport}</AppTabsTrigger>
              </AppTabsList>
              <AppTabsContent value="editor">{editorSection}</AppTabsContent>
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
          <div className="space-y-4 p-4">{auditionStage}</div>
        </AppScrollArea>
        <AppScrollArea className="h-full border-l border-[var(--app-border)] bg-[var(--app-surface)]">
          <div className="space-y-4 p-4">
            {toolbar}
            <AppTabs value={compactTab} onValueChange={setCompactTab} className="space-y-3">
              <AppTabsList className="grid w-full grid-cols-3">
                <AppTabsTrigger value="cues">{t.audio.tabCues}</AppTabsTrigger>
                <AppTabsTrigger value="editor">{t.audio.tabEditor}</AppTabsTrigger>
                <AppTabsTrigger value="audit">{t.audio.tabAuditExport}</AppTabsTrigger>
              </AppTabsList>
              <AppTabsContent value="cues">{packSidebar}</AppTabsContent>
              <AppTabsContent value="editor">{editorSection}</AppTabsContent>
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
        <div className="p-4">{packSidebar}</div>
      </AppScrollArea>
      <AppScrollArea className="h-full bg-[var(--app-bg)]">
        <div className="space-y-4 p-4">{auditionStage}</div>
      </AppScrollArea>
      <AppScrollArea className="h-full border-l border-[var(--app-border)] bg-[var(--app-surface)]">
        <div className="space-y-4 p-4">
          {toolbar}
          <AppTabs value={wideTab} onValueChange={setWideTab} className="space-y-3">
            <AppTabsList className="grid w-full grid-cols-2">
              <AppTabsTrigger value="editor">{t.audio.tabEditor}</AppTabsTrigger>
              <AppTabsTrigger value="audit">{t.audio.tabAuditExport}</AppTabsTrigger>
            </AppTabsList>
            <AppTabsContent value="editor">{editorSection}</AppTabsContent>
            <AppTabsContent value="audit">{auditExportSection}</AppTabsContent>
          </AppTabs>
        </div>
      </AppScrollArea>
    </div>
  )
}
