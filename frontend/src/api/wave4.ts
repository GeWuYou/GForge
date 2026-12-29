import { getCachedEtag, requestJson, type DeleteResponse } from './http'
import type { components } from './generated/schema'

// Typography L10n & Subsetting
export type ImportTypographyL10nRequest = components['schemas']['ImportTypographyL10nRequest']
export type ImportTypographyL10nResponse = components['schemas']['ImportTypographyL10nResponse']
export type SubsetTypographyRequest = components['schemas']['SubsetTypographyRequest']
export type TypographyFontSubsetBucket = components['schemas']['TypographyFontSubsetBucket']
export type TypographySubsetPlan = components['schemas']['TypographySubsetPlan']
export type SubsetTypographyResponse = components['schemas']['SubsetTypographyResponse']
export type TypographyAtlasMode = NonNullable<components['schemas']['TypographySpec']['atlasMode']>

// Palette-Swap LUT
export type PaletteSwapSkinSpec = components['schemas']['PaletteSwapSkinSpec']
export type GeneratePaletteSwapLutRequest = components['schemas']['GeneratePaletteSwapLutRequest']
export type PaletteSwapSkinRow = components['schemas']['PaletteSwapSkinRow']
export type PaletteSwapLutManifest = components['schemas']['PaletteSwapLutManifest']
export type PaletteSwapLutPreview = components['schemas']['PaletteSwapLutPreview']
export type GeneratePaletteSwapLutResponse = components['schemas']['GeneratePaletteSwapLutResponse']

// Build Cache Sync & Prune
export type BuildCacheStats = components['schemas']['BuildCacheStats']
export type BuildCacheArtifact = components['schemas']['BuildCacheArtifact']
export type BuildCacheEntry = components['schemas']['BuildCacheEntry']
export type BuildCacheStatusResponse = components['schemas']['BuildCacheStatusResponse']
export type PushBuildCacheRequest = components['schemas']['PushBuildCacheRequest']
export type PullBuildCacheRequest = components['schemas']['PullBuildCacheRequest']
export type BuildCacheSyncReport = components['schemas']['BuildCacheSyncReport']
export type BuildCacheSyncResponse = components['schemas']['BuildCacheSyncResponse']
export type PruneBuildCacheRequest = components['schemas']['PruneBuildCacheRequest']
export type BuildCachePruneReport = components['schemas']['BuildCachePruneReport']
export type BuildCachePruneResponse = components['schemas']['BuildCachePruneResponse']

// Non-Destructive Recipe Graph
export type RecipeNode = components['schemas']['RecipeNode']
export type RecipeOp = RecipeNode['op']
export type RecipeEdge = components['schemas']['RecipeEdge']
export type RecipeOutput = components['schemas']['RecipeOutput']
export type RecipeGraphSpec = components['schemas']['RecipeGraphSpec']
export type RecipeSummary = components['schemas']['RecipeSummary']
export type RecipeListResponse = components['schemas']['RecipeListResponse']
export type RecipeDetailResponse = components['schemas']['RecipeDetailResponse']
export type ExecuteRecipeRequest = components['schemas']['ExecuteRecipeRequest']
export type RecipeNodeResult = components['schemas']['RecipeNodeResult']
export type RecipeOutputArtifact = components['schemas']['RecipeOutputArtifact']
export type ExecuteRecipeResponse = components['schemas']['ExecuteRecipeResponse']

export function importTypographyL10n(
  slug: string,
  id: string,
  body: ImportTypographyL10nRequest,
): Promise<ImportTypographyL10nResponse> {
  return requestJson<ImportTypographyL10nResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/typography/${encodeURIComponent(id)}/import-l10n`,
    { method: 'POST', body },
  )
}

export function subsetTypography(
  slug: string,
  id: string,
  body: SubsetTypographyRequest = {},
): Promise<SubsetTypographyResponse> {
  return requestJson<SubsetTypographyResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/typography/${encodeURIComponent(id)}/subset`,
    { method: 'POST', body },
  )
}

export function generatePaletteSwapLut(
  slug: string,
  id: string,
  body: GeneratePaletteSwapLutRequest,
): Promise<GeneratePaletteSwapLutResponse> {
  return requestJson<GeneratePaletteSwapLutResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/palettes/${encodeURIComponent(id)}/swap-lut`,
    { method: 'POST', body },
  )
}

export function getBuildCacheStatus(
  slug: string,
  signal?: AbortSignal,
): Promise<BuildCacheStatusResponse> {
  return requestJson<BuildCacheStatusResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/cache/status`,
    { signal },
  )
}

export function pushBuildCache(
  slug: string,
  body: PushBuildCacheRequest = {},
): Promise<BuildCacheSyncResponse> {
  return requestJson<BuildCacheSyncResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/cache/push`,
    { method: 'POST', body },
  )
}

export function pullBuildCache(
  slug: string,
  body: PullBuildCacheRequest = {},
): Promise<BuildCacheSyncResponse> {
  return requestJson<BuildCacheSyncResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/cache/pull`,
    { method: 'POST', body },
  )
}

export function pruneBuildCache(
  slug: string,
  body: PruneBuildCacheRequest = { dryRun: true },
): Promise<BuildCachePruneResponse> {
  return requestJson<BuildCachePruneResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/cache/prune`,
    { method: 'POST', body },
  )
}

export function listRecipes(slug: string, signal?: AbortSignal): Promise<RecipeListResponse> {
  return requestJson<RecipeListResponse>(`/api/v1/workspaces/${encodeURIComponent(slug)}/recipes`, {
    signal,
  })
}

export function createSampleRecipe(
  slug: string,
  body: { id?: string; name?: string } = {},
): Promise<RecipeDetailResponse> {
  return requestJson<RecipeDetailResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/recipes/sample`,
    { method: 'POST', body },
  )
}

export function getRecipe(
  slug: string,
  id: string,
  signal?: AbortSignal,
): Promise<RecipeDetailResponse> {
  return requestJson<RecipeDetailResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/recipes/${encodeURIComponent(id)}`,
    { signal },
  )
}

export function saveRecipe(
  slug: string,
  id: string,
  body: RecipeGraphSpec,
  ifMatch?: string,
): Promise<RecipeDetailResponse> {
  const path = `/api/v1/workspaces/${encodeURIComponent(slug)}/recipes/${encodeURIComponent(id)}`
  const resolvedIfMatch = ifMatch ?? getCachedEtag(path)
  return requestJson<RecipeDetailResponse>(path, {
    method: 'PUT',
    body,
    ifMatch: resolvedIfMatch,
  })
}

export function deleteRecipe(slug: string, id: string): Promise<DeleteResponse> {
  return requestJson<DeleteResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/recipes/${encodeURIComponent(id)}`,
    { method: 'DELETE' },
  )
}

export function executeRecipe(
  slug: string,
  id: string,
  body: ExecuteRecipeRequest = {},
): Promise<ExecuteRecipeResponse> {
  return requestJson<ExecuteRecipeResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/recipes/${encodeURIComponent(id)}/execute`,
    { method: 'POST', body },
  )
}
