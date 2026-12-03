import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import ThemeSelect from '../src/components/ThemeSelect.vue'
import { APP_THEME, appTheme } from '../src/theme'
import { addStaffManifest } from '../src/appInstall'

afterEach(() => {
  window.localStorage.clear()
  window.history.replaceState({}, '', '/')
  document.documentElement.removeAttribute('data-theme')
  document.querySelector('link[rel="manifest"]')?.remove()
})

describe('appearance', () => {
  it('applies explicit choices, remembers on reload, and clears for system', async () => {
    window.localStorage.setItem('gomar.theme', 'dark')
    const theme = appTheme(window)
    expect(theme.mode.value).toBe('dark')
    const panel = mount(ThemeSelect, { global: { provide: { [APP_THEME as symbol]: theme } } })
    expect(document.documentElement.dataset.theme).toBe('dark')
    await panel.get('select').setValue('light')
    expect(document.documentElement.dataset.theme).toBe('light')
    expect(appTheme(window).mode.value).toBe('light')
    await panel.get('select').setValue('system')
    expect(document.documentElement.dataset.theme).toBeUndefined()
    expect(window.localStorage.getItem('gomar.theme')).toBeNull()
    panel.unmount()
  })

  it('ignores invalid stored values and applies cross-tab changes', () => {
    window.localStorage.setItem('gomar.theme', 'nocturnal')
    const theme = appTheme(window)
    expect(theme.mode.value).toBe('system')
    window.dispatchEvent(new StorageEvent('storage', { key: 'gomar.theme', newValue: 'dark' }))
    expect(theme.mode.value).toBe('dark')
    window.dispatchEvent(new StorageEvent('storage', { key: 'gomar.theme', newValue: null }))
    expect(theme.mode.value).toBe('system')
  })
})

describe('staff installation', () => {
  it('adds one staff manifest and leaves the install prompt to the browser', () => {
    addStaffManifest(window)
    addStaffManifest(window)
    const manifest = document.head.querySelector('link[rel="manifest"]')
    expect(manifest?.getAttribute('href')).toBe('/static/pwa/gomar.webmanifest')
    expect(document.head.querySelectorAll('link[rel="manifest"]')).toHaveLength(1)
    const nativeEvent = new Event('beforeinstallprompt', { cancelable: true })
    window.dispatchEvent(nativeEvent)
    expect(nativeEvent.defaultPrevented).toBe(false)
  })

  it.each(['/reservas/local', '/pos', '/admin/'])('does not advertise installation on %s', (path) => {
    window.history.replaceState({}, '', path)
    addStaffManifest(window)
    expect(document.head.querySelector('link[rel="manifest"]')).toBeNull()
  })
})
