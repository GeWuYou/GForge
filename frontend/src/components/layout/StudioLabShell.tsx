import { useEffect, useRef, useState, type ComponentType, type ReactNode } from 'react'
import {
  AppHorizontalScroll,
  AppScrollArea,
  AppSkeletonSection,
  AppSplitWorkbenchShell,
  Button,
  Card,
  CardContent,
  Skeleton,
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
  Tooltip,
  cn,
  useMediaQuery,
  type SplitWorkbenchHeaderControls,
} from '@gewuyou/gkit-ui'
import {
  ChevronDown,
  ChevronRight,
  List,
  Maximize2,
  Minimize2,
  PanelLeft,
  PanelRight,
} from 'lucide-react'
import { useAppStore } from '@/app/store'
import { useI18n } from '@/locales'

export interface StudioLabTab {
  value: string
  label: string
  content: ReactNode
}

export interface StudioLabShellProps {
  title: string
  icon: ComponentType<{ className?: string }>
  headerControls?: ReactNode
  headerActions?: ReactNode
  errorBanner?: ReactNode
  isLoading?: boolean
  isEmpty: boolean
  emptyState: ReactNode
  /** Optional mobile/compact selector strip shown above the stage (e.g. Palette Lab). */
  compactHeaderStrip?: ReactNode
  sidebar: ReactNode
  stage: ReactNode
  toolbar?: ReactNode
  storageKey?: string
  mobileTabs?: readonly StudioLabTab[]
  mobileTabValue?: string
  onMobileTabChange?: (next: string) => void
  compactTabs?: readonly StudioLabTab[]
  compactTabValue?: string
  onCompactTabChange?: (next: string) => void
  wideTabs?: readonly StudioLabTab[]
  wideTabValue?: string
  onWideTabChange?: (next: string) => void
  wideInspector?: ReactNode
}

/**
 * StudioLabShell v2 built on GKit `AppSplitWorkbenchShell` + `ResizableSplitPane`.
 * Defaults to a spacious `>= 70%` center canvas stage with collapsible/resizable rails,
 * `\` Zen mode toggle, `mainElement="div"` (avoiding nested `<main>` landmarks), and centered
 * empty/loading states.
 */
