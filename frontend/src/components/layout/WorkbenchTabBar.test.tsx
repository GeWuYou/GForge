import { TooltipProvider, WorkbenchUiProvider } from '@gewuyou/gkit-ui'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { useAppStore } from '@/app/store'
import { useTabStore } from '@/app/tabStore'
import { useLocaleStore } from '@/locales'
import { AppearanceMenu } from './AppearanceMenu'
import { WorkbenchTabBar } from './WorkbenchTabBar'

function renderTabBar() {
  return render(
    <TooltipProvider>
      <WorkbenchUiProvider locale="en">
        <MemoryRouter>
          <WorkbenchTabBar reviewsHref="/w/demo/reviews" />
        </MemoryRouter>
      </WorkbenchUiProvider>
    </TooltipProvider>,
  )
}

describe('WorkbenchTabBar', () => {
  beforeEach(() => {
    window.localStorage.clear()
    useLocaleStore.getState().setLocale('en')
    useAppStore.getState().setPageTabsEnabled(true)
    useTabStore.getState().resetTabs()
  })

  afterEach(() => {
    cleanup()
  })

  it('uses AppHorizontalScroll, shows concise single-workspace labels, and disambiguates multi-workspace tabs', () => {
    useTabStore
      .getState()
      .syncRouteTab('/w/ws-a/palette', 'Alpha · Palette Lab', 'ws-a', 'palette', {
        shortTitle: 'Palette Lab',
        workspaceName: 'Alpha',
      })
    useTabStore.getState().syncRouteTab('/w/ws-a/audio', 'Alpha · Audio Lab', 'ws-a', 'audio', {
      shortTitle: 'Audio Lab',
      workspaceName: 'Alpha',
    })

    const { rerender } = renderTabBar()

    const bar = screen.getByTestId('workbench-tab-bar')
    expect(bar.querySelector('nav')).not.toBeNull()
    expect(bar.querySelector('[role="tablist"]')).toBeNull()
    expect(bar.querySelector('[data-horizontal-scroll]')).not.toBeNull()
    expect(bar.className).not.toContain('overflow-x-auto')
    expect(screen.getByRole('button', { name: 'Palette Lab' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Palette Lab' })).not.toHaveAttribute('aria-current')
    expect(screen.getByRole('button', { name: 'Audio Lab' })).toHaveAttribute(
      'aria-current',
      'page',
    )

    // Adding a tab from a second workspace enables workspaceName disambiguation
    useTabStore
      .getState()
      .syncRouteTab('/w/ws-b/sprites', 'Beta · Sprite Sandbox', 'ws-b', 'sprite', {
        shortTitle: 'Sprite Sandbox',
        workspaceName: 'Beta',
      })
    rerender(
      <TooltipProvider>
        <WorkbenchUiProvider locale="en">
          <MemoryRouter>
            <WorkbenchTabBar reviewsHref="/w/ws-b/reviews" />
          </MemoryRouter>
        </WorkbenchUiProvider>
      </TooltipProvider>,
    )

    expect(screen.getByRole('button', { name: 'Alpha · Palette Lab' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Beta · Sprite Sandbox' })).toHaveAttribute(
      'aria-current',
      'page',
    )
  })

  it('prompts ConfirmDialog before closing a dirty tab and closes after confirmation', () => {
    useTabStore.getState().openTab({
      path: '/w/demo/palette/p1',
      title: 'Palette p1',
      shortTitle: 'p1',
      workspaceSlug: 'demo',
      domain: 'palette',
    })
    useTabStore.getState().openTab({
      path: '/w/demo/audio/a1',
      title: 'Audio a1',
      shortTitle: 'a1',
      workspaceSlug: 'demo',
      domain: 'audio',
    })
    useTabStore.getState().setTabDirty('/w/demo/audio/a1', true)

    renderTabBar()

    fireEvent.click(screen.getByRole('button', { name: /Close a1 tab/i }))
    expect(screen.getByText('Discard unsaved changes?')).toBeInTheDocument()
    expect(useTabStore.getState().tabs).toHaveLength(2)

    fireEvent.click(screen.getByRole('button', { name: 'Close anyway' }))
    expect(useTabStore.getState().tabs).toHaveLength(1)
    expect(useTabStore.getState().closedHistory).toHaveLength(1)
  })

  it('hides WorkbenchTabBar when toggled off via AppearanceMenu', () => {
    useTabStore.getState().openTab({
      path: '/w/demo/reviews',
      title: 'Reviews',
      shortTitle: 'Reviews',
      workspaceSlug: 'demo',
      domain: 'reviews',
    })

    render(
      <TooltipProvider>
        <WorkbenchUiProvider locale="en">
          <MemoryRouter>
            <AppearanceMenu />
            <WorkbenchTabBar reviewsHref="/w/demo/reviews" />
          </MemoryRouter>
        </WorkbenchUiProvider>
      </TooltipProvider>,
    )

    expect(screen.getByTestId('workbench-tab-bar')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Appearance' }))
    const toggle = screen.getByRole('switch', { name: 'Workbench Tabs' })
    expect(toggle).toHaveAttribute('aria-checked', 'true')

    fireEvent.click(toggle)
    expect(useAppStore.getState().pageTabsEnabled).toBe(false)
    expect(screen.queryByTestId('workbench-tab-bar')).toBeNull()
  })
})
