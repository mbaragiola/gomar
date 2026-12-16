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

async function staffContext(browser, device) {
  const context = await browser.newContext({ ...(device === 'mobile' ? devices['Pixel 7'] : { viewport: { width: 1260, height: 900 } }), serviceWorkers: 'block' })
  await context.addInitScript(() => Object.defineProperty(navigator, 'onLine', { get: () => true }))
  return context
}

function staffAsset(route, pathname) {
  if (pathname !== '/' && pathname !== '/pos' && !pathname.startsWith('/static/')) return
  const name = pathname === '/' ? 'index.html' : pathname === '/pos' ? 'pos-shell.html' : path.basename(pathname)
  if (!['index.html', 'pos-shell.html', 'app.js', 'style.css'].includes(name) && !/^chunk-[\w.-]+\.js$/.test(name)) return route.fulfill({ status: 404 })
  const contentType = name.endsWith('.html') ? 'text/html' : name.endsWith('.js') ? 'application/javascript' : 'text/css'
  return fs.readFile(path.join(root, name)).then(body => route.fulfill({ contentType, body }))
}

async function journey(browser, device, denied, useUUID) {
  const original = '/?' + (useUUID ? uuidQuery : 'entidad=7&local=42')
  const context = await staffContext(browser, device)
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
    const asset = staffAsset(route, u.pathname)
    if (asset) return asset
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
      await page.getByText('Mis negocios y locales', { exact: true }).click()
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
      await integrations.getByRole('button', { name: 'Antigravity', exact: true }).click()
      await page.getByRole('heading', { name: 'Conectar Antigravity Desktop' }).waitFor()
      assert.deepEqual(JSON.parse(await page.locator('pre code').textContent()), {
        mcpServers: { turnate: { serverUrl: product + '/mcp' } },
      })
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

async function signedInScope(browser, device) {
  const context = await staffContext(browser, device)
  const admin = { ...chosen, capacidades: [
    'read_business_data', 'sell_pos', 'export_financial_reports', 'manage_entity_access',
    'record_supplier_payments', 'read_pos_stock', 'read_delivery_orders',
  ] }
  const demoted = { ...chosen, rol: other.rol, rol_nombre: other.rol_nombre, capacidades: other.capacidades }
  const south = { id: 41, nombre: 'Sucursal Sur' }
  const north = { id: 42, uuid: branchUUID, nombre: 'Sucursal Norte' }
  const west = { id: 10, nombre: 'Sucursal Oeste' }
  const southPos = `/pos?entidad=${businessUUID}&local=${south.id}`
  const aOutlets = '/api/v1/entities/7/outlets'
  const bOutlets = '/api/v1/entities/1/outlets'
  const staleError = 'Solicitud anterior de locales rechazada.'
  let aMember = admin
  let outlets = [south, north]
  const held = new Map()
  const errors = []
  await context.route('**/*', async route => {
    const url = new URL(route.request().url())
    if (url.origin !== product || route.request().method() !== 'GET') {
      errors.push(`Unexpected request: ${route.request().method()} ${url.origin}${url.pathname}`)
      return route.abort()
    }
    const asset = staffAsset(route, url.pathname)
    if (asset) return asset
    const json = data => route.fulfill({ json: data, headers: { 'cache-control': 'no-store' } })
    if (url.pathname === '/api/v1/auth/csrf') return json({})
    if (url.pathname === '/api/v1/auth/me') return json({ usuario: 'fixture-scope' })
    if (url.pathname === '/api/v1/entities') return json([aMember, other])
    const accept = held.get(url.pathname)
    if (accept) {
      held.delete(url.pathname)
      accept(route)
      return
    }
    if (url.pathname === aOutlets || url.pathname === `/api/v1/entities/${businessUUID}/outlets`) return json(outlets)
    if (url.pathname === bOutlets) return json([west])
    return route.fulfill({ status: 404, json: {} })
  })

  const page = await context.newPage()
  page.on('pageerror', err => errors.push(err.message))
  const business = page.getByRole('combobox', { name: 'Razón social', exact: true })
  const branch = page.getByRole('combobox', { name: 'Local', exact: true })
  const tiles = page.locator('[data-module]')
  const denied = page.getByRole('heading', { name: 'Este local no está disponible', exact: true })
  const readTiles = { documentos: null, manual: null }
  function adminTiles(outlet, cajaHref) {
    return { ...readTiles, caja: cajaHref, ventas: `/exportaciones/ventas/7/${outlet.id}`,
      pagos: null, stock: null, delivery: null, reservas: null, accesos: null }
  }
  async function checkDashboard(entity, outlet, expectedTiles) {
    const grid = page.getByRole('region', { name: 'Módulos del local', exact: true })
    await grid.getByText(outlet.nombre, { exact: true }).waitFor()
    assert.equal(await business.inputValue(), String(entity.id))
    assert.equal(await branch.inputValue(), String(outlet.id))
    await page.getByText(`${entity.rol_nombre} · CUIT ${entity.cuit}`, { exact: true }).waitFor()
    assert.deepEqual(await tiles.evaluateAll(items => Object.fromEntries(
      items.map(item => [item.dataset.module, item.getAttribute('href')])
    )), expectedTiles)
    assert.equal(await tiles.count(), Object.keys(expectedTiles).length)
    await page.getByRole('heading', { name: 'Tu local, en orden.', exact: true }).waitFor()
    assert.equal(await grid.locator('.module-grid').evaluate(el => getComputedStyle(el).gridTemplateColumns.split(' ').length),
      device === 'desktop' ? 3 : 2)
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth))

  }
  async function selectWithHeldOutlets(picker, id, requestPath) {
    const pending = new Promise(resolve => held.set(requestPath, resolve))
    const [route] = await Promise.all([
      pending,
      page.waitForRequest(product + requestPath),
      picker.selectOption(String(id)),
    ])
    assert.equal(await tiles.count(), 0)
    return route
  }

  try {
    await page.goto(product + '/')
    await checkDashboard(admin, south, adminTiles(south, southPos))
    await branch.selectOption(String(north.id))
    await checkDashboard(admin, north, adminTiles(north, pos))
    await page.getByRole('link', { name: 'Caja', exact: true }).click()
    await page.waitForURL(product + pos)
    await page.getByRole('combobox', { name: 'Local', exact: true })
      .locator('option').filter({ hasText: north.nombre }).waitFor({ state: 'attached' })

    outlets = [south]
    await page.goBack()
    await denied.waitFor()
    assert.equal(await tiles.count(), 0)
    assert.equal(await page.getByText(north.nombre, { exact: true }).count(), 0)
    outlets = [south, north]
    await page.getByRole('button', { name: 'Ver mis negocios', exact: true }).click()
    await checkDashboard(admin, south, adminTiles(south, southPos))

    aMember = demoted
    const demotedOutlets = await selectWithHeldOutlets(branch, north.id, aOutlets)
    await demotedOutlets.fulfill({ json: outlets })
    await checkDashboard(demoted, north, readTiles)

    aMember = admin
    await branch.selectOption(String(south.id))
    await checkDashboard(admin, south, adminTiles(south, southPos))
    outlets = [south]
    const revokedOutlets = await selectWithHeldOutlets(branch, north.id, aOutlets)
    await revokedOutlets.fulfill({ json: outlets })
    await page.getByRole('alert').filter({ hasText: 'Este local no está disponible.' }).waitFor()
    assert.equal(await page.getByRole('region', { name: 'Módulos del local' }).count(), 0)
    assert.equal(await page.locator('a[data-module]').count(), 0)
    assert.equal(await branch.locator('option:checked').textContent(), 'Elegí un local')
    assert.equal(await branch.locator('option').filter({ hasText: north.nombre }).count(), 0)
    assert.equal(await page.getByText(north.nombre, { exact: true }).count(), 0)

    await business.selectOption(String(other.id))
    await checkDashboard(other, west, readTiles)

    const oldA = await selectWithHeldOutlets(business, admin.id, aOutlets)
    const oldB = await selectWithHeldOutlets(business, other.id, bOutlets)
    aMember = demoted
    await business.selectOption(String(demoted.id))
    await checkDashboard(demoted, south, readTiles)

    // Deliver the old success and denial after the latest outlet and role are visible.
    const lateA = page.waitForResponse(response => response.url() === product + aOutlets && response.status() === 200)
    const lateB = page.waitForResponse(response => response.url() === product + bOutlets && response.status() === 403)
    await oldA.fulfill({ json: [north] })
    await oldB.fulfill({ status: 403, json: { detail: staleError } })
    await Promise.all([lateA, lateB].map(async response => (await response).finished()))
    await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))))
    await checkDashboard(demoted, south, readTiles)
    assert.equal(await branch.locator('option').count(), 1)
    assert.equal(await page.getByRole('alert').count(), 0)

    await page.reload()
    await checkDashboard(demoted, south, readTiles)
    await page.goto(product + '/?' + uuidQuery)
    await denied.waitFor()
    assert.equal(await tiles.count(), 0)
    assert.equal(await business.count(), 0)

    await page.goto(product + southPos)
    await page.getByRole('heading', { name: 'No pudimos abrir esta Caja', exact: true }).waitFor()
    assert.equal(await page.getByRole('button', { name: 'Habilitar caja en esta pestaña', exact: true }).count(), 0)
    assert.equal(await branch.count(), 0)
    assert.deepEqual(errors, [])
  } finally {
    await context.close()
  }
}

