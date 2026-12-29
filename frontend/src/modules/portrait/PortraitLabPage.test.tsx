import { WorkbenchUiProvider } from '@gewuyou/gkit-ui'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import * as apiClient from '@/api/client'
import { useLocaleStore } from '@/locales'
import { PortraitLabPage } from './PortraitLabPage'
import { buildSamplePortraitRig } from './preview/portraitDefaults'

const sampleRig = buildSamplePortraitRig('commander-bust', 'Commander Bust')

vi.mock('@/api/client', () => ({
  listPortraits: vi.fn(),
  getPortrait: vi.fn(),
  savePortrait: vi.fn(),
  auditPortrait: vi.fn(),
  createDelivery: vi.fn(),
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

const sampleAudit: apiClient.PortraitAuditReport = {
  passed: true,
  canvas: { width: 1024, height: 1024 },
  phases: 12,
  grid: 12,
  layerCount: 5,
  gates: {
    A: { name: 'Mesh Fold & Stretch', passed: true, failures: [] },
    B: { name: 'Seamless Loop', passed: true, failures: [] },
    C: { name: 'Blink Lock', passed: true, failures: [] },
    F: { name: 'Chest Breath Isolation', passed: true, failures: [] },
    U: {
      name: 'Underlap Budget',
      passed: true,
      failures: [],
      maxDispPx: { torso: 5.1, head: 7.8, hair_front: 14.3 },
    },
    S6: { name: 'Accessory Host Parity', passed: true, failures: [] },
    G: { name: 'Art Direction Advisory', passed: true, warnings: [] },
  },
}

function renderPortraitLab(width = 1600) {
  mockViewport(width)
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <WorkbenchUiProvider locale="en">
      <QueryClientProvider client={queryClient}>
        <MemoryRouter initialEntries={['/w/demo-game/portraits/commander-bust']}>
          <Routes>
            <Route path="/w/:slug/portraits/:portraitId" element={<PortraitLabPage />} />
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

describe('PortraitLabPage', () => {
  beforeEach(() => {
    useLocaleStore.getState().setLocale('en')
    vi.mocked(apiClient.listPortraits).mockResolvedValue({
      portraits: [
        {
          id: 'commander-bust',
          name: 'Commander Bust',
          layerCount: 5,
          canvasWidth: 1024,
          canvasHeight: 1024,
          auditPassed: true,
          failCount: 0,
          feedbackStatus: 'pending',
          filePath: '.gforge/portraits/commander-bust.json',
          studioUrl: '/w/demo-game/portraits/commander-bust',
        },
      ],
    })
    vi.mocked(apiClient.getPortrait).mockResolvedValue({
      spec: structuredClone(sampleRig),
      audit: structuredClone(sampleAudit),
      feedback: {
        domain: 'portrait',
        targetId: 'commander-bust',
        status: 'pending',
        notes: 'Check hair sway',
        updatedAt: '2026-01-01T00:00:00Z',
      },
      filePath: '.gforge/portraits/commander-bust.json',
      studioUrl: '/w/demo-game/portraits/commander-bust',
    })
    vi.mocked(apiClient.savePortrait).mockImplementation(async (_slug, _id, spec) => ({
      spec,
      audit: structuredClone(sampleAudit),
      feedback: {
        domain: 'portrait',
        targetId: spec.id ?? 'commander-bust',
        status: 'pending',
        updatedAt: '2026-01-01T00:00:00Z',
      },
      filePath: '.gforge/portraits/commander-bust.json',
      studioUrl: '/w/demo-game/portraits/commander-bust',
    }))
    vi.mocked(apiClient.auditPortrait).mockResolvedValue(structuredClone(sampleAudit))
    vi.mocked(apiClient.saveAssetFeedback).mockResolvedValue({
      domain: 'portrait',
      targetId: 'commander-bust',
      status: 'approved',
      notes: 'Rig gates clean',
      updatedAt: '2026-01-01T00:00:00Z',
    })
  })

  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('renders live rig canvas, edits layer underlap, and saves rig to disk', async () => {
    renderPortraitLab()

    expect(await screen.findByLabelText(/Portrait rig canvas commander-bust/i)).toBeInTheDocument()
    const underlapInput = screen.getByLabelText('Painted Underlap (px)')
    fireEvent.change(underlapInput, { target: { value: '48' } })
    fireEvent.blur(underlapInput)
    fireEvent.click(screen.getByRole('button', { name: /Save to Disk/i }))

    await waitFor(() => {
      expect(apiClient.savePortrait).toHaveBeenCalledWith(
        'demo-game',
        'commander-bust',
        expect.objectContaining({
          layers: expect.arrayContaining([
            expect.objectContaining({ id: 'torso', underlapPx: 48 }),
          ]),
        }),
      )
    })
  })

  it('displays 6 hard gates + Gate G, triggers re-audit, and saves portrait feedback', async () => {
    renderPortraitLab()
    await screen.findByLabelText(/Portrait rig canvas commander-bust/i)

    clickTab(/QA Gates & Review/i)
    expect(await screen.findByText(/Gate A · Mesh Fold & Stretch/i)).toBeInTheDocument()
    expect(screen.getByText(/Gate U · Underlap Budget/i)).toBeInTheDocument()
    expect(screen.getByText(/Gate S6 · Accessory Host Parity/i)).toBeInTheDocument()
    expect(screen.getByText(/Gate G · Art Direction Advisory/i)).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Re-Audit/i }))
    await waitFor(() => {
      expect(apiClient.auditPortrait).toHaveBeenCalledWith('demo-game', 'commander-bust', {
        phases: 12,
        grid: 12,
      })
    })

    const notesInput = screen.getByLabelText(/Reviewer Notes/i)
    fireEvent.change(notesInput, { target: { value: 'Rig gates clean' } })
    fireEvent.click(screen.getByRole('button', { name: /Save Feedback/i }))

    await waitFor(() => {
      expect(apiClient.saveAssetFeedback).toHaveBeenCalledWith(
        'demo-game',
        'portrait',
        'commander-bust',
        {
          status: 'pending',
          notes: 'Rig gates clean',
        },
      )
    })
  })
})
