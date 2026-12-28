import type { MouseEvent } from 'react'
import { Link } from 'react-router-dom'
import { CheckCircle2, ExternalLink, Eye, Pause, Play, Volume2, XCircle } from 'lucide-react'
import type { FeedbackStatus } from '@/api/client'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppSelect } from '@/components/AppSelect'
import { cn } from '@/components/cn'
import { useI18n } from '@/locales'
import { isAudioRow, isImageRow, type AssetTableRow } from './tableUtils'

const STATUS_OPTIONS: readonly FeedbackStatus[] = ['pending', 'approved', 'revise', 'dropped']

export interface AssetTableRowItemProps {
  row: AssetTableRow
  index: number
  isSelected: boolean
  isActive: boolean
  isPlaying: boolean
  noteVal: string
  onActivate: () => void
  onToggleCheck: (idx: number, rowKey: string, e: MouseEvent) => void
  onTogglePlay: (row: AssetTableRow) => void
  onOpenCompare: (row: AssetTableRow) => void
  onOpenRow?: (row: AssetTableRow) => void
  onStatusChange: (status: FeedbackStatus) => void
  onNoteChange: (val: string) => void
  onNoteCommit: () => void
}

export function AssetTableRowItem({
  row,
  index,
  isSelected,
  isActive,
  isPlaying,
  noteVal,
  onActivate,
  onToggleCheck,
  onTogglePlay,
  onOpenCompare,
  onOpenRow,
  onStatusChange,
  onNoteChange,
  onNoteCommit,
}: AssetTableRowItemProps) {
  const { t } = useI18n()
  const asepriteSrc =
    typeof row.metadata?.asepriteSource === 'string' ? row.metadata.asepriteSource : null

  return (
    <tr
      data-active={isActive ? 'true' : 'false'}
      onClick={onActivate}
      className={cn(
        'transition-colors',
        isActive ? 'bg-[var(--app-primary-soft)]' : 'hover:bg-[var(--app-surface-hover)]',
      )}
    >
      <td className="px-2.5 py-2">
        <input
          type="checkbox"
          checked={isSelected}
          aria-label={`Select ${row.name}`}
          onClick={(e) => {
            e.stopPropagation()
            onToggleCheck(index, row.rowKey, e)
          }}
          onChange={() => undefined}
        />
      </td>
      <td className="px-2 py-1.5">
        {isImageRow(row) && row.previewUrl ? (
          <button
            type="button"
            onClick={(e) => {
              e.stopPropagation()
              onOpenCompare(row)
            }}
            className="flex h-10 w-10 cursor-pointer items-center justify-center overflow-hidden rounded border border-[var(--app-border)] bg-[var(--app-surface-muted)]"
          >
            <img
              src={row.previewUrl}
              alt={row.name}
              loading="lazy"
              className="max-h-full max-w-full object-contain"
            />
          </button>
        ) : isAudioRow(row) && row.previewUrl ? (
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
        ) : (
          <span className="inline-flex h-8 w-8 items-center justify-center rounded border border-[var(--app-border)] bg-[var(--app-surface-muted)] text-[var(--app-fg-faint)]">
            <Volume2 className="h-3.5 w-3.5 opacity-40" />
          </span>
        )}
      </td>
      <td className="px-2.5 py-2">
        <div className="flex flex-wrap items-center gap-1.5">
          <span className="font-semibold text-[var(--app-fg)]">{row.name}</span>
          {row.gitStatus && row.gitStatus !== 'clean' ? (
            <AppBadge tone="warning">
              {row.gitStatus === 'modified'
                ? t.table.gitModified
                : row.gitStatus === 'added'
                  ? t.table.gitAdded
                  : t.table.gitUntracked}
            </AppBadge>
          ) : null}
          {row.stale ? <AppBadge tone="danger">{t.table.staleBadge}</AppBadge> : null}
          {asepriteSrc ? (
            <AppBadge tone="info" title={asepriteSrc}>
              {t.observed.asepriteLinked}
            </AppBadge>
          ) : null}
        </div>
        <div className="max-w-[320px] truncate font-mono text-[10px] text-[var(--app-fg-faint)]">
          {row.relPath || row.targetId}
        </div>
      </td>
      <td className="px-2 py-2">
        <div className="flex flex-col gap-0.5">
          <AppBadge tone="primary">{t.reviews.domains[row.domain]}</AppBadge>
          {row.kind ? (
            <span className="truncate font-mono text-[10px] text-[var(--app-fg-muted)]">
              {row.kind}
            </span>
          ) : null}
        </div>
      </td>
      <td className="px-2 py-2">
        <AppBadge tone={row.auditPassed && row.failCount === 0 ? 'success' : 'danger'}>
          {row.auditPassed && row.failCount === 0 ? (
            <CheckCircle2 className="h-3 w-3" />
          ) : (
            <XCircle className="h-3 w-3" />
          )}
          <span>
            {row.auditPassed && row.failCount === 0
              ? t.reviews.auditPass
              : `${row.failCount} ${t.reviews.auditFail}`}
          </span>
        </AppBadge>
      </td>
      <td className="px-2 py-2" onClick={(e) => e.stopPropagation()}>
        <AppSelect
          value={row.status}
          onValueChange={(next) => onStatusChange(next as FeedbackStatus)}
          ariaLabel={`${t.palette.feedbackStatus} ${row.name}`}
          className="h-7 w-full text-xs"
          options={STATUS_OPTIONS.map((st) => ({
            value: st,
            label: t.palette.feedbackStatuses[st],
          }))}
        />
      </td>
      <td className="px-2 py-2" onClick={(e) => e.stopPropagation()}>
        <input
          type="text"
          value={noteVal}
          onChange={(e) => onNoteChange(e.target.value)}
          onBlur={onNoteCommit}
          onKeyDown={(e) => {
            if (e.key === 'Enter') {
              e.preventDefault()
              onNoteCommit()
            }
          }}
          placeholder={t.table.notesPlaceholder}
          aria-label={`${t.table.colNotes} ${row.name}`}
          className="h-7 w-full rounded-[var(--app-radius-control)] border border-[var(--app-border-control)] bg-[var(--app-surface-muted)] px-2 text-xs text-[var(--app-fg)] placeholder:text-[var(--app-fg-faint)]"
        />
      </td>
      <td className="px-2.5 py-2 text-right" onClick={(e) => e.stopPropagation()}>
        <div className="inline-flex items-center gap-1">
          {row.previewUrl ? (
            <AppButton
              size="sm"
              variant="ghost"
              aria-label={`${t.table.compareBtn} ${row.name}`}
              onClick={() => onOpenCompare(row)}
            >
              <Eye className="h-3.5 w-3.5" />
            </AppButton>
          ) : null}
          {onOpenRow && row.labHref ? (
            <AppButton size="sm" variant="soft" asChild>
              <Link
                to={row.labHref}
                aria-label={`${t.reviews.openInLab} ${row.name}`}
                onClick={() => onOpenRow(row)}
              >
                <ExternalLink className="h-3.5 w-3.5" />
                <span className="sr-only">{t.reviews.openInLab}</span>
              </Link>
            </AppButton>
          ) : null}
        </div>
      </td>
    </tr>
  )
}
