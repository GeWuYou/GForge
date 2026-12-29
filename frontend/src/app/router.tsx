import { Suspense, type ReactNode } from 'react'
import { Navigate, Route, Routes } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { lazyWithChunkRecovery } from '@gewuyou/gkit-ui'
import { listWorkspaces } from '@/api/client'
import { useI18n } from '@/locales'
import { AppShell } from './AppShell'
import { useAppStore } from './store'

const CHUNK_RECOVERY = { storageKey: 'gforge_chunk_reload' } as const

const DoctorPage = lazyWithChunkRecovery(
  () => import('@/modules/doctor/DoctorPage').then((m) => ({ default: m.DoctorPage })),
  CHUNK_RECOVERY,
)
const WorkspaceOverviewPage = lazyWithChunkRecovery(
  () =>
    import('@/modules/overview/WorkspaceOverviewPage').then((m) => ({
      default: m.WorkspaceOverviewPage,
    })),
  CHUNK_RECOVERY,
)
const PaletteLabPage = lazyWithChunkRecovery(
  () => import('@/modules/palette/PaletteLabPage').then((m) => ({ default: m.PaletteLabPage })),
  CHUNK_RECOVERY,
)
const UiChromeLabPage = lazyWithChunkRecovery(
  () => import('@/modules/uichrome/UiChromeLabPage').then((m) => ({ default: m.UiChromeLabPage })),
  CHUNK_RECOVERY,
)
const SpriteSandboxPage = lazyWithChunkRecovery(
  () =>
    import('@/modules/sprite/SpriteSandboxPage').then((m) => ({ default: m.SpriteSandboxPage })),
  CHUNK_RECOVERY,
)
const AudioLabPage = lazyWithChunkRecovery(
  () => import('@/modules/audio/AudioLabPage').then((m) => ({ default: m.AudioLabPage })),
  CHUNK_RECOVERY,
)
const PortraitLabPage = lazyWithChunkRecovery(
  () => import('@/modules/portrait/PortraitLabPage').then((m) => ({ default: m.PortraitLabPage })),
  CHUNK_RECOVERY,
)
const MediaQaPage = lazyWithChunkRecovery(
  () => import('@/modules/mediaqa/MediaQaPage').then((m) => ({ default: m.MediaQaPage })),
  CHUNK_RECOVERY,
)
const TilesetLabPage = lazyWithChunkRecovery(
  () => import('@/modules/tileset/TilesetLabPage').then((m) => ({ default: m.TilesetLabPage })),
  CHUNK_RECOVERY,
)
const TypographyLabPage = lazyWithChunkRecovery(
  () =>
    import('@/modules/typography/TypographyLabPage').then((m) => ({
      default: m.TypographyLabPage,
    })),
  CHUNK_RECOVERY,
)
const ReviewInboxPage = lazyWithChunkRecovery(
  () => import('@/modules/reviews/ReviewInboxPage').then((m) => ({ default: m.ReviewInboxPage })),
  CHUNK_RECOVERY,
)
const PipelineInspectorPage = lazyWithChunkRecovery(
  () =>
    import('@/modules/pipeline/PipelineInspectorPage').then((m) => ({
      default: m.PipelineInspectorPage,
    })),
  CHUNK_RECOVERY,
)

function RouteSuspense({ children }: { children: ReactNode }) {
  const { t } = useI18n()
  return (
    <Suspense
      fallback={
        <div className="flex h-full items-center justify-center text-sm text-[var(--app-fg-muted)]">
          {t.app.loading}
        </div>
      }
    >
      {children}
    </Suspense>
  )
}

function HomeRedirect() {
  const { t } = useI18n()
  const activeWorkspaceSlug = useAppStore((s) => s.activeWorkspaceSlug)
  const workspacesQuery = useQuery({
    queryKey: ['workspaces'],
    queryFn: ({ signal }) => listWorkspaces(signal),
  })

  if (workspacesQuery.isLoading) {
    return (
      <div className="flex h-full items-center justify-center text-sm text-[var(--app-fg-muted)]">
        {t.app.loading}
      </div>
    )
  }

  const workspaces = workspacesQuery.data?.workspaces ?? []
  const targetSlug =
    workspaces.find((w) => w.slug === activeWorkspaceSlug)?.slug ?? workspaces[0]?.slug

  if (targetSlug) {
    return <Navigate to={`/w/${encodeURIComponent(targetSlug)}/overview`} replace />
  }

  return <Navigate to="/doctor" replace />
}

