import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { WorkbenchUiProvider } from '@gewuyou/gkit-ui'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { TrailerAuditPanel } from './TrailerAuditPanel'
import { VfxSpecimenGrid } from './preview/VfxSpecimenGrid'

describe('MediaQA working-tree previewUrl and headPreviewUrl encoding', () => {
  afterEach(() => {
    cleanup()
    vi.restoreAllMocks()
  })

  it('TrailerAuditPanel streams working-tree previewUrl rather than %2F-encoded git HEAD URL', () => {
    const { container } = render(
      <TrailerAuditPanel
        workspaceSlug="demo"
        manifest={{
          schemaVersion: 1,
          id: 'launch-trailer',
          name: 'Launch Trailer',
          deliverables: {
            master: {
              path: 'exports/trailers/promo 1/master.mp4',
              previewUrl:
                '/api/v1/workspaces/demo/blobs/rel:ZXhwb3J0cy90cmFpbGVycy9wcm9tbyAxL21hc3Rlci5tcDQ',
              headPreviewUrl:
                '/api/v1/workspaces/demo/blobs/head/exports/trailers/promo%201/master.mp4',
            },
          },
        }}
        auditing={false}
        onRunAudit={vi.fn()}
      />,
    )

    const video = container.querySelector('video')
    expect(video).not.toBeNull()
    expect(video?.getAttribute('src')).toBe(
      '/api/v1/workspaces/demo/blobs/rel:ZXhwb3J0cy90cmFpbGVycy9wcm9tbyAxL21hc3Rlci5tcDQ',
    )
    expect(video?.getAttribute('src')).not.toContain('/blobs/head/')
    expect(video?.getAttribute('src')).not.toContain('%2F')
  })

  it('VfxSpecimenGrid uses working-tree previewUrl and per-segment encoded headPreviewUrl without %2F', () => {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    render(
      <WorkbenchUiProvider locale="en">
        <QueryClientProvider client={qc}>
          <VfxSpecimenGrid
            workspaceSlug="demo"
            specimens={[
              {
                key: 'slash',
                name: 'Slash Arc',
                category: 'vfx',
                path: 'vfx/specimens/slash arc.png',
                previewUrl:
                  '/api/v1/workspaces/demo/blobs/rel:dmZ4L3NwZWNpbWVucy9zbGFzaCBhcmMucG5n',
                headPreviewUrl: '/api/v1/workspaces/demo/blobs/head/vfx/specimens/slash%20arc.png',
              },
            ]}
            audit={{
              manifestId: 'vfx-1',
              passed: true,
              passCount: 1,
              failCount: 0,
              advisoryCount: 0,
              specimens: [],
              findings: [],
            }}
          />
        </QueryClientProvider>
      </WorkbenchUiProvider>,
    )

    const img = screen.getByAltText('Slash Arc')
    expect(img.getAttribute('src')).toBe(
      '/api/v1/workspaces/demo/blobs/rel:dmZ4L3NwZWNpbWVucy9zbGFzaCBhcmMucG5n',
    )

    // Opening Golden Diff lightbox must preserve per-segment slashes (no %2F).
    fireEvent.click(screen.getByRole('button', { name: /Golden Diff/i }))
    expect(document.body.innerHTML).not.toContain('vfx%2Fspecimens')
  })
})
