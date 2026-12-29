import type { components } from './generated/schema'
import { buildQuery, requestJson, type DeleteResponse } from './http'

export { ApiError, buildQuery, fetchArrayBuffer, requestFormData, requestJson } from './http'
export type { DeleteResponse, ErrorResponse, FeedbackStatus } from './http'
export type HealthResponse = components['schemas']['HealthResponse']
export type ToolProbe = components['schemas']['ToolProbe']
export type PluginCommand = components['schemas']['PluginCommand']
export type PluginMcpTool = components['schemas']['PluginMcpTool']
export type PluginInfo = components['schemas']['PluginInfo']
export type PluginListResponse = components['schemas']['PluginListResponse']
export type DoctorReport = components['schemas']['DoctorReport']
export type WorkspaceSummary = components['schemas']['WorkspaceSummary']
export type WorkspaceListResponse = components['schemas']['WorkspaceListResponse']
export type RegisterWorkspaceRequest = components['schemas']['RegisterWorkspaceRequest']
export type DeliveryItem = components['schemas']['DeliveryItem']
export type DeliveryListResponse = components['schemas']['DeliveryListResponse']
export type CreateDeliveryRequest = components['schemas']['CreateDeliveryRequest']
export type OklchAnchor = components['schemas']['OklchAnchor']
export type BiomeAnchors = components['schemas']['BiomeAnchors']
export type BiomeAtmosphere = components['schemas']['BiomeAtmosphere']
export type BiomeLutConfig = components['schemas']['BiomeLutConfig']
export type BiomeSpec = components['schemas']['BiomeSpec']
export type PaletteBudget = components['schemas']['PaletteBudget']
export type BiomeThemeSpec = components['schemas']['BiomeThemeSpec']
export type RampStop = components['schemas']['RampStop']
export type SynthesizedBiome = components['schemas']['SynthesizedBiome']
export type PaletteGateFinding = components['schemas']['PaletteGateFinding']
export type PaletteAuditReport = components['schemas']['PaletteAuditReport']
export type BiomeFeedbackNote = components['schemas']['BiomeFeedbackNote']
export type PaletteFeedbackInput = components['schemas']['PaletteFeedbackInput']
export type PaletteFeedback = components['schemas']['PaletteFeedback']
export type PaletteSummary = components['schemas']['PaletteSummary']
export type PaletteListResponse = components['schemas']['PaletteListResponse']
export type PaletteDetailResponse = components['schemas']['PaletteDetailResponse']
export type ExtractImageInput = components['schemas']['ExtractImageInput']
export type ExtractPaletteRequest = components['schemas']['ExtractPaletteRequest']
export type ColorCluster = components['schemas']['ColorCluster']
export type ExtractedImageResult = components['schemas']['ExtractedImageResult']
export type ExtractPaletteResponse = components['schemas']['ExtractPaletteResponse']
export type ExportPaletteRequest = components['schemas']['ExportPaletteRequest']
export type ExportedArtifact = components['schemas']['ExportedArtifact']
export type ExportPaletteResponse = components['schemas']['ExportPaletteResponse']
export type DaemonStatusResponse = components['schemas']['DaemonStatusResponse']
export type ApplyUpdateRequest = components['schemas']['ApplyUpdateRequest']
export type UpdateResult = components['schemas']['UpdateResult']

export type AnchorRole = keyof BiomeAnchors
export type ExportTarget = ExportPaletteRequest['targets'][number]

export function getHealth(signal?: AbortSignal): Promise<HealthResponse> {
  return requestJson<HealthResponse>('/api/v1/health', { signal })
}

export function getDoctorReport(workspace?: string, signal?: AbortSignal): Promise<DoctorReport> {
  return requestJson<DoctorReport>(`/api/v1/doctor${buildQuery({ workspace })}`, { signal })
}

export function listPlugins(workspace?: string, signal?: AbortSignal): Promise<PluginListResponse> {
  return requestJson<PluginListResponse>(`/api/v1/plugins${buildQuery({ workspace })}`, { signal })
}

export function listWorkspaces(signal?: AbortSignal): Promise<WorkspaceListResponse> {
  return requestJson<WorkspaceListResponse>('/api/v1/workspaces', { signal })
}

