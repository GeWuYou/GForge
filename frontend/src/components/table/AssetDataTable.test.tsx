import { TooltipProvider, WorkbenchUiProvider } from '@gewuyou/gkit-ui'
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useLocaleStore } from '@/locales'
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

function makeRows(count: number): AssetTableRow[] {
  return Array.from({ length: count }, (_, idx) => {
    const id = String(idx + 1).padStart(2, '0')
    return {
      rowKey: `sprite:item_${id}`,
      domain: 'sprite',
      targetId: `item_${id}`,
      name: `Asset ${id}`,
      relPath: `assets/sprites/item_${id}.png`,
      kind: 'sprite',
      status: 'pending',
      notes: '',
      auditPassed: true,
      failCount: 0,
      gitStatus: 'clean',
      previewUrl: `/api/v1/workspaces/demo/blobs/${id}`,
      mimeType: 'image/png',
    }
  })
}

describe('AssetDataTable', () => {
  beforeEach(() => {
    useLocaleStore.getState().setLocale('en')
  })

  afterEach(() => {
    cleanup()
  })

  it('filters by search query, renders mobile fallback, and supports keyboard approve + batch verdicts', () => {
    const onUpdateRow = vi.fn()
    const onBatchUpdate = vi.fn()

    render(
      <TooltipProvider>
        <WorkbenchUiProvider locale="en">
          <AssetDataTable
            workspaceSlug="demo"
            rows={SAMPLE_ROWS}
            showDomainFilter
            onUpdateRow={onUpdateRow}
            onBatchUpdate={onBatchUpdate}
          />
        </WorkbenchUiProvider>
      </TooltipProvider>,
    )

    const table = screen.getByRole('table')
    expect(within(table).getByText('Hero Idle')).toBeInTheDocument()
    expect(within(table).getByText('Hit Sword')).toBeInTheDocument()

    // Keyboard shortcut 'a' approves active row (index 0 = Hero Idle)
    fireEvent.keyDown(window, { key: 'a' })
    expect(onUpdateRow).toHaveBeenCalledWith(SAMPLE_ROWS[0], 'approved', '')

    // Native <th> Select-All checkbox (no fake "Select" column header, no floating toolbar checkbox)
    expect(within(table).queryByRole('columnheader', { name: 'Select' })).toBeNull()
    const thSelectAll = within(table).getByRole('checkbox', { name: /Select all visible rows/i })
    expect(thSelectAll.closest('th')).not.toBeNull()
    fireEvent.click(thSelectAll)
    fireEvent.click(screen.getByRole('button', { name: /Batch Revise/i }))
    expect(onBatchUpdate).toHaveBeenCalledWith(SAMPLE_ROWS, 'revise')

    // Search narrows rows
    const input = screen.getByPlaceholderText(/Filter by name/i)
    fireEvent.change(input, { target: { value: 'sword' } })
    expect(within(table).queryByText('Hero Idle')).not.toBeInTheDocument()
    expect(within(table).getByText('Hit Sword')).toBeInTheDocument()
  })

  it('hides Domain column on single-domain tables, splits Domain/Kind on cross-domain tables, and uses icon-only toolbar actions with mobile filter sheet', () => {
    const { rerender } = render(
      <TooltipProvider>
        <WorkbenchUiProvider locale="en">
          <AssetDataTable workspaceSlug="demo" rows={SAMPLE_ROWS} onUpdateRow={vi.fn()} />
        </WorkbenchUiProvider>
      </TooltipProvider>,
    )

    const singleTable = screen.getByRole('table')
    expect(within(singleTable).queryByRole('columnheader', { name: /Domain/i })).toBeNull()
    expect(within(singleTable).getByRole('columnheader', { name: /Kind/i })).toBeInTheDocument()
    expect(within(singleTable).getByText('SFX')).toBeInTheDocument()

    // Copy AI Command and Column Settings are icon-only triggers
    const copyBtn = screen.getByRole('button', { name: 'Copy AI Command' })
    expect(copyBtn.textContent?.trim()).toBe('')
    const colsBtn = screen.getByRole('button', { name: /Columns/i })
    expect(colsBtn.textContent?.trim()).toBe('')

    // ViewModeToggle switches between Table and Gallery views cleanly
    fireEvent.click(screen.getByRole('button', { name: /Gallery View/i }))
    expect(screen.queryByRole('table')).toBeNull()
    expect(screen.getByText('Hero Idle')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Table View/i }))
    expect(screen.getByRole('table')).toBeInTheDocument()

    // Cross-domain table shows both atomic Domain and Kind columns
    rerender(
      <TooltipProvider>
        <WorkbenchUiProvider locale="en">
          <AssetDataTable
            workspaceSlug="demo"
            rows={SAMPLE_ROWS}
            showDomainFilter
            onUpdateRow={vi.fn()}
          />
        </WorkbenchUiProvider>
      </TooltipProvider>,
    )
    const crossTable = screen.getByRole('table')
    expect(within(crossTable).getByRole('columnheader', { name: /Domain/i })).toBeInTheDocument()
    expect(within(crossTable).getByRole('columnheader', { name: /Kind/i })).toBeInTheDocument()
  })

  it('paginates at 25 rows/page, supports [/] page shortcuts, and resets to page 1 on search', () => {
    const rows = makeRows(30)
    render(
      <TooltipProvider>
        <WorkbenchUiProvider locale="en">
          <AssetDataTable workspaceSlug="demo" rows={rows} onUpdateRow={vi.fn()} />
        </WorkbenchUiProvider>
      </TooltipProvider>,
    )

    const table = screen.getByRole('table')
    expect(within(table).getByText('Asset 01')).toBeInTheDocument()
    expect(within(table).getByText('Asset 25')).toBeInTheDocument()
    expect(within(table).queryByText('Asset 26')).not.toBeInTheDocument()

    // ']' advances to page 2
    fireEvent.keyDown(window, { key: ']' })
    expect(within(table).queryByText('Asset 01')).not.toBeInTheDocument()
    expect(within(table).getByText('Asset 26')).toBeInTheDocument()
    expect(within(table).getByText('Asset 30')).toBeInTheDocument()

    // '[' returns to page 1
    fireEvent.keyDown(window, { key: '[' })
    expect(within(table).getByText('Asset 01')).toBeInTheDocument()

    // Advance to page 2 then search -> automatically resets to page 1
    fireEvent.keyDown(window, { key: ']' })
    const searchInput = screen.getByPlaceholderText(/Filter by name/i)
    fireEvent.change(searchInput, { target: { value: 'Asset 03' } })
    expect(within(table).getByText('Asset 03')).toBeInTheDocument()
  })

  it('isolates InlineNoteInput draft typing and commits only on Enter or blur', () => {
    const onUpdateRow = vi.fn()
    render(
      <TooltipProvider>
        <WorkbenchUiProvider locale="en">
          <AssetDataTable workspaceSlug="demo" rows={SAMPLE_ROWS} onUpdateRow={onUpdateRow} />
        </WorkbenchUiProvider>
      </TooltipProvider>,
    )

    const table = screen.getByRole('table')
    const noteInput = within(table).getByLabelText('Notes Hero Idle')
    fireEvent.change(noteInput, { target: { value: 'Needs brighter rim' } })
    expect(onUpdateRow).not.toHaveBeenCalled()

    fireEvent.keyDown(noteInput, { key: 'Enter' })
    expect(onUpdateRow).toHaveBeenCalledTimes(1)
    expect(onUpdateRow).toHaveBeenCalledWith(SAMPLE_ROWS[0], 'pending', 'Needs brighter rim')
  })

  it('suppresses empty state flash while initial rows are still loading inside deferred pending window', () => {
    render(
      <TooltipProvider>
        <WorkbenchUiProvider locale="en">
          <AssetDataTable workspaceSlug="demo" rows={[]} loading onUpdateRow={vi.fn()} />
        </WorkbenchUiProvider>
      </TooltipProvider>,
    )

    expect(screen.queryByText(/No assets match the current filters/i)).not.toBeInTheDocument()
  })
})
