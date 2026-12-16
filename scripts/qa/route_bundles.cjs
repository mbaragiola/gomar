const assert = require('node:assert/strict')
const fs = require('node:fs')
const http = require('node:http')
const path = require('node:path')
const { chromium } = require(process.env.GOMAR_DASHBOARD_PLAYWRIGHT || 'playwright-core')
const [root, evidence] = process.argv.slice(2)

const server = http.createServer((req, res) => {
  const route = new URL(req.url, 'http://localhost').pathname
  if (route.startsWith('/api/')) {
    res.writeHead(401, { 'Content-Type': 'application/json' })
    return res.end('{}')
  }
  const file = route === '/pos' ? 'pos-shell.html'
    : route === '/pos-sw.js' || route.startsWith('/static/') ? path.basename(route) : 'index.html'
  if (!/^[\w.-]+\.(html|js|css)$/.test(file) || !fs.existsSync(path.join(root, file))) {
    res.writeHead(404)
    return res.end()
  }
  res.setHeader('Content-Type', file.endsWith('.js') ? 'text/javascript' : file.endsWith('.css') ? 'text/css' : 'text/html')
  res.end(fs.readFileSync(path.join(root, file)))
})

async function run() {
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve))
  const browser = await chromium.launch({ executablePath: process.env.CHROME_EXECUTABLE, slowMo: evidence ? 350 : 0 })
  try {
    const origin = 'http://127.0.0.1:' + server.address().port
    const page = await browser.newPage({ recordVideo: evidence ? { dir: evidence } : undefined })
    page.setDefaultTimeout(8000)
    const errors = []
    page.on('pageerror', e => errors.push(e.message))
    for (const [route, name] of [['/', 'App'], ['/alta', 'NativeSignup'], ['/reservas/centro', 'PublicReservations'], ['/pos', 'PosRoute']]) {
      await page.goto(origin + route)
      await page.locator('main').waitFor()
      if (name === 'PublicReservations') assert.match(await page.title(), / · Reservas$/)
      const scripts = await page.evaluate(() => performance.getEntriesByType('resource')
        .map(entry => new URL(entry.name).pathname).filter(file => file.endsWith('.js')))
      const routes = scripts.filter(file => /chunk-(App|PosRoute|NativeSignup|PublicReservations|ReconciliationCloseHandoff|PayableEligibilityHandoff)-/.test(file))
      assert.equal(routes.length, 1, scripts.join(', '))
      assert.ok(routes[0].startsWith('/static/chunk-' + name + '-'))
      assert.equal(scripts.filter(file => file === '/static/app.js').length, 1)
      const bytes = scripts.reduce((n, file) => n + fs.statSync(path.join(root, path.basename(file))).size, 0)
      console.log(route, name, bytes, 'JS bytes')
    }
    await page.waitForFunction(() => !!navigator.serviceWorker.controller)
    const cdp = await page.context().newCDPSession(page)
    await cdp.send('Network.clearBrowserCache')
    await page.context().setOffline(true)
    await page.reload()
    await page.locator('.pos-workspace').waitFor()
    assert.deepEqual(errors, [])
    console.log('Offline POS reload passed')
    if (evidence) await page.screenshot({ path: path.join(evidence, 'offline.png') })
    await page.context().close()
    if (evidence) fs.renameSync(await page.video().path(), path.join(evidence, 'routes.webm'))
  } finally {
    await browser.close()
  }
}
run().catch(error => { console.error(error); process.exitCode = 1 }).finally(() => server.close())
