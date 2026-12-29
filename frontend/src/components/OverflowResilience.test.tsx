import { render, screen } from '@testing-library/react'
import { WorkbenchProviders } from '@gewuyou/gkit-ui'
import { describe, expect, it } from 'vitest'
import { StorageStatusCard } from './StorageStatusCard'
import { AssetKindCell } from './table/AssetTableRowItem'
import type { AssetTableRow } from './table/tableUtils'

describe('GForge overflow & badge truncation resilience', () => {
  it('renders AssetKindCell with native Badge truncate span and bounded wrapper', () => {
    const row = {
      rowKey: 'sprite:hero',
      workspaceSlug: 'demo',
      domain: 'sprite',
      targetId: 'hero',
      name: 'hero_super_long_character_asset_name',
      kind: 'very_long_custom_asset_kind_identifier',
      relPath: 'assets/sprites/hero.png',
      status: 'pending',
      notes: '',
      auditPassed: true,
      failCount: 0,
      origin: 'managed',
    } as AssetTableRow

    render(
      <WorkbenchProviders locale="en" toast={false} confirmDialog={false} shortcuts={false}>
        <AssetKindCell row={row} />
      </WorkbenchProviders>,
    )

    const textNode = screen.getByText('very_long_custom_asset_kind_identifier')
    expect(textNode.tagName).toBe('SPAN')
    expect(textNode.className).toContain('truncate')
    const badgeEl = textNode.closest('[data-slot="badge"]')!
    expect(badgeEl.className).toContain('overflow-hidden')
  })

  it('bounds StorageStatusCard grid children with min-w-0 and truncates long store URIs', () => {
    const longUri = 's3://very-long-bucket-name-for-assets/org/team/workspace/previews/v2'
    render(
      <WorkbenchProviders locale="en" toast={false} confirmDialog={false} shortcuts={false}>
        <StorageStatusCard
          workspaceName="very-long-workspace-display-name"
          reviewStoreUri={longUri}
          previewStoreUri={longUri}
        />
      </WorkbenchProviders>,
    )

    const uriNodes = screen.getAllByText(longUri)
    expect(uriNodes).toHaveLength(2)
    for (const node of uriNodes) {
      expect(node.className).toContain('truncate')
      expect(node.parentElement?.className).toContain('min-w-0')
    }
  })
})
