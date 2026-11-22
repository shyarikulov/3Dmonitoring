import { test, expect } from '@playwright/test'

// Visual pass of the glassy design system on 2D pages only (no WebGL in this
// browser context), dark and light theme, plus the compact sidebar.
const USER = process.env.E2E_USER ?? 'admin'
const PASS = process.env.E2E_PASSWORD
const SHOTS = '/e2e/screens/glass'

// 2D pages only: no WebGL needed, so render without the SwiftShader GPU path
test.use({ launchOptions: { args: ['--disable-gpu'] } })

test('branding: upload a logo, shine effect in sidebar and on the login page', async ({ page, browser }) => {
  await page.goto('/')
  await page.getByLabel('Login').fill(USER)
  await page.getByLabel('Parol').fill(PASS)
  await page.getByRole('button', { name: 'Kirish' }).click()
  await expect(page.getByRole('heading', { name: 'Umumiy ko‘rinish' })).toBeVisible()

  // a transparent-background PNG test logo drawn in the browser (no binary fixtures in the repo)
  const dataUrl = await page.evaluate(() => {
    const c = document.createElement('canvas')
    c.width = c.height = 512
    const g = c.getContext('2d')
    const grad = g.createLinearGradient(80, 60, 430, 460)
    grad.addColorStop(0, '#8B9CFF')
    grad.addColorStop(1, '#64D8FF')
    g.fillStyle = grad
    g.beginPath()
    for (let i = 0; i < 6; i++) {
      const a = (Math.PI / 3) * i - Math.PI / 2
      g.lineTo(256 + Math.cos(a) * 220, 256 + Math.sin(a) * 220)
    }
    g.closePath()
    g.fill()
    g.fillStyle = '#0B0E14'
    g.font = 'bold 230px sans-serif'
    g.textAlign = 'center'
    g.textBaseline = 'middle'
    g.fillText('Q', 256, 270)
    return c.toDataURL('image/png')
  })
  const png = Buffer.from(dataUrl.split(',')[1], 'base64')

  await page.locator('nav a', { hasText: /^Boshqaruv/ }).click()
  await page.getByRole('button', { name: 'Brending (nom va logotip)' }).click()
  const before = await page.evaluate(() => fetch('/api/branding').then((r) => r.json()))
  await page.getByTestId('logo-file').setInputFiles({ name: 'logo.png', mimeType: 'image/png', buffer: png })
  await expect(page.getByText('Logotip yuklandi')).toBeVisible()
  await page.getByPlaceholder(/qandolat zavodi/).fill('“Shirin” qandolat zavodi')
  await page.getByTestId('effect-shine').click()
  await page.getByRole('button', { name: 'Saqlash' }).click()
  await expect(page.getByText('Saqlandi')).toBeVisible()
  await expect(page.getByTestId('sidebar')).toContainText('“Shirin” qandolat zavodi')
  await expect(page.getByTestId('sidebar').getByTestId('brand-logo')).toHaveAttribute('data-effect', 'shine')
  await page.waitForTimeout(1200)
  await page.screenshot({ path: `${SHOTS}/branding-admin.png` })

  // login page (not signed in) shows the same logo
  const anon = await browser.newPage({ ignoreHTTPSErrors: true })
  await anon.goto('/')
  await expect(anon.getByText('“Shirin” qandolat zavodi')).toBeVisible()
  await expect(anon.getByTestId('brand-logo').locator('img')).toHaveAttribute('src', /\/api\/branding\/logo\?v=/)
  await anon.waitForTimeout(2500)
  await anon.screenshot({ path: `${SHOTS}/branding-login.png` })
  await anon.close()

  // restore what was there before the test
  await page.evaluate(async (b) => {
    const me = await fetch('/api/auth/me').then((r) => r.json())
    const h = { 'X-CSRF-Token': me.csrf, 'Content-Type': 'application/json' }
    await fetch('/api/branding/logo', { method: 'DELETE', headers: h })
    await fetch('/api/branding', { method: 'PUT', headers: h, body: JSON.stringify({ org_name: b.org_name, effect: b.effect }) })
  }, before)
})

test('glass design: 2D pages in dark and light theme, compact sidebar', async ({ page }) => {
  const errors = []
  page.on('pageerror', (e) => errors.push('pageerror: ' + e.message))

  await page.goto('/')
  await page.getByLabel('Login').fill(USER)
  await page.getByLabel('Parol').fill(PASS)
  await page.getByRole('button', { name: 'Kirish' }).click()
  await expect(page.getByRole('heading', { name: 'Umumiy ko‘rinish' })).toBeVisible()

  const nav = (text) => page.locator('nav a', { hasText: new RegExp('^' + text) })
  const pages = [
    ['Umumiy ko‘rinish', 'overview'],
    ['Hodisalar', 'alerts'],
    ['Qurilmalar', 'devices'],
    ['Analitika', 'analytics'],
    ['Texnik xizmat', 'maintenance'],
    ['Boshqaruv', 'admin'],
  ]
  for (const theme of ['dark', 'light']) {
    for (const [link, shot] of pages) {
      await nav(link).click()
      await page.waitForTimeout(1500)
      await page.screenshot({ path: `${SHOTS}/${theme}-${shot}.png` })
    }
    if (theme === 'dark') await page.locator('header button[title="Mavzu"]').click()
  }

  // compact sidebar keeps every link reachable (accessible names stay)
  await page.getByTestId('sidebar-toggle').click()
  await expect(page.getByTestId('sidebar')).toHaveClass(/w-\[64px\]/)
  await expect(nav('Hodisalar')).toBeVisible()
  await page.screenshot({ path: `${SHOTS}/light-compact.png` })
  await page.getByTestId('sidebar-toggle').click()
  await expect(page.getByTestId('sidebar')).toHaveClass(/w-60/)

  expect(errors).toEqual([])
})
