/* Real Chromium WCAG 2.2 SC 2.4.7 (Focus Visible) & SC 1.4.11 (Non-text Contrast) E2E check. */
const assert = require('node:assert/strict')
const fs = require('node:fs/promises')
const path = require('node:path')

const pwModule = process.env.GOMAR_DASHBOARD_PLAYWRIGHT || 'playwright-core'
const { chromium } = require(pwModule)

const root = process.argv[2]
assert.ok(root && path.isAbsolute(root), 'Pass absolute path to built var/static directory')

function flagValue(name) {
  const idx = process.argv.indexOf(name)
  return idx >= 0 ? process.argv[idx + 1] : undefined
}

const reportPath = flagValue('--report')
const shotsDir = flagValue('--shots')
const product = 'https://product.gomar.test'

function serveBuiltAsset(route, pathname) {
  if (pathname !== '/' && !pathname.startsWith('/static/')) return null
  const name = pathname === '/' ? 'index.html' : path.basename(pathname)
  if (!['index.html', 'app.js', 'style.css'].includes(name) && !/^chunk-[\w.-]+\.js$/.test(name)) {
    return route.fulfill({ status: 404 })
  }
  const contentType = name.endsWith('.html')
    ? 'text/html; charset=utf-8'
    : name.endsWith('.js')
      ? 'application/javascript; charset=utf-8'
      : 'text/css; charset=utf-8'
  return fs.readFile(path.join(root, name)).then((body) => route.fulfill({ contentType, body }))
}

function parseRgb(str) {
  const m = String(str).match(/rgba?\(\s*([\d.]+)[,\s]+([\d.]+)[,\s]+([\d.]+)(?:[,\s/]+([\d.]+))?\s*\)/)
  if (!m) return null
  return { r: Number(m[1]), g: Number(m[2]), b: Number(m[3]), a: m[4] === undefined ? 1 : Number(m[4]) }
}

function luminance({ r, g, b }) {
  const ch = [r, g, b].map((v) => {
    const s = v / 255
    return s <= 0.04045 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4
  })
  return 0.2126 * ch[0] + 0.7152 * ch[1] + 0.0722 * ch[2]
}

function contrast(rgbA, rgbB) {
  const la = luminance(rgbA)
  const lb = luminance(rgbB)
  return (Math.max(la, lb) + 0.05) / (Math.min(la, lb) + 0.05)
}

async function tabUntilFocused(page, locator, maxTabs = 45) {
  const handle = await locator.elementHandle({ timeout: 5000 })
  assert.ok(handle, 'Target element not found for keyboard focus')
  // Focus body or first focusable ancestor before tabbing if needed, or tab forward cleanly.
  await page.evaluate(() => {
    if (document.activeElement && document.activeElement !== document.body) {
      document.activeElement.blur()
    }
  })
  for (let i = 0; i < maxTabs; i++) {
    await page.keyboard.press('Tab')
    const matched = await handle.evaluate((el) => document.activeElement === el)
    if (matched) return
  }
  throw new Error('Could not reach target element via keyboard Tab')
}

