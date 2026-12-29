import { describe, expect, it, vi } from 'vitest'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { WorkbenchUiProvider } from '@gewuyou/gkit-ui'
import * as apiClient from '@/api/client'
import { TilesetLabPage } from './TilesetLabPage'

function mockDesktopViewport() {
  Object.defineProperty(window, 'matchMedia', {
    writable: true,
    value: vi.fn().mockImplementation((query: string) => {
      const m = /min-width:\s*(\d+)px/.exec(query)
      return {
        matches: 1600 >= (m ? Number(m[1]) : 0),
        media: query,
        onchange: null,
        addListener: vi.fn(),
        removeListener: vi.fn(),
        addEventListener: vi.fn(),
        removeEventListener: vi.fn(),
        dispatchEvent: vi.fn(),
      }
    }),
  })
}

vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client')
  return {
    ...actual,
    listTilesets: vi.fn(),
    getTileset: vi.fn(),
    listSpecSnapshots: vi.fn().mockResolvedValue({ snapshots: [] }),
    listAssetTags: vi.fn().mockResolvedValue({ items: [] }),
  }
})

describe('TilesetLabPage', () => {
  it('renders autotile canvas and TIL001-TIL004 audit report', async () => {
    vi.mocked(apiClient.listTilesets).mockResolvedValue({
      tilesets: [
        {
          id: 'meadow-ts',
          name: 'Meadow Blob47',
          autotileMode: 'blob47',
          tileWidth: 16,
          tileHeight: 16,
          coveragePct: 100,
          auditPassed: true,
          failCount: 0,
          feedbackStatus: 'pending',
          filePath: '.gforge/tilesets/meadow-ts.json',
          studioUrl: '/w/demo/tilesets/meadow-ts',
        },
      ],
    })
    vi.mocked(apiClient.getTileset).mockResolvedValue({
      spec: {
        schemaVersion: 1,
        id: 'meadow-ts',
        name: 'Meadow Blob47',
        autotileMode: 'blob47',
        tileWidth: 16,
        tileHeight: 16,
        atlasWidth: 256,
        atlasHeight: 128,
        extrudePx: 1,
        spacingPx: 2,
        tiles: [{ bitmask: 0, col: 0, row: 0, present: true }],
      },
      audit: {
        tilesetId: 'meadow-ts',
        autotileMode: 'blob47',
        passed: true,
        expectedSlots: 47,
        presentSlots: 47,
        coveragePct: 100,
        missingBitmasks: [],
        atlasIsPot: true,
        maxEdgeBleedPx: 0,
        maxSeamDeltaE: 1.2,
        passCount: 4,
        failCount: 0,
        findings: [
          {
            gate: 'TIL001',
            passed: true,
            severity: 'error',
            metric: 47,
            threshold: 47,
            message: 'blob47 bitmask set complete (47/47 tiles)',
          },
        ],
      },
      feedback: {
        domain: 'tileset',
        targetId: 'meadow-ts',
        status: 'pending',
        updatedAt: '2026-04-01T00:00:00Z',
      },
      filePath: '.gforge/tilesets/meadow-ts.json',
      studioUrl: '/w/demo/tilesets/meadow-ts',
    })

    mockDesktopViewport()
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    render(
      <WorkbenchUiProvider locale="en">
        <QueryClientProvider client={qc}>
          <MemoryRouter initialEntries={['/w/demo/tilesets/meadow-ts']}>
            <Routes>
              <Route path="/w/:slug/tilesets/:tilesetId" element={<TilesetLabPage />} />
            </Routes>
          </MemoryRouter>
        </QueryClientProvider>
      </WorkbenchUiProvider>,
    )

    await waitFor(() => {
      expect(screen.getByTestId('tileset-autotile-canvas')).toBeInTheDocument()
    })
    expect(screen.getByText('TIL001')).toBeInTheDocument()
    expect(screen.getByText('Saved to disk')).toBeInTheDocument()

    // Mutate autotile mode -> LabDraftToolbar marks dirty and enables Undo.
    const modeSelect = screen.getByLabelText('Autotile Mode')
    fireEvent.click(modeSelect)
    fireEvent.click(screen.getByRole('option', { name: /16-Tile Wang/i }))
    expect(screen.getByText('Unsaved changes')).toBeInTheDocument()

    // Live POT badge reflects draft atlasWidth immediately (without waiting for save/re-audit).
    const atlasInputs = screen.getAllByLabelText('Atlas Size')
    fireEvent.change(atlasInputs[0]!, { target: { value: '300' } })
    fireEvent.keyDown(atlasInputs[0]!, { key: 'Enter' })
    expect(screen.getByText('Non-POT')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Undo/i }))
    fireEvent.click(screen.getByRole('button', { name: /Undo/i }))
    expect(screen.getByText('Saved to disk')).toBeInTheDocument()
  })
})
