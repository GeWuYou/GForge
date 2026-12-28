import { TooltipProvider, WorkbenchUiProvider } from '@gewuyou/gkit-ui'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import * as apiClient from '@/api/client'
import { useLocaleStore } from '@/locales'
import { UiChromeLabPage } from './UiChromeLabPage'
import { buildSampleUiChromeSpec } from './preview/chromeDefaults'

const sampleChrome = buildSampleUiChromeSpec('hud-main', 'Main HUD Chrome')
const TINY_PNG =
  'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=='

vi.mock('@/api/client', () => ({
  listUiChromes: vi.fn(),
  getUiChrome: vi.fn(),
  saveUiChrome: vi.fn(),
  auditUiChrome: vi.fn(),
  exportUiChrome: vi.fn(),
  listPalettes: vi.fn(),
  getPalette: vi.fn(),
  saveAssetFeedback: vi.fn(),
  batchSaveAssetFeedback: vi.fn(),
  listObservedAssets: vi.fn(),
  listStagedBatches: vi.fn(),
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

function renderChromeLab(
  width = 1600,
  initialPath = '/w/demo-game/ui-chrome/hud-main',
  contextObservedCount = 0,
) {
  mockViewport(width)
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  if (contextObservedCount > 0) {
    queryClient.setQueryData(['workspace-context', 'demo-game'], {
      countsByDomain: { uichrome: contextObservedCount },
    })
  }
  return render(
    <TooltipProvider>
      <WorkbenchUiProvider locale="en">
        <QueryClientProvider client={queryClient}>
          <MemoryRouter initialEntries={[initialPath]}>
            <Routes>
              <Route path="/w/:slug/ui-chrome" element={<UiChromeLabPage />} />
              <Route path="/w/:slug/ui-chrome/:chromeId" element={<UiChromeLabPage />} />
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

describe('UiChromeLabPage', () => {
  beforeEach(() => {
    useLocaleStore.getState().setLocale('en')
    vi.mocked(apiClient.listPalettes).mockResolvedValue({ palettes: [] })
    vi.mocked(apiClient.listUiChromes).mockResolvedValue({
      uiChromes: [
        {
          id: sampleChrome.id,
          name: sampleChrome.name,
          plateCount: sampleChrome.plates.length,
          auditPassed: true,
          failCount: 0,
          feedbackStatus: 'pending',
          filePath: '.gforge/ui-chrome/hud-main.yaml',
          studioUrl: '/w/demo-game/ui-chrome/hud-main',
        },
      ],
    })
    vi.mocked(apiClient.getUiChrome).mockResolvedValue({
      spec: structuredClone(sampleChrome),
      resolvedRamp: sampleChrome.rampHex,
      bakedPlates: [
        {
          plateId: 'panel-hud',
          state: 'normal',
          width: 96,
          height: 96,
          previewUrl: TINY_PNG,
          dataUrl: TINY_PNG,
          sha256: 'abc123def456',
        },
      ],
      audit: {
        chromeId: sampleChrome.id,
        passed: true,
        passCount: 5,
        failCount: 0,
        findings: [
          {
            gate: 'UIB001',
            plateId: 'panel-hud',
            state: 'normal',
            passed: true,
            message: 'All 4 edges exceed min delta',
            metric: 32.5,
            threshold: 14,
          },
        ],
        plateResults: [
          {
            path: 'panel-hud_normal.png',
            plateId: 'panel-hud',
            state: 'normal',
            width: 96,
            height: 96,
            passed: true,
            metrics: {
              edgeDeltas: { top: 34, bottom: 28, left: 31, right: 31 },
              edgeOpaqueCoverage: { top: 1, bottom: 1, left: 1, right: 1 },
              horizontalSymmetryDiff: 0.4,
              marginBounds: {
                margins: { left: 18, top: 18, right: 18, bottom: 18 },
                horizontalSum: 36,
                verticalSum: 36,
                passed: true,
              },
            },
            failures: [],
          },
        ],
      },
      feedback: {
        domain: 'uichrome',
        targetId: sampleChrome.id,
        status: 'pending',
        notes: 'Initial check',
        updatedAt: '2026-01-01T00:00:00Z',
      },
      filePath: '.gforge/ui-chrome/hud-main.yaml',
      studioUrl: '/w/demo-game/ui-chrome/hud-main',
    })
    vi.mocked(apiClient.saveUiChrome).mockImplementation(async (_slug, _id, spec) => ({
      spec,
      resolvedRamp: spec.rampHex,
      bakedPlates: [],
      audit: {
        chromeId: spec.id,
        passed: true,
        passCount: 5,
        failCount: 0,
        findings: [],
        plateResults: [],
      },
      feedback: {
        domain: 'uichrome',
        targetId: spec.id,
        status: 'pending',
        updatedAt: '2026-01-01T00:00:00Z',
      },
      filePath: '.gforge/ui-chrome/hud-main.yaml',
      studioUrl: '/w/demo-game/ui-chrome/hud-main',
    }))
    vi.mocked(apiClient.exportUiChrome).mockResolvedValue({
      chromeId: sampleChrome.id,
      outDir: '.gforge/exports/ui-chrome',
      artifacts: [
        {
          target: 'png',
          plateId: 'panel-hud',
          state: 'normal',
          path: 'exports/panel-hud_normal.png',
          sha256: '1234567890abcdef',
          bytes: 2048,
        },
      ],
    })
    vi.mocked(apiClient.saveAssetFeedback).mockResolvedValue({
      domain: 'uichrome',
      targetId: sampleChrome.id,
      status: 'approved',
      notes: 'Edges crisp',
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

  it('renders baked previews, backdrop switcher, plate editor, and saves to disk', async () => {
    renderChromeLab()
    expect(await screen.findByText('HUD Elevated Panel')).toBeInTheDocument()
    expect(screen.getByAltText(/HUD Elevated Panel \(normal\) 1x/i)).toBeInTheDocument()

    // Switch backdrop to Pure White
    fireEvent.click(screen.getByRole('button', { name: 'Pure White' }))
    expect(screen.getByRole('button', { name: 'Pure White' })).toHaveAttribute(
      'aria-pressed',
      'true',
    )

    // Edit plate name and save
    const nameInput = screen.getByLabelText('Plate Name')
    fireEvent.change(nameInput, { target: { value: 'Tactical Frame' } })
    fireEvent.click(screen.getByRole('button', { name: /Save to Disk/i }))

    await waitFor(() => {
      expect(apiClient.saveUiChrome).toHaveBeenCalledWith(
        'demo-game',
        'hud-main',
        expect.objectContaining({
          plates: expect.arrayContaining([expect.objectContaining({ name: 'Tactical Frame' })]),
        }),
      )
    })
  })

  it('displays UIB001-UIB005 gates, exports artifacts, and saves review feedback', async () => {
    renderChromeLab()
    await screen.findByText('HUD Elevated Panel')

    clickTab(/Audit & Export/i)
    expect(await screen.findByText('UIB001')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Export Selected/i }))
    expect(await screen.findByText('exports/panel-hud_normal.png')).toBeInTheDocument()

    const notesInput = screen.getByLabelText(/Reviewer Notes/i)
    fireEvent.change(notesInput, { target: { value: 'Edges crisp' } })
    fireEvent.click(screen.getByRole('button', { name: /Save Feedback/i }))

    await waitFor(() => {
      expect(apiClient.saveAssetFeedback).toHaveBeenCalledWith(
        'demo-game',
        'uichrome',
        'hud-main',
        {
          status: 'pending',
          notes: 'Edges crisp',
        },
      )
    })
  })

  it('keeps persistent H1 and ObservedModeSwitch visible when managed packs are empty', async () => {
    vi.mocked(apiClient.listUiChromes).mockResolvedValue({ uiChromes: [] })
    vi.mocked(apiClient.listObservedAssets).mockResolvedValue({
      assets: [],
      total: 3,
      page: 1,
      pageSize: 25,
      totalPages: 1,
      presetCounts: { all: 3, changed: 0, unreviewed: 3, revise: 0, failed: 0, staged: 0 },
    })

    renderChromeLab(1600, '/w/demo-game/ui-chrome', 3)

    const managedBtn = await screen.findByRole('button', { name: /Managed/i })
    fireEvent.click(managedBtn)

    expect(
      await screen.findByRole('heading', { level: 1, name: /UI Chrome Lab/i }),
    ).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Managed Specs/i })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Observed Assets \(Table\)/i })).toBeInTheDocument()
    expect(await screen.findByText(/No UI chrome specs/i)).toBeInTheDocument()
  })
})