export function registerWorkspace(body: RegisterWorkspaceRequest): Promise<WorkspaceSummary> {
  return requestJson<WorkspaceSummary>('/api/v1/workspaces', {
    method: 'POST',
    body,
  })
}

export function getWorkspace(slug: string, signal?: AbortSignal): Promise<WorkspaceSummary> {
  return requestJson<WorkspaceSummary>(`/api/v1/workspaces/${encodeURIComponent(slug)}`, { signal })
}

export function deleteWorkspace(slug: string): Promise<DeleteResponse> {
  return requestJson<DeleteResponse>(`/api/v1/workspaces/${encodeURIComponent(slug)}`, {
    method: 'DELETE',
  })
}

export function listDeliveries(
  params?: { workspace?: string; limit?: number },
  signal?: AbortSignal,
): Promise<DeliveryListResponse> {
  return requestJson<DeliveryListResponse>(
    `/api/v1/deliveries${buildQuery({ workspace: params?.workspace, limit: params?.limit })}`,
    { signal },
  )
}

export function createDelivery(body: CreateDeliveryRequest): Promise<DeliveryItem> {
  return requestJson<DeliveryItem>('/api/v1/deliveries', {
    method: 'POST',
    body,
  })
}

export function listPalettes(slug: string, signal?: AbortSignal): Promise<PaletteListResponse> {
  return requestJson<PaletteListResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/palettes`,
    { signal },
  )
}

export function getPalette(
  slug: string,
  id: string,
  signal?: AbortSignal,
): Promise<PaletteDetailResponse> {
  return requestJson<PaletteDetailResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/palettes/${encodeURIComponent(id)}`,
    { signal },
  )
}

export function extractPalette(
  slug: string,
  body: ExtractPaletteRequest,
): Promise<ExtractPaletteResponse> {
  return requestJson<ExtractPaletteResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/palettes/extract`,
    {
      method: 'POST',
      body,
    },
  )
}

export function savePalette(
  slug: string,
  id: string,
  body: BiomeThemeSpec,
): Promise<PaletteDetailResponse> {
  return requestJson<PaletteDetailResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/palettes/${encodeURIComponent(id)}`,
    {
      method: 'PUT',
      body,
    },
  )
}

export function auditPalette(slug: string, id: string): Promise<PaletteAuditReport> {
  return requestJson<PaletteAuditReport>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/palettes/${encodeURIComponent(id)}/audit`,
    {
      method: 'POST',
    },
  )
}

export function exportPalette(
  slug: string,
  id: string,
  body: ExportPaletteRequest,
): Promise<ExportPaletteResponse> {
  return requestJson<ExportPaletteResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/palettes/${encodeURIComponent(id)}/export`,
    {
      method: 'POST',
      body,
    },
  )
}

export function getPaletteFeedback(
  slug: string,
  id: string,
  signal?: AbortSignal,
): Promise<PaletteFeedback> {
  return requestJson<PaletteFeedback>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/palettes/${encodeURIComponent(id)}/feedback`,
    { signal },
  )
}

export function savePaletteFeedback(
  slug: string,
  id: string,
  body: PaletteFeedbackInput,
): Promise<PaletteFeedback> {
  return requestJson<PaletteFeedback>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/palettes/${encodeURIComponent(id)}/feedback`,
    {
      method: 'PUT',
      body,
    },
  )
}

export function getDaemonStatus(signal?: AbortSignal): Promise<DaemonStatusResponse> {
  return requestJson<DaemonStatusResponse>('/api/v1/daemon/status', { signal })
}

export function checkUpdate(
  channel: 'stable' | 'beta' = 'stable',
  signal?: AbortSignal,
  refresh = false,
): Promise<UpdateResult> {
  return requestJson<UpdateResult>(
    `/api/v1/system/update${buildQuery({ channel, refresh: refresh ? 'true' : undefined })}`,
    { signal },
  )
}

export function applyUpdate(body: ApplyUpdateRequest = {}): Promise<UpdateResult> {
  return requestJson<UpdateResult>('/api/v1/system/update/apply', {
    method: 'POST',
    body,
  })
}

export * from './assets'
export * from './media'
export * from './p1'
export * from './p2'
export * from './wave3'
export * from './wave4'
export * from './workspaceV2'
