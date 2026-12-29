import { useState } from 'react'
import { formatApiError } from '@/api/formatError'
import { useMutation } from '@tanstack/react-query'
import {
  AppCheckbox,
  AppDropzone,
  AppFormValidationFeedback,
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
import {
  importSprite,
  uploadAsepriteSprite,
  type ImportSpriteRequest,
  type SpriteAnchorMode,
  type SpriteDetailResponse,
  type SpriteImportMode,
  type SpriteKeyColor,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { useI18n } from '@/locales'

type ExtendedImportMode = SpriteImportMode | 'aseprite'

const IMPORT_MODES: readonly ExtendedImportMode[] = [
  'spritesheet',
  'aseprite',
  'sprite',
  'raw',
  'double_bg_matte',
]
const KEY_COLORS: readonly SpriteKeyColor[] = ['none', 'green', 'magenta']
const ANCHOR_MODES: readonly SpriteAnchorMode[] = ['foot', 'center']

function isAsepriteFilename(name: string): boolean {
  return /\.(?:aseprite|ase)$/i.test(name.trim())
}

function readFileAsBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => {
      const result = typeof reader.result === 'string' ? reader.result : ''
      const commaIdx = result.indexOf(',')
      resolve(commaIdx >= 0 ? result.slice(commaIdx + 1) : result)
    }
    reader.onerror = () => reject(reader.error ?? new Error('Failed to read PNG'))
    reader.readAsDataURL(file)
  })
}

export interface SpriteImportModalProps {
  workspaceSlug: string
  open: boolean
  onOpenChange: (open: boolean) => void
  onImported: (detail: SpriteDetailResponse) => void
}

