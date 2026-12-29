import { useEffect, useMemo, useRef } from 'react'
import { useCommandBindings, type CommandDefinition, type ShortcutBinding } from '@gewuyou/gkit-ui'
import type { FeedbackStatus } from '@/api/client'
import { useI18n } from '@/locales'
import { isAudioRow, type AssetTableRow } from './tableUtils'

function isEditableElement(el: EventTarget | null): boolean {
  if (!(el instanceof HTMLElement)) return false
  const tag = el.tagName
  if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || el.isContentEditable) {
    return true
  }
  return Boolean(el.closest('[role="menu"], [role="listbox"], [role="combobox"]'))
}

function hasOpenOverlay(): boolean {
  return Boolean(
    document.querySelector(
      '[role="dialog"], [role="menu"], [role="listbox"], [data-radix-popper-content-wrapper]',
    ),
  )
}

export interface AssetTableKeyboardState {
  compareOpen: boolean
  pageRows: readonly AssetTableRow[]
  activeRow: AssetTableRow | null
  safePage: number
  totalPages: number
  setActiveIndex: (updater: (prev: number) => number) => void
  setLoopAudio: (updater: (prev: boolean) => boolean) => void
  onSelectRow?: (row: AssetTableRow) => void
  onUpdateRow: (row: AssetTableRow, status: FeedbackStatus, notes: string) => void
  togglePlayAudio: (row: AssetTableRow) => void
  stopAudio: () => void
  openCompare: (row: AssetTableRow) => void
  onPageChange: (targetPage: number) => void
}

/**
 * Registers Review Triage keyboard commands via GKit `useCommandBindings` (so `?`
 * displays an accurate live shortcut cheat-sheet) with a standalone fallback listener
 * when rendered outside `<ShortcutProvider>`.
 */
