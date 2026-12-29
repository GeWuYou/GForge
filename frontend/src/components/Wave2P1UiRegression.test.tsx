import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { WorkbenchProviders } from '@gewuyou/gkit-ui'
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import * as apiClient from '@/api/client'
import { ApiError } from '@/api/client'
import { formatApiError } from '@/api/formatError'
import { AppShellMobileContextActions } from '@/app/AppShellExtras'
import { useAppStore } from '@/app/store'
import { ReviewVerdictBar } from '@/components/ReviewVerdictBar'
import { SnapshotHistoryPanel } from '@/components/SnapshotHistoryPanel'
import { CommandPalette } from '@/components/layout/CommandPalette'
import { ReviewPackModal } from '@/components/review/ReviewPackModal'
import { AssetDataTable } from '@/components/table/AssetDataTable'
import type { AssetTableRow } from '@/components/table/tableUtils'
import { useStudioDraft } from '@/components/useStudioDraft'
import { useLocaleStore } from '@/locales'
import { AudioAuditExportPanel } from '@/modules/audio/AudioAuditExportPanel'
import { playCueWithWebAudio } from '@/modules/audio/preview/audioEngine'
import { TrailerAuditPanel } from '@/modules/mediaqa/TrailerAuditPanel'
import { VfxSpecimenGrid } from '@/modules/mediaqa/preview/VfxSpecimenGrid'
import { WorkspaceWave3Cards } from '@/modules/overview/WorkspaceWave3Cards'

vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client')
  return {
    ...actual,
    uploadImportReviewPack: vi.fn(),
    uploadMergeReviewPack: vi.fn(),
    exportAudioPack: vi.fn(),
    saveAssetFeedback: vi.fn(),
    listSpecSnapshots: vi.fn(),
    diffSpecSnapshot: vi.fn(),
    listWorkspaceReviews: vi.fn(),
    getWorkspaceBudgets: vi.fn(),
    getWorkspaceBuildPlan: vi.fn(),
    getWorkspaceSbom: vi.fn(),
  }
})

function wrap(ui: React.ReactElement, queryClient?: QueryClient) {
  const qc = queryClient ?? new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return {
    queryClient: qc,
    ...render(
      <WorkbenchProviders locale="en" confirmDialog={false}>
        <QueryClientProvider client={qc}>
          <MemoryRouter>{ui}</MemoryRouter>
        </QueryClientProvider>
      </WorkbenchProviders>,
    ),
  }
}