export function StudioLabShell({
  title,
  icon: Icon,
  headerControls,
  headerActions,
  errorBanner,
  isLoading = false,
  isEmpty,
  emptyState,
  compactHeaderStrip,
  sidebar,
  stage,
  toolbar,
  storageKey = 'gforge.studio-split',
  mobileTabs,
  mobileTabValue,
  onMobileTabChange,
  compactTabs,
  compactTabValue,
  onCompactTabChange,
  wideTabs,
  wideTabValue,
  onWideTabChange,
  wideInspector,
}: StudioLabShellProps) {
  const { t } = useI18n()
  const isLg = useMediaQuery('(min-width: 1024px)', true)
  const is2xl = useMediaQuery('(min-width: 1440px)', true)
  const zenMode = useAppStore((s) => s.zenMode)
  const setZenMode = useAppStore((s) => s.setZenMode)
  const [mobileSidebarOpen, setMobileSidebarOpen] = useState(false)
  const [leftOpen, setLeftOpen] = useState(is2xl)
  const [rightOpen, setRightOpen] = useState(true)
  const prevIs2xlRef = useRef(is2xl)
  const mobileSidebarLabel = compactTabs?.[0]?.label ?? title

  useEffect(() => {
    if (prevIs2xlRef.current !== is2xl) {
      prevIs2xlRef.current = is2xl
      setLeftOpen(is2xl)
    }
  }, [is2xl])

  const renderTopBar = (controls?: SplitWorkbenchHeaderControls) => (
    <div className="flex shrink-0 flex-wrap items-center justify-between gap-2.5 border-b border-[var(--app-border)] bg-[var(--app-surface)] px-3 py-2.5 sm:px-5">
      <div className="flex min-w-0 flex-wrap items-center gap-2.5">
        {controls ? (
          <Tooltip content={t.p1.toggleLeftRail} side="bottom">
            <Button
              size="iconSm"
              variant={controls.leftOpen ? 'secondary' : 'ghost'}
              onClick={controls.toggleLeft}
              aria-pressed={controls.leftOpen}
              aria-label={t.p1.toggleLeftRail}
            >
              <PanelLeft className="h-3.5 w-3.5" aria-hidden="true" />
            </Button>
          </Tooltip>
        ) : null}
        <span className="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border border-[var(--app-primary-border)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]">
          <Icon className="h-4 w-4" aria-hidden="true" />
        </span>
        <h1 className="truncate text-sm font-semibold tracking-tight text-[var(--app-fg)] sm:text-base">
          {title}
        </h1>
        {headerControls ? <div className="min-w-0 max-w-full">{headerControls}</div> : null}
      </div>
      <div className="flex min-w-0 flex-wrap items-center gap-2">
        {headerActions}
        {controls ? (
          <>
            <Tooltip content={t.p1.zenModeHint} side="bottom">
              <Button
                size="sm"
                variant={controls.zen ? 'default' : 'ghost'}
                onClick={controls.toggleZen}
                aria-pressed={controls.zen}
                aria-label={t.p1.zenMode}
              >
                {controls.zen ? (
                  <Minimize2 className="h-3.5 w-3.5" />
                ) : (
                  <Maximize2 className="h-3.5 w-3.5" />
                )}
                <span className="hidden xl:inline">{t.p1.zenMode}</span>
              </Button>
            </Tooltip>
            <Tooltip content={t.p1.toggleRightRail} side="bottom">
              <Button
                size="iconSm"
                variant={controls.rightOpen ? 'secondary' : 'ghost'}
                onClick={controls.toggleRight}
                aria-pressed={controls.rightOpen}
                aria-label={t.p1.toggleRightRail}
              >
                <PanelRight className="h-3.5 w-3.5" aria-hidden="true" />
              </Button>
            </Tooltip>
          </>
        ) : null}
      </div>
    </div>
  )

  if (isLoading && isEmpty) {
    return (
      <div className="flex h-full w-full min-w-0 flex-col overflow-hidden bg-[var(--app-bg)]">
        {renderTopBar()}
        <AppScrollArea className="min-h-0 flex-1">
          <div className="mx-auto w-full max-w-3xl space-y-4 p-4 sm:p-8">
            {errorBanner}
            <AppSkeletonSection className="space-y-4" minHeight="16rem">
              <Skeleton className="h-10 w-56" />
              <Skeleton className="h-48 w-full rounded-xl" />
              <div className="grid grid-cols-2 gap-3">
                <Skeleton className="h-24 w-full rounded-xl" />
                <Skeleton className="h-24 w-full rounded-xl" />
              </div>
            </AppSkeletonSection>
          </div>
        </AppScrollArea>
      </div>
    )
  }

  if (isEmpty) {
    return (
      <div className="flex h-full w-full min-w-0 flex-col overflow-hidden bg-[var(--app-bg)]">
        {renderTopBar()}
        <AppScrollArea className="min-h-0 flex-1">
          <div className="mx-auto w-full max-w-3xl space-y-4 p-4 sm:p-8">
            {errorBanner}
            {emptyState}
          </div>
        </AppScrollArea>
      </div>
    )
  }

  const gridColsClass = (count: number) =>
    count >= 4 ? 'grid-cols-4' : count === 3 ? 'grid-cols-3' : 'grid-cols-2'

  // Mobile / Tablet (< 1024px)
  if (!isLg) {
    return (
      <div className="flex h-full w-full min-w-0 flex-col overflow-hidden bg-[var(--app-bg)]">
        {renderTopBar()}
        <AppScrollArea className="min-h-0 flex-1">
          <div className="min-w-0 space-y-4 p-3 sm:p-4">
            {errorBanner}
            {compactHeaderStrip ?? (
              <Card>
                <button
                  type="button"
                  data-action-layout="block"
                  aria-expanded={mobileSidebarOpen}
                  onClick={() => setMobileSidebarOpen((prev) => !prev)}
                  className="flex w-full cursor-pointer items-center justify-between gap-2 px-3 py-2.5 text-left text-xs font-semibold text-[var(--app-fg)] transition-colors hover:bg-[var(--app-surface-muted)]"
                >
                  <span className="inline-flex min-w-0 items-center gap-2">
                    <List
                      className="h-3.5 w-3.5 shrink-0 text-[var(--app-primary)]"
                      aria-hidden="true"
                    />
                    <span className="truncate">{mobileSidebarLabel}</span>
                  </span>
                  {mobileSidebarOpen ? (
                    <ChevronDown
                      className="h-4 w-4 shrink-0 text-[var(--app-fg-muted)]"
                      aria-hidden="true"
                    />
                  ) : (
                    <ChevronRight
                      className="h-4 w-4 shrink-0 text-[var(--app-fg-muted)]"
                      aria-hidden="true"
                    />
                  )}
                </button>
                {mobileSidebarOpen ? (
                  <CardContent className="border-t border-[var(--app-border)] p-3">
                    {sidebar}
                  </CardContent>
                ) : null}
              </Card>
            )}
            {toolbar}
            {stage}
            {mobileTabs && mobileTabs.length > 0 && mobileTabValue && onMobileTabChange ? (
              <Tabs value={mobileTabValue} onValueChange={onMobileTabChange} className="space-y-3">
                <AppHorizontalScroll>
                  <TabsList className="w-max min-w-full">
                    {mobileTabs.map((tab) => (
                      <TabsTrigger key={tab.value} value={tab.value}>
                        {tab.label}
                      </TabsTrigger>
                    ))}
                  </TabsList>
                </AppHorizontalScroll>
                {mobileTabs.map((tab) => (
                  <TabsContent key={tab.value} value={tab.value}>
                    {tab.content}
                  </TabsContent>
                ))}
              </Tabs>
            ) : null}
          </div>
        </AppScrollArea>
      </div>
    )
  }

  const activeRightTabs = is2xl ? wideTabs : compactTabs
  const activeRightTabValue = is2xl ? wideTabValue : compactTabValue
  const handleRightTabChange = is2xl ? onWideTabChange : onCompactTabChange

  const rightInspectorNode = (
    <AppScrollArea className="h-full min-w-0 bg-[var(--app-surface)]">
      <div className="min-w-0 space-y-4 p-3.5">
        {toolbar}
        {activeRightTabs &&
        activeRightTabs.length > 0 &&
        activeRightTabValue &&
        handleRightTabChange ? (
          <Tabs
            value={activeRightTabValue}
            onValueChange={handleRightTabChange}
            className="space-y-3"
          >
            <TabsList className={cn('grid w-full', gridColsClass(activeRightTabs.length))}>
              {activeRightTabs.map((tab) => (
                <TabsTrigger key={tab.value} value={tab.value}>
                  {tab.label}
                </TabsTrigger>
              ))}
            </TabsList>
            {activeRightTabs.map((tab) => (
              <TabsContent key={tab.value} value={tab.value} className="space-y-4">
                {tab.content}
              </TabsContent>
            ))}
          </Tabs>
        ) : (
          wideInspector
        )}
      </div>
    </AppScrollArea>
  )

  return (
    <AppSplitWorkbenchShell
      mainElement="div"
      renderHeader={renderTopBar}
      zenMode={zenMode}
      onZenModeChange={setZenMode}
      storageKey={storageKey}
      defaultLeftSize={220}
      minLeftSize={180}
      maxLeftSize={320}
      defaultRightSize={320}
      minRightSize={260}
      maxRightSize={440}
      leftOpen={leftOpen}
      onLeftOpenChange={setLeftOpen}
      rightOpen={rightOpen}
      onRightOpenChange={setRightOpen}
      leftRail={
        <AppScrollArea className="h-full min-w-0 bg-[var(--app-surface)]">
          <div className="min-w-0 p-3.5">{sidebar}</div>
        </AppScrollArea>
      }
      rightInspector={rightInspectorNode}
      stageClassName="bg-[var(--app-bg)]"
      className="h-full w-full min-w-0"
    >
      <AppScrollArea className="h-full min-w-0 bg-[var(--app-bg)]">
        <div className="min-w-0 space-y-4 p-4">
          {errorBanner}
          {!is2xl ? compactHeaderStrip : null}
          {stage}
        </div>
      </AppScrollArea>
    </AppSplitWorkbenchShell>
  )
}
