import { useLocaleStore } from '@/locales'
import { ApiError } from './http'

function interpolateParams(template: string, params?: Record<string, string>): string {
  if (!params) return template
  return template.replace(/\{([^}]+)\}/g, (match, key: string) =>
    Object.prototype.hasOwnProperty.call(params, key) ? (params[key] ?? match) : match,
  )
}

/**
 * Formats an unknown API or runtime error into a user-facing string with a localized fallback.
 * Uses backend `messageKey` and `messageParams` when mapped in the active locale catalog.
 */
export function formatApiError(error: unknown, fallback: string): string {
  if (error instanceof ApiError) {
    if (error.messageKey) {
      const catalog = useLocaleStore.getState().messages.wave3.backendErrors as Record<
        string,
        string | undefined
      >
      const localized = catalog[error.messageKey]
      if (localized) {
        const formatted = interpolateParams(localized, error.messageParams)
        const raw = error.message.trim()
        if (raw && raw !== formatted && !raw.startsWith('HTTP ')) {
          return `${formatted} (${raw})`
        }
        return formatted
      }
    }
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
