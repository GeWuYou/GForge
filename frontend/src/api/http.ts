import type { components } from './generated/schema'

export type ErrorResponse = components['schemas']['ErrorResponse']
export type DeleteResponse = components['schemas']['DeleteResponse']
export type FeedbackStatus = components['schemas']['PaletteFeedback']['status']

export class ApiError extends Error {
  readonly status: number
  readonly code: string
  readonly messageKey?: string
  readonly messageParams?: Record<string, string>
  readonly requestId?: string

  constructor(status: number, body: ErrorResponse) {
    super(body.message || `HTTP ${status}`)
    this.name = 'ApiError'
    this.status = status
    this.code = body.code || 'HTTP_ERROR'
    this.messageKey = body.messageKey
    this.messageParams = body.messageParams
    this.requestId = body.requestId
  }
}

type HttpMethod = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'

interface RequestOptions {
  method?: HttpMethod
  body?: unknown
  signal?: AbortSignal
  ifMatch?: string
  headers?: Record<string, string>
}

const MUTATION_METHODS = new Set<HttpMethod>(['POST', 'PUT', 'PATCH', 'DELETE'])

const etagCache = new Map<string, string>()

export function getCachedEtag(path: string): string | undefined {
  return etagCache.get(path)
}

export function setCachedEtag(path: string, etag: string | null | undefined): void {
  if (etag && etag.trim()) {
    etagCache.set(path, etag.trim())
  }
}

export function buildQuery(params: Record<string, string | number | undefined>): string {
  const search = new URLSearchParams()
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined && value !== '') {
      search.set(key, String(value))
    }
  }
  const encoded = search.toString()
  return encoded ? `?${encoded}` : ''
}

async function throwApiError(response: Response): Promise<never> {
  let parsed: ErrorResponse = {
    code: `HTTP_${response.status}`,
    message: response.statusText || `Request failed (${response.status})`,
  }
  try {
    const json = (await response.json()) as Partial<ErrorResponse> & { msg?: unknown }
    if (json && typeof json === 'object') {
      const message =
        typeof json.message === 'string' && json.message
          ? json.message
          : typeof json.msg === 'string' && json.msg
            ? json.msg
            : parsed.message
      parsed = {
        code: typeof json.code === 'string' ? json.code : parsed.code,
        message,
        messageKey: typeof json.messageKey === 'string' ? json.messageKey : undefined,
        messageParams:
          json.messageParams && typeof json.messageParams === 'object'
            ? json.messageParams
            : undefined,
        requestId: typeof json.requestId === 'string' ? json.requestId : undefined,
      }
    }
  } catch {
    // Fall back to HTTP status error.
  }
  throw new ApiError(response.status, parsed)
}

export async function requestJson<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const method: HttpMethod = options.method ?? 'GET'
  const headers: Record<string, string> = {
    Accept: 'application/json',
    ...options.headers,
  }

  if (options.ifMatch) {
    headers['If-Match'] = options.ifMatch
  }

  if (MUTATION_METHODS.has(method)) {
    headers['X-GForge-Client'] = 'studio'
  }

  let payload: string | undefined
  if (options.body !== undefined) {
    headers['Content-Type'] = 'application/json'
    payload = JSON.stringify(options.body)
  }

  const response = await fetch(path, {
    method,
    headers,
    body: payload,
    signal: options.signal,
    cache: 'no-store',
  })

  if (!response.ok) {
    await throwApiError(response)
  }

  const responseEtag = response.headers?.get?.('ETag')
  if (responseEtag) {
    setCachedEtag(path, responseEtag)
  }

  return (await response.json()) as T
}

export async function requestFormData<T>(
  path: string,
  formData: FormData,
  options: { signal?: AbortSignal; headers?: Record<string, string> } = {},
): Promise<T> {
  const response = await fetch(path, {
    method: 'POST',
    headers: {
      Accept: 'application/json',
      'X-GForge-Client': 'studio',
      ...options.headers,
    },
    body: formData,
    signal: options.signal,
    cache: 'no-store',
  })

  if (!response.ok) {
    await throwApiError(response)
  }

  const responseEtag = response.headers?.get?.('ETag')
  if (responseEtag) {
    setCachedEtag(path, responseEtag)
  }

  return (await response.json()) as T
}

export async function fetchArrayBuffer(url: string, signal?: AbortSignal): Promise<ArrayBuffer> {
  const response = await fetch(url, { signal, cache: 'no-store' })
  if (!response.ok) {
    throw new Error(`HTTP ${response.status}`)
  }
  return response.arrayBuffer()
}
