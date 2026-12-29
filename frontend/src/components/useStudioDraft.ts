import { useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react'
import { UNSAFE_LocationContext } from 'react-router-dom'
import {
  useCommandBindings,
  useDraftState,
  useRegisterUnsavedChanges,
  type CommandDefinition,
  type ShortcutBinding,
} from '@gewuyou/gkit-ui'
import { makeTabId, useTabStore } from '@/app/tabStore'
import { useI18n } from '@/locales'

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
  onSave?: (draft: T) => void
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
const DRAFT_SHORTCUT_SCOPE = { id: 'studio-draft', kind: 'page' as const }

export function useStudioDraft<T>({
  workspaceSlug,
  specId,
  sourceSpec,
  tabPath,
  label,
  maxHistory = DEFAULT_MAX_HISTORY,
  historyDebounceMs = DEFAULT_DEBOUNCE_MS,
  enableShortcuts = true,
  onSave,
  onSync,
  onClear,
}: UseStudioDraftOptions<T>) {
  const { t } = useI18n()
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
  const onSaveRef = useRef(onSave)
  onSaveRef.current = onSave
  const draftStateRef = useRef(draftState)
  draftStateRef.current = draftState
  const draftRef = useRef<T | null>(draftState.draft)
  draftRef.current = draftState.draft

  const setTabDirty = useTabStore((s) => s.setTabDirty)
  const locationCtx = useContext(UNSAFE_LocationContext)
  const effectiveTabPath = tabPath ?? locationCtx?.location?.pathname ?? ''
  const unsavedEntryId = effectiveTabPath ? makeTabId(effectiveTabPath) : resourceKey

  const reloadDisk = useCallback(() => {
    draftStateRef.current.reloadSource()
    setHistoryEntries([])
    if (sourceSpec) {
      const cloned = structuredClone(sourceSpec)
      draftRef.current = cloned
      onSyncRef.current?.(cloned)
    } else {
      draftRef.current = null
    }
  }, [sourceSpec])

  useRegisterUnsavedChanges(unsavedEntryId, draftState.isDirty, {
    label: label ?? (specId || workspaceSlug || 'Studio draft'),
    discard: reloadDisk,
  })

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
      const current = draftRef.current
      if (current == null) return
      const next = updater(current)
      draftRef.current = next
      draftStateRef.current.update(next, { immediate: opts?.immediate })
      recordHistory(next, opts?.label, Boolean(opts?.immediate))
    },
    [recordHistory],
  )

  const restoreHistoryEntry = useCallback((entry: DraftHistoryEntry<T>) => {
    const cloned = structuredClone(entry.snapshot)
    draftRef.current = cloned
    draftStateRef.current.update(cloned, { immediate: true })
  }, [])

  const syncSaved = useCallback((saved: T, _savedId?: string) => {
    const cloned = structuredClone(saved)
    draftRef.current = cloned
    draftStateRef.current.markSaved(cloned)
    setHistoryEntries([])
    onSyncRef.current?.(cloned)
  }, [])

  const draftScope = useMemo(
    () => ({
      ...DRAFT_SHORTCUT_SCOPE,
      active: () => enableShortcuts && draftRef.current != null,
    }),
    [enableShortcuts],
  )

  const draftCommands = useMemo<readonly CommandDefinition[]>(
    () => [
      {
        id: 'studio.draft.save',
        label: t.wave3.shortcutSaveDraft,
        group: t.wave3.shortcutGroupDraft,
        canExecute: () =>
          Boolean(onSaveRef.current) &&
          draftRef.current != null &&
          draftStateRef.current.isDirty &&
          !(typeof document !== 'undefined' && document.querySelector('[role="dialog"]')),
        execute: () => {
          if (onSaveRef.current && draftRef.current != null && draftStateRef.current.isDirty) {
            onSaveRef.current(draftRef.current)
          }
        },
      },
      {
        id: 'studio.draft.undo',
        label: t.wave3.shortcutUndo,
        group: t.wave3.shortcutGroupDraft,
        canExecute: () => draftStateRef.current.canUndo,
        execute: () => draftStateRef.current.undo(),
      },
      {
        id: 'studio.draft.redo',
        label: t.wave3.shortcutRedo,
        group: t.wave3.shortcutGroupDraft,
        canExecute: () => draftStateRef.current.canRedo,
        execute: () => draftStateRef.current.redo(),
      },
    ],
    [
      t.wave3.shortcutGroupDraft,
      t.wave3.shortcutRedo,
      t.wave3.shortcutSaveDraft,
      t.wave3.shortcutUndo,
    ],
  )

  const draftBindings = useMemo<readonly ShortcutBinding[]>(
    () => [
      { command: 'studio.draft.save', keys: ['Mod+S'], category: 'action', allowInput: true },
      { command: 'studio.draft.undo', keys: ['Mod+Z'], category: 'action' },
      { command: 'studio.draft.redo', keys: ['Mod+Shift+Z', 'Mod+Y'], category: 'action' },
    ],
    [],
  )

  useCommandBindings(draftScope, draftCommands, draftBindings)

  useEffect(() => {
    if (!enableShortcuts) return
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.defaultPrevented) return
      const mod = event.metaKey || event.ctrlKey
      if (!mod) return
      const key = event.key.toLowerCase()
      if (key === 's' && onSaveRef.current && draftRef.current != null) {
        if (typeof document !== 'undefined' && document.querySelector('[role="dialog"]')) {
          return
        }
        event.preventDefault()
        if (draftStateRef.current.isDirty) {
          onSaveRef.current(draftRef.current)
        }
        return
      }
      if (isEditableTarget(event.target)) return
      const current = draftStateRef.current
      if (key === 'z' && !event.shiftKey && current.canUndo) {
        event.preventDefault()
        current.undo()
      } else if (((key === 'z' && event.shiftKey) || key === 'y') && current.canRedo) {
        event.preventDefault()
        current.redo()
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [enableShortcuts])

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
