import { useCallback, useEffect, useRef, useState } from 'react'
import { useDraftState, useRegisterUnsavedChanges } from '@gewuyou/gkit-ui'
import { useTabStore } from '@/app/tabStore'

export interface DraftHistoryEntry<T> {
  id: string
  label: string
  timestamp: number
  snapshot: T
}

export interface UseStudioDraftOptions<T> {
  workspaceSlug: string
  specId: string
  sourceSpec?: T
  tabPath?: string
  label?: string
  maxHistory?: number
  historyDebounceMs?: number
  enableShortcuts?: boolean
  onSync?: (cloned: T) => void
  onClear?: () => void
}

function isEditableTarget(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false
  const tag = target.tagName
  return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || target.isContentEditable
}

const DEFAULT_MAX_HISTORY = 80
const DEFAULT_DEBOUNCE_MS = 280

export function useStudioDraft<T>({
  workspaceSlug,
  specId,
  sourceSpec,
  tabPath,
  label,
  maxHistory = DEFAULT_MAX_HISTORY,
  historyDebounceMs = DEFAULT_DEBOUNCE_MS,
  enableShortcuts = true,
  onSync,
  onClear,
}: UseStudioDraftOptions<T>) {
  const resourceKey = sourceSpec ? `${workspaceSlug}:${specId}` : `${workspaceSlug}:__empty__`
  const draftState = useDraftState<T>({
    source: sourceSpec,
    resourceKey,
    maxHistory,
    historyDebounceMs,
  })

  const [historyEntries, setHistoryEntries] = useState<DraftHistoryEntry<T>[]>([])
  const lastHistoryAtRef = useRef(0)
  const historySeqRef = useRef(1)
  const prevResourceKeyRef = useRef<string | null>(null)
  const onSyncRef = useRef(onSync)
  onSyncRef.current = onSync
  const onClearRef = useRef(onClear)
  onClearRef.current = onClear

  const setTabDirty = useTabStore((s) => s.setTabDirty)
  const activeTabId = useTabStore((s) => s.activeTabId)
  const effectiveTabPath = tabPath ?? activeTabId ?? ''

  useRegisterUnsavedChanges(
    resourceKey,
    draftState.isDirty,
    label ?? (specId || workspaceSlug || 'Studio draft'),
  )

  useEffect(() => {
    if (!effectiveTabPath) return
    setTabDirty(effectiveTabPath, draftState.isDirty)
    return () => {
      setTabDirty(effectiveTabPath, false)
    }
  }, [effectiveTabPath, draftState.isDirty, setTabDirty])

  useEffect(() => {
    if (prevResourceKeyRef.current === resourceKey) return
    prevResourceKeyRef.current = resourceKey
    setHistoryEntries([])
    if (sourceSpec) {
      onSyncRef.current?.(structuredClone(sourceSpec))
    } else {
      onClearRef.current?.()
    }
  }, [resourceKey, sourceSpec])

  const recordHistory = useCallback(
    (snapshot: T, editLabel?: string, immediate = false) => {
      const now = Date.now()
      const coalesce = !immediate && now - lastHistoryAtRef.current < historyDebounceMs
      lastHistoryAtRef.current = now
      const cloned = structuredClone(snapshot)
      setHistoryEntries((prev) => {
        if (coalesce && prev.length > 0) {
          const head = prev[0]!
          return [{ ...head, timestamp: now, snapshot: cloned }, ...prev.slice(1)]
        }
        const entry: DraftHistoryEntry<T> = {
          id: `h-${historySeqRef.current++}`,
          label: editLabel ?? 'Edit',
          timestamp: now,
          snapshot: cloned,
        }
        return [entry, ...prev].slice(0, maxHistory)
      })
    },
    [historyDebounceMs, maxHistory],
  )

  const mutateSpec = useCallback(
    (updater: (prev: T) => T, opts?: { label?: string; immediate?: boolean }) => {
      draftState.update(
        (prev) => {
          const next = updater(prev)
          recordHistory(next, opts?.label, Boolean(opts?.immediate))
          return next
        },
        { immediate: opts?.immediate },
      )
    },
    [draftState, recordHistory],
  )

  const restoreHistoryEntry = useCallback(
    (entry: DraftHistoryEntry<T>) => {
      draftState.update(structuredClone(entry.snapshot), { immediate: true })
    },
    [draftState],
  )

  const syncSaved = useCallback(
    (saved: T, _savedId?: string) => {
      const cloned = structuredClone(saved)
      draftState.markSaved(cloned)
      setHistoryEntries([])
      onSyncRef.current?.(cloned)
    },
    [draftState],
  )

  const reloadDisk = useCallback(() => {
    draftState.reloadSource()
    setHistoryEntries([])
    if (sourceSpec) {
      onSyncRef.current?.(structuredClone(sourceSpec))
    }
  }, [draftState, sourceSpec])

  useEffect(() => {
    if (!enableShortcuts) return
    const onKeyDown = (event: KeyboardEvent) => {
      if (isEditableTarget(event.target)) return
      const mod = event.metaKey || event.ctrlKey
      if (!mod) return
      const key = event.key.toLowerCase()
      if (key === 'z' && !event.shiftKey && draftState.canUndo) {
        event.preventDefault()
        draftState.undo()
      } else if (((key === 'z' && event.shiftKey) || key === 'y') && draftState.canRedo) {
        event.preventDefault()
        draftState.redo()
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [enableShortcuts, draftState])

  return {
    draftSpec: draftState.draft,
    isDirty: draftState.isDirty,
    hasConflict: draftState.hasConflict,
    canUndo: draftState.canUndo,
    canRedo: draftState.canRedo,
    historyEntries,
    mutateSpec,
    beginTransaction: draftState.beginTransaction,
    commitTransaction: draftState.commitTransaction,
    cancelTransaction: draftState.cancelTransaction,
    undo: draftState.undo,
    redo: draftState.redo,
    restoreHistoryEntry,
    syncSaved,
    keepLocal: draftState.keepLocal,
    reloadDisk,
  }
}
