import path from 'node:path'
import process from 'node:process'
import { fileURLToPath } from 'node:url'
import { runAllGovernanceChecks } from '@gewuyou/gkit-ui/checks'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const frontendRoot = path.resolve(__dirname, '..')

const report = await runAllGovernanceChecks(frontendRoot, {
  allowInputTypes: ['file', 'color'],
  includeGKitBaseTokens: true,
  requireLocalSkeletonFile: false,
  exemptColorDirs: [
    'src/modules/palette/preview/',
    'src/modules/uichrome/preview/',
    'src/modules/sprite/preview/',
    'src/modules/audio/preview/',
    'src/modules/portrait/preview/',
    'src/modules/mediaqa/preview/',
  ],
  ui: {
    uiStorePath: 'src/locales/index.ts',
    checkDocumentLangSync: true,
    checkI18n: true,
  },
  a11y: {
    forbidNativeTitle: true,
    forbidNestedTooltipProvider: true,
    tooltipProviderRootFiles: ['src/app/AppShell.tsx'],
  },
})

if (report.totalViolations > 0) {
  const sections = [
    ['scrollbar', report.scrollbar],
    ['selectLayout', report.selectLayout],
    ['skeleton', report.skeleton],
    ['ui', report.ui],
    ['themeTokens', report.themeTokens],
    ['a11y', report.a11y],
  ] as const

  process.stderr.write(
    `GKit governance check failed (${report.totalViolations} total violation(s)):\n`,
  )
  for (const [name, list] of sections) {
    if (list.length === 0) continue
    process.stderr.write(`\n[${name}] (${list.length}):\n`)
    for (const v of list) {
      const loc = 'line' in v && v.line ? `${v.file}:${v.line}` : v.file
      process.stderr.write(`  - [${v.rule}] ${loc}: ${v.message}\n`)
    }
  }
  process.exit(1)
}

process.stdout.write('check-gkit-governance: OK\n')
