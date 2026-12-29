import { memo, useRef, useState, type MouseEvent } from 'react'
import { Link } from 'react-router-dom'
import { AppCheckbox, AppSelect, Badge, Button, Tooltip, cn } from '@gewuyou/gkit-ui'
import { getMediaBackdropStyle } from '@gewuyou/gkit-ui/media'
import {
  CheckCircle2,
  ExternalLink,
  Eye,
  Film,
  MessageSquarePlus,
  Pause,
  Play,
  Volume2,
  XCircle,
} from 'lucide-react'
import type { FeedbackStatus } from '@/api/client'
import { useI18n } from '@/locales'
import { InlineNoteInput } from './InlineNoteInput'
import { isAudioRow, isImageRow, isVideoRow, type AssetTableRow } from './tableUtils'

const STATUS_OPTIONS: readonly FeedbackStatus[] = ['pending', 'approved', 'revise', 'dropped']

function isInteractiveEventTarget(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false
  return Boolean(
    target.closest(
      'button, a, input, select, textarea, [role="checkbox"], [role="combobox"], [role="option"], [role="menuitem"]',
    ),
  )
}

export interface AssetSelectCellProps {
  row: AssetTableRow
  index: number
  isSelected: boolean
  onToggleCheck: (idx: number, rowKey: string, shiftKey: boolean) => void
}

export const AssetSelectCell = memo(function AssetSelectCell({
  row,
  index,
  isSelected,
  onToggleCheck,
}: AssetSelectCellProps) {
  const { t } = useI18n()
  const shiftPressedRef = useRef(false)
  return (
    <div
      onClickCapture={(e: MouseEvent) => {
        shiftPressedRef.current = e.shiftKey
      }}
      className="inline-flex items-center"
    >
      <AppCheckbox
        checked={isSelected}
        ariaLabel={`${t.table.selectRow} ${row.name}`}
        onCheckedChange={() => {
          onToggleCheck(index, row.rowKey, shiftPressedRef.current)
          shiftPressedRef.current = false
        }}
      />
    </div>
  )
})

export interface AssetPreviewCellProps {
  row: AssetTableRow
  isPlaying: boolean
  onTogglePlay: (row: AssetTableRow) => void
  onOpenCompare: (row: AssetTableRow) => void
}

export const AssetPreviewCell = memo(function AssetPreviewCell({
  row,
  isPlaying,
  onTogglePlay,
  onOpenCompare,
}: AssetPreviewCellProps) {
  const { t } = useI18n()
  if (isImageRow(row) && row.previewUrl) {
    return (
      <button
        type="button"
        aria-label={`${t.table.compareBtn} ${row.name}`}
        onClick={(e) => {
          e.stopPropagation()
          onOpenCompare(row)
        }}
        style={getMediaBackdropStyle('checker')}
        className="flex h-10 w-10 cursor-pointer items-center justify-center overflow-hidden rounded border border-[var(--app-border)] p-0.5"
      >
        <img
          src={row.previewUrl}
          alt={row.name}
          loading="lazy"
          className="max-h-full max-w-full object-contain"
        />
      </button>
    )
  }
  if (isVideoRow(row) && row.previewUrl) {
    return (
      <button
        type="button"
        aria-label={`${t.table.playVideo} ${row.name}`}
        onClick={(e) => {
          e.stopPropagation()
          onOpenCompare(row)
        }}
        className="inline-flex h-10 w-10 cursor-pointer items-center justify-center rounded border border-[var(--app-border-control)] bg-[var(--app-surface-muted)] text-[var(--app-primary-text)] transition-colors hover:border-[var(--app-primary)] hover:bg-[var(--app-primary-soft)]"
      >
        <Film className="h-4 w-4" aria-hidden="true" />
      </button>
    )
  }
  if (isAudioRow(row) && row.previewUrl) {
    return (
      <button
        type="button"
        onClick={(e) => {
          e.stopPropagation()
          onTogglePlay(row)
        }}
        aria-label={isPlaying ? t.table.pauseAudio : t.table.playAudio}
        className={cn(
          'inline-flex h-8 w-8 cursor-pointer items-center justify-center rounded-full border transition-colors',
          isPlaying
            ? 'border-[var(--app-primary)] bg-[var(--app-primary)] text-[var(--app-on-primary)]'
            : 'border-[var(--app-border-control)] bg-[var(--app-surface-muted)] text-[var(--app-fg)] hover:border-[var(--app-primary)]',
        )}
      >
        {isPlaying ? <Pause className="h-3.5 w-3.5" /> : <Play className="h-3.5 w-3.5" />}
      </button>
    )
  }
  return (
    <span className="inline-flex h-8 w-8 items-center justify-center rounded border border-[var(--app-border)] bg-[var(--app-surface-muted)] text-[var(--app-fg-faint)]">
      <Volume2 className="h-3.5 w-3.5 opacity-40" />
    </span>
  )
})

