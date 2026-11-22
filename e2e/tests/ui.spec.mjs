import { test, expect } from '@playwright/test'

const USER = process.env.E2E_USER ?? 'admin'
const PASS = process.env.E2E_PASSWORD
const SHOTS = '/e2e/screens'

test('UI: login, every page renders without errors, live connection, 3D/2D views', async ({ page }) => {
  // long walk-through (17 pages, 3D + walk mode) on a software-rendered WebGL
  test.setTimeout(480_000)
  const errors = []
  let expect502 = false // set while a step deliberately triggers a 502 (wrong Uptime Kuma key)
  let loggedIn = false // the pre-login session probe (/api/auth/me → 401) is expected
  page.on('pageerror', (e) => errors.push('pageerror: ' + e.message))
  page.on('console', (m) => {
    if (loggedIn && m.type() === 'error' && !/favicon|ERR_CERT/.test(m.text()) && !(expect502 && /status of 502/.test(m.text()))) errors.push('console: ' + m.text())
  })

  await page.goto('/')
  await expect(page.getByText('Tizimga kirish')).toBeVisible()
  await page.screenshot({ path: `${SHOTS}/01-login.png` })
  await page.getByLabel('Login').fill(USER)
  await page.getByLabel('Parol').fill(PASS)
  await page.getByRole('button', { name: 'Kirish' }).click()

  await expect(page.getByRole('heading', { name: 'Umumiy ko‘rinish' })).toBeVisible()
  loggedIn = true
  await expect(page.getByText('Jonli ulanish')).toBeVisible({ timeout: 15_000 })
  await expect(page.getByText('Jami qurilma')).toBeVisible()
  await page.waitForTimeout(1500)
  await page.screenshot({ path: `${SHOTS}/02-overview.png`, fullPage: true })

  // 3D building (simulation lab is the only building after seeding). The headless browser
  // renders WebGL in software, so this functional walk-through uses normal quality;
  // high quality (shadows, AO, bloom) has its own screenshot test (quality.spec.mjs).
  await page.evaluate(() => {
    const l = JSON.parse(localStorage.getItem('infra3d.layers') ?? '{}')
    localStorage.setItem('infra3d.layers', JSON.stringify({ ...l, hq: false }))
  })
  await page.getByRole('link', { name: '3D bino' }).click()
  await page.waitForURL(/\/building/)
  const canvas = page.locator('canvas:not([data-zr-dom-id]):not([data-testid])') // three.js canvas, not ECharts or the walk minimap
  await expect(canvas).toBeVisible({ timeout: 20_000 })
  await expect(page.getByText(/qurilma · \d+ zona · \d+ reja elementi/)).toBeVisible({ timeout: 20_000 })
  await page.waitForTimeout(3000)
  await page.screenshot({ path: `${SHOTS}/03-building-3d.png` })
  // draw calls of the whole factory floor stay far below the 300 budget (digital-twin-3d skill)
  const calls = Number(await canvas.getAttribute('data-calls'))
  console.log(`3D overview: ${calls} draw calls, ${await canvas.getAttribute('data-triangles')} triangles`)
  expect(calls).toBeGreaterThan(0)
  expect(calls).toBeLessThan(300)

  // export of the current view: PNG and a printable PDF (server-side, with device counts)
  const [png] = await Promise.all([page.waitForEvent('download'), page.getByTestId('view-png').click()])
  expect(png.suggestedFilename()).toMatch(/.png$/)
  const [pdf] = await Promise.all([page.waitForEvent('download', { timeout: 60_000 }), page.getByTestId('view-pdf').click()])
  expect(pdf.suggestedFilename()).toMatch(/.pdf$/)
  const head = await new Promise((res) => pdf.createReadStream().then((s) => s.once('data', (b) => res(b.subarray(0, 4).toString()))))
  expect(head).toBe('%PDF')

  // walk mode: enter at the main entrance, walk in, see the zone name, leave with Esc
  await page.getByTestId('walk-enter').click()
  await expect(page.getByTestId('walk-hud')).toBeVisible()
  await page.waitForTimeout(1500)
  await page.screenshot({ path: `${SHOTS}/03c-walk-entrance.png` })
  await page.keyboard.down('KeyW')
  await page.waitForTimeout(2500)
  await page.keyboard.up('KeyW')
  await expect(page.getByTestId('walk-hud')).not.toContainText('Zonadan tashqarida')
  await page.screenshot({ path: `${SHOTS}/03d-walk-inside.png` })
  // look around with the mouse (drag), then leave
  const box = await canvas.boundingBox()
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2)
  await page.mouse.down()
  await page.mouse.move(box.x + box.width / 2 - 300, box.y + box.height / 2, { steps: 10 })
  await page.mouse.up()
  await page.waitForTimeout(800)
  await page.screenshot({ path: `${SHOTS}/03e-walk-look.png` })
  console.log(`walk: ${await canvas.getAttribute('data-calls')} draw calls`)
  await page.keyboard.press('Escape')
  await expect(page.getByTestId('walk-enter')).toBeVisible()
  // pick the zone in the middle of the overview (a production hall), then walk from its centre
  await page.waitForTimeout(800)
  await page.mouse.click(box.x + box.width * 0.45, box.y + box.height * 0.42)
  await page.getByTestId('walk-enter').click()
  await expect(page.getByTestId('walk-hud')).toBeVisible()
  await page.waitForTimeout(2000)
  await page.screenshot({ path: `${SHOTS}/03f-walk-zone.png` })
  await page.keyboard.press('Escape')

  // click a room label area: select first room via 2D instead (deterministic) → open 2D plan
  await page.getByRole('link', { name: '2D reja' }).click()
  const plan = page.locator('[data-testid=floorplan] circle')
  await expect(plan.first()).toBeVisible({ timeout: 20_000 })
  expect(await plan.count()).toBeGreaterThan(100)
  await page.screenshot({ path: `${SHOTS}/04-floorplan-2d.png` })

  // device drawer from 2D plan: connection chain tab is the default
  await plan.nth(5).dispatchEvent('pointerdown') // devices may overlap on a dense plan
  await expect(page.getByText('Metrikalar')).toBeVisible()
  await expect(page.getByText(/Fizik ulanish zanjiri/)).toBeVisible()
  await expect(page.locator('button span', { hasText: /^SIM-CORE-01$/ }).first()).toBeVisible({ timeout: 15_000 })
  await page.waitForTimeout(1500)
  await page.screenshot({ path: `${SHOTS}/05-device-drawer.png` })
  // a switch: front-panel port view
  await page.locator('button span', { hasText: /^SIM-CORE-01$/ }).first().click()
  await expect(page.getByText('Portlar paneli')).toBeVisible()
  await expect(page.getByText(/\d+ port · \d+ ulangan/)).toBeVisible({ timeout: 15_000 })
  await page.waitForTimeout(800)
  await page.screenshot({ path: `${SHOTS}/05b-switch-ports.png` })
  await page.keyboard.press('Escape')

  // camera sectors in 2D + plan editor
  await expect(page.locator('[data-testid=floorplan] path').first()).toBeVisible()
  await page.screenshot({ path: `${SHOTS}/04b-floorplan-sectors.png` })
  await page.getByRole('button', { name: 'Reja muharriri' }).click()
  await expect(page.getByRole('button', { name: /Saqlash/ })).toBeVisible()
  await expect(page.getByText('Reja rasmi (fon)')).toBeVisible()
  await page.screenshot({ path: `${SHOTS}/04c-plan-editor.png` })
  await page.getByRole('button', { name: 'Monitoring' }).click()

  // 3D with coverage + cable layers
  await page.getByRole('link', { name: '3D ko‘rinish' }).click()
  await expect(canvas).toBeVisible({ timeout: 20_000 })
  await page.getByLabel('Kamera ko‘rish sektorlari').check()
  await page.getByLabel('Kabel ulanishlari (switch → qurilma)').check()
  await page.waitForTimeout(2500)
  await page.screenshot({ path: `${SHOTS}/03b-building-coverage.png` })
  await page.getByLabel('Kamera ko‘rish sektorlari').uncheck()
  await page.getByLabel('Kabel ulanishlari (switch → qurilma)').uncheck()

  const pages = [
    ['Qurilmalar', 'Qurilmalar', '06-devices'],
    ['Network point’lar', 'Network point’lar', '07-network-points'],
    ['Hodisalar', 'Hodisalar', '08-alerts'],
    ['Jonli monitoring', 'Jonli monitoring', '09-live'],
    ['Analitika', 'Analitika', '10-analytics'],
    ['Uptime Kuma', 'Uptime Kuma', '24-uptime-kuma'],
    ['Tarmoq topologiyasi', 'Tarmoq topologiyasi', '11-topology'],
    ['Videokuzatuv', 'Videokuzatuv', '12-cctv'],
    ['IP telefoniya', 'IP telefoniya', '13-telephony'],
    ['Serverlar va xizmatlar', 'Serverlar va xizmatlar', '14-servers'],
    ['SMTP', 'SMTP', '15-smtp'],
    ['Hisobotlar', 'Hisobotlar', '16-reports'],
    ['Texnik xizmat', 'Texnik xizmat', '17-maintenance'],
    ['Boshqaruv', 'Boshqaruv', '18-admin'],
    ['Sozlamalar', 'Sozlamalar', '19-settings'],
  ]
  const nav = (text) => page.locator('nav a', { hasText: new RegExp('^' + text) })
  for (const [link, heading, shot] of pages) {
    await nav(link).click()
    await expect(page.getByRole('heading', { name: heading, exact: true }).first()).toBeVisible({ timeout: 15_000 })
    await page.waitForTimeout(1200)
    if (['06-devices', '08-alerts', '10-analytics', '17-maintenance', '24-uptime-kuma'].includes(shot)) await page.screenshot({ path: `${SHOTS}/${shot}.png` })
  }

  // Uptime Kuma: connect dialog on the page itself; a failed test keeps nothing behind
  await nav('Uptime Kuma').click()
  await page.getByTestId('kuma-connect').click()
  await page.getByTestId('kuma-url').fill('http://snmpsim:3001')
  await page.getByTestId('kuma-key').fill('uk1_wrong-key-ui-test')
  await page.getByTestId('kuma-name').fill('E2E UI Kuma')
  await page.waitForTimeout(400)
  await page.screenshot({ path: `${SHOTS}/24b-kuma-connect.png` })
  expect502 = true
  await page.getByTestId('kuma-connect-submit').click()
  await expect(page.getByText(/API kalit/).first()).toBeVisible({ timeout: 45_000 })
  await page.getByRole('button', { name: 'Bekor qilish' }).click()
  await page.waitForTimeout(1500)
  await expect(page.getByTestId('kuma-integrations')).not.toContainText('E2E UI Kuma')
  expect502 = false

  // topology shows discovered links (legend counts come from the API's links[])
  await nav('Tarmoq topologiyasi').click()
  await page.getByLabel('Simulyatsiyani ham ko‘rsatish').check()
  const legend = page.getByTestId('topology-legend')
  await expect(legend).toContainText('LLDP', { timeout: 20_000 })
  await expect(legend).not.toContainText('Jami ulanish: 0')
  await page.waitForTimeout(3000)
  await page.screenshot({ path: `${SHOTS}/11b-topology-links.png` })

  // alert groups: a parent with related alerts expands to its children
  await nav('Hodisalar').click()
  await page.locator('select').first().selectOption('all')
  const groupBtn = page.getByTestId('alert-children-toggle').first()
  if (await groupBtn.isVisible({ timeout: 10_000 }).catch(() => false)) {
    await groupBtn.click()
    await expect(page.getByTestId('alert-child').first()).toBeVisible({ timeout: 15_000 })
    await page.screenshot({ path: `${SHOTS}/08b-alert-group.png` })
  }

  // new admin tabs
  await nav('Boshqaruv').click()
  for (const [tab, text, shot] of [
    ['Topologiya (LLDP/MAC)', 'Topologiya tekshiruvlari', '21-admin-topology'],
    ['Bildirishnomalar', 'Yuborilgan xabarlar jurnali', '22-admin-notify'],
    ['Integratsiyalar (Zabbix)', 'Tashqi monitoring tizimlari', '23-admin-zabbix'],
  ]) {
    await page.getByRole('button', { name: tab }).click()
    await expect(page.getByText(text)).toBeVisible()
    await page.waitForTimeout(800)
    await page.screenshot({ path: `${SHOTS}/${shot}.png` })
  }

  // analytics on simulated source shows labeled data
  await nav('Analitika').click()
  await page.locator('select').nth(1).selectOption('simulated')
  await expect(page.getByText('SNMP simulyatori ma’lumotlari')).toBeVisible()

  // language switch
  await page.getByRole('button', { name: 'UZ', exact: true }).click()
  await expect(nav('Overview')).toBeVisible()
  await page.getByRole('button', { name: 'EN', exact: true }).click()

  // light theme
  await nav('Umumiy ko‘rinish').click()
  await page.locator('header button[title="Mavzu"]').click()
  await page.waitForTimeout(1200)
  await page.screenshot({ path: `${SHOTS}/20-overview-light.png` })
  await page.locator('header button[title="Mavzu"]').click()

  expect(errors, errors.join('\n')).toEqual([])
})
