import { useEffect, useMemo, useRef, useState, type MouseEvent } from 'react'
import { Check, Copy, Repeat, RotateCcw, Search, X } from 'lucide-react'
import type { AssetDomain, FeedbackStatus } from '@/api/client'
import { AppButton } from '@/components/AppButton'
import { AppSelect } from '@/components/AppSelect'
import { cn } from '@/components/cn'
import { CompareLightbox, type CompareTarget } from '@/components/compare/CompareLightbox'
import { useI18n } from '@/locales'
import { AssetTableRowItem } from './AssetTableRowItem'
import {
  buildAiRevisionCommand,
  filterAndSortRows,
  isAudioRow,
  type AssetTableRow,
  type TablePreset,
  type TableSortKey,
} from './tableUtils'

export interface AssetDataTableProps {
  workspaceSlug: string
  rows: readonly AssetTableRow[]
  loading?: boolean
  showDomainFilter?: boolean
  initialPreset?: TablePreset
  onUpdateRow: (row: AssetTableRow, status: FeedbackStatus, notes: string) => void
  onBatchUpdate?: (rows: readonly AssetTableRow[], status: FeedbackStatus) => void
  onOpenRow?: (row: AssetTableRow) => void
  onSelectRow?: (row: AssetTableRow) => void
  onCopySuccess?: (msg: string) => void
}

const DOMAIN_OPTIONS: readonly ('all' | AssetDomain)[] = [
  'all',
  'palette',
  'uichrome',
  'sprite',
  'audio',
  'portrait',
  'mediaqa',
]

function isEditableElement(el: EventTarget | null): boolean {
  if (!(el instanceof HTMLElement)) return false
  const tag = el.tagName
  return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || el.isContentEditable
}

