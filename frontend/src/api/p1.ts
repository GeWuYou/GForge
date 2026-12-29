import { buildQuery, requestJson, type DeleteResponse } from './http'
import type { AssetDomain } from './assets'
import { deleteTileset, deleteTypography } from './p2'
import type { components } from './generated/schema'

export type AnnotationCoords = components['schemas']['AnnotationCoords']
export type ReviewReply = components['schemas']['ReviewReply']
export type ReviewAnnotation = components['schemas']['ReviewAnnotation']
export type AddReviewAnnotationRequest = components['schemas']['AddReviewAnnotationRequest']
export type ReplyReviewAnnotationRequest = components['schemas']['ReplyReviewAnnotationRequest']
export type ResolveReviewAnnotationRequest = components['schemas']['ResolveReviewAnnotationRequest']

export type JobItem = components['schemas']['JobItem']
export type JobListResponse = components['schemas']['JobListResponse']
export type SubmitJobRequest = components['schemas']['SubmitJobRequest']

export type RunWorkspaceCiRequest = components['schemas']['RunWorkspaceCiRequest']
export type CiFinding = components['schemas']['CiFinding']
export type WorkspaceCiReport = components['schemas']['WorkspaceCiReport']

export type AssetGraphNode = components['schemas']['AssetGraphNode']
export type AssetGraphEdge = components['schemas']['AssetGraphEdge']
export type AssetGraphIssue = components['schemas']['AssetGraphIssue']
export type AssetGraphStats = components['schemas']['AssetGraphStats']
export type AssetGraphReport = components['schemas']['AssetGraphReport']

export type RunWorkspaceGcRequest = components['schemas']['RunWorkspaceGcRequest']
export type WorkspaceGcResult = components['schemas']['WorkspaceGcResult']

export type AssetMutationRequest = components['schemas']['AssetMutationRequest']
export type AssetMutationResponse = components['schemas']['AssetMutationResponse']
export type SetAssetTagsRequest = components['schemas']['SetAssetTagsRequest']
export type AssetTagsItem = components['schemas']['AssetTagsItem']
export type AssetTagListResponse = components['schemas']['AssetTagListResponse']

export type AssetActionDomain =
  | 'palette'
  | 'uichrome'
  | 'sprite'
  | 'audio'
  | 'portrait'
  | 'mediaqa'
  | 'vfx'
  | 'trailer'
  | 'tileset'
  | 'typography'

// Review threads & annotations (PR #34)

export function addReviewAnnotation(
  slug: string,
  domain: AssetDomain,
  id: string,
  body: AddReviewAnnotationRequest,
): Promise<ReviewAnnotation> {
  return requestJson<ReviewAnnotation>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/reviews/${encodeURIComponent(domain)}/${encodeURIComponent(id)}/annotations`,
    { method: 'POST', body },
  )
}

export function replyReviewAnnotation(
  slug: string,
  domain: AssetDomain,
  id: string,
  annotationId: string,
  body: ReplyReviewAnnotationRequest,
): Promise<ReviewAnnotation> {
  return requestJson<ReviewAnnotation>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/reviews/${encodeURIComponent(domain)}/${encodeURIComponent(id)}/annotations/${encodeURIComponent(annotationId)}/replies`,
    { method: 'POST', body },
  )
}

export function resolveReviewAnnotation(
  slug: string,
  domain: AssetDomain,
  id: string,
  annotationId: string,
  body: ResolveReviewAnnotationRequest,
): Promise<ReviewAnnotation> {
  return requestJson<ReviewAnnotation>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/reviews/${encodeURIComponent(domain)}/${encodeURIComponent(id)}/annotations/${encodeURIComponent(annotationId)}`,
    { method: 'PATCH', body },
  )
}

// 6-Lab Asset CRUD (delete, rename, duplicate, tags)

export function deletePalette(slug: string, id: string): Promise<DeleteResponse> {
  return requestJson<DeleteResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/palettes/${encodeURIComponent(id)}`,
    { method: 'DELETE' },
  )
}

export function deleteUiChrome(slug: string, id: string): Promise<DeleteResponse> {
  return requestJson<DeleteResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/ui-chrome/${encodeURIComponent(id)}`,
    { method: 'DELETE' },
  )
}

export function deleteSprite(slug: string, id: string): Promise<DeleteResponse> {
  return requestJson<DeleteResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/sprites/${encodeURIComponent(id)}`,
    { method: 'DELETE' },
  )
}

export function deleteAudioPack(slug: string, id: string): Promise<DeleteResponse> {
  return requestJson<DeleteResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/audio/${encodeURIComponent(id)}`,
    { method: 'DELETE' },
  )
}

export function deletePortrait(slug: string, id: string): Promise<DeleteResponse> {
  return requestJson<DeleteResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/portraits/${encodeURIComponent(id)}`,
    { method: 'DELETE' },
  )
}

