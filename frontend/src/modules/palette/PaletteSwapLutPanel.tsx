import { useEffect, useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AppIdentifier,
  AppSelect,
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  Input,
  NumberScrubberInput,
  Switch,
} from '@gewuyou/gkit-ui'
import { getMediaBackdropStyle, MediaViewportCanvas } from '@gewuyou/gkit-ui/media'
import { ExternalLink, Layers, Plus, Sparkles, Trash2 } from 'lucide-react'
import {
  generatePaletteSwapLut,
  listSprites,
  type BiomeThemeSpec,
  type GeneratePaletteSwapLutResponse,
  type PaletteSwapSkinSpec,
} from '@/api/client'
import { formatApiError } from '@/api/formatError'
import { nextSequentialId } from '@/app/slugHelper'
import { useAppStore } from '@/app/store'
import { useI18n } from '@/locales'

export interface PaletteSwapLutPanelProps {
  workspaceSlug: string
  spec: BiomeThemeSpec
}

interface EditableSkin {
  id: string
  name: string
  biomeId?: string
  hueShiftDeg: number
  satMult: number
  lightShift: number
  remapText: string
}

const CUSTOM_PATH_VALUE = '__custom__'

function parseRemapPairs(text: string): Record<string, string> | undefined {
  const out: Record<string, string> = {}
  for (const part of text.split(/[,\n]+/)) {
    const [from, to] = part.split('=').map((s) => s.trim())
    if (from && to) out[from] = to
  }
  return Object.keys(out).length > 0 ? out : undefined
}

