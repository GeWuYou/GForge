import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import {
  AppCodeBlock,
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  ConfirmDialog,
  EmptyState,
  Tooltip,
} from '@gewuyou/gkit-ui'
import { CheckCircle2, Plug, Sparkles, Wrench } from 'lucide-react'
import { planDoctorFix, type DoctorFixPlan, type PluginInfo, type ToolProbe } from '@/api/client'
import { formatApiError } from '@/api/formatError'
import { useAppStore } from '@/app/store'
import { useI18n } from '@/locales'

export interface DoctorToolsSectionProps {
  tools: readonly ToolProbe[]
  plugins: readonly PluginInfo[]
  workspaceSlug?: string
}

export function DoctorToolsSection({ tools, plugins, workspaceSlug }: DoctorToolsSectionProps) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)
  const [fixPlan, setFixPlan] = useState<DoctorFixPlan | null>(null)
  const [confirmApplyOpen, setConfirmApplyOpen] = useState(false)

  const previewFixMutation = useMutation({
    mutationFn: () =>
      planDoctorFix({
        workspace: workspaceSlug || undefined,
        apply: false,
      }),
    onSuccess: (plan) => setFixPlan(plan),
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const applyFixMutation = useMutation({
    mutationFn: () =>
      planDoctorFix({
        workspace: workspaceSlug || undefined,
        apply: true,
      }),
    onSuccess: (plan) => {
      setFixPlan(plan)
      setConfirmApplyOpen(false)
      showToast('success', t.p1.doctorFixAppliedToast)
      void queryClient.invalidateQueries({ queryKey: ['doctor'] })
      void queryClient.invalidateQueries({ queryKey: ['daemon'] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const fixByName = new Map((fixPlan?.items ?? []).map((item) => [item.target.toLowerCase(), item]))

  return (
    <>
      <Card>
        <CardHeader className="flex-wrap">
          <div className="flex items-center gap-2">
            <Wrench className="h-4 w-4 text-[var(--app-primary)]" />
            <CardTitle as="h2">{t.doctor.toolsTitle}</CardTitle>
            <Badge variant="neutral">{tools.length}</Badge>
          </div>
          <div className="flex flex-wrap items-center gap-1.5">
            <Button
              size="sm"
              variant="secondary"
              disabled={previewFixMutation.isPending}
              onClick={() => previewFixMutation.mutate()}
            >
              <Sparkles className="h-3.5 w-3.5" />
              {previewFixMutation.isPending ? t.p1.doctorFixPreviewing : t.p1.doctorFixPreview}
            </Button>
            {fixPlan && fixPlan.autoFixCount > 0 ? (
              <Button
                size="sm"
                variant="default"
                disabled={applyFixMutation.isPending}
                onClick={() => setConfirmApplyOpen(true)}
              >
                <CheckCircle2 className="h-3.5 w-3.5" />
                {applyFixMutation.isPending ? t.p1.doctorFixApplying : t.p1.doctorFixApply}
              </Button>
            ) : null}
          </div>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
            {tools.map((tool) => {
              const plannedItem = fixByName.get(tool.name.toLowerCase())
              const remediationCmd = plannedItem?.installCommand || tool.notes
              return (
                <div
                  key={tool.name}
                  className="space-y-2 rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3"
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="font-mono text-sm font-semibold text-[var(--app-fg)]">
                      {tool.name}
                    </span>
                    <Badge variant={tool.status === 'available' ? 'success' : 'warning'}>
                      {tool.status === 'available'
                        ? t.doctor.toolsAvailable
                        : t.doctor.toolsMissing}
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
                      {remediationCmd ? (
                        <AppCodeBlock
                          code={remediationCmd}
                          scrollable
                          copyLabel={t.app.copy}
                          onCopied={() => showToast('success', t.app.copied)}
                        />
                      ) : (
                        <p className="text-[11px] text-[var(--app-fg-muted)]">
                          {t.p1.doctorFixNoPlan}
                        </p>
                      )}
                    </div>
                  ) : null}
                </div>
              )
            })}
          </div>

          {fixPlan ? (
            <div className="space-y-2 rounded-xl border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3 text-xs">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex flex-wrap items-center gap-1.5">
                  <Badge variant="info" className="font-mono">
                    {fixPlan.os}/{fixPlan.arch}
                  </Badge>
                  <Badge variant="success" className="font-mono">
                    {t.p1.doctorFixAutoLabel}: {fixPlan.autoFixCount}
                  </Badge>
                  <Badge variant="neutral" className="font-mono">
                    {t.p1.doctorFixManualLabel}: {fixPlan.manualCount}
                  </Badge>
                  {fixPlan.applied ? (
                    <Badge variant="primary" className="font-mono">
                      {t.p1.doctorFixAppliedBadge} ({fixPlan.appliedCount})
                    </Badge>
                  ) : null}
                </div>
              </div>
              <div className="space-y-2">
                {fixPlan.items.map((item) => (
                  <div
                    key={item.id}
                    className="space-y-1 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface)] p-2.5"
                  >
                    <div className="flex flex-wrap items-center justify-between gap-1.5">
                      <span className="font-mono font-semibold text-[var(--app-fg)]">
                        {item.target} · {item.action}
                      </span>
                      <Badge variant={item.safeAutoFix ? 'success' : 'warning'}>
                        {item.safeAutoFix ? t.p1.doctorFixAutoLabel : t.p1.doctorFixManualLabel}
                      </Badge>
                    </div>
                    {item.notes ? (
                      <p className="text-[11px] text-[var(--app-fg-muted)]">{item.notes}</p>
                    ) : null}
                    {item.installCommand ? (
                      <AppCodeBlock
                        code={item.installCommand}
                        scrollable
                        copyLabel={t.app.copy}
                        onCopied={() => showToast('success', t.app.copied)}
                      />
                    ) : null}
                  </div>
                ))}
              </div>
            </div>
          ) : null}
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

      <ConfirmDialog
        open={confirmApplyOpen}
        onOpenChange={setConfirmApplyOpen}
        title={t.p1.doctorFixConfirmTitle}
        description={t.p1.doctorFixConfirmDesc}
        confirmLabel={t.p1.doctorFixApply}
        cancelLabel={t.app.cancel}
        loading={applyFixMutation.isPending}
        onConfirm={() => applyFixMutation.mutate()}
      />
    </>
  )
}