async function stalledConsent(browser, device) {
  const context = await staffContext(browser, device)
  const requestID = 'synthetic-consent-request'
  const stale = 'Esta solicitud venció o fue reemplazada. Volvé al asistente e iniciá una conexión nueva.'
  let approvals = 0
  await context.route('**/*', async route => {
    const request = route.request()
    const url = new URL(request.url())
    if (url.origin !== product) return route.abort()
    const asset = staffAsset(route, url.pathname)
    if (asset) return asset
    if (url.pathname === '/api/v1/auth/me') return route.fulfill({ json: { usuario: 'fixture' } })
    if (url.pathname === '/api/v1/entities') return route.fulfill({ json: [chosen] })
    if (url.pathname === '/api/v1/entities/7/outlets') {
      return route.fulfill({ json: [{ id: 42, uuid: branchUUID, nombre: 'Cocina de prueba' }] })
    }
    if (url.pathname === '/api/v1/auth/mcp-remote-consent') {
      if (request.method() === 'GET') {
        return route.fulfill({ json: { client: 'Antigravity Desktop', request_id: requestID, proposals_allowed: false } })
      }
      assert.deepEqual(request.postDataJSON(), { entity_id: 7, outlet_id: 42, request_id: requestID, can_propose: false })
      approvals++
      return route.fulfill({ status: 409, json: { detail: stale } })
    }
    return route.fulfill({ json: {} })
  })
  try {
    const page = await context.newPage()
    await page.goto(product + '/?' + uuidQuery)
    await page.getByRole('heading', { name: 'Autorizar Antigravity Desktop' }).waitFor()
    const approve = page.getByRole('button', { name: 'Autorizar conexión' })
    await approve.click()
    await page.getByRole('alert').filter({ hasText: stale }).waitFor()
    assert.ok(await approve.isDisabled())
    assert.equal(approvals, 1)
    assert.equal(new URL(page.url()).origin, product)
  } finally {
    await context.close()
  }
}

async function main() {
  const browser = await chromium.launch({ executablePath: process.env.GOMAR_DASHBOARD_CHROME, headless:true, args:['--no-sandbox'] })
  try {
    for (const device of ['desktop','mobile']) {
      await journey(browser,device,false,false)
      await journey(browser,device,false,true)
      await journey(browser,device,true,true)
      process.stdout.write(`PASS: ${device} Chromium legacy and UUID landing links, same-tab synthetic sign-in, exact dashboard/Caja, and unknown business denial\n`)
      await signedInScope(browser, device)
      await stalledConsent(browser, device)
      process.stdout.write(`PASS: ${device} Chromium exact authorized modules, outlet selection after demotion and revocation, stale outlet responses, and denied navigation\n`)
    }
  } finally {await browser.close()}
}
main().catch(e=>{console.error(e);process.exitCode=1})
