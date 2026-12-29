import { useRef, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import {
  AppSelect,
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  Input,
  Switch,
} from '@gewuyou/gkit-ui'
import { CheckCircle2, FileSpreadsheet, Layers, Plus, Sparkles, Trash2, Upload } from 'lucide-react'
import {
  importTypographyL10n,
  subsetTypography,
  type TypographyAtlasMode,
  type TypographySpec,
  type TypographySubsetPlan,
} from '@/api/client'
import { formatApiError } from '@/api/formatError'
import { useAppStore } from '@/app/store'
import { useI18n } from '@/locales'

export interface TypographySubsetPanelProps {
  workspaceSlug: string
  typographyId: string
  spec: TypographySpec
  onMutateSpec: (updater: (prev: TypographySpec) => TypographySpec, label: string) => void
  onSyncServerSpec: (spec: TypographySpec) => void
}

const ATLAS_MODES: readonly TypographyAtlasMode[] = ['sdf', 'msdf', 'mtsdf'] as const
const ATLAS_SIZES = ['512', '1024', '2048', '4096'] as const

export function TypographySubsetPanel({
  workspaceSlug,
  typographyId,
  spec,
  onMutateSpec,
  onSyncServerSpec,
}: TypographySubsetPanelProps) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)
  const fileInputRef = useRef<HTMLInputElement | null>(null)

  const [l10nPath, setL10nPath] = useState('')
  const [replaceKeys, setReplaceKeys] = useState(false)
  const [newFallbackPath, setNewFallbackPath] = useState('')
  const [subsetPlan, setSubsetPlan] = useState<TypographySubsetPlan | null>(null)

  const atlasMode: TypographyAtlasMode = spec.atlasMode ?? 'msdf'
  const multiPage = Boolean(spec.multiPage)
  const maxAtlasSize = spec.maxAtlasSize ?? 1024
  const fallbackFonts = spec.fallbackFontPaths ?? []

  const importMutation = useMutation({
    mutationFn: (payload: { path?: string; filename?: string; rawText?: string }) =>
      importTypographyL10n(workspaceSlug, typographyId, {
        ...payload,
        replace: replaceKeys,
      }),
    onSuccess: (res) => {
      onSyncServerSpec(res.detail.spec)
      showToast(
        'success',
        t.wave4.typoL10nImportedToast
          .replace('{keys}', String(res.importedKeys))
          .replace('{locales}', String(res.importedLocales)),
      )
      setL10nPath('')
      void queryClient.invalidateQueries({ queryKey: ['typography', workspaceSlug, typographyId] })
      void queryClient.invalidateQueries({ queryKey: ['typography-list', workspaceSlug] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const subsetMutation = useMutation({
    mutationFn: (apply: boolean) =>
      subsetTypography(workspaceSlug, typographyId, {
        apply,
        atlasMode,
        multiPage,
        maxAtlasSize,
      }),
    onSuccess: (res, apply) => {
      setSubsetPlan(res.plan)
      if (apply && res.detail?.spec) {
        onSyncServerSpec(res.detail.spec)
        showToast('success', t.wave4.typoSubsetAppliedToast)
        void queryClient.invalidateQueries({
          queryKey: ['typography', workspaceSlug, typographyId],
        })
        void queryClient.invalidateQueries({ queryKey: ['typography-list', workspaceSlug] })
      }
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const handleFileChange: React.ChangeEventHandler<HTMLInputElement> = async (event) => {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (!file) return
    try {
      const rawText = await file.text()
      importMutation.mutate({ filename: file.name, rawText })
    } catch (err) {
      showToast('error', formatApiError(err, t.app.unknownError))
    }
  }

  const handleAddFallback = () => {
    const trimmed = newFallbackPath.trim()
    if (!trimmed) return
    if (fallbackFonts.includes(trimmed)) {
      setNewFallbackPath('')
      return
    }
    onMutateSpec(
      (prev) => ({
        ...prev,
        fallbackFontPaths: [...(prev.fallbackFontPaths ?? []), trimmed],
      }),
      'Add fallback font',
    )
    setNewFallbackPath('')
  }

  return (
    <div className="space-y-4" data-testid="typography-subset-panel">
      {/* 1. Localization Table Import */}
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <FileSpreadsheet className="h-4 w-4 text-[var(--app-primary)]" />
            <CardTitle>{t.wave4.typoL10nTitle}</CardTitle>
          </div>
        </CardHeader>
        <CardContent className="space-y-3 text-xs">
          <input
            ref={fileInputRef}
            type="file"
            accept=".csv,.json,text/csv,application/json"
            aria-label={t.wave4.typoL10nFilePick}
            onChange={handleFileChange}
            className="hidden"
          />
          <Button
            size="sm"
            variant="secondary"
            data-action-layout="block"
            className="w-full"
            disabled={importMutation.isPending}
            onClick={() => fileInputRef.current?.click()}
          >
            <Upload className="h-3.5 w-3.5" />
            {importMutation.isPending ? t.wave4.typoL10nImporting : t.wave4.typoL10nFilePick}
          </Button>

          <div className="space-y-1">
            <span className="text-[11px] text-[var(--app-fg-muted)]">
              {t.wave4.typoL10nPathLabel}
            </span>
            <div className="flex items-center gap-1.5">
              <Input
                value={l10nPath}
                onChange={(e) => setL10nPath(e.target.value)}
                placeholder={t.wave4.typoL10nPathPlaceholder}
                aria-label={t.wave4.typoL10nPathLabel}
                className="h-8 flex-1 font-mono text-xs"
              />
              <Button
                size="sm"
                variant="secondary"
                disabled={!l10nPath.trim() || importMutation.isPending}
                onClick={() => importMutation.mutate({ path: l10nPath.trim() })}
              >
                {t.wave4.typoL10nImportPath}
              </Button>
            </div>
          </div>

          <label className="flex cursor-pointer items-center justify-between gap-2 pt-1 text-[11px] text-[var(--app-fg-muted)]">
            <span>{t.wave4.typoL10nReplaceLabel}</span>
            <Switch
              checked={replaceKeys}
              onCheckedChange={setReplaceKeys}
              aria-label={t.wave4.typoL10nReplaceLabel}
            />
          </label>
        </CardContent>
      </Card>

      {/* 2. Atlas Mode, Multi-Page & Fallback Fonts */}
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <Layers className="h-4 w-4 text-[var(--app-primary)]" />
            <CardTitle>{t.wave4.typoAtlasTitle}</CardTitle>
          </div>
        </CardHeader>
        <CardContent className="space-y-3 text-xs">
          <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
            <div className="space-y-1">
              <span className="text-[11px] text-[var(--app-fg-muted)]">
                {t.wave4.typoAtlasModeLabel}
              </span>
              <AppSelect
                layout="field"
                value={atlasMode}
                ariaLabel={t.wave4.typoAtlasModeLabel}
                onValueChange={(val) =>
                  onMutateSpec(
                    (prev) => ({ ...prev, atlasMode: val as TypographyAtlasMode }),
                    'Atlas mode',
                  )
                }
                options={ATLAS_MODES.map((mode) => ({
                  value: mode,
                  label: t.wave4.typoAtlasModes[mode],
                }))}
              />
            </div>

            <div className="space-y-1">
              <span className="text-[11px] text-[var(--app-fg-muted)]">
                {t.wave4.typoMaxAtlasSizeLabel}
              </span>
              <AppSelect
                layout="field"
                value={String(maxAtlasSize)}
                ariaLabel={t.wave4.typoMaxAtlasSizeLabel}
                onValueChange={(val) =>
                  onMutateSpec((prev) => ({ ...prev, maxAtlasSize: Number(val) }), 'Max atlas size')
                }
                options={ATLAS_SIZES.map((sz) => ({
                  value: sz,
                  label: `${sz} × ${sz}`,
                }))}
              />
            </div>
          </div>

          <label className="flex cursor-pointer items-center justify-between gap-2 text-[11px] text-[var(--app-fg-muted)]">
            <span>{t.wave4.typoMultiPageLabel}</span>
            <Switch
              checked={multiPage}
              onCheckedChange={(checked) =>
                onMutateSpec((prev) => ({ ...prev, multiPage: checked }), 'Multi-page atlas')
              }
              aria-label={t.wave4.typoMultiPageLabel}
            />
          </label>

          {/* Fallback Font Paths Editor */}
          <div className="space-y-1.5 border-t border-[var(--app-border)] pt-2.5">
            <span className="text-[11px] font-medium text-[var(--app-fg-muted)]">
              {t.wave4.typoFallbackFontsLabel}
            </span>
            {fallbackFonts.map((fontPath, idx) => (
              <div
                key={`${fontPath}-${idx}`}
                className="flex items-center justify-between gap-2 rounded border border-[var(--app-border)] bg-[var(--app-surface-muted)] px-2 py-1 font-mono text-[10px]"
              >
                <span className="truncate text-[var(--app-fg)]">{fontPath}</span>
                <Button
                  size="iconSm"
                  variant="ghost"
                  aria-label={t.app.delete}
                  onClick={() =>
                    onMutateSpec(
                      (prev) => ({
                        ...prev,
                        fallbackFontPaths: (prev.fallbackFontPaths ?? []).filter(
                          (_, i) => i !== idx,
                        ),
                      }),
                      'Remove fallback font',
                    )
                  }
                >
                  <Trash2 className="h-3 w-3 text-[var(--app-danger)]" />
                </Button>
              </div>
            ))}
            <div className="flex items-center gap-1.5">
              <Input
                value={newFallbackPath}
                onChange={(e) => setNewFallbackPath(e.target.value)}
                placeholder={t.wave4.typoFallbackPlaceholder}
                aria-label={t.wave4.typoFallbackFontsLabel}
                className="h-8 flex-1 font-mono text-xs"
              />
              <Button
                size="sm"
                variant="secondary"
                disabled={!newFallbackPath.trim()}
                onClick={handleAddFallback}
              >
                <Plus className="h-3.5 w-3.5" />
                {t.wave4.typoAddFallback}
              </Button>
            </div>
          </div>
        </CardContent>
      </Card>

      {/* 3. Font Subsetting & Coverage Breakdown */}
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <Sparkles className="h-4 w-4 text-[var(--app-primary)]" />
            <CardTitle>{t.wave4.typoSubsetTitle}</CardTitle>
          </div>
        </CardHeader>
        <CardContent className="space-y-3 text-xs">
          <div className="flex flex-wrap items-center gap-2">
            <Button
              size="sm"
              variant="secondary"
              disabled={subsetMutation.isPending}
              onClick={() => subsetMutation.mutate(false)}
            >
              <Sparkles className="h-3.5 w-3.5" />
              {subsetMutation.isPending ? t.wave4.typoComputingSubset : t.wave4.typoComputeSubset}
            </Button>
            {subsetPlan ? (
              <Button
                size="sm"
                variant="default"
                disabled={subsetMutation.isPending}
                onClick={() => subsetMutation.mutate(true)}
              >
                <CheckCircle2 className="h-3.5 w-3.5" />
                {subsetMutation.isPending ? t.wave4.typoApplyingSubset : t.wave4.typoApplySubset}
              </Button>
            ) : null}
          </div>

          {subsetPlan ? (
            <div
              className="space-y-2.5 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2.5"
              data-testid="typography-subset-results"
            >
              <div className="flex flex-wrap items-center gap-1.5 font-mono text-[10px]">
                <Badge variant="info">
                  {t.wave4.typoSubsetRunesCount
                    .replace('{subset}', String(subsetPlan.subsetGlyphCount))
                    .replace('{total}', String(subsetPlan.totalFontGlyphs))}
                </Badge>
                <Badge variant="success">
                  {t.wave4.typoSubsetReduction.replace('{pct}', subsetPlan.reductionPct.toFixed(1))}
                </Badge>
                <Badge variant="neutral">
                  {t.wave4.typoSubsetRanges.replace(
                    '{count}',
                    String(subsetPlan.unicodeRanges.length),
                  )}
                </Badge>
              </div>

              {subsetPlan.coveredByFont.length > 0 ? (
                <div className="space-y-1">
                  <div className="text-[11px] font-semibold text-[var(--app-fg)]">
                    {t.wave4.typoSubsetFontCoverage}
                  </div>
                  {subsetPlan.coveredByFont.map((bucket) => (
                    <div
                      key={bucket.fontIndex}
                      className="flex items-center justify-between gap-2 rounded border border-[var(--app-border)] bg-[var(--app-surface)] px-2 py-1 font-mono text-[10px]"
                    >
                      <span className="truncate text-[var(--app-fg)]">
                        #{bucket.fontIndex} {bucket.fontLabel || spec.fontFamily}
                      </span>
                      <Badge variant="neutral">{bucket.glyphCount}</Badge>
                    </div>
                  ))}
                </div>
              ) : null}

              {(subsetPlan.missingRunes?.length ?? 0) > 0 ? (
                <div className="space-y-1">
                  <div className="font-semibold text-[var(--app-warning)]">
                    {t.wave4.typoSubsetMissingRunes.replace(
                      '{count}',
                      String(subsetPlan.missingRunes?.length ?? 0),
                    )}
                  </div>
                  <div className="break-all rounded border border-[var(--app-warning-border)] bg-[var(--app-warning-soft)] p-1.5 font-mono text-[11px] text-[var(--app-warning)]">
                    {(subsetPlan.missingRunes ?? []).slice(0, 64).join(' ')}
                  </div>
                </div>
              ) : null}
            </div>
          ) : null}
        </CardContent>
      </Card>
    </div>
  )
}
