import { Suspense, lazy, type ReactNode } from 'react'
import { Navigate, Route, Routes } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { listWorkspaces } from '@/api/client'
import { useI18n } from '@/locales'
import { AppShell } from './AppShell'
import { useAppStore } from './store'

const DoctorPage = lazy(() =>
  import('@/modules/doctor/DoctorPage').then((m) => ({ default: m.DoctorPage })),
)
const WorkspaceOverviewPage = lazy(() =>
  import('@/modules/overview/WorkspaceOverviewPage').then((m) => ({
    default: m.WorkspaceOverviewPage,
  })),
)
const PaletteLabPage = lazy(() =>
  import('@/modules/palette/PaletteLabPage').then((m) => ({ default: m.PaletteLabPage })),
)
const UiChromeLabPage = lazy(() =>
  import('@/modules/uichrome/UiChromeLabPage').then((m) => ({ default: m.UiChromeLabPage })),
)
const SpriteSandboxPage = lazy(() =>
  import('@/modules/sprite/SpriteSandboxPage').then((m) => ({ default: m.SpriteSandboxPage })),
)
const AudioLabPage = lazy(() =>
  import('@/modules/audio/AudioLabPage').then((m) => ({ default: m.AudioLabPage })),
)
const PortraitLabPage = lazy(() =>
  import('@/modules/portrait/PortraitLabPage').then((m) => ({ default: m.PortraitLabPage })),
)
const MediaQaPage = lazy(() =>
  import('@/modules/mediaqa/MediaQaPage').then((m) => ({ default: m.MediaQaPage })),
)
const TilesetLabPage = lazy(() =>
  import('@/modules/tileset/TilesetLabPage').then((m) => ({ default: m.TilesetLabPage })),
)
const TypographyLabPage = lazy(() =>
  import('@/modules/typography/TypographyLabPage').then((m) => ({ default: m.TypographyLabPage })),
)
const ReviewInboxPage = lazy(() =>
  import('@/modules/reviews/ReviewInboxPage').then((m) => ({ default: m.ReviewInboxPage })),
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
        <Route path="*" element={<Navigate to="/" replace />} />
      </Route>
    </Routes>
  )
}
