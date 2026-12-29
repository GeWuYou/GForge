import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { TooltipProvider, WorkbenchUiProvider } from '@gewuyou/gkit-ui'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import * as apiClient from '@/api/client'
import { useLocaleStore } from '@/locales'
import { PaletteSwapLutPanel } from '@/modules/palette/PaletteSwapLutPanel'
import { buildDefaultSamplePalette } from '@/modules/palette/preview/colorMath'
import { TypographySubsetPanel } from './TypographySubsetPanel'

vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client')
  return {
    ...actual,
    importTypographyL10n: vi.fn(),
    subsetTypography: vi.fn(),
    listSprites: vi.fn(),
    generatePaletteSwapLut: vi.fn(),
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

describe('Wave 4 Typography Subsetting & Palette-Swap LUT Panels', () => {
  beforeEach(() => {
    useLocaleStore.getState().setLocale('en')
  })

  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
    document.body.innerHTML = ''
  })

  it('TypographySubsetPanel imports L10n table, edits fallback/atlas settings, and computes/applies subset', async () => {
    const baseSpec: apiClient.TypographySpec = {
      schemaVersion: 1,
      id: 'ui-font',
      name: 'UI Font',
      fontFamily: 'Inter',
      atlasMode: 'msdf',
      multiPage: false,
      maxAtlasSize: 1024,
      fallbackFontPaths: ['assets/fonts/fallback.ttf'],
      baseSizePx: 16,
      lineHeight: 1.4,
      boxBudgetWidthPx: 240,
      boxBudgetLines: 2,
      targetCharsets: ['ascii'],
      locales: [{ locale: 'en', label: 'English', rtl: false, strings: { play: 'Play' } }],
    }

    const onMutateSpec = vi.fn()
    const onSyncServerSpec = vi.fn()

    vi.mocked(apiClient.importTypographyL10n).mockResolvedValue({
      importedLocales: 2,
      importedKeys: 18,
      detail: {
        spec: baseSpec,
        audit: {
          typographyId: 'ui-font',
          passed: true,
          glyphCoveragePct: 100,
          requiredGlyphCount: 50,
          coveredGlyphCount: 50,
          missingGlyphs: [],
          charsetBreakdown: [],
          missingKeys: {},
          placeholderMismatches: [],
          overflows: [],
          overflowCount: 0,
          passCount: 4,
          failCount: 0,
          findings: [],
        },
        feedback: {
          domain: 'typography',
          targetId: 'ui-font',
          status: 'pending',
          updatedAt: '2026-04-01T00:00:00Z',
        },
        filePath: '.gforge/typography/ui-font.json',
        studioUrl: '/w/demo/typography/ui-font',
      },
    })

    vi.mocked(apiClient.subsetTypography).mockResolvedValue({
      plan: {
        typographyId: 'ui-font',
        subsetRunes: 'Play!',
        unicodeRanges: ['U+0021', 'U+0041-007A'],
        coveredByFont: [
          { fontIndex: 0, fontLabel: 'Inter.ttf', glyphCount: 42 },
          { fontIndex: 1, fontLabel: 'fallback.ttf', glyphCount: 8 },
        ],
        missingRunes: ['龍'],
        totalFontGlyphs: 2000,
        subsetGlyphCount: 50,
        reductionPct: 97.5,
      },
      detail: {
        spec: { ...baseSpec, customGlyphs: 'Play!' },
        audit: {
          typographyId: 'ui-font',
          passed: true,
          glyphCoveragePct: 100,
          requiredGlyphCount: 50,
          coveredGlyphCount: 50,
          missingGlyphs: [],
          charsetBreakdown: [],
          missingKeys: {},
          placeholderMismatches: [],
          overflows: [],
          overflowCount: 0,
          passCount: 4,
          failCount: 0,
          findings: [],
        },
        feedback: {
          domain: 'typography',
          targetId: 'ui-font',
          status: 'pending',
          updatedAt: '2026-04-01T00:00:00Z',
        },
        filePath: '.gforge/typography/ui-font.json',
        studioUrl: '/w/demo/typography/ui-font',
      },
    })

    wrap(
      <TypographySubsetPanel
        workspaceSlug="demo"
        typographyId="ui-font"
        spec={baseSpec}
        onMutateSpec={onMutateSpec}
        onSyncServerSpec={onSyncServerSpec}
      />,
    )

    // Import L10n by workspace path
    fireEvent.change(screen.getByPlaceholderText(/localization\/strings\.csv/i), {
      target: { value: 'l10n/strings.csv' },
    })
    fireEvent.click(screen.getByRole('button', { name: /Import Path/i }))
    await waitFor(() => {
      expect(apiClient.importTypographyL10n).toHaveBeenCalledWith('demo', 'ui-font', {
        path: 'l10n/strings.csv',
        replace: false,
      })
    })
    expect(onSyncServerSpec).toHaveBeenCalledTimes(1)

    // Add a fallback font path
    fireEvent.change(screen.getByPlaceholderText(/NotoSansCJK\.ttf/i), {
      target: { value: 'assets/fonts/cjk.ttf' },
    })
    fireEvent.click(screen.getByRole('button', { name: /Add Font/i }))
    expect(onMutateSpec).toHaveBeenCalled()

    // Compute Font Subset
    fireEvent.click(screen.getByRole('button', { name: /Compute Font Subset/i }))
    expect(await screen.findByTestId('typography-subset-results')).toBeInTheDocument()
    expect(screen.getByText('50 / 2000 glyphs')).toBeInTheDocument()
    expect(screen.getByText('97.5% reduction')).toBeInTheDocument()
    expect(screen.getByText(/Inter\.ttf/)).toBeInTheDocument()
    expect(screen.getByText('龍')).toBeInTheDocument()

    // Apply Subset to Spec
    fireEvent.click(screen.getByRole('button', { name: /Apply Subset to Spec/i }))
    await waitFor(() => {
      expect(apiClient.subsetTypography).toHaveBeenLastCalledWith('demo', 'ui-font', {
        apply: true,
        atlasMode: 'msdf',
        multiPage: false,
        maxAtlasSize: 1024,
      })
    })
    expect(onSyncServerSpec).toHaveBeenCalledTimes(2)
  })

  it('PaletteSwapLutPanel loads sprites, generates swap LUT, and switches interactive skin previews', async () => {
    const samplePalette = buildDefaultSamplePalette('theme-1', 'Sample Biomes')
    vi.mocked(apiClient.listSprites).mockResolvedValue({
      sprites: [
        {
          id: 'hero-idle',
          cols: 4,
          rows: 1,
          cellWidth: 32,
          cellHeight: 32,
          anchorMode: 'foot',
          layerAuditPassed: true,
          feedbackStatus: 'pending',
          filePath: '.gforge/sprites/hero-idle.png',
          studioUrl: '/w/demo/sprites/hero-idle',
        },
      ],
    })
    vi.mocked(apiClient.generatePaletteSwapLut).mockResolvedValue({
      paletteId: 'theme-1',
      assetId: 'hero-idle',
      outDir: 'exports/palette-swap',
      indexedPreviewUrl: 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAAB',
      lutPreviewUrl: 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAAB',
      provenancePath: 'exports/palette-swap/provenance.json',
      manifest: {
        schemaVersion: 1,
        assetId: 'hero-idle',
        paletteId: 'theme-1',
        colorCount: 16,
        skinCount: 2,
        lutWidth: 16,
        lutHeight: 2,
        indexedFile: 'hero-idle_indexed.png',
        lutFile: 'hero-idle_swap_lut.png',
        baseColors: ['#223344', '#55aa77'],
        rows: [
          { rowIndex: 0, id: 'forest', name: 'Forest', colors: ['#223344', '#55aa77'] },
          { rowIndex: 1, id: 'skin-1', name: 'Ember Skin', colors: ['#442222', '#dd6633'] },
        ],
      },
      skinPreviews: [
        {
          skinId: 'forest',
          name: 'Forest',
          previewUrl: 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAAB',
          sha256: 'aaaa1111bbbb2222',
        },
        {
          skinId: 'skin-1',
          name: 'Ember Skin',
          previewUrl: 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAAB',
          sha256: 'cccc3333dddd4444',
        },
      ],
      artifacts: [
        {
          target: 'lut',
          path: 'exports/palette-swap/hero-idle_swap_lut.png',
          sha256: '9988776655443322',
          bytes: 512,
        },
      ],
    })

    wrap(<PaletteSwapLutPanel workspaceSlug="demo" spec={samplePalette} />)

    // Wait for sprite auto-selection and add a custom skin
    await waitFor(() => {
      expect(apiClient.listSprites).toHaveBeenCalledWith('demo', expect.anything())
    })
    fireEvent.click(screen.getByRole('button', { name: /Add Custom Skin/i }))

    const genBtn = screen.getByRole('button', { name: /Generate Swap LUT/i })
    expect(genBtn).not.toBeDisabled()
    fireEvent.click(genBtn)

    expect(await screen.findByTestId('palette-swap-lut-results')).toBeInTheDocument()
    expect(screen.getByText(/16×2 · 16c/)).toBeInTheDocument()
    expect(screen.getByText(/exports\/palette-swap\/hero-idle_swap_lut\.png/)).toBeInTheDocument()

    // Switch skin interactively
    fireEvent.click(screen.getByRole('button', { name: 'Ember Skin' }))
    expect(screen.getByAltText('Ember Skin')).toBeInTheDocument()
  })
})
