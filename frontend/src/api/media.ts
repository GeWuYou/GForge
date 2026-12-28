import { requestJson } from './client'
import type { components } from './generated/schema'

export type AudioEnvelopeSpec = components['schemas']['AudioEnvelopeSpec']
export type AudioFilterSpec = components['schemas']['AudioFilterSpec']
export type AudioModalPartial = components['schemas']['AudioModalPartial']
export type AudioLayerSpec = components['schemas']['AudioLayerSpec']
export type AudioCueSpec = components['schemas']['AudioCueSpec']
export type AudioRecipePack = components['schemas']['AudioRecipePack']
export type AudioManifestCue = components['schemas']['AudioManifestCue']
export type AudioManifest = components['schemas']['AudioManifest']
export type AudioAuditMetrics = components['schemas']['AudioAuditMetrics']
export type AudioPackAuditReport = components['schemas']['AudioPackAuditReport']
export type RenderedVariantPreview = components['schemas']['RenderedVariantPreview']
export type AudioPackSummary = components['schemas']['AudioPackSummary']
export type AudioPackListResponse = components['schemas']['AudioPackListResponse']
export type AudioPackDetailResponse = components['schemas']['AudioPackDetailResponse']
export type AuditAudioPackRequest = components['schemas']['AuditAudioPackRequest']
export type ExportAudioPackRequest = components['schemas']['ExportAudioPackRequest']
export type AudioExportedArtifact = components['schemas']['AudioExportedArtifact']
export type ExportAudioPackResponse = components['schemas']['ExportAudioPackResponse']

export type AudioCueCategory = AudioCueSpec['category']
export type AudioLayerType = AudioLayerSpec['type']
export type AudioWaveform = NonNullable<AudioLayerSpec['waveform']>
export type AudioNoiseColor = NonNullable<AudioLayerSpec['color']>

export type PortraitCameraConfig = components['schemas']['PortraitCameraConfig']
export type PortraitProtectedPoint = components['schemas']['PortraitProtectedPoint']
export type PortraitAccessoryPair = components['schemas']['PortraitAccessoryPair']
export type PortraitQAConfig = components['schemas']['PortraitQAConfig']
export type PortraitPinSpec = components['schemas']['PortraitPinSpec']
export type PortraitSwaySpec = components['schemas']['PortraitSwaySpec']
export type PortraitChestBounceSpec = components['schemas']['PortraitChestBounceSpec']
export type PortraitMotionSpec = components['schemas']['PortraitMotionSpec']
export type PortraitParentPivotSpec = components['schemas']['PortraitParentPivotSpec']
export type PortraitPulseSpec = components['schemas']['PortraitPulseSpec']
export type PortraitEyeEllipse = components['schemas']['PortraitEyeEllipse']
export type PortraitBlinkSpec = components['schemas']['PortraitBlinkSpec']
export type PortraitLayerSpec = components['schemas']['PortraitLayerSpec']
export type PortraitRigSpec = components['schemas']['PortraitRigSpec']
export type PortraitCanvasSize = components['schemas']['PortraitCanvasSize']
export type PortraitLayerMeshMetrics = components['schemas']['PortraitLayerMeshMetrics']
export type PortraitGateResult = components['schemas']['PortraitGateResult']
export type PortraitAuditReport = components['schemas']['PortraitAuditReport']
export type AuditPortraitRequest = components['schemas']['AuditPortraitRequest']
export type PortraitSummary = components['schemas']['PortraitSummary']
export type PortraitListResponse = components['schemas']['PortraitListResponse']
export type PortraitDetailResponse = components['schemas']['PortraitDetailResponse']

export type PortraitSwayMode = PortraitSwaySpec['mode']

export type VfxSpecimenSpec = components['schemas']['VfxSpecimenSpec']
export type VfxPreviewManifest = components['schemas']['VfxPreviewManifest']
export type VfxSpecimenPreview = components['schemas']['VfxSpecimenPreview']
export type VfxSpecimenMetrics = components['schemas']['VfxSpecimenMetrics']
export type VfxGateFinding = components['schemas']['VfxGateFinding']
export type VfxSpecimenReport = components['schemas']['VfxSpecimenReport']
export type VfxAuditReport = components['schemas']['VfxAuditReport']
export type VfxManifestSummary = components['schemas']['VfxManifestSummary']
export type VfxManifestDetailResponse = components['schemas']['VfxManifestDetailResponse']
export type CreateSampleVfxRequest = components['schemas']['CreateSampleVfxRequest']

