import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, fireEvent, render, renderHook, screen, waitFor } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import * as apiClient from '@/api/client'
import type { BiomeSpec, ReviewItem, StagedBatch } from '@/api/client'
import { useLocaleStore } from '@/locales'
import { DioramaPreview } from '@/modules/palette/preview/DioramaPreview'
import { useAssetTableKeyboard } from '@/components/table/useAssetTableKeyboard'
import { useObservedDomainTable } from '@/components/table/useObservedDomainTable'
import type { AssetTableRow } from '@/components/table/tableUtils'

vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client')
  return {
    ...actual,
    listObservedAssets: vi.fn(),
    listStagedBatches: vi.fn(),
    listWorkspaceReviews: vi.fn(),
    saveAssetFeedback: vi.fn(),
    batchSaveAssetFeedback: vi.fn(),
  }
})

const SAMPLE_BIOME: BiomeSpec = {
  id: 'forest',
  name: 'Forest',
  anchors: {
    ground: { l: 0.35, c: 0.05, h: 110, rampStops: 5 },
    foliage: { l: 0.48, c: 0.11, h: 145, rampStops: 5 },
    structural: { l: 0.42, c: 0.03, h: 240, rampStops: 5 },
    interactive: { l: 0.72, c: 0.16, h: 215, rampStops: 5 },
    hazard: { l: 0.62, c: 0.19, h: 28, rampStops: 5 },
    uiSurface: { l: 0.22, c: 0.02, h: 250, rampStops: 7 },
    uiText: { l: 0.92, c: 0.01, h: 250, rampStops: 5 },
  },
  atmosphere: {
    keyLight: '#ffe8c2',
    shadowTint: '#1a2333',
    fogColor: '#566b80',
    rimColor: '#9ce0ff',
    biomeStrength: 0.5,
  },
  lut: {
    size: 32,
    contrast: 1,
    saturation: 1,
    shadowCoolShift: 0.1,
    highlightWarmShift: 0.1,
  },
}