export function useAssetTableKeyboard(state: AssetTableKeyboardState): void {
  const { t } = useI18n()
  const stateRef = useRef(state)
  stateRef.current = state

  const scope = useMemo(
    () => ({
      id: 'asset-table-triage',
      kind: 'page' as const,
      active: () => !stateRef.current.compareOpen && !hasOpenOverlay(),
    }),
    [],
  )

  const commands = useMemo<readonly CommandDefinition[]>(
    () => [
      {
        id: 'table.next-row',
        label: t.wave3.shortcutTableNextRow,
        group: t.wave3.shortcutGroupReview,
        canExecute: () => stateRef.current.pageRows.length > 0,
        execute: () => {
          const s = stateRef.current
          s.setActiveIndex((prev) => {
            const nextIdx = Math.min(s.pageRows.length - 1, prev + 1)
            const row = s.pageRows[nextIdx]
            if (row && s.onSelectRow) s.onSelectRow(row)
            return nextIdx
          })
        },
      },
      {
        id: 'table.prev-row',
        label: t.wave3.shortcutTablePrevRow,
        group: t.wave3.shortcutGroupReview,
        canExecute: () => stateRef.current.pageRows.length > 0,
        execute: () => {
          const s = stateRef.current
          s.setActiveIndex((prev) => {
            const nextIdx = Math.max(0, prev - 1)
            const row = s.pageRows[nextIdx]
            if (row && s.onSelectRow) s.onSelectRow(row)
            return nextIdx
          })
        },
      },
      {
        id: 'table.approve',
        label: t.verdictBar.approve,
        group: t.wave3.shortcutGroupReview,
        canExecute: () => Boolean(stateRef.current.activeRow),
        execute: () => {
          const row = stateRef.current.activeRow
          if (row) stateRef.current.onUpdateRow(row, 'approved', row.notes)
        },
      },
      {
        id: 'table.revise',
        label: t.verdictBar.revise,
        group: t.wave3.shortcutGroupReview,
        canExecute: () => Boolean(stateRef.current.activeRow),
        execute: () => {
          const row = stateRef.current.activeRow
          if (row) stateRef.current.onUpdateRow(row, 'revise', row.notes)
        },
      },
      {
        id: 'table.drop',
        label: t.verdictBar.drop,
        group: t.wave3.shortcutGroupReview,
        canExecute: () => Boolean(stateRef.current.activeRow),
        execute: () => {
          const row = stateRef.current.activeRow
          if (row) stateRef.current.onUpdateRow(row, 'dropped', row.notes)
        },
      },
      {
        id: 'table.compare',
        label: t.wave3.shortcutTableCompare,
        group: t.wave3.shortcutGroupReview,
        canExecute: () => Boolean(stateRef.current.activeRow),
        execute: () => {
          const row = stateRef.current.activeRow
          if (row) stateRef.current.openCompare(row)
        },
      },
      {
        id: 'table.play-or-preview',
        label: t.wave3.shortcutTablePreview,
        group: t.wave3.shortcutGroupReview,
        canExecute: () => Boolean(stateRef.current.activeRow),
        execute: () => {
          const row = stateRef.current.activeRow
          if (!row) return
          if (isAudioRow(row)) stateRef.current.togglePlayAudio(row)
          else if (row.previewUrl) stateRef.current.openCompare(row)
        },
      },
      {
        id: 'table.prev-page',
        label: t.wave3.shortcutTablePrevPage,
        group: t.wave3.shortcutGroupReview,
        canExecute: () => stateRef.current.safePage > 1,
        execute: () => stateRef.current.onPageChange(stateRef.current.safePage - 1),
      },
      {
        id: 'table.next-page',
        label: t.wave3.shortcutTableNextPage,
        group: t.wave3.shortcutGroupReview,
        canExecute: () => stateRef.current.safePage < stateRef.current.totalPages,
        execute: () => stateRef.current.onPageChange(stateRef.current.safePage + 1),
      },
    ],
    [t],
  )

  const bindings = useMemo<readonly ShortcutBinding[]>(
    () => [
      { command: 'table.next-row', keys: ['J', 'ArrowDown'], category: 'navigation' },
      { command: 'table.prev-row', keys: ['K', 'ArrowUp'], category: 'navigation' },
      { command: 'table.approve', keys: ['A'], category: 'action' },
      { command: 'table.revise', keys: ['R'], category: 'action' },
      { command: 'table.drop', keys: ['X'], category: 'action' },
      { command: 'table.compare', keys: ['C'], category: 'action' },
      { command: 'table.play-or-preview', keys: ['Space'], category: 'action' },
      { command: 'table.prev-page', keys: ['['], category: 'navigation' },
      { command: 'table.next-page', keys: [']'], category: 'navigation' },
    ],
    [],
  )

  useCommandBindings(scope, commands, bindings)

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const s = stateRef.current
      if (
        e.defaultPrevented ||
        s.compareOpen ||
        e.ctrlKey ||
        e.metaKey ||
        e.altKey ||
        isEditableElement(e.target) ||
        hasOpenOverlay()
      ) {
        return
      }
      const key = e.key.toLowerCase()
      if (key === 's') {
        s.stopAudio()
        return
      }
      if (key === 'l') {
        s.setLoopAudio((prev) => !prev)
        return
      }
      if (e.key === '[' && s.safePage > 1) {
        e.preventDefault()
        s.onPageChange(s.safePage - 1)
        return
      }
      if (e.key === ']' && s.safePage < s.totalPages) {
        e.preventDefault()
        s.onPageChange(s.safePage + 1)
        return
      }
      if (s.pageRows.length === 0) return
      if (key === 'j' || e.key === 'ArrowDown') {
        e.preventDefault()
        s.setActiveIndex((prev) => {
          const nextIdx = Math.min(s.pageRows.length - 1, prev + 1)
          const row = s.pageRows[nextIdx]
          if (row && s.onSelectRow) s.onSelectRow(row)
          return nextIdx
        })
      } else if (key === 'k' || e.key === 'ArrowUp') {
        e.preventDefault()
        s.setActiveIndex((prev) => {
          const nextIdx = Math.max(0, prev - 1)
          const row = s.pageRows[nextIdx]
          if (row && s.onSelectRow) s.onSelectRow(row)
          return nextIdx
        })
      } else if (e.key === ' ' && s.activeRow) {
        e.preventDefault()
        if (isAudioRow(s.activeRow)) s.togglePlayAudio(s.activeRow)
        else if (s.activeRow.previewUrl) s.openCompare(s.activeRow)
      } else if (key === 'c' && s.activeRow) {
        e.preventDefault()
        s.openCompare(s.activeRow)
      } else if (key === 'a' && s.activeRow) {
        e.preventDefault()
        s.onUpdateRow(s.activeRow, 'approved', s.activeRow.notes)
      } else if (key === 'r' && s.activeRow) {
        e.preventDefault()
        s.onUpdateRow(s.activeRow, 'revise', s.activeRow.notes)
      } else if (key === 'x' && s.activeRow) {
        e.preventDefault()
        s.onUpdateRow(s.activeRow, 'dropped', s.activeRow.notes)
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [])
}
