import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import type {
  AnchorRole,
  BiomeAtmosphere,
  BiomeLutConfig,
  BiomeSpec,
  BiomeThemeSpec,
  ExtractPaletteResponse,
  OklchAnchor,
} from '@/api/client'
import { createBlankBiome } from './preview/colorMath'

const MAX_HISTORY = 40

function isEditableTarget(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false
  const tag = target.tagName
  return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || target.isContentEditable
}

function uniqueBiomeId(existingIds: readonly string[], base: string): string {
  const existing = new Set(existingIds)
  if (!existing.has(base)) return base
  let n = 2
  while (existing.has(`${base}-${n}`)) {
    n += 1
  }
  return `${base}-${n}`
}

export interface UsePaletteDraftOptions {
  workspaceSlug?: string
  sourceSpec?: BiomeThemeSpec
  newBiomeDefaultName: string
  copySuffix: string
}

export function usePaletteDraft({
  workspaceSlug = '',
  sourceSpec,
  newBiomeDefaultName,
  copySuffix,
}: UsePaletteDraftOptions) {
  const [draftSpec, setDraftSpec] = useState<BiomeThemeSpec | null>(null)
  const [past, setPast] = useState<BiomeThemeSpec[]>([])
  const [future, setFuture] = useState<BiomeThemeSpec[]>([])
  const [activeBiomeId, setActiveBiomeId] = useState<string>('')
  const [isDirty, setIsDirty] = useState(false)
  const [hasExternalConflict, setHasExternalConflict] = useState(false)

  const isDirtyRef = useRef(false)
  isDirtyRef.current = isDirty
  const loadedKeyRef = useRef<string | null>(null)
  const lastSeenSourceRef = useRef<BiomeThemeSpec | undefined>(undefined)
  const lastWorkspaceRef = useRef<string>(workspaceSlug)

  useEffect(() => {
    const workspaceChanged = lastWorkspaceRef.current !== workspaceSlug
    lastWorkspaceRef.current = workspaceSlug

    if (!sourceSpec) {
      if (workspaceChanged || lastSeenSourceRef.current !== undefined) {
        setDraftSpec(null)
        setPast([])
        setFuture([])
        setIsDirty(false)
        setHasExternalConflict(false)
        setActiveBiomeId('')
        isDirtyRef.current = false
        loadedKeyRef.current = null
        lastSeenSourceRef.current = undefined
      }
      return
    }

    const nextKey = `${workspaceSlug}:${sourceSpec.id}`
    if (
      !workspaceChanged &&
      lastSeenSourceRef.current === sourceSpec &&
      loadedKeyRef.current === nextKey
    ) {
      return
    }

    lastSeenSourceRef.current = sourceSpec
    if (!workspaceChanged && loadedKeyRef.current === nextKey && isDirtyRef.current) {
      setHasExternalConflict(true)
      return
    }

    setDraftSpec(structuredClone(sourceSpec))
    setPast([])
    setFuture([])
    setIsDirty(false)
    setHasExternalConflict(false)
    isDirtyRef.current = false
    loadedKeyRef.current = nextKey
    setActiveBiomeId((prev) => {
      const exists = sourceSpec.biomes.some((b) => b.id === prev)
      return exists ? prev : (sourceSpec.biomes[0]?.id ?? '')
    })
  }, [workspaceSlug, sourceSpec])

  const keepLocalDraft = useCallback(() => {
    setHasExternalConflict(false)
  }, [])

  const reloadDiskSpec = useCallback(() => {
    if (!sourceSpec) return
    setDraftSpec(structuredClone(sourceSpec))
    setPast([])
    setFuture([])
    setIsDirty(false)
    setHasExternalConflict(false)
    isDirtyRef.current = false
    loadedKeyRef.current = `${workspaceSlug}:${sourceSpec.id}`
    lastSeenSourceRef.current = sourceSpec
  }, [workspaceSlug, sourceSpec])

  const commitDraft = useCallback((next: BiomeThemeSpec) => {
    setDraftSpec((prev) => {
      if (prev) {
        setPast((stack) => [...stack.slice(-(MAX_HISTORY - 1)), structuredClone(prev)])
      }
      return next
    })
    setFuture([])
    isDirtyRef.current = true
    setIsDirty(true)
  }, [])

  const syncSavedSpec = useCallback(
    (saved: BiomeThemeSpec) => {
      setDraftSpec(structuredClone(saved))
      setPast([])
      setFuture([])
      setIsDirty(false)
      setHasExternalConflict(false)
      isDirtyRef.current = false
      loadedKeyRef.current = `${workspaceSlug}:${saved.id}`
      lastSeenSourceRef.current = saved
    },
    [workspaceSlug],
  )

  const undo = useCallback(() => {
    if (!draftSpec || past.length === 0) return
    const previous = past[past.length - 1]
    const nextPast = past.slice(0, -1)
    setPast(nextPast)
    setFuture((stack) => [structuredClone(draftSpec), ...stack.slice(0, MAX_HISTORY - 1)])
    setDraftSpec(previous)
    const nextDirty = nextPast.length > 0
    isDirtyRef.current = nextDirty
    setIsDirty(nextDirty)
    if (!previous.biomes.some((b) => b.id === activeBiomeId)) {
      setActiveBiomeId(previous.biomes[0]?.id ?? '')
    }
  }, [draftSpec, past, activeBiomeId])

  const redo = useCallback(() => {
    if (!draftSpec || future.length === 0) return
    const [next, ...rest] = future
    setFuture(rest)
    setPast((stack) => [...stack.slice(-(MAX_HISTORY - 1)), structuredClone(draftSpec)])
    setDraftSpec(next)
    isDirtyRef.current = true
    setIsDirty(true)
    if (!next.biomes.some((b) => b.id === activeBiomeId)) {
      setActiveBiomeId(next.biomes[0]?.id ?? '')
    }
  }, [draftSpec, future, activeBiomeId])

  const reset = useCallback(() => {
    if (!sourceSpec) return
    const fresh = structuredClone(sourceSpec)
    setDraftSpec(fresh)
    setPast([])
    setFuture([])
    isDirtyRef.current = false
    setIsDirty(false)
    setHasExternalConflict(false)
    if (!fresh.biomes.some((b) => b.id === activeBiomeId)) {
      setActiveBiomeId(fresh.biomes[0]?.id ?? '')
    }
  }, [sourceSpec, activeBiomeId])

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (isEditableTarget(event.target)) return
      const mod = event.metaKey || event.ctrlKey
      if (!mod) return
      const key = event.key.toLowerCase()
      if (key === 'z' && !event.shiftKey) {
        if (past.length > 0) {
          event.preventDefault()
          undo()
        }
      } else if ((key === 'z' && event.shiftKey) || key === 'y') {
        if (future.length > 0) {
          event.preventDefault()
          redo()
        }
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [past.length, future.length, undo, redo])

  const activeBiome: BiomeSpec | null = useMemo(() => {
    if (!draftSpec) return null
    return draftSpec.biomes.find((b) => b.id === activeBiomeId) ?? draftSpec.biomes[0] ?? null
  }, [draftSpec, activeBiomeId])

  const baselineBiome: BiomeSpec | null = useMemo(() => {
    if (!sourceSpec || !activeBiome) return null
    return sourceSpec.biomes.find((b) => b.id === activeBiome.id) ?? sourceSpec.biomes[0] ?? null
  }, [sourceSpec, activeBiome])

  const updateAnchor = (role: AnchorRole, next: OklchAnchor) => {
    if (!draftSpec || !activeBiome) return
    commitDraft({
      ...draftSpec,
      biomes: draftSpec.biomes.map((b) =>
        b.id === activeBiome.id ? { ...b, anchors: { ...b.anchors, [role]: next } } : b,
      ),
    })
  }

  const updateStyleProfile = (next: BiomeThemeSpec['styleProfile']) => {
    if (!draftSpec) return
    commitDraft({ ...draftSpec, styleProfile: next })
  }

  const updateAtmosphere = (next: BiomeAtmosphere) => {
    if (!draftSpec || !activeBiome) return
    commitDraft({
      ...draftSpec,
      biomes: draftSpec.biomes.map((b) =>
        b.id === activeBiome.id ? { ...b, atmosphere: next } : b,
      ),
    })
  }

  const updateLut = (next: BiomeLutConfig) => {
    if (!draftSpec || !activeBiome) return
    commitDraft({
      ...draftSpec,
      biomes: draftSpec.biomes.map((b) => (b.id === activeBiome.id ? { ...b, lut: next } : b)),
    })
  }

  const addBiome = () => {
    if (!draftSpec) return
    const nextId = uniqueBiomeId(
      draftSpec.biomes.map((b) => b.id),
      `biome-${draftSpec.biomes.length + 1}`,
    )
    const nextBiome = createBlankBiome(
      nextId,
      `${newBiomeDefaultName} ${draftSpec.biomes.length + 1}`,
    )
    commitDraft({ ...draftSpec, biomes: [...draftSpec.biomes, nextBiome] })
    setActiveBiomeId(nextBiome.id)
  }

  const duplicateBiome = () => {
    if (!draftSpec || !activeBiome) return
    const nextId = uniqueBiomeId(
      draftSpec.biomes.map((b) => b.id),
      `${activeBiome.id}-copy`,
    )
    const cloned = structuredClone(activeBiome)
    cloned.id = nextId
    cloned.name = `${activeBiome.name} (${copySuffix})`
    const idx = draftSpec.biomes.findIndex((b) => b.id === activeBiome.id)
    const biomes = [...draftSpec.biomes]
    biomes.splice(idx + 1, 0, cloned)
    commitDraft({ ...draftSpec, biomes })
    setActiveBiomeId(cloned.id)
  }

  const renameBiome = (id: string, name: string) => {
    if (!draftSpec) return
    commitDraft({
      ...draftSpec,
      biomes: draftSpec.biomes.map((b) => (b.id === id ? { ...b, name } : b)),
    })
  }

  const deleteBiome = (id: string) => {
    if (!draftSpec || draftSpec.biomes.length <= 1) return
    const idx = draftSpec.biomes.findIndex((b) => b.id === id)
    const remaining = draftSpec.biomes.filter((b) => b.id !== id)
    commitDraft({ ...draftSpec, biomes: remaining })
    if (activeBiome?.id === id) {
      setActiveBiomeId(remaining[Math.max(0, idx - 1)]?.id ?? remaining[0]?.id ?? '')
    }
  }

  const applySuggestedBiome = (extracted: ExtractPaletteResponse | null) => {
    const suggested = extracted?.suggestedSpec.biomes[0]
    if (!draftSpec || !activeBiome || !suggested) return
    commitDraft({
      ...draftSpec,
      biomes: draftSpec.biomes.map((b) =>
        b.id === activeBiome.id
          ? {
              ...b,
              anchors: structuredClone(suggested.anchors),
              atmosphere: structuredClone(suggested.atmosphere),
            }
          : b,
      ),
    })
  }

  return {
    draftSpec,
    activeBiome,
    baselineBiome,
    activeBiomeId,
    setActiveBiomeId,
    isDirty,
    hasExternalConflict,
    keepLocalDraft,
    reloadDiskSpec,
    canUndo: past.length > 0,
    canRedo: future.length > 0,
    undo,
    redo,
    reset,
    syncSavedSpec,
    updateAnchor,
    updateStyleProfile,
    updateAtmosphere,
    updateLut,
    addBiome,
    duplicateBiome,
    renameBiome,
    deleteBiome,
    applySuggestedBiome,
  }
}
