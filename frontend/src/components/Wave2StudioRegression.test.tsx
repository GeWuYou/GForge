import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { TooltipProvider, WorkbenchUiProvider } from '@gewuyou/gkit-ui'
import {
  act,
  cleanup,
  fireEvent,
  render,
  renderHook,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import * as apiClient from '@/api/client'
import { extractWorkspaceSection } from '@/app/AppShellExtras'
import { SnapshotHistoryPanel } from '@/components/SnapshotHistoryPanel'
import { StorageStatusCard } from '@/components/StorageStatusCard'
import type { AssetTableRow } from '@/components/table/tableUtils'
import { useAssetTableKeyboard } from '@/components/table/useAssetTableKeyboard'
import { useStudioDraft } from '@/components/useStudioDraft'
import { useLocaleStore } from '@/locales'
import { DoctorToolsSection } from '@/modules/doctor/DoctorToolsSection'
import { resolveNodeHref, WorkspaceHealthCards } from '@/modules/overview/WorkspaceHealthCards'

vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client')
  return {
    ...actual,
    listSpecSnapshots: vi.fn(),
    createSpecSnapshot: vi.fn(),
    diffSpecSnapshot: vi.fn(),
    rollbackSpecSnapshot: vi.fn(),
    planDoctorFix: vi.fn(),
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

describe('Wave 2 Studio Regressions', () => {
  beforeEach(() => {
    useLocaleStore.getState().setLocale('en')
  })

  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
    document.body.innerHTML = ''
  })

  it('extractWorkspaceSection avoids slug collision when slug matches a lab route name', () => {
    expect(extractWorkspaceSection('/w/audio/palette/hero')).toBe('palette')
    expect(extractWorkspaceSection('/w/reviews/tilesets/meadow')).toBe('tilesets')
    expect(extractWorkspaceSection('/w/palette/reviews')).toBe('reviews')
    expect(extractWorkspaceSection('/w/audio')).toBe('')
  })

  it('useStudioDraft fires onSave on Mod+S only when dirty', () => {
    const onSave = vi.fn()
    const { result } = renderHook(() =>
      useStudioDraft({
        workspaceSlug: 'demo',
        specId: 'spec-1',
        sourceSpec: { v: 1 },
        onSave,
      }),
    )

    fireEvent.keyDown(window, { key: 's', ctrlKey: true })
    expect(onSave).not.toHaveBeenCalled()

    act(() => {
      result.current.mutateSpec((prev) => ({ ...prev, v: 2 }), { label: 'bump' })
    })
    fireEvent.keyDown(window, { key: 's', ctrlKey: true })
    expect(onSave).toHaveBeenCalledTimes(1)
  })

  it('useAssetTableKeyboard ignores shortcuts when Radix menu or listbox is open', () => {
    const onUpdateRow = vi.fn()
    const row: AssetTableRow = {
      rowKey: 'sprite:hero',
      domain: 'sprite',
      targetId: 'hero',
      name: 'Hero',
      status: 'pending',
      notes: '',
      auditPassed: true,
      failCount: 0,
    }
    renderHook(() =>
      useAssetTableKeyboard({
        compareOpen: false,
        pageRows: [row],
        activeRow: row,
        safePage: 1,
        totalPages: 1,
        setActiveIndex: vi.fn(),
        setLoopAudio: vi.fn(),
        onUpdateRow,
        togglePlayAudio: vi.fn(),
        stopAudio: vi.fn(),
        openCompare: vi.fn(),
        onPageChange: vi.fn(),
      }),
    )

    const menu = document.createElement('div')
    menu.setAttribute('role', 'menu')
    document.body.appendChild(menu)
    fireEvent.keyDown(window, { key: 'a' })
    expect(onUpdateRow).not.toHaveBeenCalled()
    menu.remove()

    const listbox = document.createElement('div')
    listbox.setAttribute('role', 'listbox')
    document.body.appendChild(listbox)
    fireEvent.keyDown(window, { key: 'a' })
    expect(onUpdateRow).not.toHaveBeenCalled()
    listbox.remove()
  })

  it('SnapshotHistoryPanel renders before -> after diffs and guards rollback with ConfirmDialog', async () => {
    vi.mocked(apiClient.listSpecSnapshots).mockResolvedValue({
      snapshots: [
        {
          id: 'snap-1',
          workspaceSlug: 'demo',
          domain: 'audio',
          targetId: 'sfx',
          version: 1,
          label: 'v1 baseline',
          author: 'studio',
          contentSha256: 'abcdef123456',
          createdAt: '2026-04-01T00:00:00Z',
        },
      ],
    })
    vi.mocked(apiClient.diffSpecSnapshot).mockResolvedValue({
      snapshotId: 'snap-1',
      compareTo: 'current',
      domain: 'audio',
      targetId: 'sfx',
      identical: false,
      changeCount: 1,
      changes: [{ path: 'cues[0].gainDb', op: 'changed', before: -6, after: -2 }],
    })
    vi.mocked(apiClient.rollbackSpecSnapshot).mockResolvedValue({
      restored: {
        id: 'snap-1',
        workspaceSlug: 'demo',
        domain: 'audio',
        targetId: 'sfx',
        version: 1,
        label: 'v1 baseline',
        author: 'studio',
        contentSha256: 'abcdef123456',
        createdAt: '2026-04-01T00:00:00Z',
      },
      workspaceSlug: 'demo',
      domain: 'audio',
      targetId: 'sfx',
      restoredFile: '.gforge/audio/sfx.json',
      rolledBackAt: '2026-04-01T00:05:00Z',
    })

    wrap(<SnapshotHistoryPanel workspaceSlug="demo" domain="audio" targetId="sfx" />)

    expect(await screen.findByText('v1 baseline')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Diff/i }))
    expect(await screen.findByText('cues[0].gainDb')).toBeInTheDocument()
    expect(screen.getByText('-6')).toBeInTheDocument()
    expect(screen.getByText('-2')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Rollback/i }))
    expect(apiClient.rollbackSpecSnapshot).not.toHaveBeenCalled()
    const alert = await screen.findByRole('alertdialog')
    fireEvent.click(within(alert).getByRole('button', { name: /Rollback/i }))
    await waitFor(() => {
      expect(apiClient.rollbackSpecSnapshot).toHaveBeenCalledWith('demo', 'snap-1', 'studio')
    })
  })

  it('DoctorToolsSection runs planDoctorFix preview and confirms apply with ConfirmDialog', async () => {
    vi.mocked(apiClient.planDoctorFix).mockResolvedValue({
      os: 'linux',
      arch: 'amd64',
      applied: false,
      autoFixCount: 1,
      manualCount: 0,
      appliedCount: 0,
      checkedAt: '2026-04-01T00:00:00Z',
      items: [
        {
          id: 'fix-ffmpeg',
          target: 'ffmpeg',
          category: 'tool',
          status: 'missing',
          action: 'Install ffmpeg',
          safeAutoFix: true,
          installCommand: 'winget install Gyan.FFmpeg',
          notes: 'ffmpeg not found in PATH',
        },
      ],
    })

    wrap(
      <DoctorToolsSection
        workspaceSlug="demo"
        tools={[{ name: 'ffmpeg', status: 'missing', license: 'LGPL' }]}
        plugins={[]}
      />,
    )

    // No hardcoded apt-get / brew unix install commands before previewing
    expect(screen.queryByText(/apt install/i)).not.toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Preview Fix Plan/i }))
    expect(await screen.findByText('ffmpeg not found in PATH')).toBeInTheDocument()
    expect(screen.getAllByText('winget install Gyan.FFmpeg').length).toBeGreaterThan(0)

    fireEvent.click(screen.getByRole('button', { name: /Apply Safe Auto-Fixes/i }))
    const alert = await screen.findByRole('alertdialog')
    fireEvent.click(within(alert).getByRole('button', { name: /Apply Safe Auto-Fixes/i }))
    await waitFor(() => {
      expect(apiClient.planDoctorFix).toHaveBeenCalledWith({ workspace: 'demo', apply: true })
    })
  })

  it('WorkspaceHealthCards explores nodes/edges/orphans and protects GC Prune with ConfirmDialog', async () => {
    const onRunGc = vi.fn()
    wrap(
      <WorkspaceHealthCards
        workspaceSlug="demo"
        ciReport={null}
        graphFetching={false}
        onRefreshGraph={vi.fn()}
        gcResult={{
          workspaceSlug: 'demo',
          storeUri: 'local://project',
          dryRun: true,
          totalBlobs: 10,
          referencedBlobs: 8,
          orphanBlobs: 2,
          reclaimedBytes: 2048,
          deletedBlobs: [],
          orphanFiles: ['exports/unused.png'],
        }}
        graph={{
          workspaceSlug: 'demo',
          nodes: [
            {
              id: 'tileset:meadow',
              kind: 'spec',
              domain: 'tileset',
              name: 'Meadow Atlas',
              path: '.gforge/tilesets/meadow.json',
            },
          ],
          edges: [{ from: 'tileset:meadow', to: 'palette:spring', relation: 'uses_palette' }],
          brokenRefs: [],
          staleExports: [],
          orphanFiles: ['exports/unused.png'],
          stats: { nodeCount: 1, edgeCount: 1, brokenCount: 0, staleCount: 0, orphanCount: 1 },
        }}
        ciPending={false}
        onRunCi={vi.fn()}
        gcPending={false}
        onRunGc={onRunGc}
      />,
    )

    expect(screen.getByText('Meadow Atlas')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Edges \(1\)/i }))
    expect(screen.getByText('uses_palette')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Orphan Files \(1\)/i }))
    expect(screen.getByText('exports/unused.png')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Prune Orphans/i }))
    expect(onRunGc).not.toHaveBeenCalled()
    const alert = await screen.findByRole('alertdialog')
    fireEvent.click(within(alert).getByRole('button', { name: /Confirm Prune/i }))
    expect(onRunGc).toHaveBeenCalledWith(false)
  })

  it('StorageStatusCard distinguishes local vs s3:// remote store URIs', () => {
    wrap(
      <StorageStatusCard
        reviewStoreUri="s3://studio-bucket/reviews"
        previewStoreUri="local://project"
      />,
    )
    expect(screen.getByText('S3 Remote')).toBeInTheDocument()
    expect(screen.getAllByText('Local').length).toBeGreaterThan(0)
    expect(screen.getByText('s3://studio-bucket/reviews')).toBeInTheDocument()
  })

  it('resolveNodeHref routes audio_cue, observed, vfx, trailer, and disables non-lab artifact nodes', () => {
    expect(
      resolveNodeHref('demo', {
        id: 'audio_cue:combat-sfx/sword_hit',
        kind: 'audio_cue',
        domain: 'audio',
        name: 'sword_hit',
      }),
    ).toBe('/w/demo/audio/combat-sfx')

    expect(
      resolveNodeHref('demo', {
        id: 'observed:sprite:hero_idle',
        kind: 'sprite',
        domain: 'sprite',
        name: 'hero_idle.png',
      }),
    ).toBe('/w/demo/sprites/hero_idle')

    expect(
      resolveNodeHref('demo', {
        id: 'vfx:slash_arc',
        kind: 'manifest',
        domain: 'mediaqa',
        name: 'Slash Arc',
      }),
    ).toBe('/w/demo/media-qa/vfx/slash_arc')

    expect(
      resolveNodeHref('demo', {
        id: 'trailer:launch_16x9',
        kind: 'manifest',
        domain: 'mediaqa',
        name: 'Launch Trailer',
      }),
    ).toBe('/w/demo/media-qa/trailer/launch_16x9')

    expect(
      resolveNodeHref('demo', {
        id: 'tileset:meadow',
        kind: 'spec',
        domain: 'tileset',
        name: 'Meadow',
      }),
    ).toBe('/w/demo/tilesets/meadow')

    expect(
      resolveNodeHref('demo', {
        id: 'recipe:hero-clean',
        kind: 'spec',
        domain: 'recipe',
        name: 'Hero Cleanup',
      }),
    ).toBe('/w/demo/pipeline/hero-clean')

    for (const nonLab of [
      { id: 'export:palette:exports/p.cube', kind: 'export', domain: 'palette', name: 'p.cube' },
      { id: 'sample:audio/src/hit.wav', kind: 'sample', domain: 'audio', name: 'hit.wav' },
      { id: 'media:tilesets/atlas.png', kind: 'media', domain: 'tileset', name: 'atlas.png' },
      { id: 'aseprite:sprites/hero.aseprite', kind: 'aseprite', domain: 'sprite', name: 'hero' },
      { id: 'provenance:SOURCE.md', kind: 'provenance', domain: 'workspace', name: 'SOURCE.md' },
      { id: 'manifest:assets/m.json', kind: 'manifest', domain: 'sprite', name: 'm.json' },
    ]) {
      expect(resolveNodeHref('demo', nonLab)).toBeNull()
    }
  })
})
