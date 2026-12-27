import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import * as apiClient from '@/api/client'
import { useLocaleStore } from '@/locales'
import { UpdateDialog } from './UpdateDialog'

vi.mock('@/api/client', () => ({
  checkUpdate: vi.fn(),
  applyUpdate: vi.fn(),
  getHealth: vi.fn(),
}))

function renderUpdateDialog() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <QueryClientProvider client={queryClient}>
      <UpdateDialog open onOpenChange={vi.fn()} currentVersion="v0.1.0" gitCommit="abc1234567" />
    </QueryClientProvider>,
  )
}

describe('UpdateDialog', () => {
  beforeEach(() => {
    useLocaleStore.getState().setLocale('en')
    vi.mocked(apiClient.checkUpdate).mockResolvedValue({
      currentVersion: 'v0.1.0',
      latestVersion: '0.2.0',
      latestTag: 'v0.2.0',
      channel: 'stable',
      gitCommit: 'abc1234567',
      releaseUrl: 'https://github.com/GeWuYou/GForge/releases/tag/v0.2.0',
      releaseNotes: '## v0.2.0\n- Added systemd user service',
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

  it('displays verified manifest badge, release notes, and applies update', async () => {
    renderUpdateDialog()

    expect(await screen.findByText('Manifest Verified')).toBeInTheDocument()
    expect(screen.getByText(/Added systemd user service/)).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Apply Update v0\.2\.0/i }))
    await waitFor(() => {
      expect(apiClient.applyUpdate).toHaveBeenCalledWith({
        channel: 'stable',
        restartDaemon: true,
      })
    })
    expect(await screen.findByRole('button', { name: /Reload Studio/i })).toBeInTheDocument()
  })
})
