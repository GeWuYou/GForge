import { useStudioDraft, type UseStudioDraftOptions } from './useStudioDraft'

export type UseSpecDraftOptions<T> = UseStudioDraftOptions<T>

/**
 * Synchronizes an editable lab spec draft against a query-backed disk spec.
 * Powered by `useStudioDraft` (GKit `useDraftState` content-hash conflict FSM,
 * 80-step Undo/Redo, tab dirty state, and `UnsavedChangesProvider` registration).
 */
export function useSpecDraft<T>(options: UseSpecDraftOptions<T>) {
  return useStudioDraft<T>(options)
}
