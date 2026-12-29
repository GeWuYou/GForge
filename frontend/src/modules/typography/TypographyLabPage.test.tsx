import { describe, expect, it, vi } from 'vitest'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { WorkbenchUiProvider } from '@gewuyou/gkit-ui'
import * as apiClient from '@/api/client'
import { TypographyLabPage } from './TypographyLabPage'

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
    listTypography: vi.fn(),
    getTypography: vi.fn(),
    listSpecSnapshots: vi.fn().mockResolvedValue({ snapshots: [] }),
    listAssetTags: vi.fn().mockResolvedValue({ items: [] }),
  }
})

describe('TypographyLabPage', () => {
  it('renders box-overflow preview stage and TYP001-TYP004 audit report', async () => {
    vi.mocked(apiClient.listTypography).mockResolvedValue({
      typography: [
        {
          id: 'hud-font',
          name: 'HUD Multilingual',
          fontFamily: 'Noto Sans UI',
          localeCount: 2,
          glyphCoveragePct: 100,
          overflowCount: 0,
          auditPassed: true,
          failCount: 0,
          feedbackStatus: 'pending',
          filePath: '.gforge/typography/hud-font.json',
          studioUrl: '/w/demo/typography/hud-font',
        },
      ],
    })
    vi.mocked(apiClient.getTypography).mockResolvedValue({
      spec: {
        schemaVersion: 1,
        id: 'hud-font',
        name: 'HUD Multilingual',
        fontFamily: 'Noto Sans UI',
        baseSizePx: 16,
        lineHeight: 1.4,
        boxBudgetWidthPx: 260,
        boxBudgetLines: 2,
        targetCharsets: ['ascii'],
        availableGlyphs: 'Start Game',
        locales: [
          { locale: 'en', label: 'English', strings: { 'hud.start': 'Start Game' } },
          { locale: 'de', label: 'Deutsch', strings: { 'hud.start': 'Spiel starten' } },
        ],
      },
      audit: {
        typographyId: 'hud-font',
        passed: true,
        glyphCoveragePct: 100,
        requiredGlyphCount: 95,
        coveredGlyphCount: 95,
        missingGlyphs: [],
        charsetBreakdown: [{ charset: 'ascii', required: 95, covered: 95, coveragePct: 100 }],
        missingKeys: {},
        placeholderMismatches: [],
        overflows: [
          {
            locale: 'en',
            key: 'hud.start',
            text: 'Start Game',
            rtl: false,
            expansionFactor: 1,
            lineHeightMult: 1,
            estimatedWidthPx: 92,
            estimatedLines: 1,
            overflowPx: 0,
            overflows: false,
          },
        ],
        overflowCount: 0,
        passCount: 4,
        failCount: 0,
        findings: [
          {
            gate: 'TYP001',
            passed: true,
            severity: 'error',
            metric: 100,
            threshold: 100,
            message: 'glyph coverage 100.00% (95/95 required glyphs)',
          },
        ],
      },
      feedback: {
        domain: 'typography',
        targetId: 'hud-font',
        status: 'pending',
        updatedAt: '2026-04-01T00:00:00Z',
      },
      filePath: '.gforge/typography/hud-font.json',
      studioUrl: '/w/demo/typography/hud-font',
    })

    mockDesktopViewport()
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    render(
      <WorkbenchUiProvider locale="en">
        <QueryClientProvider client={qc}>
          <MemoryRouter initialEntries={['/w/demo/typography/hud-font']}>
            <Routes>
              <Route path="/w/:slug/typography/:typographyId" element={<TypographyLabPage />} />
            </Routes>
          </MemoryRouter>
        </QueryClientProvider>
      </WorkbenchUiProvider>,
    )

    await waitFor(() => {
      expect(screen.getByTestId('typography-overflow-stage')).toBeInTheDocument()
    })
    expect(screen.getByText('TYP001')).toBeInTheDocument()

    // Edit English string, switch locale to German and back -> unsaved English edit must survive!
    const enInput = screen.getByLabelText('en hud.start') as HTMLInputElement
    fireEvent.change(enInput, { target: { value: 'Play Now' } })
    expect(enInput.value).toBe('Play Now')

    const localeSelect = screen.getByLabelText('Active Locale')
    fireEvent.click(localeSelect)
    fireEvent.click(screen.getByRole('option', { name: /Deutsch/i }))

    const deInput = screen.getByLabelText('de hud.start') as HTMLInputElement
    expect(deInput.value).toBe('Spiel starten')

    fireEvent.click(screen.getByLabelText('Active Locale'))
    fireEvent.click(screen.getByRole('option', { name: /English/i }))

    const enInputAfter = screen.getByLabelText('en hud.start') as HTMLInputElement
    expect(enInputAfter.value).toBe('Play Now')

    // LabDraftToolbar Undo restores original string.
    fireEvent.click(screen.getByRole('button', { name: /Undo/i }))
    expect((screen.getByLabelText('en hud.start') as HTMLInputElement).value).toBe('Start Game')
  })
})
