import { WorkbenchUiProvider } from '@gewuyou/gkit-ui'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import * as apiClient from '@/api/client'
import { useLocaleStore } from '@/locales'
import { AudioLabPage } from './AudioLabPage'
import { buildSampleAudioPack } from './preview/audioDefaults'

const samplePack = buildSampleAudioPack('starter-sfx', 'Starter SFX Pack')
const TINY_WAV =
  'data:audio/wav;base64,UklGRigAAABXQVZFZm10IBIAAAABAAEARKwAAIhYAQACABAAAABkYXRhAgAAAAEA'

vi.mock('@/api/client', () => ({
  listAudioPacks: vi.fn(),
  getAudioPack: vi.fn(),
  saveAudioPack: vi.fn(),
  auditAudioPack: vi.fn(),
  exportAudioPack: vi.fn(),
  saveAssetFeedback: vi.fn(),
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

function renderAudioLab(width = 1600) {
  mockViewport(width)
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <WorkbenchUiProvider locale="en">
      <QueryClientProvider client={queryClient}>
        <MemoryRouter initialEntries={['/w/demo-game/audio/starter-sfx']}>
          <Routes>
            <Route path="/w/:slug/audio/:audioId" element={<AudioLabPage />} />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>
    </WorkbenchUiProvider>,
  )
}

function clickTab(name: RegExp) {
  const tab = screen.getByRole('tab', { name })
  fireEvent.mouseDown(tab, { button: 0 })
  fireEvent.click(tab)
}

describe('AudioLabPage', () => {
  beforeEach(() => {
    useLocaleStore.getState().setLocale('en')
    vi.mocked(apiClient.listAudioPacks).mockResolvedValue({
      audioPacks: [
        {
          id: samplePack.id,
          name: samplePack.name,
          cueCount: samplePack.cues.length,
          sampleRate: 44100,
          auditPassed: true,
          failCount: 0,
          feedbackStatus: 'pending',
          filePath: '.gforge/audio/starter-sfx.json',
          studioUrl: '/w/demo-game/audio/starter-sfx',
        },
      ],
    })
    vi.mocked(apiClient.getAudioPack).mockResolvedValue({
      spec: structuredClone(samplePack),
      variants: [
        {
          cueId: 'ui_click',
          variantIndex: 1,
          filename: 'ui_click_01.wav',
          previewUrl: TINY_WAV,
          dataUrl: TINY_WAV,
          sha256: 'abcdef1234567890',
          durationMs: 75,
          waveform: Array.from({ length: 64 }, (_, i) => (i % 8) / 8),
        },
        {
          cueId: 'wind_loop',
          variantIndex: 1,
          filename: 'wind_loop.wav',
          previewUrl: TINY_WAV,
          dataUrl: TINY_WAV,
          sha256: '1122334455667788',
          durationMs: 1200,
          waveform: Array.from({ length: 64 }, () => 0.4),
        },
      ],
      manifest: {
        schemaVersion: 1,
        sampleRate: 44100,
        cues: [],
      },
      audit: {
        packId: samplePack.id,
        passed: true,
        passCount: 2,
        failCount: 0,
        results: [
          {
            file: 'ui_click_01.wav',
            cueId: 'ui_click',
            category: 'ui',
            sampleRate: 44100,
            channels: 1,
            durationMs: 75,
            dcOffset: 0.0001,
            peakDb: -2.1,
            rmsDb: -16.4,
            startEdge: 0.001,
            endEdge: 0.001,
            peakTimeMs: 12,
            passed: true,
            issues: [],
          },
        ],
      },
      feedback: {
        domain: 'audio',
        targetId: samplePack.id,
        status: 'pending',
        notes: 'Check click brightness',
        updatedAt: '2026-01-01T00:00:00Z',
      },
      filePath: '.gforge/audio/starter-sfx.json',
      studioUrl: '/w/demo-game/audio/starter-sfx',
    })
    vi.mocked(apiClient.saveAudioPack).mockImplementation(async (_slug, _id, spec) => ({
      spec,
      variants: [],
      manifest: { schemaVersion: 1, sampleRate: 44100, cues: [] },
      audit: { packId: spec.id, passed: true, passCount: 1, failCount: 0, results: [] },
      feedback: {
        domain: 'audio',
        targetId: spec.id,
        status: 'pending',
        updatedAt: '2026-01-01T00:00:00Z',
      },
      filePath: '.gforge/audio/starter-sfx.json',
      studioUrl: '/w/demo-game/audio/starter-sfx',
    }))
    vi.mocked(apiClient.exportAudioPack).mockResolvedValue({
      packId: samplePack.id,
      outDir: '.gforge/exports/audio',
      manifestPath: '.gforge/exports/audio/audio_manifest.json',
      artifacts: [
        {
          target: 'wav',
          cueId: 'ui_click',
          path: 'exports/ui_click_01.wav',
          sha256: 'deadbeef12345678',
          bytes: 6600,
        },
      ],
    })
    vi.mocked(apiClient.saveAssetFeedback).mockResolvedValue({
      domain: 'audio',
      targetId: samplePack.id,
      status: 'approved',
      notes: 'Clean transients',
      updatedAt: '2026-01-01T00:00:00Z',
    })
  })

  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('renders waveform cards, cue editor, loop seam button, and saves edited pack to disk', async () => {
    renderAudioLab()

    expect(await screen.findByText('ui_click_01.wav')).toBeInTheDocument()
    expect(screen.getAllByRole('button', { name: /Play Shuffle/i }).length).toBeGreaterThan(0)
    expect(screen.getAllByRole('button', { name: /Rapid ×4/i }).length).toBeGreaterThan(0)
    expect(screen.getByRole('button', { name: /Loop Seam/i })).toBeInTheDocument()

    const durInput = screen.getByLabelText('Duration (ms)')
    fireEvent.change(durInput, { target: { value: '95' } })
    fireEvent.blur(durInput)
    fireEvent.click(screen.getByRole('button', { name: /Save to Disk/i }))

    await waitFor(() => {
      expect(apiClient.saveAudioPack).toHaveBeenCalledWith(
        'demo-game',
        'starter-sfx',
        expect.objectContaining({
          cues: expect.arrayContaining([
            expect.objectContaining({ id: 'ui_click', durationMs: 95 }),
          ]),
        }),
      )
    })
  })

  it('exports audio pack and saves audio review feedback', async () => {
    renderAudioLab()
    await screen.findByText('ui_click_01.wav')

    clickTab(/Audit & Export/i)
    fireEvent.click(screen.getByRole('button', { name: /Export Audio Pack/i }))
    expect(await screen.findByText('exports/ui_click_01.wav')).toBeInTheDocument()

    const notesInput = screen.getByLabelText(/Reviewer Notes/i)
    fireEvent.change(notesInput, { target: { value: 'Clean transients' } })
    fireEvent.click(screen.getByRole('button', { name: /Save Feedback/i }))

    await waitFor(() => {
      expect(apiClient.saveAssetFeedback).toHaveBeenCalledWith(
        'demo-game',
        'audio',
        'starter-sfx',
        {
          status: 'pending',
          notes: 'Clean transients',
        },
      )
    })
  })
})
