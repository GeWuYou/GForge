import { ApiError } from './http'

/**
 * Formats an unknown API or runtime error into a user-facing string with a localized fallback.
 */
export function formatApiError(error: unknown, fallback: string): string {
  if (error instanceof ApiError) {
    const trimmed = error.message.trim()
    return trimmed || fallback
  }
  if (error instanceof Error) {
    const trimmed = error.message.trim()
    return trimmed || fallback
  }
  if (typeof error === 'string' && error.trim()) {
    return error.trim()
  }
  return fallback
}
