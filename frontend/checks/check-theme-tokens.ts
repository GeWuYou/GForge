import fs from 'node:fs'
import path from 'node:path'
import process from 'node:process'
import { fileURLToPath } from 'node:url'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const srcDir = path.resolve(__dirname, '../src')

const RAW_HEX_RE = /#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})\b/g
const RAW_FN_RE = /\b(?:rgb|rgba|hsl|hsla)\s*\(/gi
const RAW_TW_COLOR_RE =
  /\b(?:bg|text|border|ring|fill|stroke|from|to|via)-(?:white|black|slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose)(?:-\d{2,3})?(?:\/\d{1,3})?\b/g

function isExempt(relPath: string): boolean {
  const normalized = relPath.replaceAll('\\', '/')
  if (normalized === 'styles/tokens.css') return true
  if (normalized.startsWith('modules/palette/preview/')) return true
  if (normalized.startsWith('api/generated/')) return true
  if (/\.test\.(?:ts|tsx)$/.test(normalized)) return true
  return false
}

function walkFiles(dir: string, out: string[] = []): string[] {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) {
      walkFiles(full, out)
    } else if (/\.(?:ts|tsx|css)$/.test(entry.name)) {
      out.push(full)
    }
  }
  return out
}

const violations: string[] = []

for (const file of walkFiles(srcDir)) {
  const rel = path.relative(srcDir, file).replaceAll('\\', '/')
  if (isExempt(rel)) continue
  const lines = fs.readFileSync(file, 'utf8').split('\n')
  lines.forEach((line, idx) => {
    const lineNo = idx + 1
    for (const [label, regex] of [
      ['raw hex color', RAW_HEX_RE],
      ['raw rgb/hsl color', RAW_FN_RE],
      ['raw Tailwind palette utility', RAW_TW_COLOR_RE],
    ] as const) {
      regex.lastIndex = 0
      const match = regex.exec(line)
      if (match) {
        violations.push(`src/${rel}:${lineNo}: forbidden ${label} "${match[0]}"`)
      }
    }
  })
}

if (violations.length > 0) {
  process.stderr.write(`Theme token check failed (${violations.length} violation(s)):\n`)
  for (const v of violations) {
    process.stderr.write(`  - ${v}\n`)
  }
  process.exit(1)
}

process.stdout.write('check-theme-tokens: OK\n')
