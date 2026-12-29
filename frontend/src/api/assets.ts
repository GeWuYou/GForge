import { buildQuery, requestJson, type FeedbackStatus } from './http'
import type { components } from './generated/schema'

export type AssetFeedback = components['schemas']['AssetFeedback']
export type SaveAssetFeedbackRequest = components['schemas']['SaveAssetFeedbackRequest']
export type ReviewItem = components['schemas']['ReviewItem']
export type ReviewListResponse = components['schemas']['ReviewListResponse']

export type UiChromePaletteRef = components['schemas']['UiChromePaletteRef']
export type UiChromeMargins = components['schemas']['UiChromeMargins']
export type UiChromePlateSpec = components['schemas']['UiChromePlateSpec']
export type UiChromeSpec = components['schemas']['UiChromeSpec']
export type UiChromeGateFinding = components['schemas']['UiChromeGateFinding']
export type UiChromeMarginBoundsCheck = components['schemas']['UiChromeMarginBoundsCheck']
export type UiChromePngMetrics = components['schemas']['UiChromePngMetrics']
export type UiChromePngAuditResult = components['schemas']['UiChromePngAuditResult']
export type UiChromeAuditReport = components['schemas']['UiChromeAuditReport']
export type BakedPlatePreview = components['schemas']['BakedPlatePreview']
export type UiChromeSummary = components['schemas']['UiChromeSummary']
export type UiChromeListResponse = components['schemas']['UiChromeListResponse']
export type UiChromeDetailResponse = components['schemas']['UiChromeDetailResponse']
export type ExportUiChromeRequest = components['schemas']['ExportUiChromeRequest']
export type UiChromeExportedArtifact = components['schemas']['UiChromeExportedArtifact']
export type ExportUiChromeResponse = components['schemas']['ExportUiChromeResponse']

export type SpriteBoxRegion = components['schemas']['SpriteBoxRegion']
export type SpriteSheetMeta = components['schemas']['SpriteSheetMeta']
export type SpriteStraightCut = components['schemas']['SpriteStraightCut']
export type SpriteLayerAuditReport = components['schemas']['SpriteLayerAuditReport']
export type SpriteWalkGaitReport = components['schemas']['SpriteWalkGaitReport']
export type SpriteSummary = components['schemas']['SpriteSummary']
export type SpriteListResponse = components['schemas']['SpriteListResponse']
export type SpriteDetailResponse = components['schemas']['SpriteDetailResponse']
export type ImportSpriteRequest = components['schemas']['ImportSpriteRequest']
export type AdjustSpriteRequest = components['schemas']['AdjustSpriteRequest']
export type MirrorSpriteRowRequest = components['schemas']['MirrorSpriteRowRequest']
export type AuditSpriteRequest = components['schemas']['AuditSpriteRequest']
export type SpriteAuditResponse = components['schemas']['SpriteAuditResponse']

export type AssetDomain = AssetFeedback['domain']
export type UiChromePlateKind = UiChromePlateSpec['kind']
export type UiChromePlateState = UiChromePlateSpec['states'][number]
export type UiChromeExportTarget = ExportUiChromeRequest['targets'][number]
export type SpriteImportMode = NonNullable<ImportSpriteRequest['mode']>
export type SpriteKeyColor = NonNullable<ImportSpriteRequest['keyColor']>
export type SpriteAnchorMode = NonNullable<ImportSpriteRequest['anchorMode']>
export type SpriteFlipMode = NonNullable<MirrorSpriteRowRequest['flipMode']>

export function listUiChromes(slug: string, signal?: AbortSignal): Promise<UiChromeListResponse> {
  return requestJson<UiChromeListResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/ui-chrome`,
    { signal },
  )
}

export function getUiChrome(
  slug: string,
  id: string,
  signal?: AbortSignal,
): Promise<UiChromeDetailResponse> {
  return requestJson<UiChromeDetailResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/ui-chrome/${encodeURIComponent(id)}`,
    { signal },
  )
}

