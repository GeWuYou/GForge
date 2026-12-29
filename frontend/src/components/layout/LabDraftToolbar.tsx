import { AppConflictBanner, AppDraftToolbar, Badge, Button } from '@gewuyou/gkit-ui'
import { History } from 'lucide-react'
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
      <AppDraftToolbar
        status={hasConflict ? 'conflict' : isDirty ? 'dirty' : 'clean'}
        isDirty={isDirty}
        canUndo={canUndo}
        canRedo={canRedo}
        saving={saving}
        onUndo={onUndo}
        onRedo={onRedo}
        onDiscard={canReset ? onReloadDisk : undefined}
        onSave={onSave}
        statusLabel={
          <Badge variant={isDirty ? 'warning' : 'success'}>
            {isDirty ? unsavedLabel : savedLabel}
          </Badge>
        }
        undoLabel={t.palette.undo}
        redoLabel={t.palette.redo}
        discardLabel={resetLabel}
        saveLabel={saveLabel}
        savingLabel={savingLabel}
        undoShortcut="⌘Z"
        redoShortcut="⇧⌘Z"
        saveShortcut="⌘S"
        trailing={
          <Button
            size="iconSm"
            variant="ghost"
            disabled={historyCount === 0}
            aria-label={t.p1.historyTitle}
            onClick={onOpenHistory}
          >
            <History className="h-3.5 w-3.5" />
          </Button>
        }
      />
    </div>
  )
}
