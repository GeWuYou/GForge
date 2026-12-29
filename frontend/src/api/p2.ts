import { buildQuery, requestFormData, requestJson, type DeleteResponse } from './http'
import type { components } from './generated/schema'

export type DoctorFixRequest = components['schemas']['DoctorFixRequest']
export type DoctorFixItem = components['schemas']['DoctorFixItem']
export type DoctorFixPlan = components['schemas']['DoctorFixPlan']

export type AudioLoudnessReport = components['schemas']['AudioLoudnessReport']
export type GenericExportArtifact = components['schemas']['GenericExportArtifact']
export type ExportSpriteRequest = components['schemas']['ExportSpriteRequest']
export type ExportSpriteResponse = components['schemas']['ExportSpriteResponse']
export type ExportPortraitRequest = components['schemas']['ExportPortraitRequest']
export type ExportPortraitResponse = components['schemas']['ExportPortraitResponse']

export type SpecSnapshotItem = components['schemas']['SpecSnapshotItem']
export type SpecSnapshotListResponse = components['schemas']['SpecSnapshotListResponse']
export type CreateSpecSnapshotRequest = components['schemas']['CreateSpecSnapshotRequest']
export type SnapshotDiffEntry = components['schemas']['SnapshotDiffEntry']
export type SnapshotDiffResponse = components['schemas']['SnapshotDiffResponse']
export type RollbackSpecSnapshotResponse = components['schemas']['RollbackSpecSnapshotResponse']

export type ExportReviewPackRequest = components['schemas']['ExportReviewPackRequest']
export type ExportReviewPackResponse = components['schemas']['ExportReviewPackResponse']
export type MergeReviewPackRequest = components['schemas']['MergeReviewPackRequest']
export type MergeReviewPackResponse = components['schemas']['MergeReviewPackResponse']

export type TileSlot = components['schemas']['TileSlot']
export type TilesetSpec = components['schemas']['TilesetSpec']
export type P2GateFinding = components['schemas']['P2GateFinding']
export type TilesetAuditReport = components['schemas']['TilesetAuditReport']
export type TilesetSummary = components['schemas']['TilesetSummary']
export type TilesetListResponse = components['schemas']['TilesetListResponse']
export type TilesetDetailResponse = components['schemas']['TilesetDetailResponse']
export type ExportTilesetRequest = components['schemas']['ExportTilesetRequest']
export type ExportTilesetResponse = components['schemas']['ExportTilesetResponse']

export type TypographyLocaleStrings = components['schemas']['TypographyLocaleStrings']
export type TypographySpec = components['schemas']['TypographySpec']
export type TypographyCharsetCoverage = components['schemas']['TypographyCharsetCoverage']
export type TypographyPlaceholderMismatch = components['schemas']['TypographyPlaceholderMismatch']
export type TypographyOverflowSimulation = components['schemas']['TypographyOverflowSimulation']
export type TypographyAuditReport = components['schemas']['TypographyAuditReport']
export type TypographySummary = components['schemas']['TypographySummary']
export type TypographyListResponse = components['schemas']['TypographyListResponse']
export type TypographyDetailResponse = components['schemas']['TypographyDetailResponse']
export type ExportTypographyRequest = components['schemas']['ExportTypographyRequest']
export type ExportTypographyResponse = components['schemas']['ExportTypographyResponse']

export function planDoctorFix(body: DoctorFixRequest = {}): Promise<DoctorFixPlan> {
  return requestJson<DoctorFixPlan>('/api/v1/doctor/fix', { method: 'POST', body })
}

export function exportSprite(
  slug: string,
  id: string,
  body: ExportSpriteRequest,
): Promise<ExportSpriteResponse> {
  return requestJson<ExportSpriteResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/sprites/${encodeURIComponent(id)}/export`,
    { method: 'POST', body },
  )
}

export function exportPortrait(
  slug: string,
  id: string,
  body: ExportPortraitRequest,
): Promise<ExportPortraitResponse> {
  return requestJson<ExportPortraitResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/portraits/${encodeURIComponent(id)}/export`,
    { method: 'POST', body },
  )
}

export function listSpecSnapshots(
  slug: string,
  params?: { domain?: string; targetId?: string; limit?: number },
  signal?: AbortSignal,
): Promise<SpecSnapshotListResponse> {
  return requestJson<SpecSnapshotListResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/snapshots${buildQuery({
      domain: params?.domain,
      targetId: params?.targetId,
      limit: params?.limit,
    })}`,
    { signal },
  )
}

export function createSpecSnapshot(
  slug: string,
  body: CreateSpecSnapshotRequest,
): Promise<SpecSnapshotItem> {
  return requestJson<SpecSnapshotItem>(`/api/v1/workspaces/${encodeURIComponent(slug)}/snapshots`, {
    method: 'POST',
    body,
  })
}

export function diffSpecSnapshot(
  slug: string,
  snapshotId: string,
  compareTo?: string,
  signal?: AbortSignal,
): Promise<SnapshotDiffResponse> {
  return requestJson<SnapshotDiffResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/snapshots/${encodeURIComponent(snapshotId)}/diff${buildQuery({ compareTo })}`,
    { signal },
  )
}

