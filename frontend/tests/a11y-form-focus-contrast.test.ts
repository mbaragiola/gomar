import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'

const styleCss = readFileSync(resolve(import.meta.dirname, '../src/style.css'), 'utf8')
const moduleGridVue = readFileSync(resolve(import.meta.dirname, '../src/components/StaffModuleGrid.vue'), 'utf8')

function relativeLuminance(hex: string): number {
  const clean = hex.replace('#', '')
  const channels = [0, 2, 4].map((offset) => {
    const srgb = Number.parseInt(clean.slice(offset, offset + 2), 16) / 255
    return srgb <= 0.04045 ? srgb / 12.92 : ((srgb + 0.055) / 1.055) ** 2.4
  })
  return 0.2126 * channels[0] + 0.7152 * channels[1] + 0.0722 * channels[2]
}

function contrastRatio(hexA: string, hexB: string): number {
  const la = relativeLuminance(hexA)
  const lb = relativeLuminance(hexB)
  return (Math.max(la, lb) + 0.05) / (Math.min(la, lb) + 0.05)
}

function tokenHex(source: string, token: string): string {
  const match = source.match(new RegExp(`${token}:\\s*(#[0-9a-fA-F]{6})`))
  if (!match) throw new Error(`Missing token ${token}`)
  return match[1]
}

describe('WCAG 2.2 SC 2.4.7 & SC 1.4.11 form control focus and border contrast', () => {
  it('light and dark control border tokens meet >= 3:1 non-text contrast', () => {
    const lightBlock = styleCss.slice(0, styleCss.indexOf(':root[data-theme="dark"]'))
    const darkBlock = styleCss.slice(
      styleCss.indexOf(':root[data-theme="dark"]'),
      styleCss.indexOf('@media (prefers-color-scheme: dark)'),
    )

    const lightControlLine = tokenHex(lightBlock, '--control-line')
    const lightPaper = tokenHex(lightBlock, '--paper')
    const lightPanel = tokenHex(lightBlock, '--panel')
    const lightAccent = tokenHex(lightBlock, '--accent')

    expect(contrastRatio(lightControlLine, lightPaper)).toBeGreaterThanOrEqual(3.0)
    expect(contrastRatio(lightControlLine, lightPanel)).toBeGreaterThanOrEqual(3.0)
    expect(contrastRatio(lightAccent, lightPaper)).toBeGreaterThanOrEqual(7.0)
    expect(contrastRatio(lightAccent, lightPanel)).toBeGreaterThanOrEqual(7.0)

    const darkControlLine = tokenHex(darkBlock, '--control-line')
    const darkControl = tokenHex(darkBlock, '--control')
    const darkPaper = tokenHex(darkBlock, '--paper')
    const darkPanel = tokenHex(darkBlock, '--panel')
    const darkAccent = tokenHex(darkBlock, '--accent')

    expect(contrastRatio(darkControlLine, darkControl)).toBeGreaterThanOrEqual(3.0)
    expect(contrastRatio(darkControlLine, darkPaper)).toBeGreaterThanOrEqual(3.0)
    expect(contrastRatio(darkControlLine, darkPanel)).toBeGreaterThanOrEqual(3.0)
    expect(contrastRatio(darkAccent, darkPaper)).toBeGreaterThanOrEqual(7.0)
    expect(contrastRatio(darkAccent, darkPanel)).toBeGreaterThanOrEqual(7.0)
  })

  it('dashboard tile control border tokens meet >= 3:1 in light and dark themes', () => {
    const lightDash = styleCss.slice(
      styleCss.indexOf('.staff-dashboard-shell {'),
      styleCss.indexOf(':root[data-theme="dark"] .staff-dashboard-shell'),
    )
    const darkDash = styleCss.slice(
      styleCss.indexOf(':root[data-theme="dark"] .staff-dashboard-shell'),
      styleCss.indexOf('@media (prefers-color-scheme: dark)', styleCss.indexOf('.staff-dashboard-shell {')),
    )

    const lightDashBorder = tokenHex(lightDash, '--dashboard-control-line')
    const lightDashGround = tokenHex(lightDash, '--dashboard-ground')
    expect(contrastRatio(lightDashBorder, '#ffffff')).toBeGreaterThanOrEqual(3.0)
    expect(contrastRatio(lightDashBorder, lightDashGround)).toBeGreaterThanOrEqual(3.0)

    const darkDashBorder = tokenHex(darkDash, '--dashboard-control-line')
    const darkDashPaper = tokenHex(darkDash, '--dashboard-paper')
    const darkDashGround = tokenHex(darkDash, '--dashboard-ground')
    expect(contrastRatio(darkDashBorder, darkDashPaper)).toBeGreaterThanOrEqual(3.0)
    expect(contrastRatio(darkDashBorder, darkDashGround)).toBeGreaterThanOrEqual(3.0)

    expect(moduleGridVue).toContain('border: 1px solid var(--_control-line);')
    expect(moduleGridVue).toContain('@media (forced-colors: active)')
  })

  it('restores visible focus outlines on form inputs, file pickers, and forced-colors mode', () => {
    expect(styleCss).not.toMatch(/input,\s*select,\s*textarea\s*\{[^}]*outline:\s*none/)
    expect(styleCss).toContain('input:focus-visible, select:focus-visible, textarea:focus-visible { border-color: var(--accent); outline: 2px solid var(--accent);')
    expect(styleCss).toContain('.file-picker:focus-within')
    expect(styleCss).toContain('.file-picker:has(input:focus-visible)')
    expect(styleCss).toContain('.staff-integration { display: inline-flex; align-items: center; gap: .45rem; min-height: 44px; padding: .5rem .75rem; border: 1px solid var(--control-line);')
    expect(styleCss).toContain('@media (forced-colors: active)')
    expect(styleCss).toContain('outline: 2px solid Highlight;')
  })
})
