import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'

import { describe, expect, it } from 'vitest'

describe('WCAG 2.2 SC 2.5.3 Label in Name', () => {
  it('keeps POS cart remove button accessible name starting with visible "Quitar uno"', () => {
    const pos = readFileSync(resolve(__dirname, '../src/pos/PosApp.vue'), 'utf-8')
    expect(pos).toContain(':aria-label="`Quitar uno — ${row.nombre}`"')
    expect(pos).not.toContain(':aria-label="`Quitar ${row.nombre}`"')
  })

  it('keeps archived treasury action buttons including "Local cerrado" in their accessible names', () => {
    const app = readFileSync(resolve(__dirname, '../src/App.vue'), 'utf-8')
    expect(app).toContain(':aria-label="`Ver movimientos · Local cerrado (${item.referencia})`"')
    expect(app).toContain(':aria-label="`Ver · Local cerrado (pago #${payment.id})`"')
    expect(app).not.toContain(':aria-label="`Ver movimientos de ${item.referencia}`"')
    expect(app).not.toContain(':aria-label="`Ver pago archivado #${payment.id}`"')
  })

  it('does not override visible file-picker labels with mismatched aria-label attributes', () => {
    const app = readFileSync(resolve(__dirname, '../src/App.vue'), 'utf-8')
    const recon = readFileSync(resolve(__dirname, '../src/components/ReconciliationPanel.vue'), 'utf-8')

    expect(app).not.toContain('aria-label="Archivo para OCR"')
    expect(app).not.toContain('aria-label="Archivo adjunto"')
    expect(recon).not.toContain('aria-label="Archivo CSV"')

    expect(app).toContain('<span class="sr-only"> (archivo para OCR)</span>')
    expect(app).toContain('<span class="sr-only"> (archivo adjunto)</span>')
    expect(recon).toContain('<span class="sr-only"> (archivo CSV)</span>')
  })

  it('defines .sr-only visually hidden helper in shared stylesheet', () => {
    const css = readFileSync(resolve(__dirname, '../src/style.css'), 'utf-8')
    expect(css).toContain('.sr-only {')
  })
})
