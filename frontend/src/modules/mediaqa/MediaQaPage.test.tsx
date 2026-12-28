import { TooltipProvider, WorkbenchUiProvider } from '@gewuyou/gkit-ui'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import * as apiClient from '@/api/client'
import { useLocaleStore } from '@/locales'
import { MediaQaPage } from './MediaQaPage'

const TINY_PNG =
  'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=='

vi.mock('@/api/client', () => ({
  listMediaQa: vi.fn(),
  createSampleVfx: vi.fn(),
  getVfxManifest: vi.fn(),
  auditVfxManifest: vi.fn(),
  getTrailerManifest: vi.fn(),
  auditTrailerManifest: vi.fn(),
  createDelivery: vi.fn(),
  saveAssetFeedback: vi.fn(),
  batchSaveAssetFeedback: vi.fn(),
  listObservedAssets: vi.fn(),
  listStagedBatches: vi.fn(),
}))

function renderMediaQa(
  initialPath = '/w/demo-game/media-qa/vfx/vfx-core',
  contextObservedCount = 0,
) {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  if (contextObservedCount > 0) {
    queryClient.setQueryData(['workspace-context', 'demo-game'], {
      countsByDomain: { mediaqa: contextObservedCount },
    })
  }
  return render(
    <TooltipProvider>
      <WorkbenchUiProvider locale="en">
        <QueryClientProvider client={queryClient}>
          <MemoryRouter initialEntries={[initialPath]}>
            <Routes>
              <Route path="/w/:slug/media-qa" element={<MediaQaPage />} />
              <Route path="/w/:slug/media-qa/:id" element={<MediaQaPage />} />
              <Route path="/w/:slug/media-qa/:kind/:id" element={<MediaQaPage />} />
            </Routes>
          </MemoryRouter>
        </QueryClientProvider>
      </WorkbenchUiProvider>
    </TooltipProvider>,
  )
}

