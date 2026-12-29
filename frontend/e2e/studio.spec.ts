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
})
