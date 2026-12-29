import {
  auditAudioPack,
  auditPalette,
  auditPortrait,
  auditSprite,
  auditTileset,
  auditTypography,
  auditUiChrome,
  runWorkspaceCi,
} from '@/api/client'
import type { AssetTableRow } from './tableUtils'

function cliDomainSubcommand(domain: AssetTableRow['domain']): string {
  switch (domain) {
    case 'uichrome':
      return 'ui-chrome'
    case 'mediaqa':
      return 'media-qa'
    default:
      return domain
  }
}

export function buildBatchExportCliCommand(
  workspaceSlug: string,
  rows: readonly AssetTableRow[],
): string {
  if (rows.length === 0) {
    return `gforge build run --workspace ${workspaceSlug}`
  }
  return rows
    .map(
      (row) =>
        `gforge ${cliDomainSubcommand(row.domain)} export --workspace ${workspaceSlug} --id ${row.targetId}`,
    )
    .join(' && \\\n')
}

export async function runBatchReAudit(
  workspaceSlug: string,
  rows: readonly AssetTableRow[],
): Promise<{ succeeded: number; failed: number }> {
  let succeeded = 0
  let failed = 0
  let ranCiFallback = false

  for (const row of rows) {
    try {
      if (
        row.origin === 'observed' ||
        row.origin === 'staged' ||
        row.origin?.startsWith('staged:') ||
        row.domain === 'mediaqa'
      ) {
        if (!ranCiFallback) {
          await runWorkspaceCi(workspaceSlug, {})
          ranCiFallback = true
        }
        succeeded += 1
        continue
      }
      switch (row.domain) {
        case 'palette':
          await auditPalette(workspaceSlug, row.targetId)
          break
        case 'uichrome':
          await auditUiChrome(workspaceSlug, row.targetId)
          break
        case 'sprite':
          await auditSprite(workspaceSlug, row.targetId, {})
          break
        case 'audio':
          await auditAudioPack(workspaceSlug, row.targetId)
          break
        case 'portrait':
          await auditPortrait(workspaceSlug, row.targetId)
          break
        case 'tileset':
          await auditTileset(workspaceSlug, row.targetId)
          break
        case 'typography':
          await auditTypography(workspaceSlug, row.targetId)
          break
      }
      succeeded += 1
    } catch {
      failed += 1
    }
  }
  return { succeeded, failed }
}