export function PaletteSwapLutPanel({ workspaceSlug, spec }: PaletteSwapLutPanelProps) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)

  const [sourceChoice, setSourceChoice] = useState<string>(CUSTOM_PATH_VALUE)
  const [customPath, setCustomPath] = useState('')
  const [maxColors, setMaxColors] = useState(64)
  const [includeShaders, setIncludeShaders] = useState(true)
  const [bakePreviews, setBakePreviews] = useState(true)
  const [skins, setSkins] = useState<EditableSkin[]>([])
  const [result, setResult] = useState<GeneratePaletteSwapLutResponse | null>(null)
  const [activeSkinId, setActiveSkinId] = useState('')

  const spritesQuery = useQuery({
    queryKey: ['sprites', workspaceSlug],
    queryFn: ({ signal }) => listSprites(workspaceSlug, signal),
    enabled: Boolean(workspaceSlug),
    retry: false,
  })

  const sprites = useMemo(() => spritesQuery.data?.sprites ?? [], [spritesQuery.data?.sprites])

  useEffect(() => {
    setSkins(
      spec.biomes.map((b) => ({
        id: b.id,
        name: b.name,
        biomeId: b.id,
        hueShiftDeg: 0,
        satMult: 1,
        lightShift: 0,
        remapText: '',
      })),
    )
    setResult(null)
    setActiveSkinId('')
  }, [spec.id, spec.biomes])

  useEffect(() => {
    if (sprites.length > 0 && sourceChoice === CUSTOM_PATH_VALUE && !customPath) {
      setSourceChoice(sprites[0].id)
    }
  }, [sprites, sourceChoice, customPath])

  const generateMutation = useMutation({
    mutationFn: () => {
      const skinSpecs: PaletteSwapSkinSpec[] = skins.map((s) => ({
        id: s.id,
        name: s.name || s.id,
        biomeId: s.biomeId || undefined,
        hueShiftDeg: s.hueShiftDeg || undefined,
        satMult: s.satMult !== 1 ? s.satMult : undefined,
        lightShift: s.lightShift || undefined,
        remap: parseRemapPairs(s.remapText),
      }))
      return generatePaletteSwapLut(workspaceSlug, spec.id, {
        spriteId: sourceChoice !== CUSTOM_PATH_VALUE ? sourceChoice : undefined,
        inputPath: sourceChoice === CUSTOM_PATH_VALUE ? customPath.trim() : undefined,
        maxColors,
        skins: skinSpecs.length > 0 ? skinSpecs : undefined,
        includeShaders,
        bakePreviews,
        createDelivery: true,
      })
    },
    onSuccess: (res) => {
      setResult(res)
      setActiveSkinId(res.manifest.rows[0]?.id ?? '')
      showToast(
        'success',
        t.wave4.swapLutGeneratedToast
          .replace('{colors}', String(res.manifest.colorCount))
          .replace('{skins}', String(res.manifest.skinCount)),
      )
      void queryClient.invalidateQueries({ queryKey: ['deliveries'] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const handleAddCustomSkin = () => {
    const nextId = nextSequentialId(
      'skin',
      skins.map((s) => s.id),
    )
    setSkins((prev) => [
      ...prev,
      {
        id: nextId,
        name: nextId,
        hueShiftDeg: 35,
        satMult: 1.05,
        lightShift: 0,
        remapText: '',
      },
    ])
  }

  const updateSkin = (id: string, patch: Partial<EditableSkin>) => {
    setSkins((prev) => prev.map((s) => (s.id === id ? { ...s, ...patch } : s)))
  }

  const activeRow =
    result?.manifest.rows.find((r) => r.id === activeSkinId) ?? result?.manifest.rows[0]
  const activeBakedPreview = result?.skinPreviews?.find((p) => p.skinId === activeRow?.id)
  const canGenerate =
    sourceChoice !== CUSTOM_PATH_VALUE ? Boolean(sourceChoice) : Boolean(customPath.trim())

  return (
    <div className="space-y-4" data-testid="palette-swap-lut-panel">
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <Layers className="h-4 w-4 text-[var(--app-primary)]" />
            <CardTitle>{t.wave4.swapLutTitle}</CardTitle>
          </div>
        </CardHeader>
        <CardContent className="space-y-3 text-xs">
          <div className="space-y-1">
            <span className="text-[11px] text-[var(--app-fg-muted)]">
              {t.wave4.swapLutSpriteLabel}
            </span>
            <AppSelect
              layout="field"
              value={sourceChoice}
              onValueChange={setSourceChoice}
              ariaLabel={t.wave4.swapLutSpriteLabel}
              options={[
                ...sprites.map((sp) => ({ value: sp.id, label: `${sp.id} (${sp.filePath})` })),
                { value: CUSTOM_PATH_VALUE, label: t.wave4.swapLutCustomPathOption },
              ]}
            />
          </div>

          {sourceChoice === CUSTOM_PATH_VALUE ? (
            <div className="space-y-1">
              <span className="text-[11px] text-[var(--app-fg-muted)]">
                {t.wave4.swapLutCustomPathLabel}
              </span>
              <Input
                value={customPath}
                onChange={(e) => setCustomPath(e.target.value)}
                placeholder={t.wave4.swapLutCustomPathPlaceholder}
                aria-label={t.wave4.swapLutCustomPathLabel}
                className="h-8 font-mono text-xs"
              />
            </div>
          ) : null}

          <NumberScrubberInput
            label={t.wave4.swapLutMaxColorsLabel}
            ariaLabel={t.wave4.swapLutMaxColorsLabel}
            min={2}
            max={256}
            step={4}
            value={maxColors}
            onChange={(v) => setMaxColors(Math.min(256, Math.max(2, Math.round(v))))}
          />

          {/* Biome & Custom Skins */}
          <div className="space-y-2 border-t border-[var(--app-border)] pt-2.5">
            <div className="flex items-center justify-between gap-2">
              <span className="font-semibold text-[var(--app-fg)]">
                {t.wave4.swapLutSkinsTitle} ({skins.length})
              </span>
              <Button size="sm" variant="secondary" onClick={handleAddCustomSkin}>
                <Plus className="h-3.5 w-3.5" />
                {t.wave4.swapLutAddCustomSkin}
              </Button>
            </div>
            <div className="space-y-2">
              {skins.map((skin) => (
                <div
                  key={skin.id}
                  className="space-y-2 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2"
                >
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex items-center gap-1.5">
                      <span className="font-mono font-semibold text-[var(--app-fg)]">
                        {skin.name}
                      </span>
                      {skin.biomeId ? (
                        <Badge variant="info" className="font-mono text-[9px]">
                          {skin.biomeId}
                        </Badge>
                      ) : null}
                    </div>
                    <Button
                      size="iconSm"
                      variant="ghost"
                      aria-label={t.app.delete}
                      onClick={() => setSkins((prev) => prev.filter((s) => s.id !== skin.id))}
                    >
                      <Trash2 className="h-3 w-3 text-[var(--app-danger)]" />
                    </Button>
                  </div>
                  <div className="grid grid-cols-3 gap-1.5">
                    <NumberScrubberInput
                      label={t.wave4.swapLutHueShift}
                      ariaLabel={`${skin.id} ${t.wave4.swapLutHueShift}`}
                      min={-180}
                      max={180}
                      step={5}
                      value={skin.hueShiftDeg}
                      onChange={(v) => updateSkin(skin.id, { hueShiftDeg: Math.round(v) })}
                    />
                    <NumberScrubberInput
                      label={t.wave4.swapLutSatMult}
                      ariaLabel={`${skin.id} ${t.wave4.swapLutSatMult}`}
                      min={0}
                      max={2}
                      step={0.05}
                      value={skin.satMult}
                      onChange={(v) => updateSkin(skin.id, { satMult: Number(v.toFixed(2)) })}
                    />
                    <NumberScrubberInput
                      label={t.wave4.swapLutLightShift}
                      ariaLabel={`${skin.id} ${t.wave4.swapLutLightShift}`}
                      min={-0.5}
                      max={0.5}
                      step={0.02}
                      value={skin.lightShift}
                      onChange={(v) => updateSkin(skin.id, { lightShift: Number(v.toFixed(2)) })}
                    />
                  </div>
                  <Input
                    value={skin.remapText}
                    onChange={(e) => updateSkin(skin.id, { remapText: e.target.value })}
                    placeholder={t.wave4.swapLutRemapLabel}
                    aria-label={`${skin.id} ${t.wave4.swapLutRemapLabel}`}
                    className="h-7 font-mono text-[10px]"
                  />
                </div>
              ))}
            </div>
          </div>

          <div className="space-y-2 border-t border-[var(--app-border)] pt-2.5">
            <label className="flex cursor-pointer items-center justify-between gap-2 text-[11px] text-[var(--app-fg-muted)]">
              <span>{t.wave4.swapLutIncludeShaders}</span>
              <Switch
                checked={includeShaders}
                onCheckedChange={setIncludeShaders}
                aria-label={t.wave4.swapLutIncludeShaders}
              />
            </label>
            <label className="flex cursor-pointer items-center justify-between gap-2 text-[11px] text-[var(--app-fg-muted)]">
              <span>{t.wave4.swapLutBakePreviews}</span>
              <Switch
                checked={bakePreviews}
                onCheckedChange={setBakePreviews}
                aria-label={t.wave4.swapLutBakePreviews}
              />
            </label>
          </div>

          <Button
            variant="default"
            data-action-layout="block"
            className="w-full"
            disabled={!canGenerate || generateMutation.isPending}
            onClick={() => generateMutation.mutate()}
          >
            <Sparkles className="h-3.5 w-3.5" />
            {generateMutation.isPending ? t.wave4.swapLutGenerating : t.wave4.swapLutGenerate}
          </Button>
        </CardContent>
      </Card>

      {/* Generated Swap LUT Previews & Artifacts */}
      {result ? (
        <Card data-testid="palette-swap-lut-results">
          <CardHeader className="flex-wrap">
            <CardTitle>{t.wave4.swapLutLivePreviewTitle}</CardTitle>
            <Badge variant="info" className="font-mono text-[10px]">
              {result.manifest.lutWidth}×{result.manifest.lutHeight} · {result.manifest.colorCount}c
            </Badge>
          </CardHeader>
          <CardContent className="space-y-3 text-xs">
            {/* Indexed Source + LUT Strip */}
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
              {result.indexedPreviewUrl ? (
                <div className="space-y-1">
                  <div className="text-[10px] font-medium text-[var(--app-fg-muted)]">
                    {t.wave4.swapLutIndexedTitle}
                  </div>
                  <div
                    className="flex h-24 items-center justify-center rounded border border-[var(--app-border)] p-1.5"
                    style={getMediaBackdropStyle('checker')}
                  >
                    <img
                      src={result.indexedPreviewUrl}
                      alt={t.wave4.swapLutIndexedTitle}
                      className="max-h-full max-w-full object-contain [image-rendering:pixelated]"
                    />
                  </div>
                </div>
              ) : null}

              {result.lutPreviewUrl ? (
                <div className="space-y-1">
                  <div className="text-[10px] font-medium text-[var(--app-fg-muted)]">
                    {t.wave4.swapLutStripTitle}
                  </div>
                  <div
                    className="flex h-24 items-center justify-center rounded border border-[var(--app-border)] p-1.5"
                    style={getMediaBackdropStyle('checker')}
                  >
                    <img
                      src={result.lutPreviewUrl}
                      alt={t.wave4.swapLutStripTitle}
                      className="max-h-full w-full object-contain [image-rendering:pixelated]"
                    />
                  </div>
                </div>
              ) : null}
            </div>

            {/* Interactive Skin Switcher */}
            <div className="flex flex-wrap gap-1.5">
              {result.manifest.rows.map((row) => (
                <Button
                  key={row.id}
                  size="sm"
                  variant={activeRow?.id === row.id ? 'default' : 'secondary'}
                  onClick={() => setActiveSkinId(row.id)}
                >
                  {row.name}
                </Button>
              ))}
            </div>

            {activeRow ? (
              <div className="space-y-2">
                <div className="flex flex-wrap gap-1">
                  {activeRow.colors.slice(0, 24).map((hex, idx) => (
                    <span
                      key={`${activeRow.id}-${idx}`}
                      className="h-4 w-4 rounded-xs border border-[var(--app-border)]"
                      style={{ backgroundColor: hex }}
                    />
                  ))}
                </div>
                <MediaViewportCanvas
                  backdrop="checker"
                  defaultPixelated
                  height={180}
                  ariaLabel={activeRow.name}
                >
                  {activeBakedPreview ? (
                    <img
                      src={activeBakedPreview.previewUrl}
                      alt={activeBakedPreview.name}
                      className="block"
                    />
                  ) : (
                    <span className="px-3 text-center text-[11px] text-[var(--app-fg-muted)]">
                      {t.wave4.swapLutNoBakedHint}
                    </span>
                  )}
                </MediaViewportCanvas>
              </div>
            ) : null}

            {/* Artifacts & Provenance */}
            <div className="space-y-1.5 border-t border-[var(--app-border)] pt-2.5">
              <div className="flex items-center justify-between gap-2">
                <span className="font-semibold text-[var(--app-fg)]">
                  {t.wave4.swapLutArtifactsTitle} ({result.artifacts.length})
                </span>
                {result.delivery ? (
                  <a
                    href={result.delivery.studioUrl}
                    target="_blank"
                    rel="noreferrer"
                    className="inline-flex items-center gap-1 font-medium text-[var(--app-primary-text)] hover:underline"
                  >
                    <ExternalLink className="h-3 w-3" />
                    {t.palette.exportDeliveryLink}
                  </a>
                ) : null}
              </div>
              {result.provenancePath ? (
                <div className="truncate font-mono text-[10px] text-[var(--app-fg-muted)]">
                  {result.provenancePath}
                </div>
              ) : null}
              {result.artifacts.map((art) => (
                <div
                  key={`${art.target}-${art.path}`}
                  className="rounded border border-[var(--app-border)] bg-[var(--app-surface-muted)] px-2 py-1.5 font-mono text-[10px]"
                >
                  <div className="truncate text-[var(--app-fg)]">
                    [{art.target}] {art.path}
                  </div>
                  <div className="mt-0.5 flex items-center justify-between gap-2 text-[var(--app-fg-faint)]">
                    <AppIdentifier value={art.sha256} label="SHA-256" head={8} tail={4} />
                    <span>{art.bytes} B</span>
                  </div>
                </div>
              ))}
            </div>
          </CardContent>
        </Card>
      ) : null}
    </div>
  )
}
