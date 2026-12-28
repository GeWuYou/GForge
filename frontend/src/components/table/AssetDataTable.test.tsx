import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { AssetDataTable } from './AssetDataTable'
import type { AssetTableRow } from './tableUtils'

const SAMPLE_ROWS: AssetTableRow[] = [
  {
    rowKey: 'sprite:hero_idle',
    domain: 'sprite',
    targetId: 'hero_idle',
    name: 'Hero Idle',
    relPath: 'assets/sprites/hero_idle.png',
    kind: 'sprite',
    status: 'pending',
    notes: '',
    auditPassed: true,
    failCount: 0,
    gitStatus: 'modified',
    previewUrl: '/api/v1/workspaces/demo/blobs/abc',
    mimeType: 'image/png',
  },
  {
    rowKey: 'audio:hit_sword',
    domain: 'audio',
    targetId: 'hit_sword',
    name: 'Hit Sword',
    relPath: 'assets/audio/hit_sword.wav',
    kind: 'sfx',
    status: 'revise',
    notes: 'Too loud',
    auditPassed: false,
    failCount: 2,
    gitStatus: 'clean',
    previewUrl: '/api/v1/workspaces/demo/blobs/def',
    mimeType: 'audio/wav',
  },
]

describe('AssetDataTable', () => {
  it('filters by search query and supports keyboard approve + batch verdicts', () => {
    const onUpdateRow = vi.fn()
    const onBatchUpdate = vi.fn()

    render(
      <AssetDataTable
        workspaceSlug="demo"
        rows={SAMPLE_ROWS}
        showDomainFilter
        onUpdateRow={onUpdateRow}
        onBatchUpdate={onBatchUpdate}
      />,
    )

    expect(screen.getByText('Hero Idle')).toBeInTheDocument()
    expect(screen.getByText('Hit Sword')).toBeInTheDocument()

    // Keyboard shortcut 'a' approves active row (index 0 = Hero Idle)
    fireEvent.keyDown(window, { key: 'a' })
    expect(onUpdateRow).toHaveBeenCalledWith(SAMPLE_ROWS[0], 'approved', '')

    // Select all and batch revise
    fireEvent.click(screen.getByLabelText('Select all'))
    fireEvent.click(screen.getByRole('button', { name: /Batch Revise|批量返修/i }))
    expect(onBatchUpdate).toHaveBeenCalledWith(SAMPLE_ROWS, 'revise')

    // Search narrows rows
    const input = screen.getByPlaceholderText(/Filter by name|按名称/i)
    fireEvent.change(input, { target: { value: 'sword' } })
    expect(screen.queryByText('Hero Idle')).not.toBeInTheDocument()
    expect(screen.getByText('Hit Sword')).toBeInTheDocument()
  })
})
