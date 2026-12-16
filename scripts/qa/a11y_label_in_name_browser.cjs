/* Real Chromium WCAG 2.2 SC 2.5.3 (Label in Name) E2E check across POS, Treasury, Documents, and Reconciliation. */
const assert = require('node:assert/strict')
const fs = require('node:fs/promises')
const path = require('node:path')

const pwModule = process.env.GOMAR_DASHBOARD_PLAYWRIGHT || 'playwright-core'
const { chromium } = require(pwModule)

const root = process.argv[2]
assert.ok(root && path.isAbsolute(root), 'Pass absolute path to built frontendembed/dist directory')

function flagValue(name) {
  const idx = process.argv.indexOf(name)
  return idx >= 0 ? process.argv[idx + 1] : undefined
}

const reportPath = flagValue('--report')
const shotsDir = flagValue('--shots')
const product = 'https://product.gomar.test'

function serveBuiltAsset(route, pathname) {
  if (pathname !== '/' && pathname !== '/pos' && !pathname.startsWith('/static/')) return null
  const name = pathname === '/' ? 'index.html' : pathname === '/pos' ? 'pos-shell.html' : path.basename(pathname)
  if (!['index.html', 'pos-shell.html', 'app.js', 'style.css'].includes(name) && !/^chunk-[\w.-]+\.js$/.test(name)) {
    return route.fulfill({ status: 404 })
  }
  const contentType = name.endsWith('.html')
    ? 'text/html; charset=utf-8'
    : name.endsWith('.js')
      ? 'application/javascript; charset=utf-8'
      : 'text/css; charset=utf-8'
  return fs.readFile(path.join(root, name)).then((body) => route.fulfill({ contentType, body }))
}

async function inspectAX(page, cdp, locator) {
  const handle = await locator.elementHandle({ timeout: 5000 })
  assert.ok(handle, 'Control element not found')
  const domInfo = await handle.evaluate((el) => {
    const tag = el.tagName.toLowerCase()
    const isFile = tag === 'input' && el.type === 'file'
    let visibleLabel = (el.innerText || el.textContent || '').replace(/\s+/g, ' ').trim()
    let labelsCount = 0
    if (isFile) {
      labelsCount = el.labels ? el.labels.length : 0
      const label = el.labels?.[0] ?? el.closest('label')
      if (label) {
        const clone = label.cloneNode(true)
        clone.querySelectorAll('.sr-only, input').forEach((n) => n.remove())
        visibleLabel = (clone.textContent || '').replace(/\s+/g, ' ').trim()
      }
    }
    return {
      tag,
      isFile,
      visibleLabel,
      hasAriaLabel: el.hasAttribute('aria-label'),
      ariaLabelAttr: el.getAttribute('aria-label'),
      labelsCount,
    }
  })

  const { node } = await cdp.send('DOM.describeNode', { objectId: handle._remoteObject?.objectId })
    .catch(async () => {
      // Fallback via Runtime.evaluate on the handle
      await cdp.send('DOM.enable')
      await cdp.send('Accessibility.enable')
      return { node: null }
    })

  let axRole = ''
  let axName = ''
  if (node && node.backendNodeId) {
    const { nodes } = await cdp.send('Accessibility.getPartialAXTree', {
      backendNodeId: node.backendNodeId,
      fetchRelatives: false,
    })
    const primary = nodes.find((n) => !n.ignored) || nodes[0]
    axRole = primary?.role?.value || ''
    axName = primary?.name?.value || ''
  } else {
    // Use Playwright's ariaSnapshot + DOM computation via CDP getFullAXTree matched by unique marker
    await handle.evaluate((el) => el.setAttribute('data-ax-probe', 'active'))
    const doc = await cdp.send('DOM.getDocument', { depth: -1 })
    const q = await cdp.send('DOM.querySelector', {
      nodeId: doc.root.nodeId,
      selector: '[data-ax-probe="active"]',
    })
    const desc = await cdp.send('DOM.describeNode', { nodeId: q.nodeId })
    const { nodes } = await cdp.send('Accessibility.getPartialAXTree', {
      backendNodeId: desc.node.backendNodeId,
      fetchRelatives: false,
    })
    await handle.evaluate((el) => el.removeAttribute('data-ax-probe'))
    const primary = nodes.find((n) => !n.ignored) || nodes[0]
    axRole = primary?.role?.value || ''
    axName = primary?.name?.value || ''
  }

  const normalizedVisible = domInfo.visibleLabel.replace(/\s+/g, ' ').trim()
  const normalizedAx = axName.replace(/\s+/g, ' ').trim()
  const sc253Pass = normalizedVisible.length > 0 && normalizedAx.toLowerCase().includes(normalizedVisible.toLowerCase())

  return {
    ...domInfo,
    visibleLabel: normalizedVisible,
    axRole,
    axName: normalizedAx,
    sc253Pass,
  }
}

