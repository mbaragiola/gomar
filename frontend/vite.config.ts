import { createHash } from 'node:crypto'
import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'
import { posShell } from './pos-shell-build'
import { themeBootstrap } from './theme-bootstrap'
import { readFileSync } from 'node:fs'

const appName = process.env.GOMAR_APP_NAME === 'Turnate' ? 'Turnate' : 'Gomar'

export default defineConfig({
  define: { __GOMAR_APP_NAME__: JSON.stringify(appName) },
  plugins: [
    vue(),
    posShell(appName),
    {
      name: 'gomar-first-paint',
      transformIndexHtml: {
        order: 'pre',
        handler: (html) => ({
          html: html.replace('<title>Gomar · Compras</title>', `<title>${appName} · Compras</title>`),
          tags: [{ tag: 'script', children: themeBootstrap, injectTo: 'head-prepend' }],
        }),
      },
      generateBundle() {
        if (appName !== 'Turnate') return
        const manifest = JSON.parse(readFileSync(new URL('./public/pwa/gomar.webmanifest', import.meta.url), 'utf8'))
        this.emitFile({
          type: 'asset',
          fileName: 'pwa/gomar.webmanifest',
          source: JSON.stringify({ ...manifest, name: appName, short_name: appName }),
        })
      },
    },
    {
      name: 'gomar-workspace-asset-versions',
      apply: 'build',
      transformIndexHtml(html, { bundle }) {
        const script = bundle?.['app.js']
        const style = bundle?.['style.css']
        if (script?.type !== 'chunk' || style?.type !== 'asset') this.error('Missing workspace assets.')
        const version = createHash('sha256').update(script.code).update(style.source).digest('hex')
        return html.replace(/"\/static\/(app\.js|style\.css)"/g, '"/static/$1?v=' + version + '"')
      },
    },
  ],
  base: '/static/',
  build: {
    outDir: '../var/static',
    emptyOutDir: true,
    manifest: true,
    cssCodeSplit: false,
    rollupOptions: {
      preserveEntrySignatures: 'strict',
      output: {
        entryFileNames: 'app.js',
        chunkFileNames: 'chunk-[name]-[hash].js',
        assetFileNames: (asset) => asset.names.some((name) => name.endsWith('.css')) ? 'style.css' : 'assets/[name][extname]',
      },
    },
  },
  test: {
    environment: 'jsdom',
    globals: true,
  },
})
