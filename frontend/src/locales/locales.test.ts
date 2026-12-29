import { describe, expect, it } from 'vitest'
import { en } from './en'
import { zhCN } from './zh-CN'

function collectLeafKeys(obj: unknown, prefix = ''): string[] {
  if (typeof obj === 'string') return [prefix]
  if (obj && typeof obj === 'object') {
    return Object.entries(obj).flatMap(([k, v]) =>
      collectLeafKeys(v, prefix ? `${prefix}.${k}` : k),
    )
  }
  return []
}

describe('locales key parity', () => {
  it('maintains identical key sets between en and zh-CN', () => {
    const enKeys = collectLeafKeys(en).sort()
    const zhKeys = collectLeafKeys(zhCN).sort()
    expect(zhKeys).toEqual(enKeys)
    expect(enKeys.length).toBeGreaterThan(50)
  })
})
