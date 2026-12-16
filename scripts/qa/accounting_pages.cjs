const assert = require('node:assert/strict')
const fs = require('node:fs/promises')
const path = require('node:path')
const { chromium } = require(process.env.GOMAR_DASHBOARD_PLAYWRIGHT || 'playwright-core')

function isFixtureAsset(file) {
  return ['index.html', 'style.css', 'app.js'].includes(file) || /^chunk-[\w.-]+\.js$/.test(file)
}

async function run() {
  assert.equal(isFixtureAsset('chunk-App-hXTIpIyM.js'), true)
  assert.equal(isFixtureAsset('chunk-App-hXTIpIyM.js.map'), false)
  assert.equal(isFixtureAsset('unrelated.js'), false)
  const [root, evidence] = process.argv.slice(2)
  const browser = await chromium.launch({ executablePath: process.env.CHROME_EXECUTABLE, slowMo: evidence ? 350 : 0 })
  try {
    const page = await browser.newPage({
      viewport: { width: 1280, height: 800 },
      recordVideo: evidence ? { dir: evidence, size: { width: 1280, height: 800 } } : undefined,
    })
    const fixtures = {
      '/auth/me': { usuario: 'Ana' },
      '/entities': [{ id: 1, nombre: 'Café del Centro', rol: 'administration', capacidades: ['read_business_data', 'record_supplier_payments'] }],
      '/entities/1/outlets': [{ id: 10, nombre: 'Centro' }],
    }
    const history = { documents: [], payables: [], payments: [] }
    await page.route('**/*', async route => {
      const { pathname } = new URL(route.request().url())
      const key = path.basename(pathname)
      if (Object.hasOwn(history, key)) {
        const query = new URL(route.request().url()).searchParams
        const offset = Number(query.get('offset'))
        if (key === 'documents') assert.equal(query.get('outlet_id'), '10')
        history[key].push(offset)
        return route.fulfill({ json: Array.from({ length: offset ? 1 : 50 }, (_, i) => ({
          id: offset + i + 1, referencia: 'Registro ' + (offset + i + 1),
          supplier: { id: 1, razon_social: 'Café Sur' }, outlet: { id: 10, nombre: 'Centro' },
          fecha_emision: '2026-11-16', moneda: 'ARS', saldo: '60.00', total: '60.00',
          estado: 'posted', estado_nombre: 'Registrado', metodo_nombre: 'Efectivo',
        })) })
      }
      if (key === 'totals') return route.fulfill({ json: { cantidad: 51, totales: [] } })
      if (pathname.startsWith('/api/v1/')) return route.fulfill({ json: fixtures[pathname.slice(7)] ?? [] })
      const file = pathname === '/' ? 'index.html' : path.basename(pathname)
      if (!isFixtureAsset(file)) return route.abort()
      return route.fulfill({ path: path.join(root, file) })
    })
    await page.goto('https://gomar.test/')
    page.setDefaultTimeout(5000)
    await page.locator('[data-module="documentos"]').click()
    for (const [key, name] of Object.entries({ documents: 'Más comprobantes', payables: 'Más facturas', payments: 'Más pagos' })) {
      if (key === 'payables') {
        await page.locator('.staff-home').click()
        await page.locator('[data-module="pagos"]').click()
      }
      const more = page.getByRole('button', { name, exact: true })
      await more.scrollIntoViewIfNeeded()
      assert.deepEqual(history[key], [0])
      if (evidence) await page.screenshot({ path: path.join(evidence, key + '.png') })
      await more.click()
      await more.waitFor({ state: 'detached' })
      assert.deepEqual(history[key], [0, 50])
      const rows = page.locator(key === 'documents' ? '.document-row' : key === 'payables' ? '.ap-column .ap-row' : '.subsection .ap-row')
      assert.equal(await rows.count(), 51)
      assert.match(await rows.last().innerText(), /Registro 51/)
    }
    await page.context().close()
    if (evidence) await fs.rename(await page.video().path(), path.join(evidence, 'history.webm'))
  } finally {
    await browser.close()
  }
}
run().catch(error => { console.error(error); process.exitCode = 1 })
