import { AppCodeBlock, EmptyState, Tooltip } from '@gewuyou/gkit-ui'
import { Plug, Wrench } from 'lucide-react'
import type { PluginInfo, ToolProbe } from '@/api/client'
import { useAppStore } from '@/app/store'
import { AppBadge } from '@/components/AppBadge'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { useI18n } from '@/locales'

const TOOL_REMEDIATION: Record<string, string> = {
  godot: 'curl -LO https://github.com/godotengine/godot/releases/latest && chmod +x godot',
  ffmpeg: 'sudo apt-get install -y ffmpeg || brew install ffmpeg',
  ffprobe: 'sudo apt-get install -y ffmpeg || brew install ffmpeg',
  aseprite: 'brew install --cask aseprite # or build from https://github.com/aseprite/aseprite',
  blender: 'sudo apt-get install -y blender || brew install --cask blender',
  resvg: 'cargo install resvg',
  python3: 'sudo apt-get install -y python3 || brew install python3',
  dotnet: 'curl -sSL https://dot.net/v1/dotnet-install.sh | bash',
}

function getToolRemediation(name: string, notes?: string): string {
  const key = name.toLowerCase()
  return TOOL_REMEDIATION[key] ?? notes ?? `which ${name}`
}

export interface DoctorToolsSectionProps {
  tools: readonly ToolProbe[]
  plugins: readonly PluginInfo[]
}

export function DoctorToolsSection({ tools, plugins }: DoctorToolsSectionProps) {
  const { t } = useI18n()
  const showToast = useAppStore((s) => s.showToast)

  return (
    <>
      <AppCard>
        <AppCardHeader>
          <div className="flex items-center gap-2">
            <Wrench className="h-4 w-4 text-[var(--app-primary)]" />
            <AppCardTitle as="h2">{t.doctor.toolsTitle}</AppCardTitle>
          </div>
          <AppBadge tone="neutral">{tools.length}</AppBadge>
        </AppCardHeader>
        <AppCardContent>
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
            {tools.map((tool) => (
              <div
                key={tool.name}
                className="space-y-2 rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3"
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="font-mono text-sm font-semibold text-[var(--app-fg)]">
                    {tool.name}
                  </span>
                  <AppBadge tone={tool.status === 'available' ? 'success' : 'warning'}>
                    {tool.status === 'available' ? t.doctor.toolsAvailable : t.doctor.toolsMissing}
                  </AppBadge>
                </div>
                <div className="flex flex-wrap items-center gap-1.5">
                  <AppBadge tone="neutral">{tool.license}</AppBadge>
                  {tool.version ? (
                    <span className="truncate font-mono text-xs text-[var(--app-fg-muted)]">
                      {tool.version}
                    </span>
                  ) : null}
                </div>
                {tool.path ? (
                  <Tooltip content={tool.path} side="bottom">
                    <div className="truncate font-mono text-[11px] text-[var(--app-fg-faint)]">
                      {tool.path}
                    </div>
                  </Tooltip>
                ) : tool.status === 'missing' ? (
                  <div className="space-y-1 pt-1">
                    <div className="text-[10px] font-medium text-[var(--app-fg-faint)]">
                      {t.p1.doctorRemediation}
                    </div>
                    <AppCodeBlock
                      code={getToolRemediation(tool.name, tool.notes)}
                      scrollable
                      copyLabel={t.app.copy}
                      onCopied={() => showToast('success', t.app.copied)}
                    />
                  </div>
                ) : null}
              </div>
            ))}
          </div>
        </AppCardContent>
      </AppCard>

      <AppCard>
        <AppCardHeader>
          <div className="flex items-center gap-2">
            <Plug className="h-4 w-4 text-[var(--app-primary)]" />
            <AppCardTitle as="h2">{t.doctor.pluginsTitle}</AppCardTitle>
          </div>
          <AppBadge tone="neutral">{plugins.length}</AppBadge>
        </AppCardHeader>
        <AppCardContent>
          {plugins.length === 0 ? (
            <EmptyState minimal title={t.doctor.pluginsEmpty} />
          ) : (
            <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
              {plugins.map((plugin) => (
                <div
                  key={plugin.name}
                  className="rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3"
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="font-mono text-sm font-semibold text-[var(--app-fg)]">
                      {plugin.name}
                    </span>
                    <div className="flex items-center gap-1.5">
                      <AppBadge tone="primary">{plugin.version}</AppBadge>
                      <AppBadge tone="neutral">{plugin.license}</AppBadge>
                    </div>
                  </div>
                  <p className="mt-1 text-xs text-[var(--app-fg-muted)]">{plugin.description}</p>
                  <div className="mt-2 flex flex-wrap gap-1.5">
                    {plugin.commands.map((cmd) => (
                      <AppBadge key={cmd.name} tone="info" className="font-mono">
                        {cmd.name}
                      </AppBadge>
                    ))}
                    {plugin.mcpTools?.map((tool) => (
                      <AppBadge key={tool.name} tone="neutral" className="font-mono">
                        mcp:{tool.name}
                      </AppBadge>
                    ))}
                  </div>
                </div>
              ))}
            </div>
          )}
        </AppCardContent>
      </AppCard>
    </>
  )
}
