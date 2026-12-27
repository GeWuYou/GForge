import fs from 'node:fs'
import path from 'node:path'
import process from 'node:process'
import { fileURLToPath } from 'node:url'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const srcDir = path.resolve(__dirname, '../src')
const MAX_LINES = 500

function walkTs(dir: string, out: string[] = []): string[] {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) {
      walkTs(full, out)
    } else if (/\.(?:ts|tsx)$/.test(entry.name)) {
      out.push(full)
    }
  }
  return out
}

const violations: string[] = []

for (const file of walkTs(srcDir)) {
  const rel = path.relative(srcDir, file).replaceAll('\\', '/')
  if (rel.startsWith('api/generated/')) continue
  const content = fs.readFileSync(file, 'utf8')
  const lineCount = content === '' ? 0 : content.replace(/\n$/, '').split('\n').length
  if (lineCount > MAX_LINES) {
    violations.push(`src/${rel}: ${lineCount} lines (limit ${MAX_LINES})`)
  }
}

if (violations.length > 0) {
  process.stderr.write(`File size check failed (${violations.length} violation(s)):\n`)
  for (const v of violations) {
    process.stderr.write(`  - ${v}\n`)
  }
  process.exit(1)
}

process.stdout.write('check-file-size: OK\n')