export type TrailerDeliverableSpec = components['schemas']['TrailerDeliverableSpec']
export type TrailerManifest = components['schemas']['TrailerManifest']
export type VideoStreamInfo = components['schemas']['VideoStreamInfo']
export type AudioStreamInfo = components['schemas']['AudioStreamInfo']
export type ProbedMedia = components['schemas']['ProbedMedia']
export type TrailerFinding = components['schemas']['TrailerFinding']
export type TrailerAuditReport = components['schemas']['TrailerAuditReport']
export type TrailerManifestSummary = components['schemas']['TrailerManifestSummary']
export type TrailerManifestDetailResponse = components['schemas']['TrailerManifestDetailResponse']
export type AuditTrailerRequest = components['schemas']['AuditTrailerRequest']
export type MediaQaListResponse = components['schemas']['MediaQaListResponse']

// Audio Lab endpoints

export function listAudioPacks(slug: string, signal?: AbortSignal): Promise<AudioPackListResponse> {
  return requestJson<AudioPackListResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/audio`,
    { signal },
  )
}

export function getAudioPack(
  slug: string,
  id: string,
  signal?: AbortSignal,
): Promise<AudioPackDetailResponse> {
  return requestJson<AudioPackDetailResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/audio/${encodeURIComponent(id)}`,
    { signal },
  )
}

export function saveAudioPack(
  slug: string,
  id: string,
  body: AudioRecipePack,
): Promise<AudioPackDetailResponse> {
  return requestJson<AudioPackDetailResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/audio/${encodeURIComponent(id)}`,
    {
      method: 'PUT',
      body,
    },
  )
}

export function auditAudioPack(
  slug: string,
  id: string,
  body: AuditAudioPackRequest = {},
): Promise<AudioPackAuditReport> {
  return requestJson<AudioPackAuditReport>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/audio/${encodeURIComponent(id)}/audit`,
    {
      method: 'POST',
      body,
    },
  )
}

export function exportAudioPack(
  slug: string,
  id: string,
  body: ExportAudioPackRequest = {},
): Promise<ExportAudioPackResponse> {
  return requestJson<ExportAudioPackResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/audio/${encodeURIComponent(id)}/export`,
    {
      method: 'POST',
      body,
    },
  )
}

// Portrait Rig Lab endpoints

export function listPortraits(slug: string, signal?: AbortSignal): Promise<PortraitListResponse> {
  return requestJson<PortraitListResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/portraits`,
    { signal },
  )
}

export function getPortrait(
  slug: string,
  id: string,
  signal?: AbortSignal,
): Promise<PortraitDetailResponse> {
  return requestJson<PortraitDetailResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/portraits/${encodeURIComponent(id)}`,
    { signal },
  )
}

export function savePortrait(
  slug: string,
  id: string,
  body: PortraitRigSpec,
): Promise<PortraitDetailResponse> {
  return requestJson<PortraitDetailResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/portraits/${encodeURIComponent(id)}`,
    {
      method: 'PUT',
      body,
    },
  )
}

export function auditPortrait(
  slug: string,
  id: string,
  body: AuditPortraitRequest = {},
): Promise<PortraitAuditReport> {
  return requestJson<PortraitAuditReport>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/portraits/${encodeURIComponent(id)}/audit`,
    {
      method: 'POST',
      body,
    },
  )
}

// Media & VFX QA endpoints

export function listMediaQa(slug: string, signal?: AbortSignal): Promise<MediaQaListResponse> {
  return requestJson<MediaQaListResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/media-qa`,
    { signal },
  )
}

export function createSampleVfx(
  slug: string,
  body: CreateSampleVfxRequest = {},
): Promise<VfxManifestDetailResponse> {
  return requestJson<VfxManifestDetailResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/media-qa/vfx/sample`,
    {
      method: 'POST',
      body,
    },
  )
}

export function getVfxManifest(
  slug: string,
  id: string,
  signal?: AbortSignal,
): Promise<VfxManifestDetailResponse> {
  return requestJson<VfxManifestDetailResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/media-qa/vfx/${encodeURIComponent(id)}`,
    { signal },
  )
}

export function auditVfxManifest(slug: string, id: string): Promise<VfxAuditReport> {
  return requestJson<VfxAuditReport>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/media-qa/vfx/${encodeURIComponent(id)}/audit`,
    {
      method: 'POST',
    },
  )
}

export function getTrailerManifest(
  slug: string,
  id: string,
  signal?: AbortSignal,
): Promise<TrailerManifestDetailResponse> {
  return requestJson<TrailerManifestDetailResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/media-qa/trailers/${encodeURIComponent(id)}`,
    { signal },
  )
}

export function auditTrailerManifest(
  slug: string,
  id: string,
  body: AuditTrailerRequest = {},
): Promise<TrailerAuditReport> {
  return requestJson<TrailerAuditReport>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/media-qa/trailers/${encodeURIComponent(id)}/audit`,
    {
      method: 'POST',
      body,
    },
  )
}
