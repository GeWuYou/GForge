import { useCallback, useEffect, useRef, useState } from 'react'

export interface UseSpecDraftOptions<T> {
  workspaceSlug: string
  specId: string
  sourceSpec?: T
  onSync?: (cloned: T) => void
  onClear?: () => void
}

/**
 * Synchronizes an editable lab spec draft against a query-backed disk spec.
 * Tracks source identity and dirty state via refs so local edits never trigger
 * false external-conflict banners, and clears stale drafts when switching to an
 * empty workspace.
 */
export function useSpecDraft<T>({
  workspaceSlug,
  specId,
  sourceSpec,
  onSync,
  onClear,
}: UseSpecDraftOptions<T>) {
  const [draftSpec, setDraftSpec] = useState<T | null>(null)
  const [isDirty, setIsDirty] = useState(false)
  const [hasConflict, setHasConflict] = useState(false)

  const draftSpecRef = useRef<T | null>(null)
  draftSpecRef.current = draftSpec
  const isDirtyRef = useRef(false)
  isDirtyRef.current = isDirty
  const loadedKeyRef = useRef<string | null>(null)
  const lastSeenSourceRef = useRef<T | undefined>(undefined)
  const lastWorkspaceRef = useRef<string>(workspaceSlug)
  const onSyncRef = useRef(onSync)
  onSyncRef.current = onSync
  const onClearRef = useRef(onClear)
  onClearRef.current = onClear

  useEffect(() => {
    const workspaceChanged = lastWorkspaceRef.current !== workspaceSlug
    lastWorkspaceRef.current = workspaceSlug

    if (!sourceSpec) {
      if (workspaceChanged || lastSeenSourceRef.current !== undefined) {
        setDraftSpec(null)
        setIsDirty(false)
        setHasConflict(false)
        draftSpecRef.current = null
        isDirtyRef.current = false
        loadedKeyRef.current = null
        lastSeenSourceRef.current = undefined
        onClearRef.current?.()
      }
      return
    }

    const nextKey = `${workspaceSlug}:${specId}`
    if (
      !workspaceChanged &&
      lastSeenSourceRef.current === sourceSpec &&
      loadedKeyRef.current === nextKey
    ) {
      return
    }

    lastSeenSourceRef.current = sourceSpec
    if (!workspaceChanged && loadedKeyRef.current === nextKey && isDirtyRef.current) {
      setHasConflict(true)
      return
    }

    const cloned = structuredClone(sourceSpec)
    setDraftSpec(cloned)
    setIsDirty(false)
    setHasConflict(false)
    draftSpecRef.current = cloned
    isDirtyRef.current = false
    loadedKeyRef.current = nextKey
    onSyncRef.current?.(cloned)
  }, [workspaceSlug, specId, sourceSpec])

  const mutateSpec = useCallback((updater: (prev: T) => T) => {
    if (!draftSpecRef.current) return
    setDraftSpec((prev) => (prev ? updater(prev) : prev))
    isDirtyRef.current = true
    setIsDirty(true)
  }, [])

  const syncSaved = useCallback(
    (saved: T, savedId?: string) => {
      const cloned = structuredClone(saved)
      setDraftSpec(cloned)
      setIsDirty(false)
      setHasConflict(false)
      draftSpecRef.current = cloned
      isDirtyRef.current = false
      loadedKeyRef.current = `${workspaceSlug}:${savedId ?? specId}`
      lastSeenSourceRef.current = saved
      onSyncRef.current?.(cloned)
    },
    [workspaceSlug, specId],
  )

  const keepLocal = useCallback(() => {
    setHasConflict(false)
  }, [])

  const reloadDisk = useCallback(() => {
    if (!sourceSpec) return
    const cloned = structuredClone(sourceSpec)
    setDraftSpec(cloned)
    setIsDirty(false)
    setHasConflict(false)
    draftSpecRef.current = cloned
    isDirtyRef.current = false
    loadedKeyRef.current = `${workspaceSlug}:${specId}`
    lastSeenSourceRef.current = sourceSpec
    onSyncRef.current?.(cloned)
  }, [workspaceSlug, specId, sourceSpec])

  return {
    draftSpec,
    isDirty,
    hasConflict,
    mutateSpec,
    syncSaved,
    keepLocal,
    reloadDisk,
  }
}
