const assert = require('node:assert/strict')
const path = require('node:path')
const { chromium } = require(process.env.GOMAR_DASHBOARD_PLAYWRIGHT || 'playwright-core')

async function check(browser, entry, evidence) {
  const name = entry === '/' ? 'dashboard' : entry === '/pos' ? 'pos' : 'scoped-pos'
  const page = await browser.newPage({ serviceWorkers: 'block', recordVideo: evidence ? { dir: evidence } : undefined })
  const started = new Set()
  let release
  const both = new Promise(resolve => { release = resolve })
  let premature = false
  await page.route('**/*', async route => {
    const { pathname } = new URL(route.request().url())
    if (pathname.startsWith('/api/v1/auth/')) {
      started.add(pathname)
      if (started.size === 2) release()
      await both
      return route.fulfill({ json: { usuario: 'Ana' } })
    }
    if (pathname.startsWith('/api/v1/')) {
      if (started.size !== 2) premature = true
      const json = pathname.endsWith('/entities')
        ? [{ id: 7, nombre: 'Café Sur', rol: 'administration', capacidades: ['sell_pos'] }]
        : [{ id: 42, nombre: 'Centro' }]
      return route.fulfill({ json })
    }
    const file = pathname === '/' ? 'index.html' : pathname === '/pos' ? 'pos-shell.html' : path.basename(pathname)
    if (!['index.html', 'pos-shell.html', 'style.css', 'app.js'].includes(file) && !/^chunk-[\w.-]+\.js$/.test(file)) return route.abort()
    return route.fulfill({ path: path.join(process.argv[2], file) })
  })
  try {
    await page.goto('https://gomar.test' + entry)
    const pos = entry !== '/'
    await page.locator(pos ? '.pos-workspace select' : '.staff-modules').first().waitFor({ timeout: 6000 })
    assert.deepEqual([...started].sort(), ['/api/v1/auth/csrf', '/api/v1/auth/me'])
    assert.equal(premature, false)
    console.log(entry, 'both session requests overlapped before entity discovery')
    if (evidence) await page.screenshot({ path: path.join(evidence, name + '.png') })
  } finally {
    release()
    await page.close()
    if (evidence) await require('node:fs/promises').rename(await page.video().path(), path.join(evidence, name + '.webm'))
  }
}

async function run() {
  const browser = await chromium.launch({ executablePath: process.env.CHROME_EXECUTABLE })
  try {
    for (const entry of ['/', '/pos', '/pos?entidad=7&local=42']) await check(browser, entry, process.argv[3])
  } finally {
    await browser.close()
  }
}
run().catch(error => { console.error(error); process.exitCode = 1 })