export const AssetNameCell = memo(function AssetNameCell({ row }: { row: AssetTableRow }) {
  const { t } = useI18n()
  const asepriteSrc =
    typeof row.metadata?.asepriteSource === 'string' ? row.metadata.asepriteSource : null

  return (
    <div className="min-w-0">
      <div className="flex min-w-0 flex-wrap items-center gap-1.5">
        <Tooltip content={row.name}>
          <span className="max-w-[260px] truncate font-semibold text-[var(--app-fg)]">
            {row.name}
          </span>
        </Tooltip>
        {row.gitStatus && row.gitStatus !== 'clean' ? (
          <Badge variant="warning">
            {row.gitStatus === 'modified'
              ? t.table.gitModified
              : row.gitStatus === 'added'
                ? t.table.gitAdded
                : t.table.gitUntracked}
          </Badge>
        ) : null}
        {row.stale ? <Badge variant="danger">{t.table.staleBadge}</Badge> : null}
        {asepriteSrc ? (
          <Tooltip content={asepriteSrc}>
            <span>
              <Badge variant="info">{t.observed.asepriteLinked}</Badge>
            </span>
          </Tooltip>
        ) : null}
        {row.collection ? (
          <Tooltip content={row.collection}>
            <span className="inline-flex max-w-[160px] min-w-0">
              <Badge variant="info" truncate className="max-w-full font-mono text-[10px]">
                {row.collection}
              </Badge>
            </span>
          </Tooltip>
        ) : null}
        {(row.tags ?? []).slice(0, 3).map((tag) => (
          <Tooltip key={tag} content={`#${tag}`}>
            <span className="inline-flex max-w-[160px] min-w-0">
              <Badge variant="neutral" truncate className="max-w-full font-mono text-[10px]">
                #{tag}
              </Badge>
            </span>
          </Tooltip>
        ))}
      </div>
      <div className="max-w-[320px] truncate font-mono text-[10px] text-[var(--app-fg-faint)]">
        {row.relPath || row.targetId}
      </div>
    </div>
  )
})

export function localizeAssetKind(
  kind: string | undefined,
  kindMap: Readonly<Record<string, string>>,
): string {
  if (!kind) return '—'
  return kindMap[kind] ?? kind
}

export const AssetDomainCell = memo(function AssetDomainCell({ row }: { row: AssetTableRow }) {
  const { t } = useI18n()
  return <Badge variant="primary">{t.reviews.domains[row.domain]}</Badge>
})

export const AssetKindCell = memo(function AssetKindCell({ row }: { row: AssetTableRow }) {
  const { t } = useI18n()
  const label = localizeAssetKind(row.kind, t.table.assetKinds)
  if (!row.kind) {
    return <span className="text-xs text-[var(--app-fg-faint)]">—</span>
  }
  return (
    <Tooltip content={label}>
      <span className="inline-flex max-w-[130px] min-w-0">
        <Badge variant="neutral" truncate className="max-w-full">
          {label}
        </Badge>
      </span>
    </Tooltip>
  )
})

export const AssetGateCell = memo(function AssetGateCell({ row }: { row: AssetTableRow }) {
  const { t } = useI18n()
  const passed = row.auditPassed && row.failCount === 0
  return (
    <Badge variant={passed ? 'success' : 'danger'}>
      {passed ? <CheckCircle2 className="h-3 w-3" /> : <XCircle className="h-3 w-3" />}
      <span>{passed ? t.reviews.auditPass : `${row.failCount} ${t.reviews.auditFail}`}</span>
    </Badge>
  )
})

export interface AssetStatusCellProps {
  row: AssetTableRow
  onStatusChange: (row: AssetTableRow, next: FeedbackStatus) => void
}

export const AssetStatusCell = memo(function AssetStatusCell({
  row,
  onStatusChange,
}: AssetStatusCellProps) {
  const { t } = useI18n()
  return (
    <AppSelect
      layout="inline"
      value={row.status}
      onValueChange={(next) => onStatusChange(row, next as FeedbackStatus)}
      ariaLabel={`${t.palette.feedbackStatus} ${row.name}`}
      className="h-7 text-xs"
      options={STATUS_OPTIONS.map((st) => ({
        value: st,
        label: t.palette.feedbackStatuses[st],
      }))}
    />
  )
})

export interface AssetActionsCellProps {
  row: AssetTableRow
  onOpenCompare: (row: AssetTableRow) => void
  onOpenRow?: (row: AssetTableRow) => void
}

