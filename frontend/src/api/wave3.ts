import { buildQuery, requestJson } from './http'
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
export type PackedSpriteFrame = components['schemas']['PackedSpriteFrame']
export type PackSpriteAtlasResponse = components['schemas']['PackSpriteAtlasResponse']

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
