import { AppConflictBanner, Badge, Button } from '@gewuyou/gkit-ui'
import { History, Redo2, RotateCcw, Save, Undo2 } from 'lucide-react'
import { useI18n } from '@/locales'

export interface LabDraftToolbarProps {
  isDirty: boolean
  hasConflict: boolean
  canUndo: boolean
  canRedo: boolean
  canReset: boolean
  saving: boolean
  historyCount: number
  unsavedLabel: string
  savedLabel: string
  resetLabel: string
  saveLabel: string
  savingLabel: string
  onKeepLocal: () => void
  onReloadDisk: () => void
  onUndo: () => void
  onRedo: () => void
  onOpenHistory: () => void
  onSave: () => void
}

export function LabDraftToolbar({
  isDirty,
  hasConflict,
  canUndo,
  canRedo,
  canReset,
  saving,
  historyCount,
  unsavedLabel,
  savedLabel,
  resetLabel,
  saveLabel,
  savingLabel,
  onKeepLocal,
  onReloadDisk,
  onUndo,
  onRedo,
  onOpenHistory,
  onSave,
}: LabDraftToolbarProps) {
  const { t } = useI18n()

  return (
    <div className="space-y-2">
      {hasConflict ? (
        <AppConflictBanner
          onKeepLocal={onKeepLocal}
          onReloadSource={onReloadDisk}
          title={t.conflict.bannerTitle}
          description={t.conflict.bannerBody}
          keepLocalLabel={t.conflict.keepLocal}
          reloadLabel={t.conflict.reloadDisk}
        />
      ) : null}
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--app-radius-surface)] border border-[var(--app-border)] bg-[var(--app-surface)] p-2.5">
        <Badge variant={isDirty ? 'warning' : 'success'}>
          {isDirty ? unsavedLabel : savedLabel}
        </Badge>
        <div className="flex items-center gap-1">
          <Button
            size="iconSm"
            variant="ghost"
            disabled={!canUndo}
            aria-label={t.palette.undo}
            onClick={onUndo}
          >
            <Undo2 className="h-3.5 w-3.5" />
          </Button>
          <Button
            size="iconSm"
            variant="ghost"
            disabled={!canRedo}
            aria-label={t.palette.redo}
            onClick={onRedo}
          >
            <Redo2 className="h-3.5 w-3.5" />
          </Button>
          <Button
            size="iconSm"
            variant="ghost"
            disabled={historyCount === 0}
            aria-label={t.p1.historyTitle}
            onClick={onOpenHistory}
          >
            <History className="h-3.5 w-3.5" />
          </Button>
          <Button size="sm" variant="ghost" disabled={!canReset} onClick={onReloadDisk}>
            <RotateCcw className="h-3.5 w-3.5" />
            {resetLabel}
          </Button>
          <Button size="sm" variant="default" disabled={saving} onClick={onSave}>
            <Save className="h-3.5 w-3.5" />
            {saving ? savingLabel : saveLabel}
          </Button>
        </div>
      </div>
    </div>
  )
}
