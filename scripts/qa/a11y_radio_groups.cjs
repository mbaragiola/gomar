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
    const run = { id: 7, entity_id: 1, outlet_ids: [10], state: 'review', revision: 1,
      counts: { sources: 2, rows: 4, confirmed: 0, rejected: 0 }, sources: [] }
    const row = (id, source) => ({ id, source, record_number: id, outlet_id: 10, date: '2026-11-01',
      amount: '100.00', currency: 'ARS', currency_source: 'imported', category: 'Ventas' })
    const group = { group_id: 1, kind: 'ambiguous', payment_count: 2, cash_flow_count: 2, decisions: [],
      payments: [row(2, 'pagos.csv'), row(3, 'pagos.csv')], cash_flow: [row(4, 'caja.csv'), row(5, 'caja.csv')] }
    const fixtures = {
      '/entities/1/reconciliations': [run],
      '/entities/1/reconciliations/7': run,
      '/entities/1/reconciliations/7/candidates': { items: [group], total: 1 },
      '/entities/1/reconciliations/7/rows': { items: [], total: 0 },
      '/entities/1/reconciliations/7/events': { items: [], total: 0 },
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
    page.setDefaultTimeout(5000)
    await panel.click()
    await page.locator('.reconciliation-run').click()
    const payments = page.getByRole('radiogroup', { name: /Base de pagos/ }).getByRole('radio')
    const cash = page.getByRole('radiogroup', { name: /Movimientos de caja/ }).getByRole('radio')
    await payments.first().check()
    await page.keyboard.press('ArrowDown')
    assert.equal(await payments.last().isChecked(), true)
    assert.equal(await payments.first().isChecked(), false)
    await page.keyboard.press('Tab')
    await page.keyboard.press('Space')
    assert.equal(await cash.first().isChecked(), true)
    assert.equal(await payments.last().isChecked(), true)
    assert.equal(await page.getByRole('button', { name: 'Rechazar par' }).isEnabled(), true)
    if (evidence) await page.screenshot({ path: path.join(evidence, 'pair.png') })
    await page.context().close()
    if (evidence) await fs.rename(await page.video().path(), path.join(evidence, 'pair.webm'))
  } finally {
    await browser.close()
  }
}
run().catch(error => { console.error(error); process.exitCode = 1 })