export function AppRouter() {
  return (
    <Routes>
      <Route element={<AppShell />}>
        <Route index element={<HomeRedirect />} />
        <Route
          path="/doctor"
          element={
            <RouteSuspense>
              <DoctorPage />
            </RouteSuspense>
          }
        />
        <Route
          path="/w/:slug/overview"
          element={
            <RouteSuspense>
              <WorkspaceOverviewPage />
            </RouteSuspense>
          }
        />
        <Route
          path="/w/:slug/palette"
          element={
            <RouteSuspense>
              <PaletteLabPage />
            </RouteSuspense>
          }
        />
        <Route
          path="/w/:slug/palette/:paletteId"
          element={
            <RouteSuspense>
              <PaletteLabPage />
            </RouteSuspense>
          }
        />
        <Route
          path="/w/:slug/ui-chrome"
          element={
            <RouteSuspense>
              <UiChromeLabPage />
            </RouteSuspense>
          }
        />
        <Route
          path="/w/:slug/ui-chrome/:chromeId"
          element={
            <RouteSuspense>
              <UiChromeLabPage />
            </RouteSuspense>
          }
        />
        <Route
          path="/w/:slug/sprites"
          element={
            <RouteSuspense>
              <SpriteSandboxPage />
            </RouteSuspense>
          }
        />
        <Route
          path="/w/:slug/sprites/:spriteId"
          element={
            <RouteSuspense>
              <SpriteSandboxPage />
            </RouteSuspense>
          }
        />
        <Route
          path="/w/:slug/audio"
          element={
            <RouteSuspense>
              <AudioLabPage />
            </RouteSuspense>
          }
        />
        <Route
          path="/w/:slug/audio/:audioId"
          element={
            <RouteSuspense>
              <AudioLabPage />
            </RouteSuspense>
          }
        />
        <Route
          path="/w/:slug/portraits"
          element={
            <RouteSuspense>
              <PortraitLabPage />
            </RouteSuspense>
          }
        />
        <Route
          path="/w/:slug/portraits/:portraitId"
          element={
            <RouteSuspense>
              <PortraitLabPage />
            </RouteSuspense>
          }
        />
        <Route
          path="/w/:slug/media-qa"
          element={
            <RouteSuspense>
              <MediaQaPage />
            </RouteSuspense>
          }
        />
        <Route
          path="/w/:slug/media-qa/:id"
          element={
            <RouteSuspense>
              <MediaQaPage />
            </RouteSuspense>
          }
        />
        <Route
          path="/w/:slug/media-qa/:kind/:id"
          element={
            <RouteSuspense>
              <MediaQaPage />
            </RouteSuspense>
          }
        />
        <Route
          path="/w/:slug/tilesets"
          element={
            <RouteSuspense>
              <TilesetLabPage />
            </RouteSuspense>
          }
        />
        <Route
          path="/w/:slug/tilesets/:tilesetId"
          element={
            <RouteSuspense>
              <TilesetLabPage />
            </RouteSuspense>
          }
        />
        <Route
          path="/w/:slug/typography"
          element={
            <RouteSuspense>
              <TypographyLabPage />
            </RouteSuspense>
          }
        />
        <Route
          path="/w/:slug/typography/:typographyId"
          element={
            <RouteSuspense>
              <TypographyLabPage />
            </RouteSuspense>
          }
        />
        <Route
          path="/w/:slug/reviews"
          element={
            <RouteSuspense>
              <ReviewInboxPage />
            </RouteSuspense>
          }
        />
        <Route
          path="/w/:slug/pipeline"
          element={
            <RouteSuspense>
              <PipelineInspectorPage />
            </RouteSuspense>
          }
        />
        <Route
          path="/w/:slug/pipeline/:recipeId"
          element={
            <RouteSuspense>
              <PipelineInspectorPage />
            </RouteSuspense>
          }
        />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Route>
    </Routes>
  )
}
