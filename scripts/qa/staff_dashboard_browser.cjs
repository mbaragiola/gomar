/* Real Chromium; isolated generated assets and in-process synthetic responses. */
const assert = require('node:assert/strict')
const fs = require('node:fs/promises')
const path = require('node:path')
const { chromium, devices } = require(process.env.GOMAR_DASHBOARD_PLAYWRIGHT)
const root = process.argv[2]
assert.ok(path.isAbsolute(root))
const brand = process.env.GOMAR_APP_NAME === 'Turnate' ? 'Turnate' : 'Gomar'
const product = 'https://product.gomar.test'
const marketing = 'https://site.gomar.test'
const google = 'https://accounts.google.com/o/oauth2/v2/auth'
const businessUUID = '77777777-7777-7777-8777-777777777777'
const branchUUID = '42424242-4242-7424-8424-424242424242'
const uuidQuery = `entidad=${businessUUID}&local=${branchUUID}`
const pos = '/pos?' + uuidQuery
const other = { id: 1, nombre: 'Otro comercio de la cuenta', cuit: '00000000001',
  rol: 'read_only', rol_nombre: 'Consulta', capacidades: ['read_business_data'] }
const chosen = { id: 7, uuid: businessUUID, nombre: 'Comercio Dos', cuit: '00000000002',
  rol: 'administration', rol_nombre: 'Administración',
  capacidades: ['read_business_data', 'sell_pos', 'record_supplier_payments', 'reconcile_financial_data', 'mcp_read', 'mcp_remote'] }

