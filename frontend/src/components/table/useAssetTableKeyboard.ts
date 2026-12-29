import { useEffect, useRef } from 'react'
import type { FeedbackStatus } from '@/api/client'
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
 * Binds window keyboard shortcuts once and reads latest table state through a ref
 * so typing or data refreshes never churn global event listeners.
 */
export function useAssetTableKeyboard(state: AssetTableKeyboardState): void {
  const stateRef = useRef(state)
  stateRef.current = state

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const s = stateRef.current
      if (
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
      } else if (key === 's') {
        s.stopAudio()
      } else if (key === 'l') {
        s.setLoopAudio((prev) => !prev)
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
