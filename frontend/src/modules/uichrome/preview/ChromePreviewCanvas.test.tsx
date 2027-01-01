import { WorkbenchUiProvider } from '@gewuyou/gkit-ui'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ChromePreviewCanvas } from './ChromePreviewCanvas'

describe('ChromePreviewCanvas', () => {
  afterEach(() => {
    cleanup()
  })

  it('uses dark text (#111827) when light/white backdrop preset is selected', () => {
    render(
      <WorkbenchUiProvider locale="en">
        <ChromePreviewCanvas
          plate={{
            id: 'btn-primary',
            name: 'Primary Button',
            kind: 'button',
            width: 48,
            height: 24,
            margins: { left: 8, top: 6, right: 8, bottom: 6 },
            contentMargins: { left: 10, top: 8, right: 10, bottom: 8 },
            cornerChamfer: 2,
            bevelWidth: 1,
            grainStrength: 0.05,
            states: ['normal'],
          }}
          backdropHex="#121826"
          bakedPlates={[
            {
              plateId: 'btn-primary',
              state: 'normal',
              width: 48,
              height: 24,
              previewUrl: '/api/v1/workspaces/demo/blobs/abc',
              sha256: 'abc',
            },
          ]}
          activeState="normal"
          onActiveStateChange={vi.fn()}
        />
      </WorkbenchUiProvider>,
    )

    // Switch backdrop to light/white preset (button inside AppBackdropSwitcher group).
    const lightBtn = screen.getByRole('button', { name: /Light/i })
    fireEvent.click(lightBtn)

    const stressBtn = screen.getByRole('button', { name: /ACTION 220×48/i })
    expect(stressBtn.style.color).toMatch(/#111827|rgb\(17, 24, 39\)/i)
  })

  it('prefers hover_pressed texture when the stress button is hovered and pressed', () => {
    render(
      <WorkbenchUiProvider locale="en">
        <ChromePreviewCanvas
          plate={{
            id: 'btn-primary',
            name: 'Primary Button',
            kind: 'button',
            width: 48,
            height: 24,
            margins: { left: 8, top: 6, right: 8, bottom: 6 },
            contentMargins: { left: 10, top: 8, right: 10, bottom: 8 },
            cornerChamfer: 2,
            bevelWidth: 1,
            grainStrength: 0.05,
            states: ['normal', 'hover', 'pressed', 'hover_pressed'],
          }}
          backdropHex="#121826"
          bakedPlates={[
            {
              plateId: 'btn-primary',
              state: 'normal',
              width: 48,
              height: 24,
              previewUrl: '/api/v1/workspaces/demo/blobs/normal',
              sha256: 'normal',
            },
            {
              plateId: 'btn-primary',
              state: 'hover',
              width: 48,
              height: 24,
              previewUrl: '/api/v1/workspaces/demo/blobs/hover',
              sha256: 'hover',
            },
            {
              plateId: 'btn-primary',
              state: 'pressed',
              width: 48,
              height: 24,
              previewUrl: '/api/v1/workspaces/demo/blobs/pressed',
              sha256: 'pressed',
            },
            {
              plateId: 'btn-primary',
              state: 'hover_pressed',
              width: 48,
              height: 24,
              previewUrl: '/api/v1/workspaces/demo/blobs/hover_pressed',
              sha256: 'hover_pressed',
            },
          ]}
          activeState="normal"
          onActiveStateChange={vi.fn()}
        />
      </WorkbenchUiProvider>,
    )

    const stressBtn = screen.getByRole('button', { name: /ACTION 220×48/i })
    fireEvent.mouseEnter(stressBtn)
    fireEvent.mouseDown(stressBtn)
    expect(stressBtn.style.borderImageSource).toContain('/blobs/hover_pressed')
  })
})
