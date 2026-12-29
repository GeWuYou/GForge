import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { WorkbenchProviders } from '@gewuyou/gkit-ui'
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import * as apiClient from '@/api/client'
import { useAppStore } from '@/app/store'
import { CompareLightbox, type CompareTarget } from '@/components/compare/CompareLightbox'
import { RealtimeStatusBadge } from '@/components/layout/RealtimeStatusBadge'
import { StudioJobsDrawer } from '@/components/layout/StudioDrawers'
import { StagedUploadTrigger } from '@/components/StagedUploadDialog'
import { AssetDataTable } from '@/components/table/AssetDataTable'
import type { AssetTableRow } from '@/components/table/tableUtils'
import { useLocaleStore } from '@/locales'
import { SpriteAtlasPackerModal } from '@/modules/sprite/SpriteAtlasPackerModal'
import { SpriteImportModal } from '@/modules/sprite/SpriteImportModal'
import { SpriteSandboxPage } from '@/modules/sprite/SpriteSandboxPage'

vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client')
  return {
    ...actual,
    packSpriteAtlas: vi.fn(),
    uploadAsepriteSprite: vi.fn(),
    listSprites: vi.fn(),
    getSprite: vi.fn(),
    updateSpriteMeta: vi.fn(),
    batchSetAssetTags: vi.fn(),
    listAssetTags: vi.fn(),
    uploadStagedAssets: vi.fn(),
    listJobs: vi.fn(),
    submitWorkspaceJob: vi.fn(),
  }
})

const SAMPLE_LAYER_AUDIT: apiClient.SpriteLayerAuditReport = {
  size: [64, 64],
  s1BlackCorePx: 0,
  s1Mode: 'native_alpha',
  s2OrphanPx: 0,
  s2OrphanComponents: 0,
  s2TotalComponents: 1,
  s3StraightCuts: [],
  s3StraightCutCount: 0,
  s3MaxStraightCutPx: 0,
  s5DarkHaloPx: 0,
  s5Strict: false,
  passed: true,
  failures: [],
  advisories: [],
}

const SAMPLE_FEEDBACK: apiClient.AssetFeedback = {
  domain: 'sprite',
  targetId: 'hero',
  status: 'pending',
  notes: '',
  updatedAt: '2026-04-01T00:00:00Z',
}

const SAMPLE_SPRITE_SUMMARY: apiClient.SpriteSummary = {
  id: 'hero',
  cols: 4,
  rows: 2,
  cellWidth: 64,
  cellHeight: 64,
  anchorMode: 'foot',
  layerAuditPassed: true,
  feedbackStatus: 'pending',
  filePath: 'sprites/hero.png',
  studioUrl: '/w/demo/sprites/hero',
}

function wrap(ui: React.ReactNode, initialPath = '/w/demo/sprites/hero') {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <WorkbenchProviders locale="en" confirmDialog={false}>
      <QueryClientProvider client={qc}>
        <MemoryRouter initialEntries={[initialPath]}>
          <Routes>
            <Route path="/w/:slug/sprites/:spriteId" element={ui} />
            <Route path="*" element={ui} />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>
    </WorkbenchProviders>,
  )
}

