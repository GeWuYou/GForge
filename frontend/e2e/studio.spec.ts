import { expect, test } from '@playwright/test'
import { expectNoSeriousAxeViolations, RealApiFaults } from '@gewuyou/gkit-ui/testing'

const WORKSPACE_SLUG = process.env.GFORGE_E2E_WORKSPACE || 'e2e-fixture'

const ALL_LAB_ROUTES = [
  'palette',
  'ui-chrome',
  'audio',
  'portraits',
  'media-qa',
  'tilesets',
  'typography',
  'reviews',
] as const

test.describe('GForge Studio E2E Smoke, Accessibility & Pixel-Crispness', () => {
  test('calibrated D65 surface, all Studio labs navigation, and Axe WCAG AA checks', async ({
    page,
  }) => {
    const faults = new RealApiFaults(page)
    const monitor = faults.attachToPage()

    await page.goto('/doctor')
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible()

    // Verify calibrated D65 neutral surface attribute is active on <html>.
    const surface = await page.evaluate(() => document.documentElement.dataset.surface)
    expect(surface).toBe('calibrated')

    // Run Axe WCAG AA check on Doctor & Workspaces view.
    await expectNoSeriousAxeViolations(page, { waitForAnimations: true })

    // Navigate to Workspace Overview and verify summary & contact-sheet gallery.
    await page.goto(`/w/${encodeURIComponent(WORKSPACE_SLUG)}/overview`)
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
    await expectNoSeriousAxeViolations(page, { waitForAnimations: true })

    // Navigate through ALL Studio labs and audit every lab with Axe WCAG AA.
    for (const route of ALL_LAB_ROUTES) {
      await page.goto(`/w/${encodeURIComponent(WORKSPACE_SLUG)}/${route}`)
      await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
      await expectNoSeriousAxeViolations(page, { waitForAnimations: true })
    }

    // Verify Shortcuts dialog (?) opens cleanly.
    await page.keyboard.press('?')
    await expect(page.getByRole('dialog')).toBeVisible()
    await page.keyboard.press('Escape')

    monitor.assertNoUnexpected()
    monitor.detach()
    faults.verify()
  })

  test('dark mode theme passes Axe WCAG AA across Doctor, Overview, Palette, Reviews, and Tilesets', async ({
    page,
  }) => {
    const faults = new RealApiFaults(page)
    const monitor = faults.attachToPage()

    await page.addInitScript(() => {
      window.localStorage.setItem('gforge_theme', 'dark')
    })

    for (const path of [
      '/doctor',
      `/w/${encodeURIComponent(WORKSPACE_SLUG)}/overview`,
      `/w/${encodeURIComponent(WORKSPACE_SLUG)}/palette`,
      `/w/${encodeURIComponent(WORKSPACE_SLUG)}/reviews`,
      `/w/${encodeURIComponent(WORKSPACE_SLUG)}/tilesets`,
    ]) {
      await page.goto(path)
      await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
      const resolvedTheme = await page.evaluate(
        () =>
          document.documentElement.dataset.theme ||
          (document.documentElement.classList.contains('dark') ? 'dark' : 'light'),
      )
      expect(resolvedTheme).toBe('dark')
      await expectNoSeriousAxeViolations(page, { waitForAnimations: true })
    }

    monitor.assertNoUnexpected()
    monitor.detach()
    faults.verify()
  })

  test('sprite sandbox canvas maintains integer zoom and pixelated rendering', async ({ page }) => {
    const faults = new RealApiFaults(page)
    const monitor = faults.attachToPage()

    await page.goto(`/w/${encodeURIComponent(WORKSPACE_SLUG)}/sprites`)
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible()

    // Create sample sprite if fixture has none yet.
    const canvas = page.getByTestId('sprite-sandbox-canvas')
    if ((await canvas.count()) === 0) {
      const sampleBtn = page.getByRole('button', { name: /Sample|示例/i }).first()
      if ((await sampleBtn.count()) > 0) {
        await sampleBtn.click()
      }
    }

    await expect(canvas).toBeVisible()

    const crispMetrics = await canvas.evaluate((el) => {
      const style = window.getComputedStyle(el)
      const rect = el.getBoundingClientRect()
      const c = el as HTMLCanvasElement
      const dpr = Math.max(1, Math.round(window.devicePixelRatio || 1))
      return {
        imageRendering: style.imageRendering,
        integerZoom: Number(el.getAttribute('data-integer-zoom')),
        backingWidth: c.width,
        backingHeight: c.height,
        cssWidth: Math.round(rect.width),
        cssHeight: Math.round(rect.height),
        dpr,
      }
    })

    expect(crispMetrics.imageRendering).toBe('pixelated')
    expect(Number.isInteger(crispMetrics.integerZoom)).toBe(true)
    expect(crispMetrics.integerZoom).toBeGreaterThanOrEqual(1)
    expect(crispMetrics.backingWidth % crispMetrics.dpr).toBe(0)
    expect(crispMetrics.backingHeight % crispMetrics.dpr).toBe(0)

    await expectNoSeriousAxeViolations(page, { waitForAnimations: true })
    monitor.assertNoUnexpected()
    monitor.detach()
    faults.verify()
  })

  test('SPA serves no-cache ETag on routes and returns 404 for missing hashed assets', async ({
    page,
  }) => {
    const htmlRes = await page.request.get('/doctor')
    expect(htmlRes.status()).toBe(200)
    expect(htmlRes.headers()['cache-control']).toBe('no-cache')
    expect(htmlRes.headers()['etag']).toBeTruthy()

    const missingAssetRes = await page.request.get('/assets/stale-deleted-chunk.js')
    expect(missingAssetRes.status()).toBe(404)
    expect(missingAssetRes.headers()['cache-control']).toBe('no-store')
  })

  test('ReviewPackModal, StudioJobsDrawer (ActivityQueueDrawer), and CompareLightbox pass Axe WCAG AA', async ({
    page,
  }) => {
    const faults = new RealApiFaults(page)
    const monitor = faults.attachToPage()

    await page.goto(`/w/${encodeURIComponent(WORKSPACE_SLUG)}/reviews`)
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible()

    // Open ReviewPackModal and verify dropzone + Axe
    const packBtn = page.getByRole('button', { name: /Review Pack|评审包/i })
    await packBtn.click()
    await expect(page.getByRole('dialog')).toBeVisible()
    await page.getByRole('button', { name: /^Import$|^导入$/i }).click()
    await expect(page.locator('[data-slot="dropzone"]')).toBeVisible()
    await expectNoSeriousAxeViolations(page, { waitForAnimations: true })
    await page.keyboard.press('Escape')

    // Open StudioJobsDrawer (GKit ActivityQueueDrawer) and verify topSlot launcher + Axe
    await page
      .getByRole('button', { name: /Jobs|任务/i })
      .first()
      .click()
    await expect(page.getByRole('dialog')).toBeVisible()
    const launcherBtn = page.getByRole('button', { name: /Run Tool|运行工具/i })
    await expect(launcherBtn).toBeVisible()
    await launcherBtn.click()
    await expectNoSeriousAxeViolations(page, { waitForAnimations: true })
    await page.keyboard.press('Escape')

    // Open CompareLightbox from reviews table if any row has Compare button
    const compareBtn = page.getByRole('button', { name: /Compare|对比/i }).first()
    if ((await compareBtn.count()) > 0) {
      await compareBtn.click()
      await expect(page.getByRole('dialog')).toBeVisible()
      await expectNoSeriousAxeViolations(page, { waitForAnimations: true })
      await page.keyboard.press('Escape')
    }

    monitor.assertNoUnexpected()
    monitor.detach()
    faults.verify()
  })

  test('mobile viewport (< 1024px) renders single stage in Tileset/Typography labs and exposes context drawers in More sheet', async ({
    page,
  }) => {
    const faults = new RealApiFaults(page)
    const monitor = faults.attachToPage()

    await page.setViewportSize({ width: 390, height: 844 })

    // Seed starter tileset & typography specs so mobile single-stage assertions are deterministic.
    await page.request.post(
      `/api/v1/workspaces/${encodeURIComponent(WORKSPACE_SLUG)}/tilesets/sample`,
      { headers: { 'X-GForge-Client': 'studio' }, data: {} },
    )
    await page.request.post(
      `/api/v1/workspaces/${encodeURIComponent(WORKSPACE_SLUG)}/typography/sample`,
      { headers: { 'X-GForge-Client': 'studio' }, data: {} },
    )

    // Tileset Lab: ensure only 1 autotile stage canvas is rendered (no duplicate mobile preview tab)
    await page.goto(`/w/${encodeURIComponent(WORKSPACE_SLUG)}/tilesets`)
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
    await expect(page.getByTestId('tileset-autotile-canvas')).toHaveCount(1)
    await expectNoSeriousAxeViolations(page, { waitForAnimations: true })

    // Typography Lab: ensure only 1 overflow stage is rendered
    await page.goto(`/w/${encodeURIComponent(WORKSPACE_SLUG)}/typography`)
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
    await expect(page.getByTestId('typography-overflow-stage')).toHaveCount(1)
    await expectNoSeriousAxeViolations(page, { waitForAnimations: true })

    // Mobile More sheet exposes Style Bible, Provenance, and Warnings drawers
    const moreBtn = page.getByRole('button', { name: /More|更多/i }).last()
    if ((await moreBtn.count()) > 0) {
      await moreBtn.click()
      await expect(page.getByRole('button', { name: /Provenance|溯源清单/i })).toBeVisible()
      await expect(page.getByRole('button', { name: /Warnings|工作区警告/i })).toBeVisible()
      await expectNoSeriousAxeViolations(page, { waitForAnimations: true })
    }

    monitor.assertNoUnexpected()
    monitor.detach()
    faults.verify()
  })

  test('Wave 3 Creative UX: Atlas Packer, Hitbox/Events Editor, Saved Views, Batch Tag, and Guided Job Launcher pass E2E & Axe', async ({
    page,
  }) => {
    const faults = new RealApiFaults(page)
    const monitor = faults.attachToPage()

    // 1. Sprite Lab: Interactive Hitbox/Pivot/Frame Events + Save via PATCH + Atlas Packer Modal
    await page.goto(`/w/${encodeURIComponent(WORKSPACE_SLUG)}/sprites`)
    await expect(page.getByTestId('sprite-sandbox-canvas')).toBeVisible()
    await expect(page.getByTestId('sprite-meta-editor')).toBeVisible()

    await page.getByTestId('sprite-tool-hitbox').click()
    await page.getByTestId('sprite-add-box-btn').click()
    await page.getByRole('button', { name: '+hit_start' }).click()
    await page.getByRole('button', { name: /^Save$|^保存$/i }).click()
    await expect(page.getByText(/saved|已保存/i).first()).toBeVisible()

    // Open Atlas Packer modal, run pack, verify preview & Axe
    await page.getByTestId('sprite-open-atlas-packer').click()
    const atlasDialog = page.getByTestId('sprite-atlas-packer-modal')
    await expect(atlasDialog).toBeVisible()
    await atlasDialog.getByRole('button', { name: /Pack Atlas|打包图集/i }).click()
    await expect(atlasDialog.getByText(/frames|帧/i).first()).toBeVisible()
    await expectNoSeriousAxeViolations(page, { waitForAnimations: true })
    await page.keyboard.press('Escape')

    // 2. Review Inbox: Saved Views Bar + Batch Tag Dialog + CompareLightbox Dailies + Axe
    await page.goto(`/w/${encodeURIComponent(WORKSPACE_SLUG)}/reviews`)
    await expect(page.getByTestId('review-saved-views-bar')).toBeVisible()
    await expectNoSeriousAxeViolations(page, { waitForAnimations: true })

    // Select first row checkbox and open Batch Tag dialog from floating bar
    const firstRowCheck = page.getByRole('checkbox', { name: /Select |选择 /i }).first()
    if ((await firstRowCheck.count()) > 0) {
      await firstRowCheck.click()
      await page.getByRole('button', { name: /Batch Tag|批量标签/i }).click()
      const tagDialog = page.getByTestId('batch-tag-dialog')
      await expect(tagDialog).toBeVisible()
      await expectNoSeriousAxeViolations(page, { waitForAnimations: true })
      await page.keyboard.press('Escape')
    }

    // Open CompareLightbox Dailies mode and verify queue position label + Axe
    const compareBtn = page.getByRole('button', { name: /Compare|对比/i }).first()
    if ((await compareBtn.count()) > 0) {
      await compareBtn.click()
      await expect(page.getByRole('dialog')).toBeVisible()
      await expect(page.getByRole('dialog').getByText(/\d+\s*\/\s*\d+/)).toBeVisible()
      await expectNoSeriousAxeViolations(page, { waitForAnimations: true })
      await page.keyboard.press('Escape')
    }

    // 3. Guided Typed Job Launcher + Advanced JSON toggle in StudioJobsDrawer
    await page
      .getByRole('button', { name: /Jobs|任务/i })
      .first()
      .click()
    await expect(page.getByRole('dialog')).toBeVisible()
    await page.getByRole('button', { name: /Run Tool|运行工具/i }).click()
    const jsonToggle = page.getByTestId('job-launcher-json-toggle')
    await expect(jsonToggle).toBeVisible()
    await jsonToggle.click()
    await expect(page.getByLabel(/Parameters \(JSON\)|参数/i)).toBeVisible()
    await expectNoSeriousAxeViolations(page, { waitForAnimations: true })
    await page.keyboard.press('Escape')

    monitor.assertNoUnexpected()
    monitor.detach()
    faults.verify()
  })

  test('Wave 4 Pipeline Inspector: Dependency Graph, Build DAG & Cache, and Recipe Graph pass Axe & zero horizontal overflow', async ({
    page,
  }) => {
    const faults = new RealApiFaults(page)
    const monitor = faults.attachToPage()

    const assertNoHorizontalOverflow = async () => {
      const overflow = await page.evaluate(
        () => document.documentElement.scrollWidth > window.innerWidth,
      )
      expect(overflow).toBe(false)
    }

    // 1. Navigate to /w/:slug/pipeline (Dependency Graph tab)
    await page.goto(`/w/${encodeURIComponent(WORKSPACE_SLUG)}/pipeline`)
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
    await expect(page.getByTestId('dependency-graph-panel')).toBeVisible()
    await assertNoHorizontalOverflow()
    await expectNoSeriousAxeViolations(page, { waitForAnimations: true })

    // 2. Switch to Build DAG & Cache tab
    await page.getByRole('button', { name: /Build DAG & Cache|构建 DAG 与缓存/i }).click()
    await expect(page.getByTestId('build-dag-panel')).toBeVisible()
    await expect(page.getByTestId('build-cache-panel')).toBeVisible()
    await assertNoHorizontalOverflow()
    await expectNoSeriousAxeViolations(page, { waitForAnimations: true })

    // 3. Switch to Recipe Graph tab
    await page.getByRole('button', { name: /Recipe Graph|配方变换图/i }).click()
    await expect(page.getByTestId('recipe-graph-panel')).toBeVisible()
    await assertNoHorizontalOverflow()
    await expectNoSeriousAxeViolations(page, { waitForAnimations: true })

    monitor.assertNoUnexpected()
    monitor.detach()
    faults.verify()
  })
})