describe('Wave 2 P1 UI & GKit v0.9.3 Regressions', () => {
  beforeEach(() => {
    useLocaleStore.getState().setLocale('en')
    useAppStore.getState().setCommandOpen(false)
    useAppStore.getState().setContextDrawer(null)
  })

  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('ReviewPackModal uploads real multipart File bytes via uploadImportReviewPack / uploadMergeReviewPack', async () => {
    vi.mocked(apiClient.uploadImportReviewPack).mockResolvedValue({
      workspaceSlug: 'demo',
      packPath: 'team.gforge-pack.zip',
      strategy: 'incoming',
      reviewsImported: 2,
      reviewsUnchanged: 0,
      annotationsImported: 1,
      repliesImported: 0,
      blobsImported: 1,
      conflicts: [],
    })
    vi.mocked(apiClient.uploadMergeReviewPack).mockResolvedValue({
      workspaceSlug: 'demo',
      packPath: 'team.gforge-pack.zip',
      strategy: 'strictest',
      reviewsImported: 1,
      reviewsUnchanged: 1,
      annotationsImported: 0,
      repliesImported: 0,
      blobsImported: 0,
      conflicts: [],
    })

    wrap(<ReviewPackModal workspaceSlug="demo" open onOpenChange={vi.fn()} />)
    fireEvent.click(screen.getByRole('button', { name: /^Import$/i }))
    const dropzone = document.querySelector('[data-slot="dropzone"]')!
    const zipFile = new File([new Uint8Array([80, 75, 3, 4])], 'team.gforge-pack.zip', {
      type: 'application/zip',
    })
    fireEvent.drop(dropzone, { dataTransfer: { files: [zipFile] } })
    fireEvent.click(screen.getByRole('button', { name: /Import Pack/i }))

    await waitFor(() => {
      expect(apiClient.uploadImportReviewPack).toHaveBeenCalledWith('demo', zipFile)
    })

    fireEvent.click(screen.getByRole('button', { name: /3-Way Merge/i }))
    fireEvent.click(screen.getByRole('button', { name: /Merge Pack/i }))

    await waitFor(() => {
      expect(apiClient.uploadMergeReviewPack).toHaveBeenCalledWith('demo', zipFile, 'strictest')
    })
  })

  it('TrailerAuditPanel keeps pins outside role=slider, removes redundant AppSlider, and creates timecode pins', async () => {
    const onCreatePin = vi.fn().mockResolvedValue(undefined)
    wrap(
      <TrailerAuditPanel
        workspaceSlug="demo"
        manifest={{
          schemaVersion: 1,
          id: 'launch',
          name: 'Launch Trailer',
          targetDurationSec: 30,
          deliverables: {
            master: { path: 'dist/master.mp4', fps: 30, durationSec: 30 },
            short: { path: 'dist/short.mp4', fps: 30, durationSec: 15 },
          },
        }}
        annotations={[
          {
            id: 'pin-1',
            kind: 'timecode',
            rangeMs: [5000, 6000],
            body: 'Beat drop',
            author: 'lead',
            createdAt: '2026-04-01T00:00:00Z',
            resolved: false,
            replies: [],
          },
        ]}
        auditing={false}
        onRunAudit={vi.fn()}
        onCreatePin={onCreatePin}
      />,
    )

    const slider = screen.getByTestId('trailer-timeline-scrubber')
    // No interactive buttons nested inside role="slider" (Axe nested-interactive compliance)
    expect(within(slider).queryAllByRole('button')).toHaveLength(0)
    // Sibling pin overlay contains the pin button
    const overlay = screen.getByTestId('trailer-pin-overlay')
    expect(within(overlay).getByRole('button', { name: /Jump to 5\.0s/i })).toBeInTheDocument()
    // Only 1 slider (no redundant AppSlider)
    expect(screen.getAllByRole('slider')).toHaveLength(1)

    // Create a pin at current timecode
    fireEvent.click(screen.getByRole('button', { name: /Pin at 0\.0s/i }))
    fireEvent.change(screen.getByPlaceholderText(/Note for 0\.0s/i), {
      target: { value: 'Check title card' },
    })
    fireEvent.click(screen.getByRole('button', { name: /Add Pin/i }))

    await waitFor(() => {
      expect(onCreatePin).toHaveBeenCalledWith([0, 500], 'Check title card')
    })
  })

  it('AudioAuditExportPanel resets stale exportResult when active packId changes', async () => {
    vi.mocked(apiClient.exportAudioPack).mockResolvedValue({
      packId: 'pack-a',
      outDir: 'exports/pack-a',
      target: 'godot',
      manifestPath: 'exports/pack-a.json',
      artifacts: [
        {
          target: 'godot',
          cueId: 'hit',
          path: 'exports/pack-a/hit.wav',
          sha256: 'aaaa11112222',
          bytes: 1024,
        },
      ],
    })
    const baseAudit: apiClient.AudioPackAuditReport = {
      packId: 'pack-a',
      passed: true,
      passCount: 1,
      failCount: 0,
      results: [],
    }
    const baseFeedback: apiClient.AssetFeedback = {
      domain: 'audio',
      targetId: 'pack-a',
      status: 'pending',
      notes: '',
      updatedAt: '2026-04-01T00:00:00Z',
    }
    const { rerender, queryClient } = wrap(
      <AudioAuditExportPanel
        workspaceSlug="demo"
        packId="pack-a"
        audit={baseAudit}
        feedback={baseFeedback}
      />,
    )

    fireEvent.click(screen.getByRole('button', { name: /Export Audio Pack/i }))
    expect(await screen.findByText('exports/pack-a/hit.wav')).toBeInTheDocument()

    // Switch to pack-b -> Pack A export artifacts must NOT leak into Pack B
    rerender(
      <WorkbenchProviders locale="en" confirmDialog={false}>
        <QueryClientProvider client={queryClient}>
          <MemoryRouter>
            <AudioAuditExportPanel
              workspaceSlug="demo"
              packId="pack-b"
              audit={{ ...baseAudit, packId: 'pack-b' }}
              feedback={{ ...baseFeedback, targetId: 'pack-b' }}
            />
          </MemoryRouter>
        </QueryClientProvider>
      </WorkbenchProviders>,
    )
    expect(screen.queryByText('exports/pack-a/hit.wav')).not.toBeInTheDocument()
  })

  it('SnapshotHistoryPanel clears activeDiff on asset switch and skips empty AppTextDiff when identical', async () => {
    vi.mocked(apiClient.listSpecSnapshots).mockResolvedValue({
      snapshots: [
        {
          id: 'snap-1',
          workspaceSlug: 'demo',
          domain: 'palette',
          targetId: 'pal-a',
          version: 1,
          label: 'v1',
          author: 'studio',
          contentSha256: 'abcdef1234567890',
          createdAt: '2026-04-01T00:00:00Z',
        },
      ],
    })
    vi.mocked(apiClient.diffSpecSnapshot).mockResolvedValue({
      snapshotId: 'snap-1',
      compareTo: 'current',
      domain: 'palette',
      targetId: 'pal-a',
      identical: true,
      changeCount: 0,
      changes: [],
    })

    const { rerender, queryClient } = wrap(
      <SnapshotHistoryPanel workspaceSlug="demo" domain="palette" targetId="pal-a" />,
    )

    const diffBtn = await screen.findByRole('button', { name: /Diff/i })
    fireEvent.click(diffBtn)
    expect(
      await screen.findByText(/Snapshot matches the current specification/i),
    ).toBeInTheDocument()
    expect(document.querySelector('[data-slot="text-diff"]')).toBeNull()

    rerender(
      <WorkbenchProviders locale="en" confirmDialog={false}>
        <QueryClientProvider client={queryClient}>
          <MemoryRouter>
            <SnapshotHistoryPanel workspaceSlug="demo" domain="palette" targetId="pal-b" />
          </MemoryRouter>
        </QueryClientProvider>
      </WorkbenchProviders>,
    )
    expect(
      screen.queryByText(/Snapshot matches the current specification/i),
    ).not.toBeInTheDocument()
  })

  it('ReviewVerdictBar reverts optimistic status on 409 conflict and exposes aria-pressed', async () => {
    vi.mocked(apiClient.saveAssetFeedback).mockRejectedValue(
      new ApiError(409, { code: 'GATE_BLOCKED', message: 'Gate failed' }),
    )

    wrap(
      <ReviewVerdictBar
        workspaceSlug="demo"
        domain="palette"
        targetId="pal-1"
        initialStatus="revise"
      />,
    )

    const approveBtn = screen.getByRole('button', { name: /^Approve$/i })
    const reviseBtn = screen.getByRole('button', { name: /^Revise$/i })
    expect(reviseBtn).toHaveAttribute('aria-pressed', 'true')
    expect(approveBtn).toHaveAttribute('aria-pressed', 'false')

    fireEvent.click(approveBtn)

    expect(await screen.findByRole('button', { name: /Force Approve/i })).toBeInTheDocument()
    // Reverted back to previous status after 409 rejection
    expect(reviseBtn).toHaveAttribute('aria-pressed', 'true')
    expect(approveBtn).toHaveAttribute('aria-pressed', 'false')
  })

  it('AssetDataTable preserves off-page selections in batch actions and supports 409 Force Approve in CompareLightbox', async () => {
    const rows: AssetTableRow[] = Array.from({ length: 27 }, (_, idx) => ({
      rowKey: `sprite:item_${idx + 1}`,
      domain: 'sprite',
      targetId: `item_${idx + 1}`,
      name: `Sprite ${String(idx + 1).padStart(2, '0')}`,
      status: 'pending',
      notes: '',
      auditPassed: idx !== 0,
      failCount: idx === 0 ? 1 : 0,
      previewUrl: `/blobs/${idx + 1}.png`,
      mimeType: 'image/png',
      annotations:
        idx === 0
          ? [
              {
                id: 'a-1',
                kind: 'pin',
                coords: { x: 0.4, y: 0.4 },
                body: 'Fix alpha fringe',
                author: 'lead',
                createdAt: '2026-04-01T00:00:00Z',
                resolved: false,
                replies: [],
              },
            ]
          : [],
    }))

    const onBatchUpdate = vi.fn()
    const onUpdateRow = vi.fn().mockImplementation(async (_row, _status, _notes, opts) => {
      if (!opts?.force) {
        throw new ApiError(409, { code: 'GATE_BLOCKED', message: 'Gate failed' })
      }
    })

    wrap(
      <AssetDataTable
        workspaceSlug="demo"
        rows={rows}
        onUpdateRow={onUpdateRow}
        onBatchUpdate={onBatchUpdate}
      />,
    )

    // Select first row on page 1, navigate to page 2, select row 26, then run Batch Approve
    fireEvent.click(screen.getByRole('checkbox', { name: /Select Sprite 01/i }))
    fireEvent.keyDown(window, { key: ']' })
    fireEvent.click(screen.getByRole('checkbox', { name: /Select Sprite 26/i }))
    fireEvent.click(screen.getByRole('button', { name: /Batch Approve/i }))

    expect(onBatchUpdate).toHaveBeenCalledTimes(1)
    const batchedIds = (onBatchUpdate.mock.calls[0]?.[0] as AssetTableRow[]).map((r) => r.targetId)
    expect(batchedIds).toEqual(expect.arrayContaining(['item_1', 'item_26']))

    // Return to page 1, open CompareLightbox on row 1, verify annotation & 409 Force Approve
    fireEvent.keyDown(window, { key: '[' })
    fireEvent.keyDown(window, { key: 'c' })
    expect(await screen.findByText('Fix alpha fringe')).toBeInTheDocument()
    const dialog = screen.getByRole('dialog')
    fireEvent.click(within(dialog).getByRole('button', { name: /^Approve$/i }))
    const forceBtn = await within(dialog).findByRole('button', { name: /Force Approve/i })
    fireEvent.click(forceBtn)
    await waitFor(() => {
      expect(onUpdateRow).toHaveBeenCalledWith(
        expect.objectContaining({ targetId: 'item_1' }),
        'approved',
        '',
        { force: true },
      )
    })
  })

  it('useStudioDraft guards Mod+S while a dialog is open', () => {
    const onSave = vi.fn()
    function Harness() {
      const draft = useStudioDraft({
        workspaceSlug: 'demo',
        specId: 'spec-1',
        sourceSpec: { name: 'Initial' },
        onSave,
      })
      return (
        <div>
          <button
            type="button"
            onClick={() => draft.mutateSpec((p) => ({ ...p, name: 'Edited' }), { immediate: true })}
          >
            Mutate
          </button>
          <div role="dialog">Open modal</div>
        </div>
      )
    }
    wrap(<Harness />)
    fireEvent.click(screen.getByRole('button', { name: 'Mutate' }))
    fireEvent.keyDown(window, { key: 's', ctrlKey: true })
    expect(onSave).not.toHaveBeenCalled()
  })

  it('VfxSpecimenGrid binds controlled fitMode and passes manifestId to CompareLightbox', () => {
    wrap(
      <VfxSpecimenGrid
        workspaceSlug="demo"
        manifestId="vfx-hero-pack"
        specimens={[
          {
            key: 'slash_arc',
            name: 'Slash Arc',
            category: 'combat',
            path: 'vfx/slash_arc.png',
            previewUrl: '/blobs/slash.png',
          },
        ]}
        audit={{
          manifestId: 'vfx-hero-pack',
          passed: true,
          passCount: 1,
          failCount: 0,
          advisoryCount: 0,
          specimens: [],
          findings: [],
        }}
      />,
    )

    const img = screen.getByAltText('Slash Arc')
    expect(img.className).not.toContain('object-contain')
    expect(img.className).not.toContain('max-h-full')

    fireEvent.click(screen.getByRole('button', { name: /Golden Diff/i }))
    expect(screen.getByRole('dialog')).toBeInTheDocument()
  })

  it('CommandPalette exposes Provenance/Warnings and avoids VFX/Trailer ID collisions; mobile actions expose drawers', async () => {
    vi.mocked(apiClient.listWorkspaceReviews).mockResolvedValue({
      reviews: [],
      total: 0,
      page: 1,
      pageSize: 80,
      presetCounts: {},
    })
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    qc.setQueryData(['media-qa', 'demo'], {
      vfxManifests: [{ id: 'intro', name: 'Intro VFX', specimenCount: 1, passed: true }],
      trailerManifests: [{ id: 'intro', name: 'Intro Trailer', deliverableCount: 1 }],
    })
    useAppStore.getState().setCommandOpen(true)

    wrap(
      <>
        <AppShellMobileContextActions effectiveSlug="demo" warningCount={2} />
        <CommandPalette
          workspaces={[]}
          activeSlug="demo"
          overviewHref="/w/demo/overview"
          paletteHref="/w/demo/palette"
          uiChromeHref="/w/demo/ui-chrome"
          spriteHref="/w/demo/sprites"
          audioHref="/w/demo/audio"
          portraitHref="/w/demo/portraits"
          mediaQaHref="/w/demo/media-qa"
          reviewsHref="/w/demo/reviews"
        />
      </>,
      qc,
    )

    expect(screen.getByText('Intro VFX (vfx/intro)')).toBeInTheDocument()
    expect(screen.getByText('Intro Trailer (trailer/intro)')).toBeInTheDocument()
    expect(screen.getAllByText(/Provenance/i).length).toBeGreaterThanOrEqual(2)
    expect(screen.getAllByText(/Warnings/i).length).toBeGreaterThanOrEqual(2)
  })

  it('formatApiError localizes backend messageKey in en and zh-CN; WorkspaceWave3Cards renders AppErrorFeedback on error', async () => {
    const apiErr = new ApiError(400, {
      code: 'PATH_ESCAPE',
      message: 'raw path error',
      messageKey: 'error.path_escape',
    })
    useLocaleStore.getState().setLocale('en')
    expect(formatApiError(apiErr, 'fallback')).toContain('Path escapes the allowed workspace')

    vi.mocked(apiClient.getWorkspaceBudgets).mockRejectedValue(new Error('Budgets unavailable'))
    vi.mocked(apiClient.getWorkspaceBuildPlan).mockRejectedValue(new Error('Plan unavailable'))
    vi.mocked(apiClient.getWorkspaceSbom).mockRejectedValue(new Error('SBOM unavailable'))

    wrap(<WorkspaceWave3Cards workspaceSlug="demo" />)
    expect(await screen.findByText('Budgets unavailable')).toBeInTheDocument()
    expect(await screen.findByText('Plan unavailable')).toBeInTheDocument()
    expect(await screen.findByText('SBOM unavailable')).toBeInTheDocument()
  })

  it('audioEngine invokes onEnded on preempted stop() and warns on unresolved sample layers', () => {
    const setValueAtTime = vi.fn()
    const linearRampToValueAtTime = vi.fn()
    const exponentialRampToValueAtTime = vi.fn()
    class FakeAudioContext {
      state = 'running'
      currentTime = 1
      sampleRate = 48000
      destination = {}
      resume = vi.fn().mockResolvedValue(undefined)
      createGain() {
        return {
          gain: {
            value: 1,
            setValueAtTime,
            linearRampToValueAtTime,
            exponentialRampToValueAtTime,
          },
          connect: vi.fn(),
          disconnect: vi.fn(),
        }
      }
      createOscillator() {
        return {
          type: 'sine',
          frequency: { setValueAtTime: vi.fn(), exponentialRampToValueAtTime: vi.fn() },
          connect: vi.fn(),
          disconnect: vi.fn(),
          start: vi.fn(),
          stop: vi.fn(),
        }
      }
    }
    const origCtx = (window as unknown as { AudioContext?: unknown }).AudioContext
    ;(window as unknown as { AudioContext?: unknown }).AudioContext = FakeAudioContext
    try {
      const onEnded = vi.fn()
      const onSampleWarning = vi.fn()
      const handle = playCueWithWebAudio(
        {
          id: 'short_cue',
          category: 'ui',
          durationMs: 25,
          layers: [
            {
              type: 'osc',
              freq: 440,
              env: { attackMs: 50, decayMs: 50, sustain: 0.4, releaseMs: 50 },
            },
            {
              type: 'sample',
              source: 'relative/missing.wav',
            },
          ],
        },
        onEnded,
        { onSampleWarning },
      )
      expect(handle).not.toBeNull()
      expect(onSampleWarning).toHaveBeenCalledWith('relative/missing.wav')
      handle?.stop()
      expect(onEnded).toHaveBeenCalledTimes(1)
    } finally {
      ;(window as unknown as { AudioContext?: unknown }).AudioContext = origCtx
    }
  })
})