async function journey(browser, device, denied, useUUID) {
  const original = '/?' + (useUUID ? uuidQuery : 'entidad=7&local=42')
  const context = await browser.newContext({ ...(device === 'mobile' ? devices['Pixel 7'] : { viewport: { width: 1260, height: 900 } }), serviceWorkers: 'block' })
  await context.addInitScript(() => Object.defineProperty(navigator, 'onLine', { get: () => true }))
  let identity = false
  const paths = [], external = [], errors = []
  await context.route('**/*', async route => {
    const req = route.request()
    const u = new URL(req.url())
    if (u.origin === marketing && u.pathname === '/margot/') {
      return route.fulfill({ contentType: 'text/html', body: `<main><a href="${product}${original}">Entrar al comercio</a></main>` })
    }
    if (u.href === google) {
      external.push(u.href)
      identity = true
      // Stub only the provider round-trip: the normal callback returns '/'.
      return route.fulfill({ contentType: 'text/html', body: `<!doctype html><script>window.location.assign(${JSON.stringify(product + '/')})</script>` })
    }
    if (u.origin !== product) {
      errors.push('unexpected external request')
      return route.abort()
    }
    if (u.pathname === '/' || u.pathname === '/pos' || u.pathname.startsWith('/static/')) {
      const name = u.pathname === '/' ? 'index.html' : u.pathname === '/pos' ? 'pos-shell.html' : path.basename(u.pathname)
      if (!['index.html','pos-shell.html','app.js','style.css'].includes(name)) return route.fulfill({ status: 404 })
      const contentType = name.endsWith('.html') ? 'text/html' : name.endsWith('.js') ? 'application/javascript' : 'text/css'
      return route.fulfill({ contentType, body: await fs.readFile(path.join(root, name)) })
    }
    paths.push(u.pathname)
    const json = (data, status = 200, headers) => route.fulfill({ status, json: data, headers })
    if (u.pathname === '/api/v1/auth/csrf') {
      return json({}, 200, { 'set-cookie': 'csrftoken=synthetic-token; Secure; Path=/; SameSite=Lax' })
    }
    if (u.pathname === '/api/v1/auth/me') return identity ? json({ usuario: 'fixture' }) : json({}, 401)
    if (u.pathname === '/api/v1/auth/providers') {
      return json({ providers: [{ id: 'google' }], local_password_enabled: false,
        employee_password_enabled: false, admin_recovery_enabled: false, google_only_enabled: true })
    }
    if (u.pathname === '/api/v1/auth/providers/google/start') {
      assert.equal(req.method(), 'POST')
      assert.equal(req.headers()['x-csrftoken'], 'synthetic-token')
      return json({ authorization_url: google })
    }
    if (u.pathname === '/api/v1/auth/mcp-remote-consent') return route.fulfill({ status: 204 })
    if (u.pathname === '/api/v1/entities') return json(denied ? [other] : [other, chosen])
    if (u.pathname === '/api/v1/entities/1/outlets') return json([{ id: 10, nombre: 'Sucursal Uno' }])
    if (u.pathname === '/api/v1/entities/7/outlets' || u.pathname === `/api/v1/entities/${businessUUID}/outlets`) {
      return json([{ id: 41, nombre: 'Otro local autorizado' }, { id: 42, uuid: branchUUID, nombre: 'Cocina de prueba' }])
    }
    if (u.pathname.endsWith('/totals')) return json({ cantidad: 0, totales: [] })
    if (u.pathname === '/api/v1/ocr/config') return json({ habilitado: false })
    if (u.pathname.includes('/suppliers') || u.pathname.includes('/documents')) return json([])
    return json({}, 404)
  })
  const page = await context.newPage()
  page.on('pageerror', err => errors.push(err.message))
  try {
    await page.goto(marketing + '/margot/')
    await page.getByRole('link',{ name: 'Entrar al comercio' }).click()
    await page.waitForURL(product + original)
    const signin = page.getByRole('button',{ name: 'Continuar con Google' })
    await signin.waitFor()
    assert.match(await page.locator('script[src^="/static/app.js"]').getAttribute('src'), /^\/static\/app\.js\?v=[a-f0-9]{64}$/)
    assert.match(await page.locator('link[href^="/static/style.css"]').getAttribute('href'), /^\/static\/style\.css\?v=[a-f0-9]{64}$/)
    assert.equal(await page.getByText('Continuar con Microsoft').count(),0)
    assert.equal(await page.getByLabel('Contraseña').count(),0)
    await signin.click()
    if (denied) {
      await page.getByRole('heading',{ name: 'Este local no está disponible' }).waitFor()
      assert.equal(await page.getByText(chosen.nombre,{ exact: true }).count(), 0)
      assert.equal(await page.getByText(other.nombre,{ exact: true }).count(), 0)
      assert.equal(await page.getByRole('link',{ name:'Caja', exact:true }).count(),0)
      assert.equal(await page.getByRole('navigation', { name: 'Conectar asistentes' }).count(), 0)
      assert.ok(!paths.some(s => s.includes('/entities/')))
    } else {
      const caja = page.getByRole('link',{ name:'Caja', exact:true })
      await caja.waitFor()
      assert.equal(await page.getByRole('button', { name: 'Instalar app', exact: true }).count(), 0)
      assert.equal(await page.locator('.topbar strong').textContent(), brand)
      assert.equal(await page.title(), `${brand} · Compras`)
      const manifestURL = '/static/pwa/gomar.webmanifest' + (brand === 'Turnate' ? '?brand=turnate' : '')
      assert.equal(await page.locator('link[rel="manifest"]').getAttribute('href'), manifestURL)
      assert.equal(await caja.getAttribute('href'), pos)
      await page.getByRole('list',{ name:'Razones sociales' }).getByRole('button',{name:other.nombre}).waitFor()
      await page.getByRole('list',{ name:'Locales comerciales' })
        .locator('[aria-current="true"]').filter({ hasText:'Cocina de prueba' }).waitFor()
      assert.equal(await page.getByLabel('Razón social', { exact: true }).locator('option:checked').textContent(), chosen.nombre)
      assert.equal(await page.getByLabel('Local', { exact: true }).locator('option:checked').textContent(), 'Cocina de prueba')
      assert.ok(!paths.some(s => s.includes('/entities/1/')))
      const integrations = page.getByRole('navigation', { name: 'Conectar asistentes' })
      await integrations.getByRole('button', { name: 'Claude', exact: true }).click()
      await page.getByRole('heading', { name: 'Conectar Claude Code' }).waitFor()
      assert.match(await page.locator('pre code').textContent(), /^claude mcp add .*https:\/\/product\.gomar\.test\/mcp.* && claude mcp login turnate$/)
      await integrations.getByRole('button', { name: 'Codex', exact: true }).click()
      await page.getByRole('heading', { name: 'Conectar Codex' }).waitFor()
      assert.match(await page.locator('pre code').textContent(), /^codex mcp add .*https:\/\/product\.gomar\.test\/mcp.* --oauth-client-id turnate-codex$/)
      await page.getByRole('button', { name: 'Volver al inicio', exact: true }).click()
      await caja.click()
      await page.waitForURL(product + pos)
      assert.equal(await page.title(), `${brand} · Caja`)
      await page.locator('select option').filter({hasText:'Cocina de prueba'}).waitFor({state:'attached'})
      assert.equal(await page.locator('select option').filter({hasText:'Otro local autorizado'}).count(),0)
      assert.equal(await page.locator('select option').filter({hasText:other.nombre}).count(),0)
      assert.equal(paths.some(s=>s.includes('/sales')),false)
    }
    assert.deepEqual(external, [google])
    assert.deepEqual(errors,[])
  } catch (err) {
    const view = await page.locator('body').innerText({timeout: 1000}).catch(() => '')
    throw new Error(`${device} scope=${denied ? 'denied' : 'allowed'} at ${page.url()} routes=${paths.join(',')} errors=${errors.join(',')} view=${view.slice(0, 420)}`, { cause: err })
  } finally { await context.close() }
}

async function main() {
  const browser = await chromium.launch({ executablePath: process.env.GOMAR_DASHBOARD_CHROME, headless:true, args:['--no-sandbox'] })
  try {
    for (const device of ['desktop','mobile']) {
      await journey(browser,device,false,false)
      await journey(browser,device,false,true)
      await journey(browser,device,true,true)
      process.stdout.write(`PASS: ${device} Chromium legacy and UUID landing links, same-tab synthetic sign-in, exact dashboard/Caja, and unknown business denial\n`)
    }
  } finally {await browser.close()}
}
main().catch(e=>{console.error(e);process.exitCode=1})
