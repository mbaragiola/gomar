import { flushPromises, mount } from '@vue/test-utils'
import { expect, it, vi } from 'vitest'
import ManageEmployees from '../src/components/ManageEmployees.vue'

it('manages an older employee and returns to the first page', async () => {
  const path = '/api/v1/entities/12/employees'
  const old = { id: 9, username: 'turno-anterior', role: 'purchasing', status: 'active' }
  const recent = { ...old, id: 200, username: 'turno-reciente' }
  const respond = (body: unknown) => Promise.resolve(new Response(JSON.stringify(body)))
  const list = vi.fn((url: string, options: RequestInit) => {
    if (url === path) return respond({ employees: [recent], next_cursor: 'a-200' })
    if (url === path + '?before=a-200') return respond({ employees: [old] })
    if (url === path + '/9/reset' && options.method === 'POST') {
      return respond({ id: 9, organization: 12, username: old.username, temporary_password: 'a'.repeat(32), expires_at: '2026-12-01T08:30:00Z' })
    }
    if (url === path + '/9/disable' && options.method === 'POST') {
      old.status = 'disabled'
      return respond({})
    }
    throw new Error(`Unexpected request: ${url}`)
  })
  vi.stubGlobal('fetch', list)
  const page = mount(ManageEmployees, { attachTo: document.body, props: { organization: 12, outlets: [] } })
  const click = async (text: string) => {
    const control = page.findAll('button').find((button) => button.text() === text)!
    control.element.focus()
    await control.trigger('click')
    await flushPromises()
  }
  try {
    await flushPromises()
    expect(page.text()).not.toContain(old.username)
    await click('Más empleados')
    await click('Reemitir contraseña de turno-anterior')
    expect(document.activeElement?.getAttribute('aria-label')).toBe('Confirmar cambio de acceso')
    await click('Volver sin cambios')
    expect(document.activeElement?.textContent).toContain('Reemitir contraseña')
    await click('Reemitir contraseña de turno-anterior')
    await click('Confirmar reemplazo de contraseña')
    expect(page.get('[role="status"]').text()).toBe('Contraseña temporal disponible.')
    expect(page.text()).toContain('Mostrar contraseña temporal')
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    await click('Mostrar contraseña temporal')
    await click('Copiar contraseña')
    expect(page.get('[role="status"]').text()).toContain('manualmente')
    await vi.advanceTimersByTimeAsync(40000)
    expect(page.get('[role="status"]').text()).toContain('20 segundos')
    await click('Volver a contar 60 segundos')
    await vi.advanceTimersByTimeAsync(20001)
    expect(page.find('code').exists()).toBe(true)
    await vi.advanceTimersByTimeAsync(39999)
    expect(page.find('code').exists()).toBe(false)
    vi.useRealTimers()
    await click('Desactivar a turno-anterior')
    await click('Confirmar desactivación')
    expect(page.text()).toContain('turno-anterior · Compras · Desactivado')
    expect(page.text()).not.toContain('Reemitir contraseña de turno-anterior')
    expect(list.mock.calls.filter(([url]) => url === path + '?before=a-200')).toHaveLength(3)
    await click('Empleados anteriores')
    expect(page.text()).toContain('turno-reciente')
    expect(page.text()).not.toContain('turno-anterior')
  } finally {
    vi.useRealTimers()
    page.unmount()
    vi.unstubAllGlobals()
  }
})
