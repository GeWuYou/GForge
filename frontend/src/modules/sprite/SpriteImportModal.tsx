import { useState, type ChangeEvent } from 'react'
import { useMutation } from '@tanstack/react-query'
import { Upload } from 'lucide-react'
import {
  importSprite,
  type ImportSpriteRequest,
  type SpriteAnchorMode,
  type SpriteDetailResponse,
  type SpriteImportMode,
  type SpriteKeyColor,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { AppButton } from '@/components/AppButton'
import { AppCheckbox } from '@/components/AppCheckbox'
import {
  AppDialog,
  AppDialogContent,
  AppDialogDescription,
  AppDialogFooter,
  AppDialogHeader,
  AppDialogTitle,
} from '@/components/AppDialog'
import { AppSelect } from '@/components/AppSelect'
import { useI18n } from '@/locales'

const IMPORT_MODES: readonly SpriteImportMode[] = [
  'spritesheet',
  'sprite',
  'raw',
  'double_bg_matte',
]
const KEY_COLORS: readonly SpriteKeyColor[] = ['none', 'green', 'magenta']
const ANCHOR_MODES: readonly SpriteAnchorMode[] = ['foot', 'center']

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

  const [mode, setMode] = useState<SpriteImportMode>('spritesheet')
  const [spriteId, setSpriteId] = useState('')
  const [cols, setCols] = useState(4)
  const [rows, setRows] = useState(2)
  const [targetHeight, setTargetHeight] = useState(96)
  const [keyColor, setKeyColor] = useState<SpriteKeyColor>('none')
  const [anchorMode, setAnchorMode] = useState<SpriteAnchorMode>('foot')
  const [createDelivery, setCreateDelivery] = useState(false)

  const [singleFile, setSingleFile] = useState<File | null>(null)
  const [blackFile, setBlackFile] = useState<File | null>(null)
  const [whiteFile, setWhiteFile] = useState<File | null>(null)

  const importMutation = useMutation({
    mutationFn: async () => {
      const payload: ImportSpriteRequest = {
        mode,
        id: spriteId.trim() || undefined,
        anchorMode,
        createDelivery,
      }
      if (mode === 'double_bg_matte') {
        if (!blackFile || !whiteFile) {
          throw new Error(t.sprite.importNeedFile)
        }
        payload.blackBase64 = await readFileAsBase64(blackFile)
        payload.whiteBase64 = await readFileAsBase64(whiteFile)
      } else {
        if (!singleFile) {
          throw new Error(t.sprite.importNeedFile)
        }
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
    onError: (err: Error) => showToast('error', err.message),
  })

  const handleFile =
    (setter: (f: File | null) => void) => (event: ChangeEvent<HTMLInputElement>) => {
      const file = event.target.files?.[0] ?? null
      setter(file)
      if (file && !spriteId) {
        setSpriteId(
          file.name
            .replace(/\.[^.]+$/, '')
            .toLowerCase()
            .replace(/[^a-z0-9_-]+/g, '-'),
        )
      }
    }

  const canSubmit =
    !importMutation.isPending &&
    (mode === 'double_bg_matte' ? Boolean(blackFile && whiteFile) : Boolean(singleFile))

  return (
    <AppDialog open={open} onOpenChange={onOpenChange}>
      <AppDialogContent closeLabel={t.app.close}>
        <AppDialogHeader>
          <AppDialogTitle>{t.sprite.importTitle}</AppDialogTitle>
          <AppDialogDescription>{t.sprite.importDesc}</AppDialogDescription>
        </AppDialogHeader>

        <div className="space-y-3 overflow-y-auto pr-1 text-xs">
          <div className="space-y-1">
            <span className="font-medium text-[var(--app-fg-muted)]">{t.sprite.importMode}</span>
            <AppSelect
              value={mode}
              onValueChange={(v) => setMode(v as SpriteImportMode)}
              ariaLabel={t.sprite.importMode}
              className="w-full"
              options={IMPORT_MODES.map((m) => ({ value: m, label: t.sprite.importModes[m] }))}
            />
          </div>

          <div className="space-y-1">
            <label htmlFor="sprite-import-id" className="font-medium text-[var(--app-fg-muted)]">
              {t.sprite.importId}
            </label>
            <input
              id="sprite-import-id"
              type="text"
              value={spriteId}
              onChange={(e) => setSpriteId(e.target.value)}
              placeholder={t.sprite.importIdPlaceholder}
              className="h-9 w-full rounded-[var(--app-radius-control)] border border-[var(--app-border-control)] bg-[var(--app-surface)] px-3 font-mono text-xs text-[var(--app-fg)]"
            />
          </div>

          {mode === 'double_bg_matte' ? (
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
              <label className="flex cursor-pointer flex-col gap-1.5 rounded-lg border border-dashed border-[var(--app-border-control)] bg-[var(--app-surface-muted)] p-3">
                <span className="font-medium text-[var(--app-fg)]">{t.sprite.importBlackFile}</span>
                <span className="truncate font-mono text-[11px] text-[var(--app-fg-muted)]">
                  {blackFile ? blackFile.name : t.sprite.importChooseFile}
                </span>
                <input
                  type="file"
                  accept="image/png"
                  className="sr-only"
                  onChange={handleFile(setBlackFile)}
                />
              </label>
              <label className="flex cursor-pointer flex-col gap-1.5 rounded-lg border border-dashed border-[var(--app-border-control)] bg-[var(--app-surface-muted)] p-3">
                <span className="font-medium text-[var(--app-fg)]">{t.sprite.importWhiteFile}</span>
                <span className="truncate font-mono text-[11px] text-[var(--app-fg-muted)]">
                  {whiteFile ? whiteFile.name : t.sprite.importChooseFile}
                </span>
                <input
                  type="file"
                  accept="image/png"
                  className="sr-only"
                  onChange={handleFile(setWhiteFile)}
                />
              </label>
            </div>
          ) : (
            <label className="flex cursor-pointer flex-col items-center gap-1.5 rounded-lg border border-dashed border-[var(--app-border-control)] bg-[var(--app-surface-muted)] p-4 text-center">
              <Upload className="h-4 w-4 text-[var(--app-primary)]" />
              <span className="font-medium text-[var(--app-fg)]">{t.sprite.importFile}</span>
              <span className="truncate font-mono text-[11px] text-[var(--app-fg-muted)]">
                {singleFile ? singleFile.name : t.sprite.importChooseFile}
              </span>
              <input
                type="file"
                accept="image/png"
                className="sr-only"
                onChange={handleFile(setSingleFile)}
              />
            </label>
          )}

          {mode === 'spritesheet' ? (
            <div className="grid grid-cols-3 gap-2">
              <div className="space-y-1">
                <label htmlFor="sprite-cols" className="text-[11px] text-[var(--app-fg-muted)]">
                  {t.sprite.importCols}
                </label>
                <input
                  id="sprite-cols"
                  type="number"
                  min={1}
                  max={32}
                  value={cols}
                  onChange={(e) => setCols(Math.max(1, Number(e.target.value) || 1))}
                  className="h-8 w-full rounded-[var(--app-radius-control)] border border-[var(--app-border-control)] bg-[var(--app-surface)] px-2 font-mono text-xs text-[var(--app-fg)]"
                />
              </div>
              <div className="space-y-1">
                <label htmlFor="sprite-rows" className="text-[11px] text-[var(--app-fg-muted)]">
                  {t.sprite.importRows}
                </label>
                <input
                  id="sprite-rows"
                  type="number"
                  min={1}
                  max={16}
                  value={rows}
                  onChange={(e) => setRows(Math.max(1, Number(e.target.value) || 1))}
                  className="h-8 w-full rounded-[var(--app-radius-control)] border border-[var(--app-border-control)] bg-[var(--app-surface)] px-2 font-mono text-xs text-[var(--app-fg)]"
                />
              </div>
              <div className="space-y-1">
                <label htmlFor="sprite-target-h" className="text-[11px] text-[var(--app-fg-muted)]">
                  {t.sprite.importTargetHeight}
                </label>
                <input
                  id="sprite-target-h"
                  type="number"
                  min={16}
                  max={512}
                  value={targetHeight}
                  onChange={(e) => setTargetHeight(Math.max(16, Number(e.target.value) || 64))}
                  className="h-8 w-full rounded-[var(--app-radius-control)] border border-[var(--app-border-control)] bg-[var(--app-surface)] px-2 font-mono text-xs text-[var(--app-fg)]"
                />
              </div>
            </div>
          ) : null}

          {mode === 'spritesheet' || mode === 'sprite' ? (
            <div className="grid grid-cols-2 gap-2">
              <div className="space-y-1">
                <span className="text-[11px] text-[var(--app-fg-muted)]">
                  {t.sprite.importKeyColor}
                </span>
                <AppSelect
                  value={keyColor}
                  onValueChange={(v) => setKeyColor(v as SpriteKeyColor)}
                  ariaLabel={t.sprite.importKeyColor}
                  className="w-full"
                  options={KEY_COLORS.map((k) => ({ value: k, label: t.sprite.keyColors[k] }))}
                />
              </div>
              <div className="space-y-1">
                <span className="text-[11px] text-[var(--app-fg-muted)]">
                  {t.sprite.importAnchorMode}
                </span>
                <AppSelect
                  value={anchorMode}
                  onValueChange={(v) => setAnchorMode(v as SpriteAnchorMode)}
                  ariaLabel={t.sprite.importAnchorMode}
                  className="w-full"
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
        </div>

        <AppDialogFooter>
          <AppButton variant="secondary" onClick={() => onOpenChange(false)}>
            {t.app.cancel}
          </AppButton>
          <AppButton
            variant="primary"
            disabled={!canSubmit}
            onClick={() => importMutation.mutate()}
          >
            {importMutation.isPending ? t.sprite.importing : t.sprite.importSubmit}
          </AppButton>
        </AppDialogFooter>
      </AppDialogContent>
    </AppDialog>
  )
}