describe('P0 Frontend Keyboard & Staged Table Hotfixes', () => {
  afterEach(() => {
    vi.clearAllMocks()
    document.body.innerHTML = ''
  })

  it('useAssetTableKeyboard ignores Ctrl/Cmd/Alt modifiers and open dialogs', () => {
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

    // Ctrl+A / Cmd+R / Alt+X must NOT trigger verdict mutations.
    fireEvent.keyDown(window, { key: 'a', ctrlKey: true })
    fireEvent.keyDown(window, { key: 'r', metaKey: true })
    fireEvent.keyDown(window, { key: 'x', altKey: true })
    expect(onUpdateRow).not.toHaveBeenCalled()

    // Open [role="dialog"] blocks single-key shortcuts.
    const dlg = document.createElement('div')
    dlg.setAttribute('role', 'dialog')
    document.body.appendChild(dlg)
    fireEvent.keyDown(window, { key: 'a' })
    expect(onUpdateRow).not.toHaveBeenCalled()

    // Without dialog or modifiers, 'a' triggers approve.
    dlg.remove()
    fireEvent.keyDown(window, { key: 'a' })
    expect(onUpdateRow).toHaveBeenCalledWith(row, 'approved', '')
  })

  it('DioramaPreview does not hijack Tab, toggles A/B on backslash/Q, and ignores Ctrl+C', () => {
    useLocaleStore.getState().setLocale('en')
    render(<DioramaPreview biome={SAMPLE_BIOME} baselineBiome={SAMPLE_BIOME} />)

    // Save Snap 1 and Snap 2.
    fireEvent.click(screen.getByRole('button', { name: /Save 1/i }))
    fireEvent.click(screen.getByRole('button', { name: /Save 2/i }))
    expect(screen.getAllByText('Snap 2').length).toBeGreaterThan(0)

    // Tab must NOT hijack focus or toggle snapshots.
    const tabEvent = new KeyboardEvent('keydown', { key: 'Tab', cancelable: true })
    window.dispatchEvent(tabEvent)
    expect(tabEvent.defaultPrevented).toBe(false)

    // Backslash toggles Snap 2 -> Snap 1, Q toggles Snap 1 -> Snap 2.
    fireEvent.keyDown(window, { key: '\\' })
    expect(screen.getAllByText('Snap 1').length).toBeGreaterThan(0)
    fireEvent.keyDown(window, { key: 'q' })
    expect(screen.getAllByText('Snap 2').length).toBeGreaterThan(0)

    // Ctrl+C must NOT trigger baseline hold mode.
    fireEvent.keyDown(window, { key: 'c', ctrlKey: true })
    expect(screen.queryByText('Baseline')).not.toBeInTheDocument()
  })

  it('useObservedDomainTable filters, sorts, paginates staged preset and preserves real verdict status', async () => {
    const batches: StagedBatch[] = [
      {
        id: 'b1',
        projectId: 'demo',
        domain: 'sprite',
        title: 'Candidate batch',
        origin: 'staged:b1',
        storeUri: 'cas://local',
        createdAt: '2026-01-01T00:00:00Z',
        items: [
          {
            id: 'staged:b1/01-zebra.png',
            name: 'zebra.png',
            relPath: 'zebra.png',
            sha256: 'sha1',
            mimeType: 'image/png',
            mode: 'copy',
            byteSize: 100,
            previewUrl: '/blobs/sha1',
          },
          {
            id: 'staged:b1/02-alpha.png',
            name: 'alpha.png',
            relPath: 'alpha.png',
            sha256: 'sha2',
            mimeType: 'image/png',
            mode: 'copy',
            byteSize: 100,
            previewUrl: '/blobs/sha2',
          },
          {
            id: 'staged:b1/03-beta.png',
            name: 'beta.png',
            relPath: 'beta.png',
            sha256: 'sha3',
            mimeType: 'image/png',
            mode: 'copy',
            byteSize: 100,
            previewUrl: '/blobs/sha3',
          },
        ],
      },
    ]
    const savedReviews: ReviewItem[] = [
      {
        domain: 'sprite',
        targetId: 'staged:b1/02-alpha.png',
        name: 'alpha.png',
        status: 'approved',
        notes: 'Looks sharp',
        auditPassed: true,
        failCount: 0,
        studioUrl: '/w/demo/sprites',
        updatedAt: '2026-01-02T00:00:00Z',
      },
    ]

    vi.mocked(apiClient.listObservedAssets).mockResolvedValue({
      assets: [],
      total: 0,
      page: 1,
      pageSize: 25,
    })
    vi.mocked(apiClient.listStagedBatches).mockResolvedValue({ batches })
    vi.mocked(apiClient.listWorkspaceReviews).mockResolvedValue({
      reviews: savedReviews,
      total: savedReviews.length,
      page: 1,
      pageSize: 500,
    })

    useLocaleStore.getState().setLocale('en')
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={qc}>{children}</QueryClientProvider>
    )

    const { result } = renderHook(() => useObservedDomainTable('demo', 'sprite'), { wrapper })

    act(() => {
      result.current.serverMode.onQueryChange({ preset: 'staged', pageSize: 2, sortKey: 'name' })
    })

    await waitFor(() => {
      expect(result.current.total).toBe(3)
      expect(result.current.rows).toHaveLength(2)
    })

    // Sorted ascending by name: alpha.png (with preserved 'approved' status) then beta.png.
    expect(result.current.rows[0]?.name).toBe('alpha.png')
    expect(result.current.rows[0]?.status).toBe('approved')
    expect(result.current.rows[0]?.notes).toBe('Looks sharp')
    expect(result.current.rows[1]?.name).toBe('beta.png')

    // Page 2 returns zebra.png.
    act(() => {
      result.current.serverMode.onQueryChange({ page: 2 })
    })
    await waitFor(() => {
      expect(result.current.rows).toHaveLength(1)
      expect(result.current.rows[0]?.name).toBe('zebra.png')
    })

    // Search filters client-side and resets to page 1.
    act(() => {
      result.current.serverMode.onQueryChange({ search: 'alp' })
    })
    await waitFor(() => {
      expect(result.current.total).toBe(1)
      expect(result.current.rows[0]?.name).toBe('alpha.png')
    })
  })
})
