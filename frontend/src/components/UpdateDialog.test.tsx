import { TooltipProvider, WorkbenchUiProvider } from '@gewuyou/gkit-ui'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import * as apiClient from '@/api/client'
import { useAppStore } from '@/app/store'
import { useLocaleStore } from '@/locales'
import { UpdateDialog } from './UpdateDialog'

vi.mock('@/api/client', () => ({
  checkUpdate: vi.fn(),
  applyUpdate: vi.fn(),
  getHealth: vi.fn(),
}))

function renderUpdateDialog(currentVersion = 'v0.1.0', open = true) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  const onOpenChange = vi.fn()
  const ui = (isOpen: boolean) => (
    <TooltipProvider>
      <WorkbenchUiProvider locale="en">
        <QueryClientProvider client={queryClient}>
          <UpdateDialog
            open={isOpen}
            onOpenChange={onOpenChange}
            currentVersion={currentVersion}
            gitCommit="abc1234567"
          />
        </QueryClientProvider>
      </WorkbenchUiProvider>
    </TooltipProvider>
  )
  const utils = render(ui(open))
  return { ...utils, rerenderOpen: (nextOpen: boolean) => utils.rerender(ui(nextOpen)) }
}

describe('UpdateDialog', () => {
  beforeEach(() => {
    useLocaleStore.getState().setLocale('en')
    useAppStore.getState().clearToast()
    vi.mocked(apiClient.checkUpdate).mockResolvedValue({
      currentVersion: 'v0.1.0',
      latestVersion: '0.2.0',
      latestTag: 'v0.2.0',
      channel: 'stable',
      gitCommit: 'abc1234567',
      releaseUrl: 'https://github.com/GeWuYou/GForge/releases/tag/v0.2.0',
      releaseNotes: '## v0.2.0\n- Added systemd user service',
      assetSha256: 'a'.repeat(64),
      manifestVerified: true,
      updateAvailable: true,
      canApply: true,
      updated: false,
      action: 'check_only',
      message: 'Update available: v0.1.0 -> v0.2.0',
    })
    vi.mocked(apiClient.applyUpdate).mockResolvedValue({
      currentVersion: 'v0.1.0',
      latestVersion: '0.2.0',
      latestTag: 'v0.2.0',
      manifestVerified: true,
      updateAvailable: true,
      canApply: true,
      updated: true,
      restarting: false,
      action: 'updated',
      message: 'Updated gforge v0.1.0 -> v0.2.0',
    })
  })

  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('uses gold-shimmer emphasis without NEW badge, sticky header/body/footer, and applies update', async () => {
    renderUpdateDialog()

    expect(await screen.findByText('Manifest Verified')).toBeInTheDocument()
    expect(screen.getByText(/Added systemd user service/)).toBeInTheDocument()
    expect(screen.getByText('Asset SHA-256')).toBeInTheDocument()

    // Latest version uses gold-shimmer emphasis with keyboard-focusable tooltip and no NEW badge
    expect(screen.queryByText('NEW')).not.toBeInTheDocument()
    const shimmerValue = document.querySelector('[data-emphasis="gold-shimmer"]')
    expect(shimmerValue).toHaveTextContent('v0.2.0')
    expect(shimmerValue?.closest('[tabindex="0"]')).toBeInTheDocument()

    // Sticky header, scrollable dialog body, sticky footer
    expect(document.querySelectorAll('[data-sticky="true"]').length).toBe(2)
    expect(document.querySelector('[data-slot="dialog-body"]')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Apply Update v0\.2\.0/i }))
    await waitFor(() => {
      expect(apiClient.applyUpdate).toHaveBeenCalledWith({
        channel: 'stable',
        restartDaemon: true,
      })
    })
    expect(await screen.findByText('Update Completed')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Reload Studio/i })).toBeInTheDocument()
  })

  it('triggers refresh=true on manual check and surfaces checkError warning without reporting Up to Date', async () => {
    vi.mocked(apiClient.checkUpdate).mockResolvedValue({
      currentVersion: 'v0.5.0',
      latestVersion: '0.5.0',
      latestTag: 'v0.5.0',
      channel: 'stable',
      gitCommit: 'abc1234567',
      releaseUrl: 'https://github.com/GeWuYou/GForge/releases/tag/v0.5.0',
      releaseNotes: '## v0.5.0\n- Cached notes from earlier check',
      manifestVerified: true,
      updateAvailable: false,
      canApply: true,
      updated: false,
      action: 'check_only',
      message: 'Using cached release metadata (HTTP 403 rate limit)',
      checkError: 'fetch releases from GeWuYou/GForge: HTTP 403 rate limit',
      fromCache: true,
    })

    renderUpdateDialog('v0.5.0')

    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('HTTP 403 rate limit')
    expect(screen.getByText(/Cached notes from earlier check/)).toBeInTheDocument()
    expect(screen.getByText('Cached Metadata')).toBeInTheDocument()
    expect(screen.queryByText('Up to Date')).not.toBeInTheDocument()

    const checkButtons = screen.getAllByRole('button', { name: /Check updates/i })
    fireEvent.click(checkButtons[0])
    await waitFor(() => {
      expect(apiClient.checkUpdate).toHaveBeenCalledWith('stable', undefined, true)
      const toast = useAppStore.getState().toast
      expect(toast?.kind).toBe('error')
      expect(toast?.text).toContain('HTTP 403 rate limit')
    })
  })

  it('resets transient apply state when closed and reopened', async () => {
    const { rerenderOpen } = renderUpdateDialog()

    await screen.findByText('Manifest Verified')
    fireEvent.click(screen.getByRole('button', { name: /Apply Update v0\.2\.0/i }))
    expect(await screen.findByRole('button', { name: /Reload Studio/i })).toBeInTheDocument()

    rerenderOpen(false)
    rerenderOpen(true)

    await waitFor(() => {
      expect(screen.queryByRole('button', { name: /Reload Studio/i })).not.toBeInTheDocument()
      expect(screen.getByRole('button', { name: /Apply Update v0\.2\.0/i })).toBeInTheDocument()
    })
  })
})