async function run() {
  const launchOpts = {}
  if (process.env.CHROME_EXECUTABLE) {
    launchOpts.executablePath = process.env.CHROME_EXECUTABLE
  } else {
    try {
      await fs.access('/opt/google/chrome/chrome')
      launchOpts.executablePath = '/opt/google/chrome/chrome'
    } catch {
      // Use Playwright default Chromium.
    }
  }
  const browser = await chromium.launch(launchOpts)
  const results = []
  const errors = []

  const entity = {
    id: 1,
    nombre: 'Comercio Accesible',
    cuit: '20123456789',
    rol: 'administration',
    rol_nombre: 'Administración',
    capacidades: [
      'read_business_data',
      'download_attachments',
      'manage_suppliers',
      'manage_draft_documents',
      'manage_reviewed_documents',
      'review_documents',
      'sell_pos',
      'record_supplier_payments',
      'reverse_supplier_payments',
      'reconcile_financial_data',
    ],
  }
  const centro = { id: 10, nombre: 'Centro' }
  const supplier = { id: 20, razon_social: 'Proveedor de prueba', cuit: '30712345678' }
  const archivedPayable = {
    id: 91,
    documento_id: 1,
    referencia: 'Factura 00001-00000002',
    outlet: { id: 11, nombre: 'Norte' },
    supplier,
    moneda: 'ARS',
    fecha_emision: '2026-10-09',
    fecha_vencimiento: null,
    importe_original: '50.00',
    saldo: '50.00',
    estado: 'open',
    estado_nombre: 'Pendiente',
    vencida: false,
    registrada: '2026-10-10T00:00:00Z',
    archivada: true,
    movimientos: [],
  }
  const archivedPayment = {
    id: 55,
    outlet: centro,
    supplier,
    moneda: 'ARS',
    total: '30.00',
    metodo: 'cash',
    metodo_nombre: 'Efectivo',
    referencia: 'PAGO ARCHIVADO',
    estado: 'posted',
    estado_nombre: 'Registrado',
    tipo: 'payment',
    reversion_de: null,
    motivo_reversion: '',
    creado: '2026-10-10T00:00:00Z',
    registrado: '2026-10-10T00:05:00Z',
    tiene_comprobante: true,
    archivado: true,
    idempotency_key: 'archived-payment-55',
    aplicaciones: [],
  }
  const sampleDoc = {
    id: 101,
    entity_id: 1,
    tipo: 'invoice',
    tipo_nombre: 'Factura',
    letra: 'A',
    punto_venta: 1,
    numero: '00000101',
    referencia: 'Factura A 00001-00000101',
    fecha_emision: '2026-10-15',
    fecha_vencimiento: null,
    moneda: 'ARS',
    neto: '1033.06',
    iva: '216.94',
    total: '1250.00',
    estado: 'draft',
    estado_nombre: 'Borrador',
    supplier,
    outlet: centro,
    observaciones: '',
    adjuntos: [],
    tiene_adjuntos: false,
  }
  const sampleRun = {
    id: 1,
    entity_id: 1,
    outlet_ids: [10],
    state: 'draft',
    revision: 1,
    match_reference: false,
    unresolved_count: null,
    counts: { sources: 0, rows: 0, confirmed: 0, rejected: 0 },
    sources: [],
  }

  try {
    // 1. POS cart remove button ("Quitar uno" -> "Quitar uno — Café doble")
    {
      const context = await browser.newContext({ viewport: { width: 1280, height: 860 }, serviceWorkers: 'block' })
      await context.addInitScript(() => {
        Object.defineProperty(navigator, 'onLine', { get: () => true })
        Object.defineProperty(navigator, 'serviceWorker', {
          configurable: true,
          value: {
            controller: {},
            addEventListener: () => {},
            register: async () => ({}),
          },
        })
      })
      await context.route('**/*', async (route) => {
        const u = new URL(route.request().url())
        if (u.origin !== product) return route.abort()
        const asset = serveBuiltAsset(route, u.pathname)
        if (asset) return asset
        const json = (data, status = 200) => route.fulfill({ status, json: data })
        if (u.pathname === '/api/v1/auth/csrf') return json({})
        if (u.pathname === '/api/v1/auth/me') return json({ usuario: 'qa-pos' })
        if (u.pathname === '/api/v1/entities') return json([entity])
        if (u.pathname === '/api/v1/entities/1/outlets') return json([centro])
        if (u.pathname === '/api/v1/entities/1/outlets/10/pos/catalog') {
          return json({
            actor_id: 3,
            moneda: 'ARS',
            productos: [
              { id: 7, nombre: 'Café doble', revision: 1, precio_centavos: 450000, activo: true },
            ],
            table_checks: false,
          })
        }
        return json({})
      })
      const page = await context.newPage()
      page.on('pageerror', (e) => errors.push(`POS: ${e.message}`))
      const cdp = await context.newCDPSession(page)
      await cdp.send('DOM.enable')
      await cdp.send('Accessibility.enable')

      await page.goto(`${product}/pos?entidad=1&local=10`)
      const enableBtn = page.getByRole('button', { name: 'Habilitar caja en esta pestaña' })
      await enableBtn.waitFor({ state: 'visible', timeout: 5000 })
      await enableBtn.click()
      await page.getByRole('button', { name: 'Agregar Café doble' }).click({ timeout: 5000 })
      const removeBtn = page.getByRole('button', { name: /Quitar uno/ })
      await removeBtn.waitFor({ state: 'visible', timeout: 5000 })
      const ax = await inspectAX(page, cdp, removeBtn)
      assert.equal(ax.visibleLabel, 'Quitar uno')
      assert.equal(ax.axName, 'Quitar uno — Café doble')
      assert.equal(ax.sc253Pass, true)
      results.push({ control: 'POS cart remove button', ...ax })
      if (shotsDir) {
        await page.screenshot({ path: path.join(shotsDir, 'pos-cart-remove-a11y.png'), fullPage: false })
      }
      await context.close()
    }

    // 2 & 3. Archived treasury payable & payment buttons
    {
      const context = await browser.newContext({ viewport: { width: 1280, height: 860 }, serviceWorkers: 'block' })
      await context.route('**/*', async (route) => {
        const u = new URL(route.request().url())
        if (u.origin !== product) return route.abort()
        const asset = serveBuiltAsset(route, u.pathname)
        if (asset) return asset
        const json = (data, status = 200) => route.fulfill({ status, json: data })
        if (u.pathname === '/api/v1/auth/csrf') return json({})
        if (u.pathname === '/api/v1/auth/me') return json({ usuario: 'qa-treasury' })
        if (u.pathname === '/api/v1/entities') return json([entity])
        if (u.pathname === '/api/v1/entities/1/outlets') return json([])
        if (u.pathname === '/api/v1/ocr/config') return json({ habilitado: false, mensaje: '' })
        if (u.pathname.endsWith('/totals')) return json({ cantidad: 0, totales: [] })
        if (u.pathname === '/api/v1/entities/1/payables') return json([archivedPayable])
        if (u.pathname === '/api/v1/entities/1/payments') return json([archivedPayment])
        if (u.pathname === '/api/v1/entities/1/documents') return json([])
        return json([])
      })
      const page = await context.newPage()
      page.on('pageerror', (e) => errors.push(`Treasury: ${e.message}`))
      const cdp = await context.newCDPSession(page)
      await cdp.send('DOM.enable')
      await cdp.send('Accessibility.enable')

      await page.goto(`${product}/`)
      await page.getByRole('button', { name: /Historial de tesorería|Pagos a proveedores/i }).click()

      const payableBtn = page.getByRole('button', { name: /Ver movimientos · Local cerrado/ })
      await payableBtn.waitFor({ state: 'visible', timeout: 5000 })
      const payableAx = await inspectAX(page, cdp, payableBtn)
      assert.equal(payableAx.visibleLabel, 'Ver movimientos · Local cerrado')
      assert.equal(payableAx.axName, 'Ver movimientos · Local cerrado (Factura 00001-00000002)')
      assert.equal(payableAx.sc253Pass, true)
      results.push({ control: 'Archived treasury payable button', ...payableAx })

      const paymentBtn = page.getByRole('button', { name: /Ver · Local cerrado/ })
      await paymentBtn.waitFor({ state: 'visible', timeout: 5000 })
      const paymentAx = await inspectAX(page, cdp, paymentBtn)
      assert.equal(paymentAx.visibleLabel, 'Ver · Local cerrado')
      assert.equal(paymentAx.axName, 'Ver · Local cerrado (pago #55)')
      assert.equal(paymentAx.sc253Pass, true)
      results.push({ control: 'Archived treasury payment button', ...paymentAx })

      if (shotsDir) {
        await page.screenshot({ path: path.join(shotsDir, 'treasury-archived-a11y.png'), fullPage: false })
      }
      await context.close()
    }

    // 4, 5 & 6. OCR picker, Document attachment picker, and Reconciliation CSV picker (before + after file selection)
    {
      const context = await browser.newContext({ viewport: { width: 1280, height: 900 }, serviceWorkers: 'block' })
      await context.route('**/*', async (route) => {
        const u = new URL(route.request().url())
        if (u.origin !== product) return route.abort()
        const asset = serveBuiltAsset(route, u.pathname)
        if (asset) return asset
        const json = (data, status = 200) => route.fulfill({ status, json: data })
        if (u.pathname === '/api/v1/auth/csrf') return json({})
        if (u.pathname === '/api/v1/auth/me') return json({ usuario: 'qa-docs' })
        if (u.pathname === '/api/v1/entities') return json([entity])
        if (u.pathname === '/api/v1/entities/1/outlets') return json([centro])
        if (u.pathname === '/api/v1/entities/1/suppliers') return json([supplier])
        if (u.pathname === '/api/v1/ocr/config') {
          return json({ habilitado: true, mensaje: 'OCR disponible para comprobantes privados.', version_aviso: 'v1' })
        }
        if (u.pathname.endsWith('/totals')) return json({ cantidad: 1, totales: [{ moneda: 'ARS', total: '1250.00' }] })
        if (u.pathname === '/api/v1/entities/1/documents') return json([sampleDoc])
        if (u.pathname === '/api/v1/entities/1/documents/101') return json(sampleDoc)
        if (u.pathname === '/api/v1/entities/1/reconciliations') return json([sampleRun])
        if (u.pathname === '/api/v1/entities/1/reconciliations/1') return json(sampleRun)
        return json([])
      })
      const page = await context.newPage()
      page.on('pageerror', (e) => errors.push(`Docs/Reconcil: ${e.message}`))
      const cdp = await context.newCDPSession(page)
      await cdp.send('DOM.enable')
      await cdp.send('Accessibility.enable')

      await page.goto(`${product}/`)
      await page.getByRole('button', { name: /Comprobantes de compras/i }).first().click({ timeout: 5000 })

      // Control 4: Document attachment file picker (select existing document first)
      await page.locator('.document-row').first().click({ timeout: 5000 })
      const attachInput = page.locator('input[data-picker="document-attachment"]')
      await attachInput.waitFor({ state: 'attached', timeout: 5000 })
      const attachBefore = await inspectAX(page, cdp, attachInput)
      assert.equal(attachBefore.hasAriaLabel, false)
      assert.equal(attachBefore.labelsCount, 1)
      assert.equal(attachBefore.visibleLabel, 'Elegir archivo')
      assert.equal(attachBefore.axName, 'Elegir archivo (archivo adjunto)')
      assert.equal(attachBefore.sc253Pass, true)

      await attachInput.setInputFiles({
        name: 'comprobante-mayo.png',
        mimeType: 'image/png',
        buffer: Buffer.from([0x89, 0x50, 0x4e, 0x47]),
      })
      const attachAfter = await inspectAX(page, cdp, attachInput)
      assert.equal(attachAfter.visibleLabel, 'comprobante-mayo.png')
      assert.equal(attachAfter.axName, 'comprobante-mayo.png (archivo adjunto)')
      assert.equal(attachAfter.sc253Pass, true)
      results.push({ control: 'Document attachment file picker', before: attachBefore, after: attachAfter, sc253Pass: true })

      if (shotsDir) {
        await page.screenshot({ path: path.join(shotsDir, 'documents-pickers-selected-a11y.png'), fullPage: false })
      }

      // Control 5: OCR file picker (open new document / OCR intake form)
      await page.locator('.new-button').click({ timeout: 5000 })
      const ocrInput = page.locator('input[data-picker="ocr-intake"]')
      await ocrInput.waitFor({ state: 'attached', timeout: 5000 })
      const ocrBefore = await inspectAX(page, cdp, ocrInput)
      assert.equal(ocrBefore.hasAriaLabel, false)
      assert.equal(ocrBefore.labelsCount, 1)
      assert.equal(ocrBefore.visibleLabel, 'Elegir PDF o foto')
      assert.equal(ocrBefore.axName, 'Elegir PDF o foto (archivo para OCR)')
      assert.equal(ocrBefore.sc253Pass, true)

      await ocrInput.setInputFiles({
        name: 'factura-abril.pdf',
        mimeType: 'application/pdf',
        buffer: Buffer.from('%PDF-1.4\n%synthetic'),
      })
      const ocrAfter = await inspectAX(page, cdp, ocrInput)
      assert.equal(ocrAfter.visibleLabel, 'factura-abril.pdf')
      assert.equal(ocrAfter.axName, 'factura-abril.pdf (archivo para OCR)')
      assert.equal(ocrAfter.sc253Pass, true)
      results.push({ control: 'OCR file picker', before: ocrBefore, after: ocrAfter, sc253Pass: true })

      if (shotsDir) {
        await page.screenshot({ path: path.join(shotsDir, 'ocr-picker-selected-a11y.png'), fullPage: false })
      }

      // Control 6: Reconciliation CSV file picker
      await page.goto(`${product}/`)
      await page.getByRole('button', { name: /Conciliación financiera/i }).first().click({ timeout: 5000 })
      const csvInput = page.locator('input[data-picker="reconciliation-csv"]')
      if (!(await csvInput.count())) {
        await page.getByRole('button', { name: /#1|Abrir/i }).first().click({ timeout: 5000 })
      }
      await csvInput.waitFor({ state: 'attached', timeout: 5000 })
      const csvBefore = await inspectAX(page, cdp, csvInput)
      assert.equal(csvBefore.hasAriaLabel, false)
      assert.equal(csvBefore.labelsCount, 1)
      assert.equal(csvBefore.visibleLabel, 'Elegir CSV')
      assert.equal(csvBefore.axName, 'Elegir CSV (archivo CSV)')
      assert.equal(csvBefore.sc253Pass, true)

      await csvInput.setInputFiles({
        name: 'movimientos-banco.csv',
        mimeType: 'text/csv',
        buffer: Buffer.from('fecha,importe\n2026-10-15,100.00\n'),
      })
      const csvAfter = await inspectAX(page, cdp, csvInput)
      assert.equal(csvAfter.visibleLabel, 'movimientos-banco.csv')
      assert.equal(csvAfter.axName, 'movimientos-banco.csv (archivo CSV)')
      assert.equal(csvAfter.sc253Pass, true)
      results.push({ control: 'Reconciliation CSV file picker', before: csvBefore, after: csvAfter, sc253Pass: true })

      if (shotsDir) {
        await page.screenshot({ path: path.join(shotsDir, 'reconciliation-csv-selected-a11y.png'), fullPage: false })
      }
      await context.close()
    }
  } finally {
    await browser.close()
  }

  assert.deepEqual(errors, [], `Browser page errors: ${errors.join('; ')}`)
  const summary = {
    standard: 'WCAG 2.2 Level A SC 2.5.3 Label in Name',
    controlsChecked: results.length,
    allPassed: results.every((r) => r.sc253Pass),
    results,
  }
  if (reportPath) {
    await fs.mkdir(path.dirname(reportPath), { recursive: true })
    await fs.writeFile(reportPath, JSON.stringify(summary, null, 2) + '\n')
  }
  console.log(JSON.stringify(summary, null, 2))
}

run().catch((err) => {
  console.error(err)
  process.exit(1)
})
