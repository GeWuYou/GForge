import process from 'node:process'
import { en } from '../src/locales/en'
import { zhCN } from '../src/locales/zh-CN'

function collectLeafKeys(obj: unknown, prefix = ''): Map<string, string> {
  const map = new Map<string, string>()
  if (typeof obj === 'string') {
    map.set(prefix, obj)
    return map
  }
  if (obj && typeof obj === 'object') {
    for (const [key, value] of Object.entries(obj)) {
      const nextPrefix = prefix ? `${prefix}.${key}` : key
      for (const [leafKey, leafVal] of collectLeafKeys(value, nextPrefix)) {
        map.set(leafKey, leafVal)
      }
    }
  }
  return map
}

const enKeys = collectLeafKeys(en)
const zhKeys = collectLeafKeys(zhCN)
const errors: string[] = []

for (const [key, val] of enKeys) {
  if (!zhKeys.has(key)) {
    errors.push(`Missing key in zh-CN.ts: ${key}`)
  }
  if (!val.trim()) {
    errors.push(`Empty value in en.ts: ${key}`)
  }
}

for (const [key, val] of zhKeys) {
  if (!enKeys.has(key)) {
    errors.push(`Extra key in zh-CN.ts not in en.ts: ${key}`)
  }
  if (!val.trim()) {
    errors.push(`Empty value in zh-CN.ts: ${key}`)
  }
}

if (errors.length > 0) {
  process.stderr.write(`i18n parity check failed (${errors.length} issue(s)):\n`)
  for (const err of errors) {
    process.stderr.write(`  - ${err}\n`)
  }
  process.exit(1)
}

process.stdout.write(`check-i18n: OK (${enKeys.size} keys verified)\n`)
