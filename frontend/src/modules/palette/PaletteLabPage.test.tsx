import { TooltipProvider, WorkbenchUiProvider } from '@gewuyou/gkit-ui'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import * as apiClient from '@/api/client'
import { useLocaleStore } from '@/locales'
import { PaletteLabPage } from './PaletteLabPage'
import { buildDefaultSamplePalette } from './preview/colorMath'

const sampleSpec = buildDefaultSamplePalette('highland', 'Highland Theme')

vi.mock('@/api/client', () => ({
  listPalettes: vi.fn(),
  getPalette: vi.fn(),
  savePalette: vi.fn(),
  extractPalette: vi.fn(),
  exportPalette: vi.fn(),
  savePaletteFeedback: vi.fn(),
}))

function mockViewport(width: number) {
  Object.defineProperty(window, 'matchMedia', {
    writable: true,
    value: vi.fn().mockImplementation((query: string) => {
      const minMatch = /min-width:\s*(\d+)px/.exec(query)
      const minPx = minMatch ? Number(minMatch[1]) : 0
      return {
        matches: width >= minPx,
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

function renderPaletteLab(viewportWidth = 1600) {
  mockViewport(viewportWidth)
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <TooltipProvider>
      <WorkbenchUiProvider locale="en">
        <QueryClientProvider client={queryClient}>
          <MemoryRouter initialEntries={['/w/sample-game/palette/highland']}>
            <Routes>
              <Route path="/w/:slug/palette/:paletteId" element={<PaletteLabPage />} />
            </Routes>
          </MemoryRouter>
        </QueryClientProvider>
      </WorkbenchUiProvider>
    </TooltipProvider>,
  )
}

function clickTab(name: RegExp) {
  const tab = screen.getByRole('tab', { name })
  fireEvent.mouseDown(tab, { button: 0 })
  fireEvent.click(tab)
}

describe('PaletteLabPage', () => {
  beforeEach(() => {
    useLocaleStore.getState().setLocale('en')
    vi.mocked(apiClient.listPalettes).mockResolvedValue({
      palettes: [
        {
          id: sampleSpec.id,
          name: sampleSpec.name,
          styleProfile: sampleSpec.styleProfile,
          biomeCount: sampleSpec.biomes.length,
          filePath: '.gforge/palettes/highland.yaml',
          auditPassed: true,
          feedbackStatus: 'pending',
          studioUrl: '/w/sample-game/palette/highland',
        },
      ],
    })
    vi.mocked(apiClient.getPalette).mockResolvedValue({
      spec: structuredClone(sampleSpec),
      synthesized: [],
      audit: {
        paletteId: sampleSpec.id,
        passed: true,
        passCount: 4,
        failCount: 0,
        findings: [
          {
            code: 'PAL001',
            biomeId: sampleSpec.biomes[0].id,
            severity: 'error',
            passed: true,
            pair: 'ground vs interactive',
            metric: 0.34,
            threshold: 0.18,
            message: 'Figure-ground lightness separation passed',
          },
        ],
      },
      feedback: {
        schemaVersion: 1,
        paletteId: sampleSpec.id,
        updatedAt: '2026-01-01T00:00:00Z',
        status: 'pending',
        notes: 'Initial review',
      },
      filePath: '.gforge/palettes/highland.yaml',
      studioUrl: '/w/sample-game/palette/highland',
    })
    vi.mocked(apiClient.savePalette).mockImplementation(async (_slug, _id, body) => ({
      spec: body,
      synthesized: [],
      audit: {
        paletteId: body.id,
        passed: true,
        passCount: 4,
        failCount: 0,
        findings: [],
      },
      feedback: {
        schemaVersion: 1,
        paletteId: body.id,
        updatedAt: '2026-01-01T00:00:00Z',
        status: 'pending',
      },
      filePath: '.gforge/palettes/highland.yaml',
      studioUrl: '/w/sample-game/palette/highland',
    }))
    vi.mocked(apiClient.exportPalette).mockResolvedValue({
      paletteId: sampleSpec.id,
      outDir: '.gforge/exports/highland',
      artifacts: [
        {
          target: 'lut',
          biomeId: sampleSpec.biomes[0].id,
          path: 'exports/sunlit-highland.cube',
          sha256: 'abcdef1234567890abcdef1234567890',
          bytes: 4096,
        },
      ],
      delivery: {
        id: 'del-99',
        workspaceSlug: 'sample-game',
        domain: 'palette',
        targetId: sampleSpec.id,
        title: 'Highland Export',
        studioUrl: 'http://127.0.0.1:4173/w/sample-game/palette/highland',
        createdAt: '2026-01-01T00:00:00Z',
      },
    })
    vi.mocked(apiClient.savePaletteFeedback).mockImplementation(async (_slug, id, body) => ({
      schemaVersion: 1,
      paletteId: id,
      updatedAt: '2026-01-01T00:00:00Z',
      status: body.status,
      notes: body.notes,
      biomeNotes: body.biomeNotes,
    }))
  })

  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('renders diorama preview, gates, anchors, and supports vision filter + snapshot toggles', async () => {
    renderPaletteLab()

    expect(await screen.findByText('Sunlit Highland')).toBeInTheDocument()
    expect(screen.getByRole('img', { name: /Interactive Diorama/i })).toBeInTheDocument()

    // Switch vision filter to Deuteranopia & Save Snapshot 1
    fireEvent.click(screen.getByRole('button', { name: 'Deuteranopia' }))
    fireEvent.click(screen.getByRole('button', { name: /Save 1/i }))
    expect(screen.getAllByText('Snap 1').length).toBeGreaterThanOrEqual(1)

    // Open Gates & Export tab and verify PAL001 badge
    clickTab(/Gates & Export/i)
    expect(await screen.findByText('PAL001')).toBeInTheDocument()
  })

  it('saves palette to disk, exports artifacts, and submits overall + per-biome feedback', async () => {
    renderPaletteLab()
    await screen.findByText('Sunlit Highland')

    // Make a draft edit on the active biome so AppDraftToolbar enables Save to Disk
    fireEvent.change(screen.getByLabelText(/Biome Name/i), {
      target: { value: 'Sunlit Highland v2' },
    })

    fireEvent.click(screen.getByRole('button', { name: /Save to Disk/i }))
    await waitFor(() => {
      expect(apiClient.savePalette).toHaveBeenCalledWith(
        'sample-game',
        sampleSpec.id,
        expect.objectContaining({ id: sampleSpec.id }),
      )
    })

    clickTab(/Gates & Export/i)
    fireEvent.click(await screen.findByRole('button', { name: /Export Selected/i }))
    expect(await screen.findByText('exports/sunlit-highland.cube')).toBeInTheDocument()

    const notesInput = screen.getByLabelText(/Reviewer Notes/i)
    fireEvent.change(notesInput, { target: { value: 'Looks crisp on HUD' } })
    const biomeNoteInput = screen.getByLabelText(/Active Biome Note/i)
    fireEvent.change(biomeNoteInput, { target: { value: 'Warm up fog slightly' } })
    fireEvent.click(screen.getByRole('button', { name: /Save Feedback/i }))

    await waitFor(() => {
      expect(apiClient.savePaletteFeedback).toHaveBeenCalledWith('sample-game', sampleSpec.id, {
        status: 'pending',
        notes: 'Looks crisp on HUD',
        biomeNotes: [
          {
            biomeId: 'sunlit-highland',
            status: 'pending',
            note: 'Warm up fog slightly',
          },
        ],
      })
    })
  })

  it('supports Biome add, duplicate, rename, delete, Atmosphere editing, live audit, and Undo/Redo', async () => {
    renderPaletteLab()
    await screen.findByText('Sunlit Highland')

    // Add a new biome (2 -> 3)
    fireEvent.click(screen.getByRole('button', { name: /Add Biome/i }))
    expect(screen.getByText(/Biomes \(3\)/i)).toBeInTheDocument()

    // Rename active biome
    const nameInput = screen.getByLabelText(/Rename biome/i)
    fireEvent.change(nameInput, { target: { value: 'Crystal Cavern' } })
    expect(screen.getByText('Crystal Cavern')).toBeInTheDocument()

    // Duplicate active biome (3 -> 4)
    fireEvent.click(screen.getByRole('button', { name: /Duplicate/i }))
    expect(screen.getByText(/Biomes \(4\)/i)).toBeInTheDocument()
    expect(screen.getByText('Crystal Cavern (Copy)')).toBeInTheDocument()

    // Delete duplicated biome (4 -> 3)
    fireEvent.click(screen.getByRole('button', { name: /Delete biome Crystal Cavern \(Copy\)/i }))
    expect(screen.getByText(/Biomes \(3\)/i)).toBeInTheDocument()

    // Edit Atmosphere keyLight hex & check dirty + live audit badge
    const keyLightInput = screen.getByLabelText('Key Light')
    fireEvent.change(keyLightInput, { target: { value: '#ffe0aa' } })
    expect(keyLightInput).toHaveValue('#ffe0aa')

    clickTab(/Gates & Export/i)
    expect(await screen.findByText('Live Preview')).toBeInTheDocument()
    expect(screen.getByText('All Gates Passed')).toBeInTheDocument()

    // Undo restores previous keyLight value; Redo re-applies it
    clickTab(/Anchors & Atmosphere/i)
    fireEvent.click(screen.getByRole('button', { name: 'Undo' }))
    expect(screen.getByLabelText('Key Light')).not.toHaveValue('#ffe0aa')

    fireEvent.click(screen.getByRole('button', { name: 'Redo' }))
    expect(screen.getByLabelText('Key Light')).toHaveValue('#ffe0aa')
  })
})
