import { useEffect, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import {
  AppCheckbox,
  AppFormValidationFeedback,
  AppScrollArea,
  AppSelect,
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Input,
  NumberScrubberInput,
} from '@gewuyou/gkit-ui'
import { Package } from 'lucide-react'
import {
  packSpriteAtlas,
  type PackSpriteAtlasRequest,
  type PackSpriteAtlasResponse,
  type SpriteSummary,
} from '@/api/client'
import { formatApiError } from '@/api/formatError'
import { useAppStore } from '@/app/store'
import { useI18n } from '@/locales'
import { SpriteAtlasPreviewPane } from './SpriteAtlasPreviewPane'

const COMPANION_CHANNELS = ['normal', 'emission', 'mask', 'specular'] as const
type CompanionChannel = (typeof COMPANION_CHANNELS)[number]
type TextureFormat = NonNullable<PackSpriteAtlasRequest['textureFormat']>
type Ktx2Mode = NonNullable<PackSpriteAtlasRequest['ktx2Mode']>

const TEXTURE_FORMATS: readonly TextureFormat[] = ['png', 'webp', 'ktx2']
const KTX2_MODES: readonly Ktx2Mode[] = ['uastc', 'etc1s']
const DIMENSION_PRESETS = [256, 512, 1024, 2048, 4096] as const

export interface SpriteAtlasPackerModalProps {
  workspaceSlug: string
  sprites: readonly SpriteSummary[]
  defaultSpriteId?: string
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function SpriteAtlasPackerModal({
  workspaceSlug,
  sprites,
  defaultSpriteId,
  open,
  onOpenChange,
}: SpriteAtlasPackerModalProps) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)

  const [atlasId, setAtlasId] = useState('atlas-main')
  const [selectedIds, setSelectedIds] = useState<string[]>([])
  const [maxWidth, setMaxWidth] = useState(2048)
  const [maxHeight, setMaxHeight] = useState(2048)
  const [maxPages, setMaxPages] = useState(1)
  const [paddingPx, setPaddingPx] = useState(2)
  const [extrudePx, setExtrudePx] = useState(1)
  const [powerOfTwo, setPowerOfTwo] = useState(true)
  const [trimAlpha, setTrimAlpha] = useState(true)
  const [channels, setChannels] = useState<CompanionChannel[]>([])
  const [textureFormat, setTextureFormat] = useState<TextureFormat>('png')
  const [textureQuality, setTextureQuality] = useState(85)
  const [ktx2Mode, setKtx2Mode] = useState<Ktx2Mode>('uastc')
  const [mipmaps, setMipmaps] = useState(false)
  const [result, setResult] = useState<PackSpriteAtlasResponse | null>(null)

  useEffect(() => {
    if (!open) return
    setSelectedIds((prev) => {
      const valid = prev.filter((id) => sprites.some((s) => s.id === id))
      if (valid.length > 0) return valid
      if (sprites.length > 0) return sprites.map((s) => s.id)
      return defaultSpriteId ? [defaultSpriteId] : []
    })
  }, [open, sprites, defaultSpriteId])

  const packMutation = useMutation({
    mutationFn: () =>
      packSpriteAtlas(workspaceSlug, {
        atlasId: atlasId.trim() || 'atlas-main',
        spriteIds: selectedIds,
        maxWidth,
        maxHeight,
        maxPages,
        paddingPx,
        extrudePx,
        powerOfTwo,
        trimAlpha,
        channels: channels.length > 0 ? channels : undefined,
        textureFormat,
        textureQuality: textureFormat === 'webp' ? textureQuality : undefined,
        ktx2Mode: textureFormat === 'ktx2' ? ktx2Mode : undefined,
        mipmaps: textureFormat === 'ktx2' ? mipmaps : undefined,
        targets: ['all'],
      }),
    onSuccess: (res) => {
      setResult(res)
      showToast(
        'success',
        t.wave3.atlasPackedToast
          .replace('{frames}', String(res.frames.length))
          .replace('{pages}', String(Math.max(1, res.pages?.length ?? 1))),
      )
      void queryClient.invalidateQueries({ queryKey: ['deliveries'] })
      void queryClient.invalidateQueries({ queryKey: ['workspace-context', workspaceSlug] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const toggleSprite = (id: string) =>
    setSelectedIds((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]))

  const toggleChannel = (ch: CompanionChannel) =>
    setChannels((prev) => (prev.includes(ch) ? prev.filter((x) => x !== ch) : [...prev, ch]))

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent size="lg" closeLabel={t.app.close} data-testid="sprite-atlas-packer-modal">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <Package className="h-4 w-4 text-[var(--app-primary)]" />
            <span>{t.wave3.atlasPackerTitle}</span>
          </DialogTitle>
          <DialogDescription>{t.wave3.atlasPackerDesc}</DialogDescription>
        </DialogHeader>

        <div className="grid grid-cols-1 gap-4 pt-2 text-xs lg:grid-cols-2">
          <div className="space-y-3">
            <div className="space-y-1">
              <label htmlFor="atlas-packer-id" className="font-medium text-[var(--app-fg-muted)]">
                {t.wave3.atlasIdLabel}
              </label>
              <Input
                id="atlas-packer-id"
                value={atlasId}
                onChange={(e) => setAtlasId(e.target.value)}
                placeholder="atlas-main"
                className="h-8 font-mono text-xs"
              />
            </div>

            <div className="space-y-1.5">
              <div className="flex items-center justify-between gap-2">
                <span className="font-medium text-[var(--app-fg-muted)]">
                  {t.wave3.atlasSpritesLabel} ({selectedIds.length}/{sprites.length})
                </span>
                <div className="flex items-center gap-1">
                  <Button
                    size="sm"
                    variant="ghost"
                    className="h-6 px-2 text-[11px]"
                    onClick={() => setSelectedIds(sprites.map((s) => s.id))}
                  >
                    {t.wave3.atlasSelectAll}
                  </Button>
                  <Button
                    size="sm"
                    variant="ghost"
                    className="h-6 px-2 text-[11px]"
                    onClick={() => setSelectedIds([])}
                  >
                    {t.wave3.atlasClearSelection}
                  </Button>
                </div>
              </div>
              <AppScrollArea
                className="rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2"
                viewportClassName="max-h-28"
              >
                <div className="space-y-1">
                  {sprites.map((sp) => (
                    <label
                      key={sp.id}
                      className="flex cursor-pointer items-center justify-between gap-2 rounded px-1.5 py-1 hover:bg-[var(--app-surface-hover)]"
                    >
                      <span className="flex min-w-0 items-center gap-2">
                        <AppCheckbox
                          checked={selectedIds.includes(sp.id)}
                          onCheckedChange={() => toggleSprite(sp.id)}
                          ariaLabel={sp.id}
                        />
                        <span className="truncate font-mono">{sp.id}</span>
                      </span>
                      <span className="shrink-0 font-mono text-[10px] text-[var(--app-fg-muted)]">
                        {sp.cols}×{sp.rows}
                      </span>
                    </label>
                  ))}
                </div>
              </AppScrollArea>
            </div>

            <div className="grid grid-cols-3 gap-2">
              <div className="space-y-1">
                <span className="text-[11px] text-[var(--app-fg-muted)]">
                  {t.wave3.atlasMaxWidth}
                </span>
                <AppSelect
                  layout="field"
                  value={String(maxWidth)}
                  onValueChange={(v) => setMaxWidth(Number(v))}
                  ariaLabel={t.wave3.atlasMaxWidth}
                  options={DIMENSION_PRESETS.map((d) => ({ value: String(d), label: `${d}px` }))}
                />
              </div>
              <div className="space-y-1">
                <span className="text-[11px] text-[var(--app-fg-muted)]">
                  {t.wave3.atlasMaxHeight}
                </span>
                <AppSelect
                  layout="field"
                  value={String(maxHeight)}
                  onValueChange={(v) => setMaxHeight(Number(v))}
                  ariaLabel={t.wave3.atlasMaxHeight}
                  options={DIMENSION_PRESETS.map((d) => ({ value: String(d), label: `${d}px` }))}
                />
              </div>
              <NumberScrubberInput
                label={t.wave3.atlasMaxPages}
                min={1}
                max={16}
                step={1}
                value={maxPages}
                ariaLabel={t.wave3.atlasMaxPages}
                onChange={(v) => setMaxPages(Math.max(1, Math.min(16, Math.round(v))))}
              />
            </div>

            <div className="grid grid-cols-2 gap-2">
              <NumberScrubberInput
                label={t.wave3.atlasPadding}
                unit="px"
                min={0}
                max={32}
                step={1}
                value={paddingPx}
                ariaLabel={t.wave3.atlasPadding}
                onChange={(v) => setPaddingPx(Math.max(0, Math.round(v)))}
              />
              <NumberScrubberInput
                label={t.wave3.atlasExtrude}
                unit="px"
                min={0}
                max={16}
                step={1}
                value={extrudePx}
                ariaLabel={t.wave3.atlasExtrude}
                onChange={(v) => setExtrudePx(Math.max(0, Math.round(v)))}
              />
            </div>

            <div className="flex flex-wrap items-center gap-4">
              <label className="flex cursor-pointer items-center gap-2 text-[var(--app-fg)]">
                <AppCheckbox
                  checked={powerOfTwo}
                  onCheckedChange={setPowerOfTwo}
                  ariaLabel={t.wave3.atlasPowerOfTwo}
                />
                <span>{t.wave3.atlasPowerOfTwo}</span>
              </label>
              <label className="flex cursor-pointer items-center gap-2 text-[var(--app-fg)]">
                <AppCheckbox
                  checked={trimAlpha}
                  onCheckedChange={setTrimAlpha}
                  ariaLabel={t.wave3.atlasTrimAlpha}
                />
                <span>{t.wave3.atlasTrimAlpha}</span>
              </label>
            </div>

            <div className="space-y-1.5">
              <span className="font-medium text-[var(--app-fg-muted)]">
                {t.wave3.atlasChannelsLabel}
              </span>
              <div className="flex flex-wrap gap-3">
                {COMPANION_CHANNELS.map((ch) => (
                  <label key={ch} className="flex cursor-pointer items-center gap-1.5">
                    <AppCheckbox
                      checked={channels.includes(ch)}
                      onCheckedChange={() => toggleChannel(ch)}
                      ariaLabel={ch}
                    />
                    <span className="font-mono text-[11px]">{ch}</span>
                  </label>
                ))}
              </div>
            </div>

            <div className="grid grid-cols-2 gap-2">
              <div className="space-y-1">
                <span className="text-[11px] text-[var(--app-fg-muted)]">
                  {t.wave3.atlasTextureFormat}
                </span>
                <AppSelect
                  layout="field"
                  value={textureFormat}
                  onValueChange={(v) => setTextureFormat(v as TextureFormat)}
                  ariaLabel={t.wave3.atlasTextureFormat}
                  options={TEXTURE_FORMATS.map((fmt) => ({
                    value: fmt,
                    label: fmt.toUpperCase(),
                  }))}
                />
              </div>
              {textureFormat === 'webp' ? (
                <NumberScrubberInput
                  label={t.wave3.atlasTextureQuality}
                  min={10}
                  max={100}
                  step={5}
                  value={textureQuality}
                  ariaLabel={t.wave3.atlasTextureQuality}
                  onChange={(v) => setTextureQuality(Math.max(10, Math.min(100, Math.round(v))))}
                />
              ) : textureFormat === 'ktx2' ? (
                <div className="space-y-1">
                  <span className="text-[11px] text-[var(--app-fg-muted)]">KTX2</span>
                  <AppSelect
                    layout="field"
                    value={ktx2Mode}
                    onValueChange={(v) => setKtx2Mode(v as Ktx2Mode)}
                    ariaLabel="KTX2 mode"
                    options={KTX2_MODES.map((m) => ({ value: m, label: m.toUpperCase() }))}
                  />
                </div>
              ) : null}
            </div>

            {textureFormat === 'ktx2' ? (
              <label className="flex cursor-pointer items-center gap-2 text-[var(--app-fg)]">
                <AppCheckbox
                  checked={mipmaps}
                  onCheckedChange={setMipmaps}
                  ariaLabel={t.wave3.atlasMipmaps}
                />
                <span>{t.wave3.atlasMipmaps}</span>
              </label>
            ) : null}

            <AppFormValidationFeedback
              error={
                packMutation.error ? formatApiError(packMutation.error, t.app.unknownError) : null
              }
            />
          </div>

          <SpriteAtlasPreviewPane result={result} />
        </div>

        <DialogFooter>
          <Button variant="secondary" onClick={() => onOpenChange(false)}>
            {t.app.close}
          </Button>
          <Button
            variant="default"
            disabled={selectedIds.length === 0 || packMutation.isPending}
            onClick={() => packMutation.mutate()}
          >
            <Package className="h-3.5 w-3.5" />
            {packMutation.isPending ? t.wave3.atlasPacking : t.wave3.atlasPackSubmit}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
