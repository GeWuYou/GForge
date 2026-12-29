import {
  AppCodeBlock,
  Badge,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  EmptyState,
  Tooltip,
} from '@gewuyou/gkit-ui'
import { Plug, Wrench } from 'lucide-react'
import type { PluginInfo, ToolProbe } from '@/api/client'
import { useAppStore } from '@/app/store'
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
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <Wrench className="h-4 w-4 text-[var(--app-primary)]" />
            <CardTitle as="h2">{t.doctor.toolsTitle}</CardTitle>
          </div>
          <Badge variant="neutral">{tools.length}</Badge>
        </CardHeader>
        <CardContent>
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
                  <Badge variant={tool.status === 'available' ? 'success' : 'warning'}>
                    {tool.status === 'available' ? t.doctor.toolsAvailable : t.doctor.toolsMissing}
                  </Badge>
                </div>
                <div className="flex flex-wrap items-center gap-1.5">
                  <Badge variant="neutral">{tool.license}</Badge>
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
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <Plug className="h-4 w-4 text-[var(--app-primary)]" />
            <CardTitle as="h2">{t.doctor.pluginsTitle}</CardTitle>
          </div>
          <Badge variant="neutral">{plugins.length}</Badge>
        </CardHeader>
        <CardContent>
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
                      <Badge variant="primary">{plugin.version}</Badge>
                      <Badge variant="neutral">{plugin.license}</Badge>
                    </div>
                  </div>
                  <p className="mt-1 text-xs text-[var(--app-fg-muted)]">{plugin.description}</p>
                  <div className="mt-2 flex flex-wrap gap-1.5">
                    {plugin.commands.map((cmd) => (
                      <Badge key={cmd.name} variant="info" className="font-mono">
                        {cmd.name}
                      </Badge>
                    ))}
                    {plugin.mcpTools?.map((tool) => (
                      <Badge key={tool.name} variant="neutral" className="font-mono">
                        mcp:{tool.name}
                      </Badge>
                    ))}
                  </div>
                </div>
              ))}
            </div>
          )}
        </CardContent>
      </Card>
    </>
  )
}
