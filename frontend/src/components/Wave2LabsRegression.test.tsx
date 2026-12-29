import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { TooltipProvider, WorkbenchUiProvider } from '@gewuyou/gkit-ui'
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import * as apiClient from '@/api/client'
import { AssetDataTable } from '@/components/table/AssetDataTable'
import type { AssetTableRow } from '@/components/table/tableUtils'
import { useLocaleStore } from '@/locales'
import { AudioAuditExportPanel } from '@/modules/audio/AudioAuditExportPanel'
import { TilesetAuditExportPanel } from '@/modules/tileset/TilesetAuditExportPanel'
import { TypographyAuditPanel } from '@/modules/typography/TypographyAuditPanel'
import { ChromePreviewCanvas } from '@/modules/uichrome/preview/ChromePreviewCanvas'

vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client')
  return {
    ...actual,
    auditTileset: vi.fn(),
    auditTypography: vi.fn(),
    exportAudioPack: vi.fn(),
    listAssetTags: vi.fn().mockResolvedValue({ items: [] }),
    listSpecSnapshots: vi.fn().mockResolvedValue({ snapshots: [] }),
  }
})

function wrap(ui: React.ReactElement) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <TooltipProvider>
      <WorkbenchUiProvider locale="en">
        <QueryClientProvider client={qc}>
          <MemoryRouter>{ui}</MemoryRouter>
        </QueryClientProvider>
      </WorkbenchUiProvider>
    </TooltipProvider>,
  )
}