export function saveUiChrome(
  slug: string,
  id: string,
  body: UiChromeSpec,
): Promise<UiChromeDetailResponse> {
  return requestJson<UiChromeDetailResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/ui-chrome/${encodeURIComponent(id)}`,
    {
      method: 'PUT',
      body,
    },
  )
}

export function auditUiChrome(slug: string, id: string): Promise<UiChromeAuditReport> {
  return requestJson<UiChromeAuditReport>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/ui-chrome/${encodeURIComponent(id)}/audit`,
    {
      method: 'POST',
    },
  )
}

export function exportUiChrome(
  slug: string,
  id: string,
  body: ExportUiChromeRequest,
): Promise<ExportUiChromeResponse> {
  return requestJson<ExportUiChromeResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/ui-chrome/${encodeURIComponent(id)}/export`,
    {
      method: 'POST',
      body,
    },
  )
}

export function listSprites(slug: string, signal?: AbortSignal): Promise<SpriteListResponse> {
  return requestJson<SpriteListResponse>(`/api/v1/workspaces/${encodeURIComponent(slug)}/sprites`, {
    signal,
  })
}

export function importSprite(
  slug: string,
  body: ImportSpriteRequest,
): Promise<SpriteDetailResponse> {
  return requestJson<SpriteDetailResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/sprites/import`,
    {
      method: 'POST',
      body,
    },
  )
}

export function getSprite(
  slug: string,
  id: string,
  signal?: AbortSignal,
): Promise<SpriteDetailResponse> {
  return requestJson<SpriteDetailResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/sprites/${encodeURIComponent(id)}`,
    { signal },
  )
}

export function adjustSprite(
  slug: string,
  id: string,
  body: AdjustSpriteRequest,
): Promise<SpriteDetailResponse> {
  return requestJson<SpriteDetailResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/sprites/${encodeURIComponent(id)}/adjust`,
    {
      method: 'POST',
      body,
    },
  )
}

export function mirrorSpriteRow(
  slug: string,
  id: string,
  body: MirrorSpriteRowRequest,
): Promise<SpriteDetailResponse> {
  return requestJson<SpriteDetailResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/sprites/${encodeURIComponent(id)}/mirror-row`,
    {
      method: 'POST',
      body,
    },
  )
}

export function auditSprite(
  slug: string,
  id: string,
  body: AuditSpriteRequest = {},
): Promise<SpriteAuditResponse> {
  return requestJson<SpriteAuditResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/sprites/${encodeURIComponent(id)}/audit`,
    {
      method: 'POST',
      body,
    },
  )
}

export type ListPresetFilter = 'all' | 'changed' | 'unreviewed' | 'revise' | 'failed' | 'staged'
export type ListSortField = 'name' | 'status' | 'gate' | 'updated' | 'kind' | 'domain'
export type ListSortOrder = 'asc' | 'desc'

export function listWorkspaceReviews(
  slug: string,
  params?: {
    domain?: AssetDomain
    kind?: string
    tag?: string
    status?: FeedbackStatus
    changedOnly?: boolean
    failedOnly?: boolean
    reviewStore?: string
    q?: string
    preset?: ListPresetFilter
    sort?: ListSortField
    order?: ListSortOrder
    page?: number
    pageSize?: number
    refresh?: boolean
  },
  signal?: AbortSignal,
): Promise<ReviewListResponse> {
  return requestJson<ReviewListResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/reviews${buildQuery({
      domain: params?.domain,
      kind: params?.kind,
      tag: params?.tag,
      status: params?.status,
      changedOnly: params?.changedOnly ? 'true' : undefined,
      failedOnly: params?.failedOnly ? 'true' : undefined,
      reviewStore: params?.reviewStore,
      q: params?.q,
      preset: params?.preset,
      sort: params?.sort,
      order: params?.order,
      page: params?.page,
      pageSize: params?.pageSize,
      refresh: params?.refresh ? 'true' : undefined,
    })}`,
    { signal },
  )
}

export function saveAssetFeedback(
  slug: string,
  domain: AssetDomain,
  id: string,
  body: SaveAssetFeedbackRequest,
): Promise<AssetFeedback> {
  return requestJson<AssetFeedback>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/reviews/${encodeURIComponent(domain)}/${encodeURIComponent(id)}`,
    {
      method: 'PUT',
      body,
    },
  )
}
