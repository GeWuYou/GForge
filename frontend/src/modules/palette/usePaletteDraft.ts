import { useMemo, useState } from 'react'
import type {
  AnchorRole,
  BiomeAtmosphere,
  BiomeLutConfig,
  BiomeSpec,
  BiomeThemeSpec,
  ExtractPaletteResponse,
  OklchAnchor,
} from '@/api/client'
import { useStudioDraft } from '@/components/useStudioDraft'
import { createBlankBiome } from './preview/colorMath'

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
  onSave?: (draft: BiomeThemeSpec) => void
}

export function usePaletteDraft({
  workspaceSlug = '',
  sourceSpec,
  newBiomeDefaultName,
  copySuffix,
  onSave,
}: UsePaletteDraftOptions) {
  const [activeBiomeId, setActiveBiomeId] = useState<string>('')

  const studioDraft = useStudioDraft<BiomeThemeSpec>({
    workspaceSlug,
    specId: sourceSpec?.id ?? '',
    sourceSpec,
    maxHistory: 80,
    onSave,
    onSync: (cloned) => {
      setActiveBiomeId((prev) =>
        cloned.biomes.some((b) => b.id === prev) ? prev : (cloned.biomes[0]?.id ?? ''),
      )
    },
    onClear: () => setActiveBiomeId(''),
  })

  const { draftSpec } = studioDraft

  const activeBiome: BiomeSpec | null = useMemo(() => {
    if (!draftSpec) return null
    return draftSpec.biomes.find((b) => b.id === activeBiomeId) ?? draftSpec.biomes[0] ?? null
  }, [draftSpec, activeBiomeId])

  const baselineBiome: BiomeSpec | null = useMemo(() => {
    if (!sourceSpec || !activeBiome) return null
    return sourceSpec.biomes.find((b) => b.id === activeBiome.id) ?? sourceSpec.biomes[0] ?? null
  }, [sourceSpec, activeBiome])

  const updateAnchor = (role: AnchorRole, next: OklchAnchor) => {
    if (!activeBiome) return
    studioDraft.mutateSpec(
      (prev) => ({
        ...prev,
        biomes: prev.biomes.map((b) =>
          b.id === activeBiome.id ? { ...b, anchors: { ...b.anchors, [role]: next } } : b,
        ),
      }),
      { label: `Anchor ${role}` },
    )
  }

  const updateStyleProfile = (next: BiomeThemeSpec['styleProfile']) => {
    studioDraft.mutateSpec((prev) => ({ ...prev, styleProfile: next }), {
      label: `Profile ${next}`,
      immediate: true,
    })
  }

  const updateAtmosphere = (next: BiomeAtmosphere) => {
    if (!activeBiome) return
    studioDraft.mutateSpec(
      (prev) => ({
        ...prev,
        biomes: prev.biomes.map((b) => (b.id === activeBiome.id ? { ...b, atmosphere: next } : b)),
      }),
      { label: 'Atmosphere' },
    )
  }

  const updateLut = (next: BiomeLutConfig) => {
    if (!activeBiome) return
    studioDraft.mutateSpec(
      (prev) => ({
        ...prev,
        biomes: prev.biomes.map((b) => (b.id === activeBiome.id ? { ...b, lut: next } : b)),
      }),
      { label: 'LUT' },
    )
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
    studioDraft.mutateSpec((prev) => ({ ...prev, biomes: [...prev.biomes, nextBiome] }), {
      label: `Add ${nextBiome.name}`,
      immediate: true,
    })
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
    studioDraft.mutateSpec(
      (prev) => {
        const biomes = [...prev.biomes]
        biomes.splice(idx + 1, 0, cloned)
        return { ...prev, biomes }
      },
      { label: `Duplicate ${activeBiome.name}`, immediate: true },
    )
    setActiveBiomeId(cloned.id)
  }

  const renameBiome = (id: string, name: string) => {
    studioDraft.mutateSpec(
      (prev) => ({
        ...prev,
        biomes: prev.biomes.map((b) => (b.id === id ? { ...b, name } : b)),
      }),
      { label: `Rename ${id}` },
    )
  }

  const deleteBiome = (id: string) => {
    if (!draftSpec || draftSpec.biomes.length <= 1) return
    const idx = draftSpec.biomes.findIndex((b) => b.id === id)
    const remaining = draftSpec.biomes.filter((b) => b.id !== id)
    studioDraft.mutateSpec(
      (prev) => ({ ...prev, biomes: prev.biomes.filter((b) => b.id !== id) }),
      {
        label: `Delete ${id}`,
        immediate: true,
      },
    )
    if (activeBiome?.id === id) {
      setActiveBiomeId(remaining[Math.max(0, idx - 1)]?.id ?? remaining[0]?.id ?? '')
    }
  }

  const applySuggestedBiome = (extracted: ExtractPaletteResponse | null) => {
    const suggested = extracted?.suggestedSpec.biomes[0]
    if (!activeBiome || !suggested) return
    studioDraft.mutateSpec(
      (prev) => ({
        ...prev,
        biomes: prev.biomes.map((b) =>
          b.id === activeBiome.id
            ? {
                ...b,
                anchors: structuredClone(suggested.anchors),
                atmosphere: structuredClone(suggested.atmosphere),
              }
            : b,
        ),
      }),
      { label: 'Apply Extracted Biome', immediate: true },
    )
  }

  return {
    draftSpec,
    activeBiome,
    baselineBiome,
    activeBiomeId,
    setActiveBiomeId,
    isDirty: studioDraft.isDirty,
    hasExternalConflict: studioDraft.hasConflict,
    keepLocalDraft: studioDraft.keepLocal,
    reloadDiskSpec: studioDraft.reloadDisk,
    canUndo: studioDraft.canUndo,
    canRedo: studioDraft.canRedo,
    historyEntries: studioDraft.historyEntries,
    restoreHistoryEntry: studioDraft.restoreHistoryEntry,
    undo: studioDraft.undo,
    redo: studioDraft.redo,
    beginTransaction: studioDraft.beginTransaction,
    commitTransaction: studioDraft.commitTransaction,
    cancelTransaction: studioDraft.cancelTransaction,
    reset: studioDraft.reloadDisk,
    syncSavedSpec: studioDraft.syncSaved,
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
