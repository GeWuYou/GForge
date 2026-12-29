import { buildQuery, getCachedEtag, requestFormData, requestJson } from './http'
import type { AssetDomain, SpriteDetailResponse } from './assets'
import type { AssetTagListResponse } from './p1'
import type { StagedBatch } from './workspaceV2'
import type { components } from './generated/schema'

export type AudioContainerMetadata = components['schemas']['AudioContainerMetadata']
export type AudioLoudnessEntry = components['schemas']['AudioLoudnessEntry']

export type BuildStepSpec = components['schemas']['BuildStepSpec']
export type BuildPlanStep = components['schemas']['BuildPlanStep']
export type BuildPlanResponse = components['schemas']['BuildPlanResponse']
export type RunBuildRequest = components['schemas']['RunBuildRequest']
export type BuildStepResult = components['schemas']['BuildStepResult']
export type BuildRunResponse = components['schemas']['BuildRunResponse']

export type PackSpriteAtlasRequest = components['schemas']['PackSpriteAtlasRequest']
export type PackedAtlasPage = components['schemas']['PackedAtlasPage']
export type PackedSpriteFrame = components['schemas']['PackedSpriteFrame']
export type PackSpriteAtlasResponse = components['schemas']['PackSpriteAtlasResponse']
export type TextureCompressionEstimate = components['schemas']['TextureCompressionEstimate']

export type ImportAsepriteRequest = components['schemas']['ImportAsepriteRequest']
export type UpdateSpriteMetaRequest = components['schemas']['UpdateSpriteMetaRequest']
export type SpriteFrameEvent = components['schemas']['SpriteFrameEvent']

export type ExportTextureRequest = components['schemas']['ExportTextureRequest']
export type ExportTextureResponse = components['schemas']['ExportTextureResponse']

export type BatchTagTargetItem = components['schemas']['BatchTagTargetItem']
export type BatchSetAssetTagsRequest = components['schemas']['BatchSetAssetTagsRequest']

export type SbomFormat = WorkspaceSbomResponse['format']
export type SbomAssetEntry = components['schemas']['SbomAssetEntry']
export type WorkspaceSbomResponse = components['schemas']['WorkspaceSbomResponse']

export type BudgetAssetEstimate = components['schemas']['BudgetAssetEstimate']
export type BudgetGateFinding = components['schemas']['BudgetGateFinding']
export type WorkspaceBudgetsResponse = components['schemas']['WorkspaceBudgetsResponse']

export function getWorkspaceBuildPlan(
  slug: string,
  target?: string,
  signal?: AbortSignal,
): Promise<BuildPlanResponse> {
  return requestJson<BuildPlanResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/build/plan${buildQuery({ target })}`,
    { signal },
  )
}

export function runWorkspaceBuild(
  slug: string,
  body: RunBuildRequest = {},
): Promise<BuildRunResponse> {
  return requestJson<BuildRunResponse>(`/api/v1/workspaces/${encodeURIComponent(slug)}/build`, {
    method: 'POST',
    body,
  })
}

export function getWorkspaceBudgets(
  slug: string,
  signal?: AbortSignal,
): Promise<WorkspaceBudgetsResponse> {
  return requestJson<WorkspaceBudgetsResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/budgets`,
    { signal },
  )
}

export function getWorkspaceSbom(
  slug: string,
  format: SbomFormat = 'json',
  signal?: AbortSignal,
): Promise<WorkspaceSbomResponse> {
  return requestJson<WorkspaceSbomResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/sbom${buildQuery({ format })}`,
    { signal },
  )
}

export function packSpriteAtlas(
  slug: string,
  body: PackSpriteAtlasRequest,
): Promise<PackSpriteAtlasResponse> {
  return requestJson<PackSpriteAtlasResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/sprites/pack`,
    { method: 'POST', body },
  )
}

export function importAsepriteSprite(
  slug: string,
  body: ImportAsepriteRequest,
): Promise<SpriteDetailResponse> {
  return requestJson<SpriteDetailResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/sprites/import-aseprite`,
    { method: 'POST', body },
  )
}

export function uploadAsepriteSprite(
  slug: string,
  input: {
    file: File
    id?: string
    bleedPx?: number
    anchorMode?: 'foot' | 'center'
    createDelivery?: boolean
  },
): Promise<SpriteDetailResponse> {
  const formData = new FormData()
  formData.append('file', input.file, input.file.name)
  if (input.id?.trim()) formData.append('id', input.id.trim())
  if (typeof input.bleedPx === 'number') formData.append('bleedPx', String(input.bleedPx))
  if (input.anchorMode) formData.append('anchorMode', input.anchorMode)
  if (input.createDelivery) formData.append('createDelivery', 'true')
  return requestFormData<SpriteDetailResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/sprites/import-aseprite`,
    formData,
  )
}

export function updateSpriteMeta(
  slug: string,
  id: string,
  body: UpdateSpriteMetaRequest,
  ifMatch?: string,
): Promise<SpriteDetailResponse> {
  const path = `/api/v1/workspaces/${encodeURIComponent(slug)}/sprites/${encodeURIComponent(id)}`
  const resolvedIfMatch = ifMatch ?? getCachedEtag(path)
  return requestJson<SpriteDetailResponse>(path, {
    method: 'PATCH',
    body,
    ifMatch: resolvedIfMatch,
  })
}

export function exportTexture(
  slug: string,
  body: ExportTextureRequest,
): Promise<ExportTextureResponse> {
  return requestJson<ExportTextureResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/textures/export`,
    { method: 'POST', body },
  )
}

export function batchSetAssetTags(
  slug: string,
  body: BatchSetAssetTagsRequest,
): Promise<AssetTagListResponse> {
  return requestJson<AssetTagListResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/reviews/batch-tags`,
    { method: 'POST', body },
  )
}

export function uploadStagedAssets(
  slug: string,
  input: {
    files: readonly File[]
    domain: AssetDomain
    title?: string
    origin?: string
    batchId?: string
    previewStore?: string
  },
): Promise<StagedBatch> {
  const formData = new FormData()
  formData.append('domain', input.domain)
  if (input.title?.trim()) formData.append('title', input.title.trim())
  if (input.origin?.trim()) formData.append('origin', input.origin.trim())
  if (input.batchId?.trim()) formData.append('batchId', input.batchId.trim())
  if (input.previewStore?.trim()) formData.append('previewStore', input.previewStore.trim())
  for (const file of input.files) {
    formData.append('file', file, file.name)
  }
  return requestFormData<StagedBatch>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/staged/upload`,
    formData,
  )
}