export function deleteVfxManifest(slug: string, id: string): Promise<DeleteResponse> {
  return requestJson<DeleteResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/media-qa/vfx/${encodeURIComponent(id)}`,
    { method: 'DELETE' },
  )
}

export function deleteTrailerManifest(slug: string, id: string): Promise<DeleteResponse> {
  return requestJson<DeleteResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/media-qa/trailers/${encodeURIComponent(id)}`,
    { method: 'DELETE' },
  )
}

export function deleteManagedAsset(
  slug: string,
  domain: AssetActionDomain,
  id: string,
): Promise<DeleteResponse> {
  switch (domain) {
    case 'palette':
      return deletePalette(slug, id)
    case 'uichrome':
      return deleteUiChrome(slug, id)
    case 'sprite':
      return deleteSprite(slug, id)
    case 'audio':
      return deleteAudioPack(slug, id)
    case 'portrait':
      return deletePortrait(slug, id)
    case 'trailer':
      return deleteTrailerManifest(slug, id)
    case 'vfx':
    case 'mediaqa':
      return deleteVfxManifest(slug, id)
    case 'tileset':
      return deleteTileset(slug, id)
    case 'typography':
      return deleteTypography(slug, id)
  }
}

export function renameAsset(
  slug: string,
  domain: AssetActionDomain,
  id: string,
  body: AssetMutationRequest,
): Promise<AssetMutationResponse> {
  return requestJson<AssetMutationResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/assets/${encodeURIComponent(domain)}/${encodeURIComponent(id)}/rename`,
    { method: 'POST', body },
  )
}

export function duplicateAsset(
  slug: string,
  domain: AssetActionDomain,
  id: string,
  body: AssetMutationRequest,
): Promise<AssetMutationResponse> {
  return requestJson<AssetMutationResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/assets/${encodeURIComponent(domain)}/${encodeURIComponent(id)}/duplicate`,
    { method: 'POST', body },
  )
}

export function listAssetTags(
  slug: string,
  params?: { domain?: AssetActionDomain; tag?: string; collection?: string },
  signal?: AbortSignal,
): Promise<AssetTagListResponse> {
  return requestJson<AssetTagListResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/tags${buildQuery({
      domain: params?.domain,
      tag: params?.tag,
      collection: params?.collection,
    })}`,
    { signal },
  )
}

export function setAssetTags(
  slug: string,
  domain: AssetActionDomain,
  id: string,
  body: SetAssetTagsRequest,
): Promise<AssetTagsItem> {
  return requestJson<AssetTagsItem>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/assets/${encodeURIComponent(domain)}/${encodeURIComponent(id)}/tags`,
    { method: 'PUT', body },
  )
}

// Persistent async jobs

export function listJobs(
  params?: { workspace?: string; status?: JobItem['status']; limit?: number },
  signal?: AbortSignal,
): Promise<JobListResponse> {
  return requestJson<JobListResponse>(
    `/api/v1/jobs${buildQuery({
      workspace: params?.workspace,
      status: params?.status,
      limit: params?.limit,
    })}`,
    { signal },
  )
}

export function getJob(id: string, signal?: AbortSignal): Promise<JobItem> {
  return requestJson<JobItem>(`/api/v1/jobs/${encodeURIComponent(id)}`, { signal })
}

export function submitWorkspaceJob(slug: string, body: SubmitJobRequest): Promise<JobItem> {
  return requestJson<JobItem>(`/api/v1/workspaces/${encodeURIComponent(slug)}/jobs`, {
    method: 'POST',
    body,
  })
}

export function cancelJob(id: string): Promise<JobItem> {
  return requestJson<JobItem>(`/api/v1/jobs/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  })
}

// Workspace CI, Dependency Graph, GC

export function runWorkspaceCi(
  slug: string,
  body: RunWorkspaceCiRequest = {},
): Promise<WorkspaceCiReport> {
  return requestJson<WorkspaceCiReport>(`/api/v1/workspaces/${encodeURIComponent(slug)}/ci`, {
    method: 'POST',
    body,
  })
}

export function getWorkspaceGraph(slug: string, signal?: AbortSignal): Promise<AssetGraphReport> {
  return requestJson<AssetGraphReport>(`/api/v1/workspaces/${encodeURIComponent(slug)}/graph`, {
    signal,
  })
}

export function runWorkspaceGc(
  slug: string,
  body: RunWorkspaceGcRequest = { dryRun: true },
): Promise<WorkspaceGcResult> {
  return requestJson<WorkspaceGcResult>(`/api/v1/workspaces/${encodeURIComponent(slug)}/gc`, {
    method: 'POST',
    body,
  })
}
