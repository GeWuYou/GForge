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

function renderPaletteLab() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={['/w/sample-game/palette/highland']}>
        <Routes>
          <Route path="/w/:slug/palette/:paletteId" element={<PaletteLabPage />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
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
      spec: sampleSpec,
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
            threshold: 0.22,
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
    expect(screen.getByText('PAL001')).toBeInTheDocument()

    // Switch vision filter to Deuteranopia
    fireEvent.click(screen.getByRole('button', { name: 'Deuteranopia' }))
    // Save Snapshot 1
    fireEvent.click(screen.getByRole('button', { name: /Save 1/i }))
    expect(screen.getAllByText('Snap 1').length).toBeGreaterThanOrEqual(1)
  })

  it('saves palette to disk, exports artifacts, and submits human feedback', async () => {
    renderPaletteLab()
    await screen.findByText('Sunlit Highland')

    fireEvent.click(screen.getByRole('button', { name: /Save to Disk/i }))
    await waitFor(() => {
      expect(apiClient.savePalette).toHaveBeenCalledWith(
        'sample-game',
        sampleSpec.id,
        expect.objectContaining({ id: sampleSpec.id }),
      )
    })

    fireEvent.click(screen.getByRole('button', { name: /Export Selected/i }))
    expect(await screen.findByText('exports/sunlit-highland.cube')).toBeInTheDocument()

    const notesInput = screen.getByLabelText(/Reviewer Notes/i)
    fireEvent.change(notesInput, { target: { value: 'Looks crisp on HUD' } })
    fireEvent.click(screen.getByRole('button', { name: /Save Feedback/i }))

    await waitFor(() => {
      expect(apiClient.savePaletteFeedback).toHaveBeenCalledWith('sample-game', sampleSpec.id, {
        status: 'pending',
        notes: 'Looks crisp on HUD',
      })
    })
  })
})
