import { buildQuery, requestJson } from './http'
import type { AssetDomain, ListPresetFilter, ListSortField, ListSortOrder } from './assets'
import type { components } from './generated/schema'

export type ProjectCheckoutItem = components['schemas']['ProjectCheckoutItem']
export type ProjectCheckoutListResponse = components['schemas']['ProjectCheckoutListResponse']
export type ActivateCheckoutRequest = components['schemas']['ActivateCheckoutRequest']
export type WorkspaceContextResponse = components['schemas']['WorkspaceContextResponse']
export type ReviewSummary = components['schemas']['ReviewSummary']
export type BatchFeedbackItem = components['schemas']['BatchFeedbackItem']
export type BatchSaveAssetFeedbackRequest = components['schemas']['BatchSaveAssetFeedbackRequest']
export type BatchSaveAssetFeedbackResponse = components['schemas']['BatchSaveAssetFeedbackResponse']
export type ObservedAssetItem = components['schemas']['ObservedAssetItem']
export type ObservedCatalogResponse = components['schemas']['ObservedCatalogResponse']
export type ObservedKindCounts = NonNullable<ObservedCatalogResponse['kindCounts']>
export type StagedItem = components['schemas']['StagedItem']
export type StagedBatch = components['schemas']['StagedBatch']
export type StagedBatchListResponse = components['schemas']['StagedBatchListResponse']
export type CreateStagedBatchRequest = components['schemas']['CreateStagedBatchRequest']

export function getWorkspaceContext(
  slug: string,
  params?: { reviewStore?: string; previewStore?: string },
  signal?: AbortSignal,
): Promise<WorkspaceContextResponse> {
  return requestJson<WorkspaceContextResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/context${buildQuery({
      reviewStore: params?.reviewStore,
      previewStore: params?.previewStore,
    })}`,
    { signal },
  )
}

export function listWorkspaceCheckouts(
  slug: string,
  signal?: AbortSignal,
): Promise<ProjectCheckoutListResponse> {
  return requestJson<ProjectCheckoutListResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/checkouts`,
    { signal },
  )
}

export function activateWorkspaceCheckout(
  slug: string,
  checkoutId: string,
): Promise<ProjectCheckoutItem> {
  return requestJson<ProjectCheckoutItem>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/checkouts/activate`,
    {
      method: 'POST',
      body: { checkoutId } satisfies ActivateCheckoutRequest,
    },
  )
}

export function listObservedAssets(
  slug: string,
  params?: {
    domain?: AssetDomain
    kind?: string
    tag?: string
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
): Promise<ObservedCatalogResponse> {
  return requestJson<ObservedCatalogResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/observed${buildQuery({
      domain: params?.domain,
      kind: params?.kind,
      tag: params?.tag,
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

export function getWorkspaceReviewSummary(
  slug: string,
  reviewStore?: string,
  signal?: AbortSignal,
): Promise<ReviewSummary> {
  return requestJson<ReviewSummary>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/reviews/summary${buildQuery({ reviewStore })}`,
    { signal },
  )
}

export function batchSaveAssetFeedback(
  slug: string,
  body: BatchSaveAssetFeedbackRequest,
): Promise<BatchSaveAssetFeedbackResponse> {
  return requestJson<BatchSaveAssetFeedbackResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/reviews/batch`,
    {
      method: 'POST',
      body,
    },
  )
}

export function listStagedBatches(
  slug: string,
  params?: { domain?: AssetDomain; limit?: number },
  signal?: AbortSignal,
): Promise<StagedBatchListResponse> {
  return requestJson<StagedBatchListResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/staged${buildQuery({
      domain: params?.domain,
      limit: params?.limit,
    })}`,
    { signal },
  )
}

export function createStagedBatch(
  slug: string,
  body: CreateStagedBatchRequest,
): Promise<StagedBatch> {
  return requestJson<StagedBatch>(`/api/v1/workspaces/${encodeURIComponent(slug)}/staged`, {
    method: 'POST',
    body,
  })
}
