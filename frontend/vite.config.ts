import { createHash } from 'node:crypto'
import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'
import { posShell } from './pos-shell-build'
import { themeBootstrap } from './theme-bootstrap'

export default defineConfig({
  plugins: [
    vue(),
    posShell(),
    {
      name: 'gomar-first-paint',
      transformIndexHtml: {
        order: 'pre',
        handler: () => [{ tag: 'script', children: themeBootstrap, injectTo: 'head-prepend' }],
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
    rollupOptions: {
      output: {
        entryFileNames: 'app.js',
        assetFileNames: (asset) => asset.names.some((name) => name.endsWith('.css')) ? 'style.css' : 'assets/[name][extname]',
      },
    },
  },
  test: {
    environment: 'jsdom',
    globals: true,
  },
})
