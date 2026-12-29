import { formatApiError } from '@/api/formatError'
import { useState } from 'react'
import { useLocation, useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AppErrorFeedback,
  AppSelect,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  EmptyState,
  Input,
  NumberScrubberInput,
} from '@gewuyou/gkit-ui'
import { Code2, Plus, Type } from 'lucide-react'
import {
  createSampleTypography,
  getTypography,
  listTypography,
  saveTypography,
  type TypographySpec,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { AssetCrudActions } from '@/components/AssetCrudActions'
import { RawJsonSpecModal } from '@/components/RawJsonSpecModal'
import { LabDraftToolbar } from '@/components/layout/LabDraftToolbar'
import { DraftHistoryDrawer } from '@/components/layout/StudioDrawers'
import { StudioLabShell } from '@/components/layout/StudioLabShell'
import { useSpecDraft } from '@/components/useSpecDraft'
import { useI18n } from '@/locales'
import { TypographyAuditPanel } from './TypographyAuditPanel'
import { TypographySubsetPanel } from './TypographySubsetPanel'
import { TypographyPreviewCanvas } from './preview/TypographyPreviewCanvas'

export function TypographyLabPage() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const location = useLocation()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)
  const { slug = '', typographyId = '' } = useParams<{ slug: string; typographyId?: string }>()

  const [activeLocale, setActiveLocale] = useState('en')
  const [historyOpen, setHistoryOpen] = useState(false)
  const [rawJsonOpen, setRawJsonOpen] = useState(false)
  const [mobileTab, setMobileTab] = useState('strings')
  const [compactTab, setCompactTab] = useState('strings')
  const [wideTab, setWideTab] = useState('audit')

  const listQuery = useQuery({
    queryKey: ['typography-list', slug],
    queryFn: ({ signal }) => listTypography(slug, signal),
    enabled: Boolean(slug),
  })

  const items = listQuery.data?.typography ?? []
  const activeId = typographyId || items[0]?.id || ''

  const detailQuery = useQuery({
    queryKey: ['typography', slug, activeId],
    queryFn: ({ signal }) => getTypography(slug, activeId, signal),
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
  } = useSpecDraft<TypographySpec>({
    workspaceSlug: slug,
    specId: detailQuery.data?.spec.id ?? activeId,
    sourceSpec: detailQuery.data?.spec,
    tabPath: location.pathname,
    onSave: (spec) => saveMutation.mutate(spec),
    onSync: (cloned) => {
      setActiveLocale((prev) =>
        cloned.locales.some((l) => l.locale === prev) ? prev : (cloned.locales[0]?.locale ?? 'en'),
      )
    },
    onClear: () => setActiveLocale('en'),
  })

  const sampleMutation = useMutation({
    mutationFn: () => createSampleTypography(slug),
    onSuccess: (created) => {
      showToast('success', t.p2.typography.savedToast)
      void queryClient.invalidateQueries({ queryKey: ['typography-list', slug] })
      navigate(`/w/${encodeURIComponent(slug)}/typography/${encodeURIComponent(created.spec.id)}`)
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const saveMutation = useMutation({
    mutationFn: (nextSpec: TypographySpec) => saveTypography(slug, activeId, nextSpec),
    onSuccess: (updated) => {
      syncSaved(updated.spec, updated.spec.id)
      showToast('success', t.p2.typography.savedToast)
      void queryClient.invalidateQueries({ queryKey: ['typography-list', slug] })
      void queryClient.invalidateQueries({ queryKey: ['typography', slug, activeId] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const updateLocaleString = (locale: string, key: string, value: string) => {
    mutateSpec(
      (prev) => ({
        ...prev,
        locales: prev.locales.map((l) =>
          l.locale === locale ? { ...l, strings: { ...l.strings, [key]: value } } : l,
        ),
      }),
      { label: `${locale}:${key}` },
    )
  }

  const detail = detailQuery.data
  const currentLocaleObj =
    draft?.locales.find((l) => l.locale === activeLocale) ?? draft?.locales[0]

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

  const sidebar = draft ? (
    <Card>
      <CardHeader>
        <CardTitle>{t.p2.typography.tabStrings}</CardTitle>
      </CardHeader>
      <CardContent className="space-y-3 text-xs">
        <div className="space-y-1">
          <span className="text-[11px] font-medium text-[var(--app-fg-muted)]">
            {t.p2.typography.localeSelect}
          </span>
          <AppSelect
            layout="field"
            value={currentLocaleObj?.locale ?? activeLocale}
            onValueChange={setActiveLocale}
            ariaLabel={t.p2.typography.localeSelect}
            options={draft.locales.map((l) => ({
              value: l.locale,
              label: l.label ? `${l.label} (${l.locale})` : l.locale,
            }))}
          />
        </div>

        <div className="grid grid-cols-2 gap-2">
          <NumberScrubberInput
            label={t.p2.typography.boxW}
            min={80}
            max={800}
            step={10}
            value={draft.boxBudgetWidthPx}
            ariaLabel={t.p2.typography.boxWidthLabel}
            onChange={(v) =>
              mutateSpec((p) => ({ ...p, boxBudgetWidthPx: Math.max(80, Math.round(v)) }), {
                label: 'Box Width',
              })
            }
          />
          <NumberScrubberInput
            label={t.p2.typography.linesShort}
            min={1}
            max={10}
            step={1}
            value={draft.boxBudgetLines}
            ariaLabel={t.p2.typography.boxLinesLabel}
            onChange={(v) =>
              mutateSpec((p) => ({ ...p, boxBudgetLines: Math.max(1, Math.round(v)) }), {
                label: 'Box Lines',
              })
            }
          />
          <NumberScrubberInput
            label={t.p2.typography.sizeShort}
            min={8}
            max={64}
            step={1}
            value={draft.baseSizePx}
            ariaLabel={t.p2.typography.baseSizeLabel}
            onChange={(v) =>
              mutateSpec((p) => ({ ...p, baseSizePx: Math.max(8, Math.round(v)) }), {
                label: 'Font Size',
              })
            }
          />
          <NumberScrubberInput
            label={t.p2.typography.lhShort}
            min={1}
            max={2.5}
            step={0.05}
            value={draft.lineHeight}
            ariaLabel={t.p2.typography.lineHeightLabel}
            onChange={(v) =>
              mutateSpec((p) => ({ ...p, lineHeight: Math.max(1, Number(v.toFixed(2))) }), {
                label: 'Line Height',
              })
            }
          />
        </div>

        {currentLocaleObj ? (
          <div className="space-y-2 border-t border-[var(--app-border)] pt-2.5">
            {Object.entries(currentLocaleObj.strings).map(([k, val]) => (
              <div key={k} className="space-y-1">
                <span className="font-mono text-[10px] text-[var(--app-fg-muted)]">{k}</span>
                <Input
                  value={val}
                  dir={currentLocaleObj.rtl ? 'rtl' : 'ltr'}
                  aria-label={`${currentLocaleObj.locale} ${k}`}
                  onChange={(e) => updateLocaleString(currentLocaleObj.locale, k, e.target.value)}
                  className="h-8 text-xs"
                />
              </div>
            ))}
          </div>
        ) : null}
      </CardContent>
    </Card>
  ) : null

  const auditPanel = detail ? (
    <TypographyAuditPanel
      workspaceSlug={slug}
      typographyId={detail.spec.id}
      audit={detail.audit}
      feedback={detail.feedback}
    />
  ) : null

  const subsetPanel =
    draft && detail ? (
      <TypographySubsetPanel
        workspaceSlug={slug}
        typographyId={detail.spec.id}
        spec={draft}
        onMutateSpec={(updater, label) => mutateSpec(updater, { label })}
        onSyncServerSpec={(nextSpec) => syncSaved(nextSpec, nextSpec.id)}
      />
    ) : null

  const stage =
    draft && detail ? (
      <TypographyPreviewCanvas
        spec={draft}
        audit={detail.audit}
        activeLocale={currentLocaleObj?.locale ?? activeLocale}
      />
    ) : null

  return (
    <>
      <StudioLabShell
        title={t.p2.typography.title}
        icon={Type}
        storageKey="gforge-typography-lab"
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
                navigate(`/w/${encodeURIComponent(slug)}/typography/${encodeURIComponent(id)}`)
              }
              ariaLabel={t.p2.typography.selectLabel}
              options={items.map((it) => ({ value: it.id, label: `${it.name} (${it.id})` }))}
            />
          ) : null
        }
        headerActions={
          <div className="flex items-center gap-1.5">
            {draft ? (
              <Button size="sm" variant="secondary" onClick={() => setRawJsonOpen(true)}>
                <Code2 className="h-3.5 w-3.5" />
                {t.wave3.rawJsonButton}
              </Button>
            ) : null}
            {activeId ? (
              <AssetCrudActions
                workspaceSlug={slug}
                domain="typography"
                assetId={activeId}
                assetName={draft?.name}
                invalidateKeys={[
                  ['typography-list', slug],
                  ['typography', slug, activeId],
                ]}
                onRenamed={(newId) =>
                  navigate(`/w/${encodeURIComponent(slug)}/typography/${encodeURIComponent(newId)}`)
                }
                onDuplicated={(newId) =>
                  navigate(`/w/${encodeURIComponent(slug)}/typography/${encodeURIComponent(newId)}`)
                }
                onDeleted={() => navigate(`/w/${encodeURIComponent(slug)}/typography`)}
              />
            ) : null}
            <Button
              size="sm"
              variant="secondary"
              disabled={sampleMutation.isPending}
              onClick={() => sampleMutation.mutate()}
            >
              <Plus className="h-3.5 w-3.5" />
              {sampleMutation.isPending
                ? t.p2.typography.creatingSample
                : t.p2.typography.newSample}
            </Button>
          </div>
        }
        emptyState={
          <EmptyState
            title={t.p2.typography.emptyTitle}
            description={t.p2.typography.emptyDesc}
            action={
              <Button
                variant="default"
                disabled={sampleMutation.isPending}
                onClick={() => sampleMutation.mutate()}
              >
                <Plus className="h-4 w-4" />
                {sampleMutation.isPending
                  ? t.p2.typography.creatingSample
                  : t.p2.typography.newSample}
              </Button>
            }
          />
        }
        sidebar={sidebar}
        stage={stage}
        toolbar={toolbar}
        wideTabs={[
          { value: 'audit', label: t.p2.typography.tabAudit, content: auditPanel },
          { value: 'subset', label: t.wave4.typoSubsetTab, content: subsetPanel },
        ]}
        wideTabValue={wideTab}
        onWideTabChange={setWideTab}
        compactTabs={[
          { value: 'strings', label: t.p2.typography.tabStrings, content: sidebar },
          { value: 'audit', label: t.p2.typography.tabAudit, content: auditPanel },
          { value: 'subset', label: t.wave4.typoSubsetTab, content: subsetPanel },
        ]}
        compactTabValue={compactTab}
        onCompactTabChange={setCompactTab}
        mobileTabs={[
          { value: 'strings', label: t.p2.typography.tabStrings, content: sidebar },
          { value: 'audit', label: t.p2.typography.tabAudit, content: auditPanel },
          { value: 'subset', label: t.wave4.typoSubsetTab, content: subsetPanel },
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
