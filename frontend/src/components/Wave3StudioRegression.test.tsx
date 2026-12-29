import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { TooltipProvider, WorkbenchUiProvider } from '@gewuyou/gkit-ui'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import * as apiClient from '@/api/client'
import { RawJsonSpecModal } from '@/components/RawJsonSpecModal'
import { SnapshotHistoryPanel } from '@/components/SnapshotHistoryPanel'
import { WorkspaceContextDrawer } from '@/components/layout/WorkspaceContextDrawer'
import { ReviewPackModal } from '@/components/review/ReviewPackModal'
import { AssetDataTable } from '@/components/table/AssetDataTable'
import type { AssetTableRow } from '@/components/table/tableUtils'
import { useLocaleStore } from '@/locales'
import { AudioAuditExportPanel } from '@/modules/audio/AudioAuditExportPanel'
import { AudioWaveformCard } from '@/modules/audio/preview/AudioWaveformCard'
import { TrailerAuditPanel } from '@/modules/mediaqa/TrailerAuditPanel'
import { WorkspaceWave3Cards } from '@/modules/overview/WorkspaceWave3Cards'
import { SpriteImportModal } from '@/modules/sprite/SpriteImportModal'
import { SpriteSandboxCanvas } from '@/modules/sprite/preview/SpriteSandboxCanvas'
import { collectFrameBoxRegions } from '@/modules/sprite/preview/spriteCanvasDraw'

vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client')
  return {
    ...actual,
    listSpecSnapshots: vi.fn(),
    createSpecSnapshot: vi.fn(),
    diffSpecSnapshot: vi.fn(),
    rollbackSpecSnapshot: vi.fn(),
    getWorkspaceBudgets: vi.fn(),
    getWorkspaceBuildPlan: vi.fn(),
    runWorkspaceBuild: vi.fn(),
    getWorkspaceSbom: vi.fn(),
    exportAudioPack: vi.fn(),
    auditAudioPack: vi.fn(),
    importSprite: vi.fn(),
    exportReviewPack: vi.fn(),
    importReviewPack: vi.fn(),
    mergeReviewPack: vi.fn(),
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

function makeGalleryRows(count: number): AssetTableRow[] {
  return Array.from({ length: count }, (_, idx) => {
    const id = String(idx + 1).padStart(3, '0')
    return {
      rowKey: `sprite:sheet_${id}`,
      domain: 'sprite',
      targetId: `sheet_${id}`,
      name: `Catalog Sprite ${id}`,
      relPath: `assets/sprites/sheet_${id}.png`,
      kind: 'sprite',
      status: 'pending',
      notes: '',
      auditPassed: true,
      failCount: 0,
      gitStatus: 'clean',
      previewUrl: `/api/v1/workspaces/demo/blobs/${id}`,
      mimeType: 'image/png',
    }
  })
}

describe('Wave 3 Studio Regressions', () => {
  beforeEach(() => {
    useLocaleStore.getState().setLocale('en')
  })

  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
    document.body.innerHTML = ''
  })

  it('WorkspaceContextDrawer renders Style Bible and Provenance safely via AppMarkdown', () => {
    const context: apiClient.WorkspaceContextResponse = {
      projectId: 'demo',
      name: 'Demo Workspace',
      engine: 'godot4',
      branch: 'main',
      activeCheckout: 'primary',
      reviewStoreUri: 'local://project',
      previewStoreUri: 'local://project',
      styleBible: 'STYLE_BIBLE.md',
      styleBibleContent:
        '# Visual Pillars\n\n- **Crisp** silhouettes\n- Safe [docs](https://example.com)',
      provenance: 'SOURCE.md',
      provenanceContent:
        '# Provenance\n\n| Asset | License |\n| --- | --- |\n| hero.png | CC-BY-4.0 |',
      studioPath: '/w/demo/overview',
      studioUrl: 'http://127.0.0.1:4173/w/demo/overview',
      countsByDomain: {},
      stagedBatches: 0,
      warnings: [],
      reviewSummary: {
        total: 0,
        pending: 0,
        approved: 0,
        revise: 0,
        dropped: 0,
        failedGates: 0,
        changedVsHead: 0,
        stale: 0,
        storeUri: 'local://project',
      },
    }

    const { rerender } = wrap(
      <WorkspaceContextDrawer kind="styleBible" onClose={vi.fn()} context={context} />,
    )
    expect(document.querySelector('[data-slot="markdown"]')).not.toBeNull()
    expect(screen.getByText('Visual Pillars')).toBeInTheDocument()
    expect(screen.getByText('Crisp')).toBeInTheDocument()

    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    rerender(
      <TooltipProvider>
        <WorkbenchUiProvider locale="en">
          <QueryClientProvider client={qc}>
            <MemoryRouter>
              <WorkspaceContextDrawer kind="provenance" onClose={vi.fn()} context={context} />
            </MemoryRouter>
          </QueryClientProvider>
        </WorkbenchUiProvider>
      </TooltipProvider>,
    )
    expect(document.querySelector('[data-slot="markdown"]')).not.toBeNull()
    expect(screen.getByText('CC-BY-4.0')).toBeInTheDocument()
  })

  it('SnapshotHistoryPanel renders AppTextDiff and toggles between unified and split modes', async () => {
    vi.mocked(apiClient.listSpecSnapshots).mockResolvedValue({
      snapshots: [
        {
          id: 'snap-w3',
          workspaceSlug: 'demo',
          domain: 'tileset',
          targetId: 'meadow',
          version: 2,
          label: 'Wave 3 checkpoint',
          author: 'studio',
          contentSha256: '1234567890abcdef',
          createdAt: '2026-04-01T12:00:00Z',
        },
      ],
    })
    vi.mocked(apiClient.diffSpecSnapshot).mockResolvedValue({
      snapshotId: 'snap-w3',
      compareTo: 'current',
      domain: 'tileset',
      targetId: 'meadow',
      identical: false,
      changeCount: 1,
      changes: [{ path: 'extrudePx', op: 'changed', before: 1, after: 2 }],
    })

    wrap(<SnapshotHistoryPanel workspaceSlug="demo" domain="tileset" targetId="meadow" />)
    expect(await screen.findByText('Wave 3 checkpoint')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Diff/i }))
    await waitFor(() => {
      expect(document.querySelector('[data-slot="text-diff"]')).not.toBeNull()
    })
    const diffRoot = document.querySelector('[data-slot="text-diff"]')!
    expect(diffRoot).toHaveAttribute('data-diff-mode', 'unified')

    fireEvent.click(screen.getByRole('button', { name: /Split/i }))
    expect(diffRoot).toHaveAttribute('data-diff-mode', 'split')
  })

  it('ReviewPackModal and SpriteImportModal accept files via AppDropzone', async () => {
    wrap(<ReviewPackModal workspaceSlug="demo" open onOpenChange={vi.fn()} />)
    fireEvent.click(screen.getByRole('button', { name: /^Import$/i }))

    const dropzone = document.querySelector('[data-slot="dropzone"]')!
    expect(dropzone).not.toBeNull()
    const zipFile = new File(['zip-bytes'], 'team-review.gforge-pack.zip', {
      type: 'application/zip',
    })
    fireEvent.drop(dropzone, { dataTransfer: { files: [zipFile] } })
    expect(screen.getByText(/Ready to upload: team-review\.gforge-pack\.zip/i)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Import Pack/i })).not.toBeDisabled()

    cleanup()
    wrap(
      <SpriteImportModal workspaceSlug="demo" open onOpenChange={vi.fn()} onImported={vi.fn()} />,
    )
    const spriteDropzone = document.querySelector('[data-slot="dropzone"]')!
    expect(spriteDropzone).not.toBeNull()
    const pngFile = new File([new Uint8Array([137, 80, 78, 71])], 'Scout_Idle.png', {
      type: 'image/png',
    })
    fireEvent.drop(spriteDropzone, { dataTransfer: { files: [pngFile] } })
    expect(screen.getByDisplayValue('scout_idle')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Import Sprite/i })).not.toBeDisabled()
  })

  it('WorkspaceWave3Cards renders AppMeter budgets, Build DAG, and SBOM actions', async () => {
    vi.mocked(apiClient.getWorkspaceBudgets).mockResolvedValue({
      workspaceSlug: 'demo',
      vramFormat: 'ASTC_4x4',
      passed: false,
      totalVramBytes: 300_000_000,
      totalVramMb: 286.1,
      maxTotalVramMb: 256,
      vramUtilizationPct: 111.8,
      totalAudioBytes: 12_000_000,
      totalAudioMb: 11.4,
      maxAudioBankMb: 64,
      audioUtilizationPct: 17.8,
      textureCount: 22,
      audioCount: 8,
      passCount: 3,
      failCount: 1,
      assets: [],
      findings: [
        {
          gate: 'BUD001',
          severity: 'error',
          domain: 'sprite',
          message: 'Total VRAM exceeds 256 MB budget',
          metric: 286.1,
          threshold: 256,
          passed: false,
        },
      ],
    })
    vi.mocked(apiClient.getWorkspaceBuildPlan).mockResolvedValue({
      workspaceSlug: 'demo',
      topologicalOrder: ['bake-ui'],
      steps: [
        {
          step: { id: 'bake-ui', domain: 'uichrome', action: 'export' },
          order: 0,
          cacheKey: 'sha256:111',
          inputCount: 3,
          cached: true,
        },
      ],
    })
    vi.mocked(apiClient.getWorkspaceSbom).mockResolvedValue({
      workspaceSlug: 'demo',
      format: 'json',
      generatedAt: '2026-04-01T00:00:00Z',
      assetCount: 4,
      licensedCount: 3,
      unlicensedCount: 1,
      aiDisclosedCount: 2,
      missingAiDisclosureCount: 1,
      licenseBreakdown: { 'CC0-1.0': 3 },
      originBreakdown: { human: 2, ai_assisted: 2 },
      entries: [],
      document: { bomFormat: 'CycloneDX', components: [] },
    })

    wrap(<WorkspaceWave3Cards workspaceSlug="demo" />)
    expect(await screen.findByText('ASTC_4x4')).toBeInTheDocument()
    expect(screen.getByText('BUD001')).toBeInTheDocument()
    expect(screen.getAllByRole('meter').length).toBe(2)
    expect(screen.getByText(/100% cached/i)).toBeInTheDocument()
    expect(screen.getByText('CC0-1.0: 3')).toBeInTheDocument()
  })

  it('RawJsonSpecModal validates JSON live with AppCodeEditor and applies valid edits', () => {
    const onApply = vi.fn()
    wrap(
      <RawJsonSpecModal
        open
        onOpenChange={vi.fn()}
        spec={{ id: 'meadow', tileWidth: 16 }}
        onApply={onApply}
      />,
    )

    const textarea = screen.getByLabelText(/Raw JSON spec source/i)
    fireEvent.change(textarea, { target: { value: '{ invalid json' } })
    expect(screen.getByRole('button', { name: /Apply to Draft/i })).toBeDisabled()
    expect(screen.getByTestId('code-editor-diagnostics-list')).toBeInTheDocument()

    fireEvent.change(textarea, { target: { value: '{"id":"meadow","tileWidth":32}' } })
    const applyBtn = screen.getByRole('button', { name: /Apply to Draft/i })
    expect(applyBtn).not.toBeDisabled()
    fireEvent.click(applyBtn)
    expect(onApply).toHaveBeenCalledWith({ id: 'meadow', tileWidth: 32 })
  })

  it('AudioAuditExportPanel displays ITU-R BS.1770-4 LUFS/dBTP and exports OGG format; AudioWaveformCard scrubs timeline', async () => {
    vi.mocked(apiClient.listSpecSnapshots).mockResolvedValue({ snapshots: [] })
    vi.mocked(apiClient.exportAudioPack).mockResolvedValue({
      packId: 'combat-sfx',
      outDir: 'exports/audio',
      manifestPath: 'exports/audio/audio_manifest.json',
      artifacts: [
        {
          target: 'ogg',
          cueId: 'slash',
          path: 'exports/audio/slash_01.ogg',
          sha256: 'abc123456789',
          bytes: 3200,
        },
      ],
    })

    wrap(
      <AudioAuditExportPanel
        workspaceSlug="demo"
        packId="combat-sfx"
        audit={{
          packId: 'combat-sfx',
          passed: true,
          passCount: 1,
          failCount: 0,
          results: [
            {
              file: 'slash_01.wav',
              cueId: 'slash',
              category: 'sfx',
              sampleRate: 48000,
              channels: 1,
              durationMs: 420,
              dcOffset: 0.0001,
              peakDb: -1.8,
              rmsDb: -14.2,
              integratedLufs: -15.6,
              truePeakDbtp: -1.2,
              startEdge: 0,
              endEdge: 0,
              peakTimeMs: 35,
              passed: true,
              issues: [],
            },
          ],
        }}
        loudness={{
          packId: 'combat-sfx',
          targetEngine: 'godot',
          defaultTargetLufs: -16,
          passed: true,
          containers: [],
          loudness: [
            {
              cueId: 'slash',
              filename: 'slash_01.wav',
              category: 'sfx',
              integratedLufs: -15.6,
              targetLufs: -16,
              deltaLufs: 0.4,
              truePeakDbtp: -1.2,
              withinTarget: true,
            },
          ],
        }}
        feedback={{
          domain: 'audio',
          targetId: 'combat-sfx',
          status: 'pending',
          updatedAt: '2026-04-01T00:00:00Z',
        }}
      />,
    )

    expect(screen.getAllByText('-15.6 LUFS').length).toBeGreaterThanOrEqual(2)
    expect(screen.getByText('-1.2 dBTP')).toBeInTheDocument()
    expect(screen.getByText(/True Peak: -1\.2 dBTP/)).toBeInTheDocument()
    expect(screen.getByTestId('audio-loudness-report')).toBeInTheDocument()

    // Select OGG output format and trigger export
    fireEvent.click(screen.getByLabelText(/Output Format/i))
    fireEvent.click(screen.getByRole('option', { name: /OGG \(Compressed\)/i }))
    fireEvent.click(screen.getByRole('button', { name: /Export Audio Pack/i }))
    await waitFor(() => {
      expect(apiClient.exportAudioPack).toHaveBeenCalledWith('demo', 'combat-sfx', {
        target: 'godot',
        format: 'ogg',
        oggCodec: 'vorbis',
        createDelivery: true,
      })
    })

    cleanup()
    wrap(
      <AudioWaveformCard
        cue={{
          id: 'wind_loop',
          category: 'ambient',
          durationMs: 2000,
          loop: true,
          layers: [],
        }}
        variants={[
          {
            cueId: 'wind_loop',
            variantIndex: 1,
            filename: 'wind_loop_01.wav',
            previewUrl: 'data:audio/wav;base64,UklGRigAAABXQVZF',
            sha256: '11223344',
            durationMs: 2000,
            waveform: [0.2, 0.5, 0.8, 0.4],
          },
        ]}
        auditMetrics={[
          {
            file: 'wind_loop_01.wav',
            cueId: 'wind_loop',
            category: 'ambient',
            sampleRate: 48000,
            channels: 1,
            durationMs: 2000,
            dcOffset: 0,
            peakDb: -3,
            rmsDb: -18,
            integratedLufs: -18.4,
            truePeakDbtp: -2.1,
            startEdge: 0,
            endEdge: 0,
            peakTimeMs: 400,
            passed: true,
            issues: [],
          },
        ]}
      />,
    )

    expect(screen.getByText('Loop region active')).toBeInTheDocument()
    expect(screen.getByText(/-18\.4 LUFS · -2\.1 dBTP/)).toBeInTheDocument()
    const scrubber = screen.getByTestId('audio-waveform-scrubber')
    fireEvent.keyDown(scrubber, { key: 'ArrowRight' })
    expect(Number(scrubber.getAttribute('aria-valuenow'))).toBeGreaterThan(0)
  })

  it('TrailerAuditPanel supports interactive timeline scrubbing and clickable annotation timecode pins', () => {
    wrap(
      <TrailerAuditPanel
        workspaceSlug="demo"
        manifest={{
          schemaVersion: 1,
          id: 'launch',
          name: 'Launch Trailer',
          targetDurationSec: 40,
          deliverables: {
            master_16x9: {
              path: 'dist/master_16x9.mp4',
              width: 1920,
              height: 1080,
              fps: 30,
              durationSec: 40,
            },
          },
        }}
        annotations={[
          {
            id: 'pin-1',
            kind: 'timecode',
            rangeMs: [12500, 14000],
            body: 'Tighten impact flash cut',
            author: 'lead',
            createdAt: '2026-04-01T00:00:00Z',
            resolved: false,
          },
        ]}
        auditing={false}
        onRunAudit={vi.fn()}
      />,
    )

    const scrubber = screen.getByTestId('trailer-timeline-scrubber')
    expect(scrubber).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Jump to 12\.5s/i }))
    expect(screen.getByText('Tighten impact flash cut')).toBeInTheDocument()
    expect(scrubber).toHaveAttribute('aria-valuenow', '12.5')
  })

  it('SpriteSandboxCanvas filters frame-matched hitbox/hurtbox/collider regions and toggles overlay', () => {
    const meta: apiClient.SpriteSheetMeta = {
      cols: 4,
      rows: 1,
      cellWidth: 64,
      cellHeight: 64,
      bottomPadRatio: 0.08,
      hitboxes: [
        { name: 'sword_arc', kind: 'hitbox', x: 30, y: 12, w: 20, h: 24, frame: '0:0' },
        { name: 'late_swing', kind: 'hitbox', x: 36, y: 12, w: 18, h: 20, frame: '0:2' },
      ],
      hurtboxes: [{ name: 'torso', kind: 'hurtbox', x: 18, y: 10, w: 24, h: 42 }],
      colliders: [{ name: 'feet', kind: 'collider', x: 20, y: 48, w: 20, h: 12, frame: '' }],
    }

    const frame0Boxes = collectFrameBoxRegions(meta, 0, 0)
    expect(frame0Boxes.map((b) => b.name)).toEqual(['feet', 'torso', 'sword_arc'])
    const frame2Boxes = collectFrameBoxRegions(meta, 0, 2)
    expect(frame2Boxes.map((b) => b.name)).toEqual(['feet', 'torso', 'late_swing'])

    wrap(
      <SpriteSandboxCanvas
        detail={{
          id: 'hero-slash',
          meta,
          previewUrl: 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAAB',
          layerAudit: {
            size: [256, 64],
            s1BlackCorePx: 0,
            s1Mode: 'native_alpha',
            s2OrphanPx: 0,
            s2OrphanComponents: 0,
            s2TotalComponents: 1,
            s3StraightCuts: [],
            s3StraightCutCount: 0,
            s3MaxStraightCutPx: 0,
            s5DarkHaloPx: 0,
            s5Strict: false,
            passed: true,
            failures: [],
            advisories: [],
          },
          feedback: {
            domain: 'sprite',
            targetId: 'hero-slash',
            status: 'pending',
            updatedAt: '2026-04-01T00:00:00Z',
          },
          filePath: '.gforge/sprites/hero-slash.png',
          studioUrl: '/w/demo/sprites/hero-slash',
        }}
        activeRow={0}
        onActiveRowChange={vi.fn()}
        offsets={{}}
        excluded={[]}
        hasPendingEdits={false}
        savingAdjustments={false}
        onNudge={vi.fn()}
        onToggleExclude={vi.fn()}
        onResetEdits={vi.fn()}
        onSaveAdjustments={vi.fn()}
      />,
    )

    expect(screen.getByText('Hitbox: 1')).toBeInTheDocument()
    expect(screen.getByText('Hurtbox: 1')).toBeInTheDocument()
    expect(screen.getByText('Collider: 1')).toBeInTheDocument()
    const canvas = screen.getByTestId('sprite-sandbox-canvas')
    expect(canvas).toHaveAttribute('data-hitbox-overlay', 'on')

    const hitboxToggle = screen.getByRole('button', { name: /Pivot & Hitbox/i })
    fireEvent.click(hitboxToggle)
    expect(canvas).toHaveAttribute('data-hitbox-overlay', 'off')
    expect(screen.queryByText('Hitbox: 1')).not.toBeInTheDocument()
  })

  it('AssetDataTable virtualizes gallery grids with > 60 items using bounded DOM nodes and spacers', () => {
    const rows = makeGalleryRows(120)
    wrap(<AssetDataTable workspaceSlug="demo" rows={rows} onUpdateRow={vi.fn()} />)

    fireEvent.click(screen.getByRole('button', { name: /Gallery View/i }))
    const grid = screen.getByTestId('windowed-gallery-grid')
    expect(grid).toHaveAttribute('data-virtualized', 'true')

    const renderedCards = screen.getAllByTestId('asset-gallery-card')
    expect(renderedCards.length).toBeGreaterThan(0)
    expect(renderedCards.length).toBeLessThan(60)
    expect(screen.getByTestId('gallery-bottom-spacer')).toBeInTheDocument()

    // Scroll down to shift the visible window
    const viewport = grid.querySelector('[data-radix-scroll-area-viewport]') as HTMLDivElement
    expect(viewport).not.toBeNull()
    viewport.scrollTop = 2640
    fireEvent.scroll(viewport)
    expect(screen.getByTestId('gallery-top-spacer')).toBeInTheDocument()
  })
})
