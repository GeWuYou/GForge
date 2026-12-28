import { WorkbenchUiProvider } from '@gewuyou/gkit-ui'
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

function renderUpdateDialog(currentVersion = 'v0.1.0') {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <WorkbenchUiProvider locale="en">
      <QueryClientProvider client={queryClient}>
        <UpdateDialog
          open
          onOpenChange={vi.fn()}
          currentVersion={currentVersion}
          gitCommit="abc1234567"
        />
      </QueryClientProvider>
    </WorkbenchUiProvider>,
  )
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

  it('displays verified manifest badge, release notes, identifier, and applies update', async () => {
    renderUpdateDialog()

    expect(await screen.findByText('Manifest Verified')).toBeInTheDocument()
    expect(screen.getByText(/Added systemd user service/)).toBeInTheDocument()
    expect(screen.getByText('Asset SHA-256')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Apply Update v0\.2\.0/i }))
    await waitFor(() => {
      expect(apiClient.applyUpdate).toHaveBeenCalledWith({
        channel: 'stable',
        restartDaemon: true,
      })
    })
    expect(await screen.findByRole('button', { name: /Reload Studio/i })).toBeInTheDocument()
  })

  it('surfaces checkError warning even when cached releaseNotes exist and never falsely reports Up to Date', async () => {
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
      const toast = useAppStore.getState().toast
      expect(toast?.kind).toBe('error')
      expect(toast?.text).toContain('HTTP 403 rate limit')
    })
  })
})