async function measureControl(locator) {
  return locator.evaluate((el) => {
    const cs = getComputedStyle(el)
    const parentBg = (() => {
      let cur = el.parentElement
      while (cur) {
        const bg = getComputedStyle(cur).backgroundColor
        if (bg && bg !== 'rgba(0, 0, 0, 0)' && bg !== 'transparent') return bg
        cur = cur.parentElement
      }
      return getComputedStyle(document.documentElement).backgroundColor
    })()
    return {
      borderColor: cs.borderTopColor,
      backgroundColor: cs.backgroundColor,
      parentBackgroundColor: parentBg,
      outlineStyle: cs.outlineStyle,
      outlineWidth: parseFloat(cs.outlineWidth) || 0,
      outlineColor: cs.outlineColor,
      matchesFocusVisible: el.matches(':focus-visible'),
      matchesFocusWithin: el.matches(':focus-within'),
    }
  })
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
      // Use default Playwright Chromium.
    }
  }
  const browser = await chromium.launch(launchOpts)
  const errors = []
  const measurements = []

  const entity = {
    id: 1,
    nombre: 'Comercio Contraste',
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
      'reconcile_financial_data',
    ],
  }
  const centro = { id: 10, nombre: 'Centro' }
  const supplier = { id: 20, razon_social: 'Proveedor Contraste', cuit: '30712345678' }

  async function setupPage(theme, forcedColors = false) {
    const context = await browser.newContext({
      viewport: { width: 1280, height: 860 },
      serviceWorkers: 'block',
      forcedColors: forcedColors ? 'active' : 'none',
    })
    await context.route('**/*', async (route) => {
      const u = new URL(route.request().url())
      if (u.origin !== product) return route.abort()
      const asset = serveBuiltAsset(route, u.pathname)
      if (asset) return asset
      const json = (data, status = 200) => route.fulfill({ status, json: data })
      if (u.pathname === '/api/v1/auth/csrf') return json({})
      if (u.pathname === '/api/v1/auth/me') return json({ usuario: 'qa-a11y' })
      if (u.pathname === '/api/v1/entities') return json([entity])
      if (u.pathname === '/api/v1/entities/1/outlets') return json([centro])
      if (u.pathname === '/api/v1/entities/1/suppliers') return json([supplier])
      if (u.pathname === '/api/v1/ocr/config') {
        return json({ habilitado: true, mensaje: 'OCR disponible.', version_aviso: 'v1' })
      }
      if (u.pathname.endsWith('/totals')) return json({ cantidad: 0, totales: [] })
      if (u.pathname === '/api/v1/entities/1/documents') return json([])
      return json([])
    })
    const page = await context.newPage()
    page.on('pageerror', (e) => errors.push(e.message))
    await page.goto(`${product}/`)
    await page.evaluate((t) => {
      document.documentElement.setAttribute('data-theme', t)
    }, theme)
    return { context, page }
  }

  try {
    for (const theme of ['light', 'dark']) {
      const { context, page } = await setupPage(theme, false)

      // 1. Staff dashboard module tile border contrast + keyboard focus outline
      const tile = page.locator('.module-tile[data-module="documentos"]')
      await tile.waitFor({ state: 'visible', timeout: 5000 })
      const tileIdle = await measureControl(tile)
      const tileBorderVsSelf = contrast(parseRgb(tileIdle.borderColor), parseRgb(tileIdle.backgroundColor))
      const tileBorderVsParent = contrast(parseRgb(tileIdle.borderColor), parseRgb(tileIdle.parentBackgroundColor))
      assert.ok(tileBorderVsSelf >= 3.0, `${theme} .module-tile border vs card bg ${tileBorderVsSelf.toFixed(2)} < 3.0`)
      assert.ok(tileBorderVsParent >= 3.0, `${theme} .module-tile border vs ground ${tileBorderVsParent.toFixed(2)} < 3.0`)

      await tabUntilFocused(page, tile)
      const tileFocused = await measureControl(tile)
      assert.equal(tileFocused.matchesFocusVisible, true)
      assert.equal(tileFocused.outlineStyle, 'solid')
      assert.ok(tileFocused.outlineWidth >= 2, `${theme} .module-tile outlineWidth ${tileFocused.outlineWidth} < 2`)
      measurements.push({
        theme,
        control: '.module-tile',
        borderVsCard: Number(tileBorderVsSelf.toFixed(2)),
        borderVsGround: Number(tileBorderVsParent.toFixed(2)),
        focusOutlineWidth: tileFocused.outlineWidth,
        focusOutlineStyle: tileFocused.outlineStyle,
      })

      // 2. Context <select> border contrast + keyboard Tab focus outline
      const entitySelect = page.locator('.staff-context select').first()
      const selectIdle = await measureControl(entitySelect)
      const selectBorderVsSelf = contrast(parseRgb(selectIdle.borderColor), parseRgb(selectIdle.backgroundColor))
      const selectBorderVsParent = contrast(parseRgb(selectIdle.borderColor), parseRgb(selectIdle.parentBackgroundColor))
      assert.ok(selectBorderVsSelf >= 3.0, `${theme} select border vs bg ${selectBorderVsSelf.toFixed(2)} < 3.0`)
      assert.ok(selectBorderVsParent >= 3.0, `${theme} select border vs parent ${selectBorderVsParent.toFixed(2)} < 3.0`)

      await tabUntilFocused(page, entitySelect)
      const selectFocused = await measureControl(entitySelect)
      assert.equal(selectFocused.matchesFocusVisible, true)
      assert.equal(selectFocused.outlineStyle, 'solid')
      assert.ok(selectFocused.outlineWidth >= 2)
      const selectOutlineCr = contrast(parseRgb(selectFocused.outlineColor), parseRgb(selectFocused.parentBackgroundColor))
      assert.ok(selectOutlineCr >= 7.0, `${theme} select outline contrast ${selectOutlineCr.toFixed(2)} < 7.0`)
      measurements.push({
        theme,
        control: 'select (staff-context)',
        borderVsControl: Number(selectBorderVsSelf.toFixed(2)),
        borderVsPanel: Number(selectBorderVsParent.toFixed(2)),
        focusOutlineWidth: selectFocused.outlineWidth,
        focusOutlineContrast: Number(selectOutlineCr.toFixed(2)),
      })

      if (shotsDir) {
        await page.screenshot({ path: path.join(shotsDir, `dashboard-${theme}-focus.png`) })
      }

      // 3. Open Comprobantes -> Nuevo comprobante: verify <input>, <textarea>, and .file-picker keyboard focus & border contrast
      await tile.click()
      await page.locator('.new-button').click({ timeout: 5000 })

      const ocrPickerLabel = page.locator('label.file-picker').filter({ has: page.locator('input[type="file"]') }).first()
      const ocrInput = ocrPickerLabel.locator('input[type="file"]')
      await ocrInput.waitFor({ state: 'attached', timeout: 5000 })

      const pickerIdle = await measureControl(ocrPickerLabel)
      const pickerBorderVsSelf = contrast(parseRgb(pickerIdle.borderColor), parseRgb(pickerIdle.backgroundColor))
      const pickerBorderVsPanel = contrast(parseRgb(pickerIdle.borderColor), parseRgb(pickerIdle.parentBackgroundColor))
      assert.ok(pickerBorderVsSelf >= 3.0, `${theme} .file-picker border vs control ${pickerBorderVsSelf.toFixed(2)} < 3.0`)
      assert.ok(pickerBorderVsPanel >= 3.0, `${theme} .file-picker border vs panel ${pickerBorderVsPanel.toFixed(2)} < 3.0`)

      await tabUntilFocused(page, ocrInput, 60)
      const pickerFocused = await measureControl(ocrPickerLabel)
      assert.equal(pickerFocused.matchesFocusWithin, true)
      assert.equal(pickerFocused.outlineStyle, 'solid')
      assert.ok(pickerFocused.outlineWidth >= 2, `${theme} .file-picker focus outlineWidth ${pickerFocused.outlineWidth} < 2`)
      const pickerOutlineCr = contrast(parseRgb(pickerFocused.outlineColor), parseRgb(pickerFocused.parentBackgroundColor))
      assert.ok(pickerOutlineCr >= 7.0, `${theme} .file-picker outline contrast ${pickerOutlineCr.toFixed(2)} < 7.0`)
      measurements.push({
        theme,
        control: '.file-picker (OCR upload)',
        borderVsControl: Number(pickerBorderVsSelf.toFixed(2)),
        borderVsPanel: Number(pickerBorderVsPanel.toFixed(2)),
        focusOutlineWidth: pickerFocused.outlineWidth,
        focusOutlineContrast: Number(pickerOutlineCr.toFixed(2)),
      })

      if (shotsDir) {
        await ocrPickerLabel.scrollIntoViewIfNeeded()
        await page.screenshot({ path: path.join(shotsDir, `file-picker-${theme}-focus.png`) })
      }

      // Check text <input> and <textarea> keyboard focus outlines
      const textInput = page.locator('.form-grid input[type="text"], .form-grid input[type="date"]').first()
      await tabUntilFocused(page, textInput, 60)
      const inputFocused = await measureControl(textInput)
      assert.equal(inputFocused.matchesFocusVisible, true)
      assert.equal(inputFocused.outlineStyle, 'solid')
      assert.ok(inputFocused.outlineWidth >= 2)
      const inputOutlineCr = contrast(parseRgb(inputFocused.outlineColor), parseRgb(inputFocused.parentBackgroundColor))
      assert.ok(inputOutlineCr >= 7.0, `${theme} input outline contrast ${inputOutlineCr.toFixed(2)} < 7.0`)
      measurements.push({
        theme,
        control: 'input (.form-grid)',
        focusOutlineWidth: inputFocused.outlineWidth,
        focusOutlineContrast: Number(inputOutlineCr.toFixed(2)),
      })

      const textarea = page.locator('.form-grid textarea').first()
      await tabUntilFocused(page, textarea, 65)
      const taFocused = await measureControl(textarea)
      assert.equal(taFocused.matchesFocusVisible, true)
      assert.equal(taFocused.outlineStyle, 'solid')
      assert.ok(taFocused.outlineWidth >= 2)
      measurements.push({
        theme,
        control: 'textarea (.form-grid)',
        focusOutlineWidth: taFocused.outlineWidth,
        focusOutlineStyle: taFocused.outlineStyle,
      })

      await context.close()
    }

    // 4. Forced-colors emulation (Windows High Contrast)
    {
      const { context, page } = await setupPage('light', true)
      const tile = page.locator('.module-tile[data-module="documentos"]')
      await tile.waitFor({ state: 'visible', timeout: 5000 })
      await tile.click()
      await page.locator('.new-button').click({ timeout: 5000 })

      const ocrPickerLabel = page.locator('label.file-picker').filter({ has: page.locator('input[type="file"]') }).first()
      const ocrInput = ocrPickerLabel.locator('input[type="file"]')
      await tabUntilFocused(page, ocrInput, 60)
      const fcPicker = await measureControl(ocrPickerLabel)
      assert.equal(fcPicker.matchesFocusWithin, true)
      assert.equal(fcPicker.outlineStyle, 'solid')
      assert.ok(fcPicker.outlineWidth >= 2)
      measurements.push({
        theme: 'forced-colors',
        control: '.file-picker (OCR upload)',
        focusOutlineWidth: fcPicker.outlineWidth,
        focusOutlineStyle: fcPicker.outlineStyle,
        focusOutlineColor: fcPicker.outlineColor,
      })

      const textInput = page.locator('.form-grid input[type="text"], .form-grid input[type="date"]').first()
      await tabUntilFocused(page, textInput, 60)
      const fcInput = await measureControl(textInput)
      assert.equal(fcInput.matchesFocusVisible, true)
      assert.equal(fcInput.outlineStyle, 'solid')
      assert.ok(fcInput.outlineWidth >= 2)
      measurements.push({
        theme: 'forced-colors',
        control: 'input (.form-grid)',
        focusOutlineWidth: fcInput.outlineWidth,
        focusOutlineStyle: fcInput.outlineStyle,
        focusOutlineColor: fcInput.outlineColor,
      })

      if (shotsDir) {
        await page.screenshot({ path: path.join(shotsDir, 'forced-colors-focus.png') })
      }
      await context.close()
    }
  } finally {
    await browser.close()
  }

  assert.deepEqual(errors, [], `Browser page errors: ${errors.join('; ')}`)
  const summary = {
    standard: 'WCAG 2.2 Level AA SC 2.4.7 Focus Visible & SC 1.4.11 Non-text Contrast',
    allPassed: true,
    measurements,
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