describe('Wave 3 Creative UX & GKit v0.10.0 Adoption', () => {
  beforeEach(() => {
    useLocaleStore.getState().setLocale('en')
    useAppStore.setState({
      realtimeStatus: 'connected',
      realtimePaused: false,
      realtimeBufferedCount: 0,
    })
    vi.mocked(apiClient.listAssetTags).mockResolvedValue({ items: [] })
  })

  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('SpriteAtlasPackerModal configures multi-page/channels/textureFormat and renders packed preview', async () => {
    vi.mocked(apiClient.packSpriteAtlas).mockResolvedValue({
      atlasId: 'atlas-main',
      width: 512,
      height: 512,
      paddingPx: 2,
      extrudePx: 1,
      powerOfTwo: true,
      efficiency: 0.78,
      sha256: 'abc123',
      textureFormat: 'webp',
      previewUrl: '/blobs/atlas.png',
      pages: [
        {
          page: 0,
          width: 512,
          height: 512,
          efficiency: 0.78,
          sha256: 'p0',
          filename: 'atlas_0.png',
        },
        {
          page: 1,
          width: 512,
          height: 512,
          efficiency: 0.42,
          sha256: 'p1',
          filename: 'atlas_1.png',
        },
      ],
      textureEstimates: [
        {
          width: 512,
          height: 512,
          format: 'webp',
          mipmaps: false,
          sourcePngBytes: 120000,
          outputBytes: 32000,
          estimatedOutput: false,
          diskSavingsPct: 73,
          rgba8VramBytes: 1048576,
          targetVramBytes: 1048576,
          vramSavingsPct: 0,
          recommendedFormat: 'webp',
        },
      ],
      frames: [
        {
          name: 'hero_0',
          page: 0,
          x: 0,
          y: 0,
          w: 64,
          h: 64,
          trimmed: true,
          sourceX: 0,
          sourceY: 0,
          sourceW: 64,
          sourceH: 64,
        },
      ],
      artifacts: [{ target: 'godot', path: 'out/atlas.tres', sha256: 's1', bytes: 2048 }],
    })

    wrap(
      <SpriteAtlasPackerModal
        workspaceSlug="demo"
        sprites={[SAMPLE_SPRITE_SUMMARY]}
        open
        onOpenChange={vi.fn()}
      />,
    )

    fireEvent.click(screen.getByRole('checkbox', { name: 'normal' }))
    fireEvent.click(screen.getByRole('button', { name: /Pack Atlas/i }))

    await waitFor(() => {
      expect(apiClient.packSpriteAtlas).toHaveBeenCalledWith(
        'demo',
        expect.objectContaining({
          atlasId: 'atlas-main',
          spriteIds: ['hero'],
          channels: ['normal'],
        }),
      )
    })

    expect(await screen.findByText('512×512')).toBeInTheDocument()
    expect(screen.getByText('out/atlas.tres')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '#2' })).toBeInTheDocument()
  })

  it('SpriteImportModal auto-switches to .aseprite mode and uploads multipart File via uploadAsepriteSprite', async () => {
    vi.mocked(apiClient.uploadAsepriteSprite).mockResolvedValue({
      id: 'knight',
      filePath: 'sprites/knight.png',
      previewUrl: '/blobs/knight.png',
      pngDataUrl: 'data:image/png;base64,AA==',
      studioUrl: '/w/demo/sprites/knight',
      feedback: { ...SAMPLE_FEEDBACK, targetId: 'knight' },
      meta: {
        cols: 2,
        rows: 1,
        cellWidth: 32,
        cellHeight: 32,
        bottomPadRatio: 0.08,
      },
      layerAudit: SAMPLE_LAYER_AUDIT,
    })
    const onImported = vi.fn()
    wrap(
      <SpriteImportModal
        workspaceSlug="demo"
        open
        onOpenChange={vi.fn()}
        onImported={onImported}
      />,
    )

    const fileInput = document.querySelector('input[type="file"]') as HTMLInputElement
    const aseFile = new File([new Uint8Array([1, 2, 3, 4])], 'knight.aseprite', {
      type: 'application/octet-stream',
    })
    fireEvent.change(fileInput, { target: { files: [aseFile] } })
    fireEvent.click(screen.getByRole('button', { name: /Import & Audit|Import Sprite|Import/i }))

    await waitFor(() => {
      expect(apiClient.uploadAsepriteSprite).toHaveBeenCalledWith(
        'demo',
        expect.objectContaining({
          file: aseFile,
          id: 'knight',
        }),
      )
    })
    expect(onImported).toHaveBeenCalledTimes(1)
  })

  it('SpriteSandboxPage edits hitboxes & frameEvents and saves via PATCH updateSpriteMeta', async () => {
    const sampleDetail: apiClient.SpriteDetailResponse = {
      id: 'hero',
      filePath: 'sprites/hero.png',
      previewUrl: '/blobs/hero.png',
      pngDataUrl: 'data:image/png;base64,AA==',
      studioUrl: '/w/demo/sprites/hero',
      feedback: SAMPLE_FEEDBACK,
      meta: {
        cols: 4,
        rows: 1,
        cellWidth: 64,
        cellHeight: 64,
        anchorXRatio: 0.5,
        bottomPadRatio: 0.08,
        fps: 10,
        hitboxes: [],
        hurtboxes: [],
        colliders: [],
        frameEvents: [],
      },
      layerAudit: SAMPLE_LAYER_AUDIT,
    }
    vi.mocked(apiClient.listSprites).mockResolvedValue({
      sprites: [SAMPLE_SPRITE_SUMMARY],
    })
    vi.mocked(apiClient.getSprite).mockResolvedValue(sampleDetail)
    vi.mocked(apiClient.updateSpriteMeta).mockResolvedValue(sampleDetail)

    wrap(<SpriteSandboxPage />, '/w/demo/sprites/hero')

    await screen.findByTestId('sprite-meta-editor')
    fireEvent.click(screen.getByTestId('sprite-tool-hitbox'))
    fireEvent.click(screen.getByTestId('sprite-add-box-btn'))
    fireEvent.click(screen.getByRole('button', { name: '+hit_start' }))

    const saveBtn = screen.getByRole('button', { name: /^Save$/i })
    fireEvent.click(saveBtn)

    await waitFor(() => {
      expect(apiClient.updateSpriteMeta).toHaveBeenCalledWith(
        'demo',
        'hero',
        expect.objectContaining({
          hitboxes: [expect.objectContaining({ kind: 'hitbox', name: 'hitbox_1' })],
          frameEvents: [
            expect.objectContaining({
              name: 'hit_start',
              frame: expect.stringMatching(/^0:\d+$/),
            }),
          ],
        }),
      )
    })
  })

  it('CompareLightbox supports Dailies keyboard nav, verdict without closing, and audio Mark In/Out + seek', async () => {
    const onPrev = vi.fn()
    const onNext = vi.fn()
    const onVerdict = vi.fn()
    const target: CompareTarget = {
      id: 'sfx-slash',
      workspaceSlug: 'demo',
      domain: 'audio',
      name: 'Slash SFX',
      mimeType: 'audio/wav',
      previewUrl: '/blobs/slash.wav',
      status: 'pending',
      annotations: [
        {
          id: 'tc-1',
          kind: 'timecode',
          rangeMs: [1200, 2400],
          body: 'Trim click transient',
          author: 'reviewer',
          createdAt: '2026-01-01T00:00:00Z',
          resolved: false,
          replies: [],
        },
      ],
    }

    wrap(
      <CompareLightbox
        open
        onOpenChange={vi.fn()}
        target={target}
        onPrevAsset={onPrev}
        onNextAsset={onNext}
        positionLabel="2 / 5"
        onVerdict={onVerdict}
      />,
    )

    expect(screen.getByText('2 / 5')).toBeInTheDocument()
    expect(screen.getByTestId('compare-mark-in')).toBeInTheDocument()
    expect(screen.getByTestId('compare-mark-out')).toBeInTheDocument()
    expect(screen.getByTestId('compare-seek-tc-1')).toHaveTextContent('1.20s–2.40s')

    fireEvent.keyDown(window, { key: 'j' })
    fireEvent.keyDown(window, { key: 'k' })
    fireEvent.keyDown(window, { key: 'a' })
    expect(onNext).toHaveBeenCalledTimes(1)
    expect(onPrev).toHaveBeenCalledTimes(1)
    expect(onVerdict).toHaveBeenCalledWith('approved', { force: false })
  })

  it('AssetDataTable opens BatchTagDialog from floating bar and posts POST /reviews/batch-tags', async () => {
    vi.mocked(apiClient.batchSetAssetTags).mockResolvedValue({
      items: [
        {
          workspaceSlug: 'demo',
          domain: 'sprite',
          targetId: 'hero',
          tags: ['boss'],
          collection: 'act-1',
          updatedAt: '2026-04-01T00:00:00Z',
        },
      ],
    })
    const rows: AssetTableRow[] = [
      {
        rowKey: 'sprite:hero',
        domain: 'sprite',
        targetId: 'hero',
        name: 'Hero Sheet',
        status: 'pending',
        notes: '',
        auditPassed: true,
        failCount: 0,
      },
    ]

    wrap(<AssetDataTable workspaceSlug="demo" rows={rows} onUpdateRow={vi.fn()} />)

    fireEvent.click(screen.getByRole('checkbox', { name: /Select Hero Sheet/i }))
    fireEvent.click(screen.getByRole('button', { name: /Batch Tag/i }))

    const dialog = await screen.findByTestId('batch-tag-dialog')
    const collectionInput = within(dialog).getByLabelText(/Collection/i)
    fireEvent.change(collectionInput, { target: { value: 'act-1' } })
    fireEvent.click(within(dialog).getByRole('button', { name: /Apply Tags/i }))

    await waitFor(() => {
      expect(apiClient.batchSetAssetTags).toHaveBeenCalledWith(
        'demo',
        expect.objectContaining({
          mode: 'add',
          collection: 'act-1',
          items: [{ domain: 'sprite', targetId: 'hero' }],
        }),
      )
    })
  })

  it('StudioJobsDrawer renders AppAnsiLogViewer and submits guided typed job parameters', async () => {
    vi.mocked(apiClient.listJobs).mockResolvedValue({
      jobs: [
        {
          id: 'job-ansi',
          workspaceSlug: 'demo',
          kind: 'audio_render',
          targetId: 'sfx-pack',
          status: 'succeeded',
          progressPct: 100,
          message: 'Rendered',
          logs: ['\u001b[32mRendered 4 cues\u001b[0m'],
          createdAt: '2026-04-01T00:00:00Z',
        },
      ],
    })
    vi.mocked(apiClient.submitWorkspaceJob).mockResolvedValue({
      id: 'job-new',
      workspaceSlug: 'demo',
      kind: 'audio_render',
      targetId: 'sfx-pack',
      status: 'queued',
      progressPct: 0,
      message: 'Queued',
      logs: [],
      createdAt: '2026-04-01T00:01:00Z',
    })

    wrap(<StudioJobsDrawer open onOpenChange={vi.fn()} workspaceSlug="demo" />)

    expect(await screen.findByTestId('job-ansi-log-viewer')).toBeInTheDocument()
    expect(screen.getByText(/Rendered 4 cues/)).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Run Tool \/ Pipeline Job/i }))
    fireEvent.change(screen.getByPlaceholderText(/e\.g\./i), { target: { value: 'sfx-pack' } })
    fireEvent.click(screen.getByRole('checkbox', { name: /Dry run/i }))
    fireEvent.click(screen.getByRole('button', { name: /Enqueue Job/i }))

    await waitFor(() => {
      expect(apiClient.submitWorkspaceJob).toHaveBeenCalledWith(
        'demo',
        expect.objectContaining({
          kind: 'audio_render',
          targetId: 'sfx-pack',
          params: expect.objectContaining({ format: 'wav', codec: 'vorbis', dryRun: true }),
        }),
      )
    })
  })

  it('StagedUploadTrigger uploads candidate files via POST /staged/upload and RealtimeStatusBadge shows paused state', async () => {
    vi.mocked(apiClient.uploadStagedAssets).mockResolvedValue({
      id: 'batch-1',
      projectId: 'demo',
      title: 'Audio Drop',
      domain: 'audio',
      origin: 'studio-upload',
      storeUri: 'local://project',
      createdAt: '2026-04-01T00:00:00Z',
      items: [
        {
          id: 'item-1',
          name: 'hit.wav',
          sha256: 'abc',
          byteSize: 4096,
          mimeType: 'audio/wav',
          mode: 'staged',
          previewUrl: '/blobs/hit.wav',
        },
      ],
    })

    useAppStore.setState({
      realtimeStatus: 'connected',
      realtimePaused: true,
      realtimeBufferedCount: 3,
    })
    wrap(
      <>
        <RealtimeStatusBadge />
        <StagedUploadTrigger workspaceSlug="demo" domain="audio" accept=".wav,audio/*" />
      </>,
    )

    expect(screen.getByText(/Paused/i)).toBeInTheDocument()

    fireEvent.click(screen.getByTestId('staged-upload-trigger-audio'))
    const dialog = await screen.findByTestId('staged-upload-dialog-audio')
    const fileInput = dialog.querySelector('input[type="file"]') as HTMLInputElement
    const wavFile = new File([new Uint8Array([82, 73, 70, 70])], 'hit.wav', { type: 'audio/wav' })
    fireEvent.change(fileInput, { target: { files: [wavFile] } })
    fireEvent.click(within(dialog).getByRole('button', { name: /Upload & Stage/i }))

    await waitFor(() => {
      expect(apiClient.uploadStagedAssets).toHaveBeenCalledWith(
        'demo',
        expect.objectContaining({
          domain: 'audio',
          files: [wavFile],
        }),
      )
    })
  })
})
