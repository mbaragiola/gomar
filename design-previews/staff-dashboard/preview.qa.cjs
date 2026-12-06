'use strict';
const assert = require('node:assert/strict');
const { mkdir } = require('node:fs/promises');
const { resolve } = require('node:path');
const { pathToFileURL } = require('node:url');
const { chromium } = require(process.env.GOMAR_DASHBOARD_PLAYWRIGHT);

async function main() {
  const out = resolve(process.argv[2]);
  await mkdir(out, {recursive:true});
  const browser = await chromium.launch({
    executablePath: process.env.CHROME_PATH || '/usr/bin/google-chrome',
    headless: true, chromiumSandbox: true,
  });
  try {
    const configurations = [
      [1280, 900, 'light', 'gomar-dashboard-desktop.png'],
      [390, 844, 'light', 'gomar-dashboard-mobile.png'],
      [390, 844, 'dark', 'gomar-dashboard-mobile-dark.png'],
      [320, 760, 'light', null],
    ];
    for (const [width, height, colorScheme, shot] of configurations) {
      const context = await browser.newContext({viewport: {width, height}, colorScheme, serviceWorkers:'block'});
      try {
        const page = await context.newPage();
        const problems = [];
        await page.route(/^https?:/, route => { problems.push('Unexpected external request: ' + route.request().url()); return route.abort(); });
        page.on('pageerror', error => problems.push(error.message));
        const url = pathToFileURL(resolve(__dirname, 'index.html')).href;
        await page.goto(url);
        const branch = page.getByLabel('Local activo');
        const theme = page.getByLabel('Tema');
        const names = page.locator('.card strong');
        assert.equal(await page.title(), 'Gomar · Vista previa del panel');
        assert.equal(await page.locator('html').getAttribute('lang'), 'es-AR');
        assert.equal(await names.count(), 6);
        const computedScheme = () => page.locator('html').evaluate(el => getComputedStyle(el).colorScheme);
        assert.equal(await computedScheme(), colorScheme);
        assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), width, 'horizontal overflow');
        assert.equal(await page.locator('.card').first().evaluate(el => el.getBoundingClientRect().height >= 44), true);
        if (shot) await page.screenshot({path:resolve(out, shot), fullPage:true});

        await page.keyboard.press('Tab');
        assert.equal(await page.locator(':focus').innerText(), 'Saltar a los módulos');
        await page.keyboard.press('Enter');
        assert.equal(await page.locator(':focus').getAttribute('id'), 'modulos');
        await page.keyboard.press('Tab');
        assert.equal(await page.locator(':focus').getAttribute('data-module'), 'caja');
        assert.equal(await page.locator(':focus-visible').evaluate(el => getComputedStyle(el).outlineStyle), 'solid');
        await page.keyboard.press('Enter');
        await page.locator('#detail').waitFor();
        assert.match(await page.locator('#detail').innerText(), /No se realizó ninguna acción/);

        await branch.selectOption('norte');
        assert.deepEqual(await names.allTextContents(), ['Caja', 'Stock', 'Manual del local']);
        assert.equal(await page.locator('#detail').isVisible(), false);
        await branch.selectOption('taller');
        assert.equal(await names.count(), 0);
        assert.equal(await page.locator('#empty').isVisible(), true);
        await branch.selectOption('centro');
        assert.equal(await names.count(), 6);

        await theme.selectOption('dark'); assert.equal(await computedScheme(), 'dark');
        await theme.selectOption('light'); assert.equal(await computedScheme(), 'light');
        await theme.selectOption('system'); assert.equal(await computedScheme(), colorScheme);
        assert.deepEqual(problems, []);
        console.log(`Chrome ${width}×${height} ${colorScheme}: branch scopes, empty state, keyboard, themes, no network`);
      } finally {
        await context.close();
      }
    }
  } finally {
    await browser.close();
  }
}
main().catch(error => { console.error(error); process.exitCode = 1; });