describe('Wave 2 Labs & Gallery Regressions', () => {
  beforeEach(() => {
    useLocaleStore.getState().setLocale('en')
  })

  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('AssetDataTable gallery mode renders checkboxes, video poster fallback, tags, and removes phantom tabIndex', () => {
    const onBatchUpdate = vi.fn()
    const rows: AssetTableRow[] = [
      {
        rowKey: 'mediaqa:trailer_1',
        domain: 'mediaqa',
        targetId: 'trailer_1',
        name: 'Launch Trailer',
        relPath: 'exports/launch.mp4',
        kind: 'trailer',
        status: 'pending',
        notes: '',
        auditPassed: true,
        failCount: 0,
        previewUrl: '/api/v1/workspaces/demo/blobs/vid1',
        mimeType: 'video/mp4',
        tags: ['release', '16x9'],
      },
    ]

    wrap(
      <AssetDataTable
        workspaceSlug="demo"
        rows={rows}
        onUpdateRow={vi.fn()}
        onBatchUpdate={onBatchUpdate}
      />,
    )

    const table = screen.getByRole('table')
    expect(table.querySelectorAll('td div[tabindex="0"]').length).toBe(0)
    expect(within(table).getByText('#release')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Gallery View/i }))
    expect(document.querySelector('img[src*="vid1"]')).toBeNull()
    expect(screen.getByText('VIDEO')).toBeInTheDocument()

    const cb = screen.getByRole('checkbox', { name: /Select Launch Trailer/i })
    fireEvent.click(cb)
    fireEvent.click(screen.getByRole('button', { name: /Batch Approve/i }))
    expect(onBatchUpdate).toHaveBeenCalledWith(rows, 'approved')
  })

  it('ChromePreviewCanvas 9-slice sliders expose ARIA attributes and nudge via Arrow keys', () => {
    const onMarginsChange = vi.fn()
    wrap(
      <ChromePreviewCanvas
        plate={{
          id: 'btn-1',
          name: 'Btn',
          kind: 'button',
          width: 48,
          height: 24,
          margins: { left: 8, top: 6, right: 8, bottom: 6 },
          contentMargins: { left: 10, top: 8, right: 10, bottom: 8 },
          cornerChamfer: 2,
          bevelWidth: 1,
          grainStrength: 0.05,
          states: ['normal'],
        }}
        backdropHex="#121826"
        bakedPlates={[
          {
            plateId: 'btn-1',
            state: 'normal',
            width: 48,
            height: 24,
            previewUrl: '/api/v1/workspaces/demo/blobs/btn1',
            sha256: 'abc123',
          },
        ]}
        activeState="normal"
        onActiveStateChange={vi.fn()}
        onUpdateMargins={onMarginsChange}
      />,
    )

    const leftSlider = screen.getByRole('slider', { name: /Left 9-slice margin/i })
    expect(leftSlider).toHaveAttribute('aria-valuemin', '0')
    expect(leftSlider).toHaveAttribute('tabindex', '0')
    fireEvent.keyDown(leftSlider, { key: 'ArrowRight' })
    expect(onMarginsChange).toHaveBeenCalledWith(expect.objectContaining({ left: 9 }))
  })

  it('AudioAuditExportPanel renders loudness report and Tileset/Typography panels trigger Re-Audit', async () => {
    vi.mocked(apiClient.auditTileset).mockResolvedValue({
      tilesetId: 'meadow',
      autotileMode: 'blob47',
      passed: true,
      expectedSlots: 47,
      presentSlots: 47,
      coveragePct: 100,
      missingBitmasks: [],
      atlasIsPot: true,
      maxEdgeBleedPx: 0,
      maxSeamDeltaE: 0.5,
      passCount: 4,
      failCount: 0,
      findings: [],
    })
    vi.mocked(apiClient.auditTypography).mockResolvedValue({
      typographyId: 'hud',
      passed: true,
      glyphCoveragePct: 100,
      requiredGlyphCount: 95,
      coveredGlyphCount: 95,
      missingGlyphs: [],
      charsetBreakdown: [],
      missingKeys: {},
      placeholderMismatches: [],
      overflows: [],
      overflowCount: 0,
      passCount: 4,
      failCount: 0,
      findings: [],
    })
    vi.mocked(apiClient.exportAudioPack).mockResolvedValue({
      packId: 'sfx',
      outDir: '.gforge/exports/audio',
      manifestPath: '.gforge/exports/audio/manifest.json',
      artifacts: [
        {
          target: 'wav',
          cueId: 'ui_click',
          path: 'exports/ui_click_01.wav',
          sha256: 'deadbeef12345678',
          bytes: 4096,
        },
      ],
      loudness: {
        packId: 'sfx',
        targetEngine: 'godot',
        defaultTargetLufs: -14,
        passed: true,
        loudness: [
          {
            cueId: 'ui_click',
            filename: 'ui_click_01.wav',
            category: 'ui',
            integratedLufs: -14.2,
            targetLufs: -14,
            deltaLufs: -0.2,
            truePeakDbtp: -1.1,
            withinTarget: true,
          },
        ],
        containers: [
          {
            filename: 'ui_click_01.wav',
            cueId: 'ui_click',
            sourceFormat: 'wav',
            recommendedDistributionFormat: 'ogg',
            sampleRate: 44100,
            channels: 1,
            channelLayout: 'mono',
            bitDepth: 16,
            oggQuality: 0.7,
            loop: false,
            durationMs: 85,
            sha256: 'deadbeef12345678',
          },
        ],
      },
    })

    wrap(
      <div>
        <AudioAuditExportPanel
          workspaceSlug="demo"
          packId="sfx"
          audit={{
            packId: 'sfx',
            passed: true,
            passCount: 1,
            failCount: 0,
            results: [],
          }}
          feedback={{
            domain: 'audio',
            targetId: 'sfx',
            status: 'pending',
            updatedAt: '2026-04-01T00:00:00Z',
          }}
        />
        <TilesetAuditExportPanel
          workspaceSlug="demo"
          tilesetId="meadow"
          audit={{
            tilesetId: 'meadow',
            autotileMode: 'blob47',
            passed: true,
            expectedSlots: 47,
            presentSlots: 47,
            coveragePct: 100,
            missingBitmasks: [],
            atlasIsPot: true,
            maxEdgeBleedPx: 0,
            maxSeamDeltaE: 0.5,
            passCount: 4,
            failCount: 0,
            findings: [],
          }}
          feedback={{
            domain: 'tileset',
            targetId: 'meadow',
            status: 'pending',
            updatedAt: '2026-04-01T00:00:00Z',
          }}
        />
        <TypographyAuditPanel
          workspaceSlug="demo"
          typographyId="hud"
          audit={{
            typographyId: 'hud',
            passed: true,
            glyphCoveragePct: 100,
            requiredGlyphCount: 95,
            coveredGlyphCount: 95,
            missingGlyphs: [],
            charsetBreakdown: [],
            missingKeys: {},
            placeholderMismatches: [],
            overflows: [],
            overflowCount: 0,
            passCount: 4,
            failCount: 0,
            findings: [],
          }}
          feedback={{
            domain: 'typography',
            targetId: 'hud',
            status: 'pending',
            updatedAt: '2026-04-01T00:00:00Z',
          }}
        />
      </div>,
    )

    fireEvent.click(screen.getByRole('button', { name: /Export Audio Pack/i }))
    expect(await screen.findByText('-14.2 LUFS')).toBeInTheDocument()
    expect(screen.getByText(/True Peak: -1\.1 dBTP/i)).toBeInTheDocument()
    expect(screen.getByText(/OGG · 44100Hz/i)).toBeInTheDocument()

    const reAuditButtons = screen.getAllByRole('button', { name: /Re-Audit/i })
    expect(reAuditButtons.length).toBeGreaterThanOrEqual(2)
    for (const btn of reAuditButtons) {
      fireEvent.click(btn)
    }
    await waitFor(() => {
      expect(apiClient.auditTileset).toHaveBeenCalledWith('demo', 'meadow')
      expect(apiClient.auditTypography).toHaveBeenCalledWith('demo', 'hud')
    })
  })
})