describe('MediaQaPage', () => {
  beforeEach(() => {
    useLocaleStore.getState().setLocale('en')
    vi.mocked(apiClient.listMediaQa).mockResolvedValue({
      vfxManifests: [
        {
          id: 'vfx-core',
          name: 'Core VFX Specimens',
          specimenCount: 1,
          auditPassed: true,
          failCount: 0,
          advisoryCount: 0,
          feedbackStatus: 'pending',
          filePath: '.gforge/vfx/vfx-core.json',
          studioUrl: '/w/demo-game/media-qa/vfx-core',
        },
      ],
      trailerManifests: [
        {
          id: 'launch-trailer',
          name: 'Launch Trailer',
          deliverableCount: 1,
          targetDurationSec: 45,
          auditPassed: true,
          failCount: 0,
          feedbackStatus: 'pending',
          filePath: '.gforge/trailers/launch-trailer.json',
          studioUrl: '/w/demo-game/media-qa/launch-trailer',
        },
      ],
    })
    vi.mocked(apiClient.getVfxManifest).mockResolvedValue({
      manifest: {
        schemaVersion: 1,
        id: 'vfx-core',
        name: 'Core VFX Specimens',
        backgroundRgb: [18, 21, 28],
        specimens: [
          {
            key: 'slash_arc',
            name: 'Plasma Slash Arc',
            category: 'vfx',
            path: 'slash_arc.png',
            goldenSha256: 'aabbccdd11223344',
          },
        ],
      },
      specimens: [
        {
          key: 'slash_arc',
          name: 'Plasma Slash Arc',
          category: 'vfx',
          path: 'slash_arc.png',
          dataUrl: TINY_PNG,
          sha256: 'aabbccdd11223344',
        },
      ],
      audit: {
        manifestId: 'vfx-core',
        passed: true,
        passCount: 5,
        failCount: 0,
        advisoryCount: 0,
        specimens: [
          {
            key: 'slash_arc',
            name: 'Plasma Slash Arc',
            category: 'vfx',
            path: 'slash_arc.png',
            passed: true,
            sha256: 'aabbccdd11223344',
            goldenMatch: true,
            metrics: {
              width: 128,
              height: 128,
              totalPixels: 16384,
              foregroundPixels: 3400,
              coverage: 0.2075,
              edgeMarginPx: 14,
              bgLuma: 21,
              meanFgLuma: 145,
              p10FgLuma: 82,
              p85FgLuma: 196,
              p90FgLuma: 205,
              bgContrastDelta: 175,
              lumaSpread: 114,
              brightAccentRate: 0.085,
              sha256: 'aabbccdd11223344',
            },
            findings: [
              {
                gate: 'VFX001',
                specimenKey: 'slash_arc',
                severity: 'error',
                passed: true,
                message: 'Coverage in range',
                metric: 0.2075,
                threshold: 0.08,
              },
            ],
            failures: [],
          },
        ],
        findings: [],
      },
      feedback: {
        domain: 'mediaqa',
        targetId: 'vfx-core',
        status: 'pending',
        notes: 'Verify bright share',
        updatedAt: '2026-01-01T00:00:00Z',
      },
      filePath: '.gforge/vfx/vfx-core.json',
      studioUrl: '/w/demo-game/media-qa/vfx-core',
    })
    vi.mocked(apiClient.getTrailerManifest).mockResolvedValue({
      manifest: {
        schemaVersion: 1,
        id: 'launch-trailer',
        name: 'Launch Trailer',
        targetDurationSec: 45,
        deliverables: {
          master_16x9: {
            path: 'dist/master_16x9.mp4',
            width: 1920,
            height: 1080,
            fps: 60,
            durationSec: 45,
            maxMb: 120,
          },
        },
      },
      feedback: {
        domain: 'mediaqa',
        targetId: 'launch-trailer',
        status: 'pending',
        updatedAt: '2026-01-01T00:00:00Z',
      },
      filePath: '.gforge/trailers/launch-trailer.json',
      studioUrl: '/w/demo-game/media-qa/launch-trailer',
    })
    vi.mocked(apiClient.auditTrailerManifest).mockResolvedValue({
      manifestId: 'launch-trailer',
      status: 'pass',
      passed: true,
      deliverablesChecked: 1,
      rawShotsChecked: 6,
      failureCount: 0,
      deliverables: {
        master_16x9: {
          path: 'dist/master_16x9.mp4',
          sizeBytes: 42_000_000,
          sizeMb: 40.05,
          durationSec: 45.1,
          video: { codec: 'h264', pixFmt: 'yuv420p', width: 1920, height: 1080, fps: 60 },
          audio: {
            codec: 'aac',
            sampleRate: 48000,
            channels: 2,
            meanVolumeDb: -16.2,
            maxVolumeDb: -1.1,
          },
        },
      },
      findings: [
        {
          gate: 'TRL001',
          target: 'master_16x9',
          status: 'pass',
          message: 'Codec h264 yuv420p 1920x1080@60fps verified',
        },
      ],
    })
    vi.mocked(apiClient.saveAssetFeedback).mockResolvedValue({
      domain: 'mediaqa',
      targetId: 'vfx-core',
      status: 'approved',
      notes: 'Clean silhouette contrast',
      updatedAt: '2026-01-01T00:00:00Z',
    })
    vi.mocked(apiClient.listObservedAssets).mockResolvedValue({
      assets: [],
      total: 0,
      page: 1,
      pageSize: 25,
      totalPages: 1,
      presetCounts: { all: 0, changed: 0, unreviewed: 0, revise: 0, failed: 0, staged: 0 },
    })
    vi.mocked(apiClient.listStagedBatches).mockResolvedValue({ batches: [] })
  })

  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('renders VFX specimen cards, switches 5 backdrops, and saves mediaqa feedback', async () => {
    renderMediaQa()

    expect(await screen.findByText('Plasma Slash Arc')).toBeInTheDocument()
    expect(screen.getByText('VFX001')).toBeInTheDocument()
    expect(screen.getByText('Golden Match')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Clay Gray' }))
    expect(screen.getByRole('button', { name: 'Clay Gray' })).toHaveAttribute(
      'aria-pressed',
      'true',
    )

    const notesInput = screen.getByLabelText(/Reviewer Notes/i)
    fireEvent.change(notesInput, { target: { value: 'Clean silhouette contrast' } })
    fireEvent.click(screen.getByRole('button', { name: /Save Feedback/i }))

    await waitFor(() => {
      expect(apiClient.saveAssetFeedback).toHaveBeenCalledWith('demo-game', 'mediaqa', 'vfx-core', {
        status: 'pending',
        notes: 'Clean silhouette contrast',
      })
    })
  })

  it('switches to Trailer QA mode and runs TRL001-TRL005 trailer audit', async () => {
    renderMediaQa()
    await screen.findByText('Plasma Slash Arc')

    fireEvent.click(screen.getByRole('button', { name: /Trailer QA/i }))
    expect(await screen.findByText('master_16x9')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Run Trailer Audit/i }))
    expect(await screen.findByText('TRL001')).toBeInTheDocument()
    expect(screen.getByText(/TRL005: 6 Raw Shots Scanned/i)).toBeInTheDocument()
  })

  it('auto-switches to Observed once when manifests are empty and allows switching back to VFX empty state', async () => {
    vi.mocked(apiClient.listMediaQa).mockResolvedValue({
      vfxManifests: [],
      trailerManifests: [],
    })
    vi.mocked(apiClient.listObservedAssets).mockResolvedValue({
      assets: [
        {
          canonicalId: 'obs-1',
          sourceId: 'src-1',
          domain: 'mediaqa',
          name: 'explosion_preview.mp4',
          relPath: 'vfx/explosion_preview.mp4',
          kind: 'video',
          mimeType: 'video/mp4',
          byteSize: 1024,
          previewUrl: '/api/v1/workspaces/demo-game/blobs/deadbeef',
          sha256: 'deadbeef',
          gitStatus: 'clean',
          reviewStatus: 'pending',
          auditPassed: true,
          failCount: 0,
        },
      ],
      total: 1,
      page: 1,
      pageSize: 25,
      totalPages: 1,
      presetCounts: { all: 1, changed: 0, unreviewed: 1, revise: 0, failed: 0, staged: 0 },
    })

    renderMediaQa('/w/demo-game/media-qa', 1)

    // Auto-selects observed once when manifests are empty and observedCount > 0
    expect((await screen.findAllByText('explosion_preview.mp4')).length).toBeGreaterThanOrEqual(1)

    // User explicitly switches back to VFX -> stays on VFX empty state with CLI hint
    fireEvent.click(screen.getByRole('button', { name: /VFX Craft QA/i }))
    expect(await screen.findByText(/No VFX preview manifests/i)).toBeInTheDocument()
    expect(
      screen.getByText(/gforge observe --workspace demo-game --domain mediaqa --json/),
    ).toBeInTheDocument()
  })
})