export function AssetDataTable({
  workspaceSlug,
  rows,
  loading = false,
  showDomainFilter = false,
  initialPreset = 'all',
  onUpdateRow,
  onBatchUpdate,
  onOpenRow,
  onSelectRow,
  onCopySuccess,
}: AssetDataTableProps) {
  const { t } = useI18n()
  const [search, setSearch] = useState('')
  const [preset, setPreset] = useState<TablePreset>(initialPreset)
  const [domainFilter, setDomainFilter] = useState<'all' | AssetDomain>('all')
  const [sortKey, setSortKey] = useState<TableSortKey>('name')
  const [selectedKeys, setSelectedKeys] = useState<Set<string>>(() => new Set())
  const [activeIndex, setActiveIndex] = useState(0)
  const [draftNotes, setDraftNotes] = useState<Record<string, string>>({})
  const [compareTarget, setCompareTarget] = useState<CompareTarget | null>(null)
  const [compareRow, setCompareRow] = useState<AssetTableRow | null>(null)
  const [playingKey, setPlayingKey] = useState<string | null>(null)
  const [loopAudio, setLoopAudio] = useState(false)
  const lastClickedIdxRef = useRef<number | null>(null)
  const audioRef = useRef<HTMLAudioElement | null>(null)

  const visibleRows = useMemo(
    () => filterAndSortRows(rows, { search, preset, domainFilter, sortKey }),
    [rows, search, preset, domainFilter, sortKey],
  )
  const clampedIndex = visibleRows.length > 0 ? Math.min(activeIndex, visibleRows.length - 1) : 0
  const activeRow = visibleRows[clampedIndex] ?? null

  useEffect(() => {
    if (audioRef.current) audioRef.current.loop = loopAudio
  }, [loopAudio])

  useEffect(
    () => () => {
      audioRef.current?.pause()
      audioRef.current = null
    },
    [],
  )

  const stopAudio = () => {
    if (audioRef.current) {
      audioRef.current.pause()
      audioRef.current.currentTime = 0
    }
    setPlayingKey(null)
  }

  const togglePlayAudio = (row: AssetTableRow) => {
    if (!row.previewUrl) return
    if (playingKey === row.rowKey && audioRef.current) {
      audioRef.current.pause()
      setPlayingKey(null)
      return
    }
    audioRef.current?.pause()
    const el = new Audio(row.previewUrl)
    el.loop = loopAudio
    el.onended = () => setPlayingKey((cur) => (cur === row.rowKey ? null : cur))
    audioRef.current = el
    setPlayingKey(row.rowKey)
    void el.play().catch(() => setPlayingKey(null))
  }

  const openCompare = (row: AssetTableRow) => {
    setCompareRow(row)
    setCompareTarget({
      id: row.targetId,
      name: row.name,
      relPath: row.relPath,
      mimeType: row.mimeType,
      previewUrl: row.previewUrl,
      headPreviewUrl: row.headPreviewUrl,
      status: row.status,
    })
  }

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (compareTarget || isEditableElement(e.target) || visibleRows.length === 0) return
      const key = e.key.toLowerCase()
      if (key === 'j' || e.key === 'ArrowDown') {
        e.preventDefault()
        setActiveIndex((prev) => {
          const next = Math.min(visibleRows.length - 1, prev + 1)
          const row = visibleRows[next]
          if (row && onSelectRow) onSelectRow(row)
          return next
        })
      } else if (key === 'k' || e.key === 'ArrowUp') {
        e.preventDefault()
        setActiveIndex((prev) => {
          const next = Math.max(0, prev - 1)
          const row = visibleRows[next]
          if (row && onSelectRow) onSelectRow(row)
          return next
        })
      } else if (e.key === ' ' && activeRow) {
        e.preventDefault()
        if (isAudioRow(activeRow)) togglePlayAudio(activeRow)
        else if (activeRow.previewUrl) openCompare(activeRow)
      } else if (key === 's') {
        stopAudio()
      } else if (key === 'l') {
        setLoopAudio((prev) => !prev)
      } else if (key === 'c' && activeRow) {
        e.preventDefault()
        openCompare(activeRow)
      } else if (key === 'a' && activeRow) {
        e.preventDefault()
        onUpdateRow(activeRow, 'approved', draftNotes[activeRow.rowKey] ?? activeRow.notes)
      } else if (key === 'r' && activeRow) {
        e.preventDefault()
        onUpdateRow(activeRow, 'revise', draftNotes[activeRow.rowKey] ?? activeRow.notes)
      } else if (key === 'x' && activeRow) {
        e.preventDefault()
        onUpdateRow(activeRow, 'dropped', draftNotes[activeRow.rowKey] ?? activeRow.notes)
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  })

  const toggleRowCheck = (idx: number, rowKey: string, e: MouseEvent) => {
    setSelectedKeys((prev) => {
      const next = new Set(prev)
      if (e.shiftKey && lastClickedIdxRef.current !== null) {
        const start = Math.min(lastClickedIdxRef.current, idx)
        const end = Math.max(lastClickedIdxRef.current, idx)
        for (let i = start; i <= end; i++) {
          const item = visibleRows[i]
          if (item) next.add(item.rowKey)
        }
      } else if (next.has(rowKey)) {
        next.delete(rowKey)
      } else {
        next.add(rowKey)
      }
      return next
    })
    lastClickedIdxRef.current = idx
  }

  const allVisibleSelected =
    visibleRows.length > 0 && visibleRows.every((r) => selectedKeys.has(r.rowKey))
  const selectedRows = useMemo(
    () => visibleRows.filter((r) => selectedKeys.has(r.rowKey)),
    [visibleRows, selectedKeys],
  )

  const applyBatch = (status: FeedbackStatus) => {
    if (selectedRows.length === 0) return
    if (onBatchUpdate) {
      onBatchUpdate(selectedRows, status)
    } else {
      for (const row of selectedRows) {
        onUpdateRow(row, status, draftNotes[row.rowKey] ?? row.notes)
      }
    }
    setSelectedKeys(new Set())
  }

  const handleCopyAiCmd = async () => {
    const targets =
      selectedRows.length > 0 ? selectedRows : visibleRows.filter((r) => r.status === 'revise')
    try {
      await navigator.clipboard.writeText(buildAiRevisionCommand(workspaceSlug, targets))
      onCopySuccess?.(t.table.aiCommandCopied)
    } catch {
      // Ignore clipboard failures.
    }
  }

  const presetItems: readonly { id: TablePreset; label: string }[] = [
    { id: 'all', label: t.table.presetAll },
    { id: 'changed', label: t.table.presetChanged },
    { id: 'unreviewed', label: t.table.presetUnreviewed },
    { id: 'revise', label: t.table.presetRevise },
    { id: 'failed', label: t.table.presetFailed },
    { id: 'staged', label: t.table.presetStaged },
  ]

  return (
    <div className="space-y-2.5" data-testid="asset-data-table">
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--app-radius-surface)] border border-[var(--app-border)] bg-[var(--app-surface)] p-2.5">
        <div className="flex flex-wrap items-center gap-1.5">
          <div className="relative">
            <Search className="pointer-events-none absolute top-2 left-2.5 h-3.5 w-3.5 text-[var(--app-fg-muted)]" />
            <input
              type="text"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder={t.table.searchPlaceholder}
              aria-label={t.table.searchPlaceholder}
              className="h-7 w-56 rounded-[var(--app-radius-control)] border border-[var(--app-border-control)] bg-[var(--app-surface-muted)] pr-2 pl-8 text-xs text-[var(--app-fg)] placeholder:text-[var(--app-fg-faint)]"
            />
          </div>
          <div className="flex flex-wrap items-center gap-1">
            {presetItems.map((p) => (
              <button
                key={p.id}
                type="button"
                aria-pressed={preset === p.id}
                onClick={() => setPreset(p.id)}
                className={cn(
                  'cursor-pointer rounded-full border px-2 py-0.5 text-[11px] font-medium transition-colors',
                  preset === p.id
                    ? 'border-[var(--app-primary)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]'
                    : 'border-[var(--app-border)] bg-[var(--app-surface-muted)] text-[var(--app-fg-muted)] hover:text-[var(--app-fg)]',
                )}
              >
                {p.label}
              </button>
            ))}
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          <div className="w-32">
            <AppSelect
              value={sortKey}
              onValueChange={(v) => setSortKey(v as TableSortKey)}
              ariaLabel={t.table.sortLabel}
              className="h-7 w-full text-xs"
              options={[
                { value: 'name', label: t.table.sortName },
                { value: 'status', label: t.table.sortStatus },
                { value: 'gate', label: t.table.sortGate },
                { value: 'updated', label: t.table.sortUpdated },
              ]}
            />
          </div>
          <AppButton
            size="sm"
            variant={loopAudio ? 'soft' : 'ghost'}
            onClick={() => setLoopAudio((prev) => !prev)}
            title={t.table.loopAudio}
            aria-label={t.table.loopAudio}
          >
            <Repeat className="h-3.5 w-3.5" />
          </AppButton>
          <AppButton size="sm" variant="secondary" onClick={() => void handleCopyAiCmd()}>
            <Copy className="h-3.5 w-3.5" />
            {t.table.copyAiCommand}
          </AppButton>
        </div>
      </div>

      {showDomainFilter ? (
        <div className="flex flex-wrap items-center gap-1 px-0.5">
          {DOMAIN_OPTIONS.map((dom) => (
            <button
              key={dom}
              type="button"
              aria-pressed={domainFilter === dom}
              onClick={() => setDomainFilter(dom)}
              className={cn(
                'cursor-pointer rounded-full border px-2.5 py-0.5 text-[11px] font-medium transition-colors',
                domainFilter === dom
                  ? 'border-[var(--app-primary)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]'
                  : 'border-[var(--app-border)] bg-[var(--app-surface)] text-[var(--app-fg-muted)] hover:text-[var(--app-fg)]',
              )}
            >
              {dom === 'all' ? t.reviews.allDomains : t.reviews.domains[dom]}
            </button>
          ))}
        </div>
      ) : null}

      {selectedRows.length > 0 ? (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--app-radius-control)] border border-[var(--app-primary-border)] bg-[var(--app-primary-soft)] px-3 py-1.5 text-xs">
          <span className="font-semibold text-[var(--app-primary-text)]">
            {selectedRows.length} {t.table.selectedCount}
          </span>
          <div className="flex flex-wrap items-center gap-1.5">
            <AppButton size="sm" variant="soft" onClick={() => applyBatch('approved')}>
              <Check className="h-3.5 w-3.5" />
              {t.table.batchApprove}
            </AppButton>
            <AppButton size="sm" variant="secondary" onClick={() => applyBatch('revise')}>
              <RotateCcw className="h-3.5 w-3.5" />
              {t.table.batchRevise}
            </AppButton>
            <AppButton size="sm" variant="ghost" onClick={() => applyBatch('dropped')}>
              <X className="h-3.5 w-3.5" />
              {t.table.batchDrop}
            </AppButton>
          </div>
        </div>
      ) : null}

      <div className="overflow-x-auto rounded-[var(--app-radius-surface)] border border-[var(--app-border)] bg-[var(--app-surface)]">
        <table className="w-full border-collapse text-left text-xs">
          <thead className="border-b border-[var(--app-border)] bg-[var(--app-surface-muted)] text-[11px] font-semibold text-[var(--app-fg-muted)]">
            <tr>
              <th className="w-9 px-2.5 py-2">
                <input
                  type="checkbox"
                  checked={allVisibleSelected}
                  aria-label="Select all"
                  onChange={(e) =>
                    setSelectedKeys(
                      e.target.checked ? new Set(visibleRows.map((r) => r.rowKey)) : new Set(),
                    )
                  }
                />
              </th>
              <th className="w-16 px-2 py-2">{t.table.colPreview}</th>
              <th className="min-w-[200px] px-2.5 py-2">{t.table.colAsset}</th>
              <th className="w-32 px-2 py-2">{t.table.colDomain}</th>
              <th className="w-24 px-2 py-2">{t.table.colGate}</th>
              <th className="w-32 px-2 py-2">{t.table.colStatus}</th>
              <th className="min-w-[180px] px-2 py-2">{t.table.colNotes}</th>
              <th className="w-28 px-2.5 py-2 text-right">{t.table.colActions}</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[var(--app-border)]">
            {loading ? (
              <tr>
                <td colSpan={8} className="py-10 text-center text-sm text-[var(--app-fg-muted)]">
                  {t.app.loading}
                </td>
              </tr>
            ) : visibleRows.length === 0 ? (
              <tr>
                <td colSpan={8} className="py-10 text-center text-sm text-[var(--app-fg-muted)]">
                  {t.table.emptyFiltered}
                </td>
              </tr>
            ) : (
              visibleRows.map((row, idx) => {
                const noteVal = draftNotes[row.rowKey] ?? row.notes
                return (
                  <AssetTableRowItem
                    key={row.rowKey}
                    row={row}
                    index={idx}
                    isSelected={selectedKeys.has(row.rowKey)}
                    isActive={idx === clampedIndex}
                    isPlaying={playingKey === row.rowKey}
                    noteVal={noteVal}
                    onActivate={() => {
                      setActiveIndex(idx)
                      onSelectRow?.(row)
                    }}
                    onToggleCheck={toggleRowCheck}
                    onTogglePlay={togglePlayAudio}
                    onOpenCompare={openCompare}
                    onOpenRow={onOpenRow}
                    onStatusChange={(next) => onUpdateRow(row, next, noteVal)}
                    onNoteChange={(val) =>
                      setDraftNotes((prev) => ({ ...prev, [row.rowKey]: val }))
                    }
                    onNoteCommit={() => {
                      if (noteVal !== row.notes) onUpdateRow(row, row.status, noteVal)
                    }}
                  />
                )
              })
            )}
          </tbody>
        </table>
      </div>

      <div className="px-1 text-[11px] text-[var(--app-fg-faint)]">{t.table.shortcutsHint}</div>

      <CompareLightbox
        open={Boolean(compareTarget)}
        onOpenChange={(open) => {
          if (!open) {
            setCompareTarget(null)
            setCompareRow(null)
          }
        }}
        target={compareTarget}
        onVerdict={(status) => {
          if (compareRow) {
            onUpdateRow(compareRow, status, draftNotes[compareRow.rowKey] ?? compareRow.notes)
          }
          setCompareTarget(null)
          setCompareRow(null)
        }}
      />
    </div>
  )
}
