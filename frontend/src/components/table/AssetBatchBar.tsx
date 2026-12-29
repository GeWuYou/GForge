import { AppFloatingBatchBar } from '@gewuyou/gkit-ui'
import { Check, Copy, RefreshCw, RotateCcw, Tags, Terminal, X } from 'lucide-react'
import type { FeedbackStatus } from '@/api/client'
import { useI18n } from '@/locales'

export interface AssetBatchBarProps {
  selectedCount: number
  batchAuditing: boolean
  onApplyBatch: (status: FeedbackStatus) => void
  onOpenBatchTag: () => void
  onBatchReAudit: () => void
  onCopyExportCli: () => void
  onCopyAiCommand: () => void
  onClear: () => void
}

export function AssetBatchBar({
  selectedCount,
  batchAuditing,
  onApplyBatch,
  onOpenBatchTag,
  onBatchReAudit,
  onCopyExportCli,
  onCopyAiCommand,
  onClear,
}: AssetBatchBarProps) {
  const { t } = useI18n()

  return (
    <AppFloatingBatchBar
      visible={selectedCount > 0}
      selectionLabel={`${selectedCount} ${t.table.selectedCount}`}
      primaryAction={{
        label: t.table.batchApprove,
        onClick: () => onApplyBatch('approved'),
        icon: <Check className="h-3.5 w-3.5" />,
      }}
      secondaryActions={[
        {
          key: 'revise',
          label: t.table.batchRevise,
          onClick: () => onApplyBatch('revise'),
          variant: 'secondary',
          icon: <RotateCcw className="h-3.5 w-3.5" />,
        },
        {
          key: 'drop',
          label: t.table.batchDrop,
          onClick: () => onApplyBatch('dropped'),
          variant: 'ghost',
          icon: <X className="h-3.5 w-3.5" />,
        },
        {
          key: 'batch-tag',
          label: t.wave3.batchTagButton,
          onClick: onOpenBatchTag,
          variant: 'secondary',
          icon: <Tags className="h-3.5 w-3.5" />,
        },
        {
          key: 're-audit',
          label: batchAuditing ? t.wave3.batchReAuditRunning : t.wave3.batchReAuditButton,
          onClick: onBatchReAudit,
          variant: 'outline',
          disabled: batchAuditing,
          icon: <RefreshCw className="h-3.5 w-3.5" />,
        },
        {
          key: 'export-cli',
          label: t.wave3.batchCopyExportCli,
          onClick: onCopyExportCli,
          variant: 'outline',
          icon: <Terminal className="h-3.5 w-3.5" />,
        },
        {
          key: 'copy-ai',
          label: t.table.copyAiCommand,
          onClick: onCopyAiCommand,
          variant: 'outline',
          icon: <Copy className="h-3.5 w-3.5" />,
        },
      ]}
      onClear={onClear}
      clearLabel={t.table.clearSelection}
    />
  )
}