export const AssetActionsCell = memo(function AssetActionsCell({
  row,
  onOpenCompare,
  onOpenRow,
}: AssetActionsCellProps) {
  const { t } = useI18n()
  return (
    <div className="inline-flex items-center gap-1">
      {row.previewUrl ? (
        <Tooltip content={t.table.compareBtn}>
          <Button
            size="sm"
            variant="ghost"
            aria-label={`${t.table.compareBtn} ${row.name}`}
            onClick={(e) => {
              e.stopPropagation()
              onOpenCompare(row)
            }}
          >
            <Eye className="h-3.5 w-3.5" />
          </Button>
        </Tooltip>
      ) : null}
      {onOpenRow && row.labHref ? (
        <Tooltip content={t.reviews.openInLab}>
          <Button size="sm" variant="soft" asChild>
            <Link
              to={row.labHref}
              aria-label={`${t.reviews.openInLab} ${row.name}`}
              onClick={(e) => {
                if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return
                e.preventDefault()
                e.stopPropagation()
                onOpenRow(row)
              }}
            >
              <ExternalLink className="h-3.5 w-3.5" />
              <span className="sr-only">{t.reviews.openInLab}</span>
            </Link>
          </Button>
        </Tooltip>
      ) : null}
    </div>
  )
})

export interface AssetMobileCardProps {
  row: AssetTableRow
  index: number
  isSelected: boolean
  isActive: boolean
  isPlaying: boolean
  showDomainColumn?: boolean
  onActivate: (index: number, row: AssetTableRow) => void
  onToggleCheck: (idx: number, rowKey: string, shiftKey: boolean) => void
  onTogglePlay: (row: AssetTableRow) => void
  onOpenCompare: (row: AssetTableRow) => void
  onOpenRow?: (row: AssetTableRow) => void
  onStatusChange: (row: AssetTableRow, status: FeedbackStatus) => void
  onNoteCommit: (row: AssetTableRow, nextNote: string) => void
}

export const AssetMobileCard = memo(function AssetMobileCard({
  row,
  index,
  isSelected,
  isActive,
  isPlaying,
  showDomainColumn = false,
  onActivate,
  onToggleCheck,
  onTogglePlay,
  onOpenCompare,
  onOpenRow,
  onStatusChange,
  onNoteCommit,
}: AssetMobileCardProps) {
  const { t } = useI18n()
  const [editingNote, setEditingNote] = useState(false)
  const showNoteInput = row.notes.trim().length > 0 || editingNote

  return (
    <div
      role="group"
      tabIndex={0}
      data-active={isActive ? 'true' : 'false'}
      onClick={(e) => {
        if (isInteractiveEventTarget(e.target)) return
        onActivate(index, row)
      }}
      onKeyDown={(e) => {
        if (e.target === e.currentTarget && (e.key === 'Enter' || e.key === ' ')) {
          e.preventDefault()
          onActivate(index, row)
        }
      }}
      className={cn(
        'space-y-2.5 rounded-[var(--app-radius-surface)] border p-3 text-xs transition-colors',
        isActive
          ? 'border-[var(--app-primary-border)] bg-[var(--app-primary-soft)]/60'
          : 'border-[var(--app-border)] bg-[var(--app-surface)]',
      )}
    >
      {/* Tier 1: Checkbox + Thumbnail/Play + Unobstructed Name & Path */}
      <div className="flex items-start gap-2.5">
        <div className="pt-1">
          <AssetSelectCell
            row={row}
            index={index}
            isSelected={isSelected}
            onToggleCheck={onToggleCheck}
          />
        </div>
        <AssetPreviewCell
          row={row}
          isPlaying={isPlaying}
          onTogglePlay={onTogglePlay}
          onOpenCompare={onOpenCompare}
        />
        <div className="min-w-0 flex-1">
          <AssetNameCell row={row} />
        </div>
      </div>

      {/* Tier 2: Atomic Metadata Badges + Verdict Selector */}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-1.5">
          {showDomainColumn ? <AssetDomainCell row={row} /> : null}
          <AssetKindCell row={row} />
          <AssetGateCell row={row} />
        </div>
        <AssetStatusCell row={row} onStatusChange={onStatusChange} />
      </div>

      {/* Tier 3: Progressive Note Area + Compare / Open-in-Lab Actions */}
      <div className="flex items-center justify-between gap-2 border-t border-[var(--app-border)]/60 pt-2">
        <div className="min-w-0 flex-1">
          {showNoteInput ? (
            <InlineNoteInput
              value={row.notes}
              placeholder={t.table.notesPlaceholder}
              ariaLabel={`${t.table.colNotes} ${row.name}`}
              onCommit={(nextNote) => {
                onNoteCommit(row, nextNote)
                if (!nextNote.trim()) setEditingNote(false)
              }}
            />
          ) : (
            <button
              type="button"
              onClick={() => setEditingNote(true)}
              aria-label={`${t.table.editNote} ${row.name}`}
              className="inline-flex max-w-full cursor-pointer items-center gap-1.5 rounded-md px-1.5 py-1 text-left text-[11px] text-[var(--app-fg-muted)] transition-colors hover:bg-[var(--app-surface-muted)] hover:text-[var(--app-fg)]"
            >
              <MessageSquarePlus className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
              <span className="truncate">{t.table.editNote}</span>
            </button>
          )}
        </div>
        <AssetActionsCell row={row} onOpenCompare={onOpenCompare} onOpenRow={onOpenRow} />
      </div>
    </div>
  )
})