export function rollbackSpecSnapshot(
  slug: string,
  snapshotId: string,
  author = 'studio',
): Promise<RollbackSpecSnapshotResponse> {
  return requestJson<RollbackSpecSnapshotResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/snapshots/${encodeURIComponent(snapshotId)}/rollback`,
    { method: 'POST', body: { author } },
  )
}

export function exportReviewPack(
  slug: string,
  body: ExportReviewPackRequest = { includeBlobs: true },
): Promise<ExportReviewPackResponse> {
  return requestJson<ExportReviewPackResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/packs/export`,
    { method: 'POST', body },
  )
}

export function importReviewPack(
  slug: string,
  body: MergeReviewPackRequest,
): Promise<MergeReviewPackResponse> {
  return requestJson<MergeReviewPackResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/packs/import`,
    { method: 'POST', body },
  )
}

export function uploadImportReviewPack(slug: string, file: File): Promise<MergeReviewPackResponse> {
  const formData = new FormData()
  formData.append('file', file, file.name)
  return requestFormData<MergeReviewPackResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/packs/import/upload`,
    formData,
  )
}

export function mergeReviewPack(
  slug: string,
  body: MergeReviewPackRequest,
): Promise<MergeReviewPackResponse> {
  return requestJson<MergeReviewPackResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/packs/merge`,
    { method: 'POST', body },
  )
}

export function uploadMergeReviewPack(
  slug: string,
  file: File,
  strategy?: MergeReviewPackRequest['strategy'],
): Promise<MergeReviewPackResponse> {
  const formData = new FormData()
  formData.append('file', file, file.name)
  if (strategy) {
    formData.append('strategy', strategy)
  }
  return requestFormData<MergeReviewPackResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/packs/merge/upload`,
    formData,
  )
}

// Tileset & Autotile QA Lab

export function listTilesets(slug: string, signal?: AbortSignal): Promise<TilesetListResponse> {
  return requestJson<TilesetListResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/tilesets`,
    { signal },
  )
}

export function createSampleTileset(
  slug: string,
  body?: { id?: string; name?: string },
): Promise<TilesetDetailResponse> {
  return requestJson<TilesetDetailResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/tilesets/sample`,
    { method: 'POST', body: body ?? {} },
  )
}

export function getTileset(
  slug: string,
  id: string,
  signal?: AbortSignal,
): Promise<TilesetDetailResponse> {
  return requestJson<TilesetDetailResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/tilesets/${encodeURIComponent(id)}`,
    { signal },
  )
}

export function saveTileset(
  slug: string,
  id: string,
  body: TilesetSpec,
): Promise<TilesetDetailResponse> {
  return requestJson<TilesetDetailResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/tilesets/${encodeURIComponent(id)}`,
    { method: 'PUT', body },
  )
}

export function deleteTileset(slug: string, id: string): Promise<DeleteResponse> {
  return requestJson<DeleteResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/tilesets/${encodeURIComponent(id)}`,
    { method: 'DELETE' },
  )
}

export function auditTileset(slug: string, id: string): Promise<TilesetAuditReport> {
  return requestJson<TilesetAuditReport>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/tilesets/${encodeURIComponent(id)}/audit`,
    { method: 'POST' },
  )
}

export function exportTileset(
  slug: string,
  id: string,
  body: ExportTilesetRequest,
): Promise<ExportTilesetResponse> {
  return requestJson<ExportTilesetResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/tilesets/${encodeURIComponent(id)}/export`,
    { method: 'POST', body },
  )
}

// Typography & Localization QA Lab

export function listTypography(
  slug: string,
  signal?: AbortSignal,
): Promise<TypographyListResponse> {
  return requestJson<TypographyListResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/typography`,
    { signal },
  )
}

export function createSampleTypography(
  slug: string,
  body?: { id?: string; name?: string },
): Promise<TypographyDetailResponse> {
  return requestJson<TypographyDetailResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/typography/sample`,
    { method: 'POST', body: body ?? {} },
  )
}

export function getTypography(
  slug: string,
  id: string,
  signal?: AbortSignal,
): Promise<TypographyDetailResponse> {
  return requestJson<TypographyDetailResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/typography/${encodeURIComponent(id)}`,
    { signal },
  )
}

export function saveTypography(
  slug: string,
  id: string,
  body: TypographySpec,
): Promise<TypographyDetailResponse> {
  return requestJson<TypographyDetailResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/typography/${encodeURIComponent(id)}`,
    { method: 'PUT', body },
  )
}

export function deleteTypography(slug: string, id: string): Promise<DeleteResponse> {
  return requestJson<DeleteResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/typography/${encodeURIComponent(id)}`,
    { method: 'DELETE' },
  )
}

export function auditTypography(slug: string, id: string): Promise<TypographyAuditReport> {
  return requestJson<TypographyAuditReport>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/typography/${encodeURIComponent(id)}/audit`,
    { method: 'POST' },
  )
}

export function exportTypography(
  slug: string,
  id: string,
  body: ExportTypographyRequest,
): Promise<ExportTypographyResponse> {
  return requestJson<ExportTypographyResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/typography/${encodeURIComponent(id)}/export`,
    { method: 'POST', body },
  )
}
