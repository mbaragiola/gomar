const assert = require('node:assert/strict')
const fs = require('node:fs/promises')
const path = require('node:path')
const { chromium } = require(process.env.GOMAR_DASHBOARD_PLAYWRIGHT || 'playwright-core')

async function run() {
  const [root, evidence] = process.argv.slice(2)
  const browser = await chromium.launch({ executablePath: process.env.CHROME_EXECUTABLE, slowMo: evidence ? 350 : 0 })
  try {
    const page = await browser.newPage({
      viewport: { width: 1280, height: 800 },
      recordVideo: evidence ? { dir: evidence, size: { width: 1280, height: 800 } } : undefined,
    })
    const fixtures = {
      '/auth/me': { usuario: 'Ana' },
      '/entities': [{ id: 1, nombre: 'Café del Centro', rol: 'administration', capacidades: ['reconcile_financial_data'] }],
      '/entities/1/outlets': [{ id: 10, nombre: 'Centro' }],
    }
    await page.route('**/*', async route => {
      const { pathname } = new URL(route.request().url())
      if (pathname.startsWith('/api/v1/')) return route.fulfill({ json: fixtures[pathname.slice(7)] ?? [] })
      const file = pathname === '/' ? 'index.html' : path.basename(pathname)
      if (!['index.html', 'style.css', 'app.js'].includes(file) && !/^chunk-[\w.-]+\.js$/.test(file)) return route.abort()
      return route.fulfill({ path: path.join(root, file) })
    })
    await page.goto('https://gomar.test/')
    const panel = page.getByRole('button', { name: /Conciliación financiera/ })
    await panel.waitFor({ timeout: 5000 })
    assert.match(await page.title(), / · Inicio$/)
    await page.keyboard.press('Tab')
    assert.equal(await page.locator(':focus').innerText(), 'Saltar al contenido principal')
    if (evidence) await page.screenshot({ path: path.join(evidence, 'skip.png') })
    await page.keyboard.press('Enter')
    assert.equal(await page.locator(':focus .staff-modules').count(), 1)
    assert.equal(new URL(page.url()).hash, '')
    await panel.click()
    await page.locator('.reconciliation-panel [role=status]').filter({ hasText: 'Lista de conciliaciones' }).waitFor({ state: 'attached', timeout: 5000 })
    assert.match(await page.title(), / · Conciliación financiera$/)
    assert.equal(await page.locator('h1:focus').count(), 1)
    if (evidence) await page.screenshot({ path: path.join(evidence, 'panel.png') })
    await page.context().close()
    if (evidence) await fs.rename(await page.video().path(), path.join(evidence, 'navigation.webm'))
  } finally {
    await browser.close()
  }
}
run().catch(error => { console.error(error); process.exitCode = 1 })
