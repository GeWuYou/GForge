import { Navigate, Route, Routes } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { listWorkspaces } from '@/api/client'
import { useI18n } from '@/locales'
import { AudioLabPage } from '@/modules/audio/AudioLabPage'
import { DoctorPage } from '@/modules/doctor/DoctorPage'
import { MediaQaPage } from '@/modules/mediaqa/MediaQaPage'
import { WorkspaceOverviewPage } from '@/modules/overview/WorkspaceOverviewPage'
import { PaletteLabPage } from '@/modules/palette/PaletteLabPage'
import { PortraitLabPage } from '@/modules/portrait/PortraitLabPage'
import { ReviewInboxPage } from '@/modules/reviews/ReviewInboxPage'
import { SpriteSandboxPage } from '@/modules/sprite/SpriteSandboxPage'
import { TilesetLabPage } from '@/modules/tileset/TilesetLabPage'
import { TypographyLabPage } from '@/modules/typography/TypographyLabPage'
import { UiChromeLabPage } from '@/modules/uichrome/UiChromeLabPage'
import { AppShell } from './AppShell'
import { useAppStore } from './store'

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
        <Route path="/doctor" element={<DoctorPage />} />
        <Route path="/w/:slug/overview" element={<WorkspaceOverviewPage />} />
        <Route path="/w/:slug/palette" element={<PaletteLabPage />} />
        <Route path="/w/:slug/palette/:paletteId" element={<PaletteLabPage />} />
        <Route path="/w/:slug/ui-chrome" element={<UiChromeLabPage />} />
        <Route path="/w/:slug/ui-chrome/:chromeId" element={<UiChromeLabPage />} />
        <Route path="/w/:slug/sprites" element={<SpriteSandboxPage />} />
        <Route path="/w/:slug/sprites/:spriteId" element={<SpriteSandboxPage />} />
        <Route path="/w/:slug/audio" element={<AudioLabPage />} />
        <Route path="/w/:slug/audio/:audioId" element={<AudioLabPage />} />
        <Route path="/w/:slug/portraits" element={<PortraitLabPage />} />
        <Route path="/w/:slug/portraits/:portraitId" element={<PortraitLabPage />} />
        <Route path="/w/:slug/media-qa" element={<MediaQaPage />} />
        <Route path="/w/:slug/media-qa/:id" element={<MediaQaPage />} />
        <Route path="/w/:slug/media-qa/:kind/:id" element={<MediaQaPage />} />
        <Route path="/w/:slug/tilesets" element={<TilesetLabPage />} />
        <Route path="/w/:slug/tilesets/:tilesetId" element={<TilesetLabPage />} />
        <Route path="/w/:slug/typography" element={<TypographyLabPage />} />
        <Route path="/w/:slug/typography/:typographyId" element={<TypographyLabPage />} />
        <Route path="/w/:slug/reviews" element={<ReviewInboxPage />} />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Route>
    </Routes>
  )
}
