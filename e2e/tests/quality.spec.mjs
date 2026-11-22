import { test, expect } from '@playwright/test'

// High-quality 3D (shadows + GTAO + bloom): renders, stays within the draw-call budget,
// and the walk view comes up. Kept separate and interaction-light because the headless
// browser renders WebGL in software (seconds per frame); real GPUs are not measured here.
const USER = process.env.E2E_USER ?? 'admin'
const PASS = process.env.E2E_PASSWORD
const SHOTS = '/e2e/screens'

test('3D high quality: overview and walk view', async ({ page }) => {
  test.setTimeout(300_000)
  const errors = []
  page.on('pageerror', (e) => errors.push(e.message))
  await page.goto('/')
  await page.getByLabel('Login').fill(USER)
  await page.getByLabel('Parol').fill(PASS)
  await page.getByRole('button', { name: 'Kirish' }).click()
  await expect(page.getByRole('heading', { name: 'Umumiy ko‘rinish' })).toBeVisible()
  await page.evaluate(() => {
    const l = JSON.parse(localStorage.getItem('infra3d.layers') ?? '{}')
    localStorage.setItem('infra3d.layers', JSON.stringify({ ...l, hq: true }))
  })
  await page.getByRole('link', { name: '3D bino' }).click()
  const canvas = page.locator('canvas:not([data-zr-dom-id]):not([data-testid])')
  await expect(canvas).toHaveAttribute('data-quality', 'high', { timeout: 60_000 })
  await page.waitForTimeout(8000)
  await page.screenshot({ path: `${SHOTS}/03-building-3d-hq.png` })
  const calls = Number(await canvas.getAttribute('data-calls'))
  console.log(`HQ overview: ${calls} draw calls, ${await canvas.getAttribute('data-triangles')} triangles`)
  expect(calls).toBeLessThan(300)

  await page.getByTestId('walk-enter').click()
  await expect(page.getByTestId('walk-hud')).toBeVisible()
  await expect(page.getByTestId('walk-minimap')).toBeVisible()
  await page.waitForTimeout(10000)
  await page.screenshot({ path: `${SHOTS}/03c-walk-hq.png` })
  console.log(`HQ walk: ${await canvas.getAttribute('data-calls')} draw calls`)
  // shaders compiled and ran without errors (custom detail shader, GTAO, bloom)
  expect(errors).toEqual([])
  // leave quality setting as the app default for later tests
  await page.evaluate(() => localStorage.removeItem('infra3d.layers'))
})
