import { formatApiError } from '@/api/formatError'
import { useEffect, useMemo, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { skipToken, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AppErrorFeedback,
  AppResponsivePage,
  AppSelect,
  Button,
  cn,
  EmptyState,
} from '@gewuyou/gkit-ui'
import { Plus, Sparkles, Table2, Trash2, Volume2 } from 'lucide-react'
import {
  getAudioPack,
  listAudioPacks,
  saveAudioPack,
  type AudioCueSpec,
  type AudioRecipePack,
  type WorkspaceContextResponse,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { nextSequentialId } from '@/app/slugHelper'
import { AssetCrudActions } from '@/components/AssetCrudActions'
import { StagedUploadTrigger } from '@/components/StagedUploadDialog'
import { LabDraftToolbar } from '@/components/layout/LabDraftToolbar'
import { DraftHistoryDrawer } from '@/components/layout/StudioDrawers'
import { StudioLabHeader } from '@/components/layout/StudioLabHeader'
import { StudioLabShell } from '@/components/layout/StudioLabShell'
import { AssetDataTable } from '@/components/table/AssetDataTable'
import { ObservedModeSwitch } from '@/components/table/ObservedModeSwitch'
import { useObservedDomainTable } from '@/components/table/useObservedDomainTable'
import { useSpecDraft } from '@/components/useSpecDraft'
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

  const [viewMode, setViewMode] = useState<'auto' | 'observed' | 'managed'>('auto')
  const [activeCueIndex, setActiveCueIndex] = useState(0)
  const [historyOpen, setHistoryOpen] = useState(false)
  const [mobileTab, setMobileTab] = useState('editor')
  const [compactTab, setCompactTab] = useState('editor')
  const [wideTab, setWideTab] = useState('editor')

  useEffect(() => {
    setViewMode('auto')
    setActiveCueIndex(0)
  }, [slug])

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

  const {
    draftSpec,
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
  } = useSpecDraft<AudioRecipePack>({
    workspaceSlug: slug,
    specId: detailQuery.data?.spec.id ?? selectedPackId,
    sourceSpec: detailQuery.data?.spec,
    onSave: (spec) => saveMutation.mutate(spec),
    onSync: (cloned) => setActiveCueIndex((prev) => (prev < cloned.cues.length ? prev : 0)),
    onClear: () => setActiveCueIndex(0),
  })

  const activeCue = useMemo(
    () => draftSpec?.cues[activeCueIndex] ?? draftSpec?.cues[0] ?? null,
    [draftSpec, activeCueIndex],
  )

  const createSampleMutation = useMutation({
    mutationFn: () => {
      const id = nextSequentialId(
        'audio',
        packs.map((p) => p.id),
      )
      const spec = buildSampleAudioPack(id, 'Starter SFX Pack')
      return saveAudioPack(slug, id, spec)
    },
    onSuccess: (created) => {
      setViewMode('managed')
      void queryClient.invalidateQueries({ queryKey: ['audio-packs', slug] })
      void queryClient.invalidateQueries({ queryKey: ['reviews', slug] })
      navigate(`/w/${encodeURIComponent(slug)}/audio/${encodeURIComponent(created.spec.id)}`)
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const saveMutation = useMutation({
    mutationFn: (spec: AudioRecipePack) => saveAudioPack(slug, spec.id, spec),
    onSuccess: (saved) => {
      syncSaved(saved.spec, saved.spec.id)
      queryClient.setQueryData(['audio-pack', slug, saved.spec.id], saved)
      showToast('success', t.audio.savedToDisk)
      void queryClient.invalidateQueries({ queryKey: ['audio-packs', slug] })
      void queryClient.invalidateQueries({ queryKey: ['reviews', slug] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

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

  const modeSwitcher = (
    <ObservedModeSwitch
      inline
      effectiveView={effectiveView}
      observedCount={observed.observedCount}
      managedCount={packs.length}
      onChange={setViewMode}
    />
  )

  if (effectiveView === 'observed') {
    return (
      <AppResponsivePage measure="wide">
        <StudioLabHeader
          icon={Volume2}
          title={t.audio.title}
          modeSwitcher={modeSwitcher}
          primaryAction={{
            key: 'new-sample',
            label: createSampleMutation.isPending ? t.audio.creatingSample : t.audio.newSample,
            icon: <Sparkles className="h-3.5 w-3.5" />,
            disabled: !slug || createSampleMutation.isPending,
            onClick: () => createSampleMutation.mutate(),
          }}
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
          tableId="audio-observed-table"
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

  const errorBanner =
    packsQuery.isError || detailQuery.isError ? (
      <AppErrorFeedback
        tone="error"
        title={t.errorBoundary.queryFailed}
        message={formatApiError(packsQuery.error ?? detailQuery.error, t.errorBoundary.queryFailed)}
        retryLabel={t.errorBoundary.queryRetry}
        onRetry={() => {
          void packsQuery.refetch()
          void detailQuery.refetch()
        }}
      />
    ) : null

  const toolbar = draftSpec ? (
    <LabDraftToolbar
      isDirty={isDirty}
      hasConflict={hasConflict}
      canUndo={canUndo}
      canRedo={canRedo}
      canReset={isDirty && Boolean(detailQuery.data)}
      saving={saveMutation.isPending}
      historyCount={historyEntries.length}
      unsavedLabel={t.audio.unsavedChanges}
      savedLabel={t.audio.savedToDisk}
      resetLabel={t.audio.resetDraft}
      saveLabel={t.audio.saveToDisk}
      savingLabel={t.audio.saving}
      onKeepLocal={keepLocal}
      onReloadDisk={reloadDisk}
      onUndo={undo}
      onRedo={redo}
      onOpenHistory={() => setHistoryOpen(true)}
      onSave={() => saveMutation.mutate(draftSpec)}
    />
  ) : null

  const packSidebar = (
    <div className="space-y-4">
      <div className="space-y-2">
        <span className="text-xs font-semibold text-[var(--app-fg-muted)]">
          {t.audio.selectPack}
        </span>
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
        ) : null}
      </div>

      {draftSpec ? (
        <div className="space-y-2 border-t border-[var(--app-border)] pt-3">
          <div className="flex items-center justify-between">
            <span className="text-xs font-semibold text-[var(--app-fg)]">
              {t.audio.cuesTitle} ({draftSpec.cues.length})
            </span>
            <Button size="sm" variant="secondary" onClick={addCue}>
              <Plus className="h-3 w-3" />
              {t.audio.addCue}
            </Button>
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
                    data-action-layout="block"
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
    ) : null

  const editorSection = activeCue ? (
    <AudioCueEditor cue={activeCue} onUpdateCue={updateActiveCue} />
  ) : null

  const auditExportSection =
    draftSpec && detailQuery.data ? (
      <AudioAuditExportPanel
        workspaceSlug={slug}
        packId={draftSpec.id}
        audit={detailQuery.data.audit}
        loudness={detailQuery.data.loudness}
        feedback={detailQuery.data.feedback}
      />
    ) : null

  return (
    <>
      <StudioLabShell
        title={t.audio.title}
        icon={Volume2}
        storageKey="gforge.split.audio"
        headerControls={modeSwitcher}
        headerActions={
          <div className="flex items-center gap-1.5">
            <StagedUploadTrigger
              workspaceSlug={slug}
              domain="audio"
              accept=".wav,.ogg,.mp3,.flac,audio/*"
            />
            {draftSpec ? (
              <AssetCrudActions
                workspaceSlug={slug}
                domain="audio"
                assetId={draftSpec.id}
                assetName={draftSpec.name}
                invalidateKeys={[['audio-packs', slug]]}
                onRenamed={handleSelectPack}
                onDuplicated={handleSelectPack}
                onDeleted={() => navigate(`/w/${encodeURIComponent(slug)}/audio`)}
              />
            ) : null}
            <Button
              size="sm"
              variant="soft"
              disabled={!slug || createSampleMutation.isPending}
              onClick={() => createSampleMutation.mutate()}
            >
              <Sparkles className="h-3.5 w-3.5" />
              {createSampleMutation.isPending ? t.audio.creatingSample : t.audio.newSample}
            </Button>
          </div>
        }
        errorBanner={errorBanner}
        isLoading={packsQuery.isLoading || (Boolean(selectedPackId) && detailQuery.isLoading)}
        isEmpty={!draftSpec || !activeCue}
        emptyState={
          <EmptyState
            size="lg"
            tone="primary"
            reserve
            icon={Volume2}
            title={t.audio.noPacks}
            description={t.audio.noPacksDesc}
            action={
              <Button
                size="sm"
                variant="default"
                disabled={!slug || createSampleMutation.isPending}
                onClick={() => createSampleMutation.mutate()}
              >
                <Sparkles className="h-3.5 w-3.5" />
                {createSampleMutation.isPending ? t.audio.creatingSample : t.audio.newSample}
              </Button>
            }
            secondaryAction={
              observed.observedCount > 0 ? (
                <Button size="sm" variant="secondary" onClick={() => setViewMode('observed')}>
                  <Table2 className="h-3.5 w-3.5" />
                  {`${t.observed.switchToObserved} (${observed.observedCount})`}
                </Button>
              ) : undefined
            }
          />
        }
        sidebar={packSidebar}
        stage={auditionStage}
        toolbar={toolbar}
        mobileTabValue={mobileTab}
        onMobileTabChange={setMobileTab}
        mobileTabs={[
          { value: 'editor', label: t.audio.tabEditor, content: editorSection },
          { value: 'audit', label: t.audio.tabAuditExport, content: auditExportSection },
        ]}
        compactTabValue={compactTab}
        onCompactTabChange={setCompactTab}
        compactTabs={[
          { value: 'cues', label: t.audio.tabCues, content: packSidebar },
          { value: 'editor', label: t.audio.tabEditor, content: editorSection },
          { value: 'audit', label: t.audio.tabAuditExport, content: auditExportSection },
        ]}
        wideTabValue={wideTab}
        onWideTabChange={setWideTab}
        wideTabs={[
          { value: 'editor', label: t.audio.tabEditor, content: editorSection },
          { value: 'audit', label: t.audio.tabAuditExport, content: auditExportSection },
        ]}
      />
      <DraftHistoryDrawer
        open={historyOpen}
        onOpenChange={setHistoryOpen}
        entries={historyEntries}
        onRestore={restoreHistoryEntry}
      />
    </>
  )
}