export function SpriteImportModal({
  workspaceSlug,
  open,
  onOpenChange,
  onImported,
}: SpriteImportModalProps) {
  const { t } = useI18n()
  const showToast = useAppStore((s) => s.showToast)

  const [mode, setMode] = useState<ExtendedImportMode>('spritesheet')
  const [spriteId, setSpriteId] = useState('')
  const [cols, setCols] = useState(4)
  const [rows, setRows] = useState(2)
  const [targetHeight, setTargetHeight] = useState(96)
  const [bleedPx, setBleedPx] = useState(1)
  const [keyColor, setKeyColor] = useState<SpriteKeyColor>('none')
  const [anchorMode, setAnchorMode] = useState<SpriteAnchorMode>('foot')
  const [createDelivery, setCreateDelivery] = useState(false)

  const [singleFile, setSingleFile] = useState<File | null>(null)
  const [blackFile, setBlackFile] = useState<File | null>(null)
  const [whiteFile, setWhiteFile] = useState<File | null>(null)

  const importMutation = useMutation({
    mutationFn: async () => {
      if (mode === 'aseprite') {
        if (!singleFile) throw new Error(t.sprite.importNeedFile)
        return uploadAsepriteSprite(workspaceSlug, {
          file: singleFile,
          id: spriteId.trim() || undefined,
          bleedPx,
          anchorMode,
          createDelivery,
        })
      }
      const payload: ImportSpriteRequest = {
        mode,
        id: spriteId.trim() || undefined,
        anchorMode,
        createDelivery,
      }
      if (mode === 'double_bg_matte') {
        if (!blackFile || !whiteFile) throw new Error(t.sprite.importNeedFile)
        payload.blackBase64 = await readFileAsBase64(blackFile)
        payload.whiteBase64 = await readFileAsBase64(whiteFile)
      } else {
        if (!singleFile) throw new Error(t.sprite.importNeedFile)
        payload.dataBase64 = await readFileAsBase64(singleFile)
      }
      if (mode === 'spritesheet') {
        payload.cols = cols
        payload.rows = rows
        payload.targetHeight = targetHeight
        payload.keyColor = keyColor
      } else if (mode === 'sprite') {
        payload.targetHeight = targetHeight
        payload.keyColor = keyColor
      }
      return importSprite(workspaceSlug, payload)
    },
    onSuccess: (detail) => {
      showToast('success', t.sprite.importedToast)
      onImported(detail)
      onOpenChange(false)
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const handleDroppedFile = (setter: (f: File | null) => void) => (files: File[]) => {
    const file = files[0] ?? null
    setter(file)
    if (file) {
      if (setter === setSingleFile && isAsepriteFilename(file.name)) {
        setMode('aseprite')
      }
      if (!spriteId) {
        setSpriteId(
          file.name
            .replace(/\.[^.]+$/, '')
            .toLowerCase()
            .replace(/[^a-z0-9_-]+/g, '-'),
        )
      }
    }
  }

  const canSubmit =
    !importMutation.isPending &&
    (mode === 'double_bg_matte' ? Boolean(blackFile && whiteFile) : Boolean(singleFile))

  const getModeLabel = (m: ExtendedImportMode) =>
    m === 'aseprite' ? t.wave3.spriteImportModeAseprite : t.sprite.importModes[m]

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent closeLabel={t.app.close}>
        <DialogHeader>
          <DialogTitle>{t.sprite.importTitle}</DialogTitle>
          <DialogDescription>{t.sprite.importDesc}</DialogDescription>
        </DialogHeader>

        <div className="space-y-3 pt-3 text-xs">
          <div className="space-y-1">
            <span className="font-medium text-[var(--app-fg-muted)]">{t.sprite.importMode}</span>
            <AppSelect
              layout="field"
              value={mode}
              onValueChange={(v) => setMode(v as ExtendedImportMode)}
              ariaLabel={t.sprite.importMode}
              options={IMPORT_MODES.map((m) => ({ value: m, label: getModeLabel(m) }))}
            />
          </div>

          <div className="space-y-1">
            <label htmlFor="sprite-import-id" className="font-medium text-[var(--app-fg-muted)]">
              {t.sprite.importId}
            </label>
            <Input
              id="sprite-import-id"
              type="text"
              value={spriteId}
              onChange={(e) => setSpriteId(e.target.value)}
              placeholder={t.sprite.importIdPlaceholder}
              className="h-9 font-mono text-xs"
            />
          </div>

          {mode === 'double_bg_matte' ? (
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
              <AppDropzone
                accept="image/png,.png"
                maxFiles={1}
                multiple={false}
                label={t.wave3.spriteDropBlackLabel}
                description={blackFile ? blackFile.name : t.sprite.importChooseFile}
                onFiles={handleDroppedFile(setBlackFile)}
              />
              <AppDropzone
                accept="image/png,.png"
                maxFiles={1}
                multiple={false}
                label={t.wave3.spriteDropWhiteLabel}
                description={whiteFile ? whiteFile.name : t.sprite.importChooseFile}
                onFiles={handleDroppedFile(setWhiteFile)}
              />
            </div>
          ) : (
            <AppDropzone
              accept={mode === 'aseprite' ? '.aseprite,.ase' : 'image/png,.png,.aseprite,.ase'}
              maxFiles={1}
              multiple={false}
              label={
                singleFile
                  ? singleFile.name
                  : mode === 'aseprite'
                    ? t.wave3.spriteDropAsepriteLabel
                    : t.wave3.spriteDropLabel
              }
              description={
                singleFile
                  ? t.sprite.importFile
                  : mode === 'aseprite'
                    ? t.wave3.spriteDropAsepriteDesc
                    : t.wave3.spriteDropDesc
              }
              onFiles={handleDroppedFile(setSingleFile)}
            />
          )}

          {mode === 'aseprite' ? (
            <div className="grid grid-cols-2 gap-2">
              <NumberScrubberInput
                label={t.wave3.spriteBleedPx}
                unit="px"
                min={0}
                max={8}
                step={1}
                value={bleedPx}
                ariaLabel={t.wave3.spriteBleedPx}
                onChange={(v) => setBleedPx(Math.max(0, Math.min(8, Math.round(v))))}
              />
              <div className="space-y-1">
                <span className="text-[11px] text-[var(--app-fg-muted)]">
                  {t.sprite.importAnchorMode}
                </span>
                <AppSelect
                  layout="field"
                  value={anchorMode}
                  onValueChange={(v) => setAnchorMode(v as SpriteAnchorMode)}
                  ariaLabel={t.sprite.importAnchorMode}
                  options={ANCHOR_MODES.map((a) => ({ value: a, label: t.sprite.anchorModes[a] }))}
                />
              </div>
            </div>
          ) : null}

          {mode === 'spritesheet' ? (
            <div className="grid grid-cols-3 gap-2">
              <NumberScrubberInput
                label="Cols"
                min={1}
                max={32}
                step={1}
                value={cols}
                ariaLabel={t.sprite.importCols}
                onChange={(v) => setCols(Math.max(1, Math.round(v)))}
              />
              <NumberScrubberInput
                label="Rows"
                min={1}
                max={16}
                step={1}
                value={rows}
                ariaLabel={t.sprite.importRows}
                onChange={(v) => setRows(Math.max(1, Math.round(v)))}
              />
              <NumberScrubberInput
                label="H"
                unit="px"
                min={16}
                max={512}
                step={4}
                value={targetHeight}
                ariaLabel={t.sprite.importTargetHeight}
                onChange={(v) => setTargetHeight(Math.max(16, Math.round(v)))}
              />
            </div>
          ) : null}

          {mode === 'spritesheet' || mode === 'sprite' ? (
            <div className="grid grid-cols-2 gap-2">
              <div className="space-y-1">
                <span className="text-[11px] text-[var(--app-fg-muted)]">
                  {t.sprite.importKeyColor}
                </span>
                <AppSelect
                  layout="field"
                  value={keyColor}
                  onValueChange={(v) => setKeyColor(v as SpriteKeyColor)}
                  ariaLabel={t.sprite.importKeyColor}
                  options={KEY_COLORS.map((k) => ({ value: k, label: t.sprite.keyColors[k] }))}
                />
              </div>
              <div className="space-y-1">
                <span className="text-[11px] text-[var(--app-fg-muted)]">
                  {t.sprite.importAnchorMode}
                </span>
                <AppSelect
                  layout="field"
                  value={anchorMode}
                  onValueChange={(v) => setAnchorMode(v as SpriteAnchorMode)}
                  ariaLabel={t.sprite.importAnchorMode}
                  options={ANCHOR_MODES.map((a) => ({ value: a, label: t.sprite.anchorModes[a] }))}
                />
              </div>
            </div>
          ) : null}

          <label className="flex cursor-pointer items-center gap-2 pt-1 text-xs text-[var(--app-fg-muted)]">
            <AppCheckbox
              checked={createDelivery}
              onCheckedChange={setCreateDelivery}
              ariaLabel={t.sprite.importCreateDelivery}
            />
            <span>{t.sprite.importCreateDelivery}</span>
          </label>

          <AppFormValidationFeedback
            error={
              importMutation.error ? formatApiError(importMutation.error, t.app.unknownError) : null
            }
          />
        </div>

        <DialogFooter>
          <Button variant="secondary" onClick={() => onOpenChange(false)}>
            {t.app.cancel}
          </Button>
          <Button variant="default" disabled={!canSubmit} onClick={() => importMutation.mutate()}>
            {importMutation.isPending ? t.sprite.importing : t.sprite.importSubmit}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
