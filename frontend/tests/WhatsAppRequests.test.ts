import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, expect, it, vi } from 'vitest'
import WhatsAppRequests from '../src/components/WhatsAppRequests.vue'

afterEach(() => { vi.unstubAllGlobals() })

it('alerts once for a waiting guest and distinguishes an actual reply from a claim', async () => {
  const item = { id: 'a', revision: 1, requested: 123, suffix: '1234', assigned: '', mine: false }
  const fetch = vi.fn()
  for (const row of [item, item, { ...item, mine: true, assigned: 'ana' }, { ...item, answered: 243 }]) {
    fetch.mockResolvedValueOnce(new Response(JSON.stringify([row])))
  }
  vi.stubGlobal('fetch', fetch)
  const panel = mount(WhatsAppRequests, { props: { path: '/reservations' } })
  const click = async (name: string) => {
    await panel.findAll('button').find(b => b.text() === name)!.trigger('click')
    await flushPromises()
  }
  await flushPromises()
  expect(panel.get('[role=alert]').text()).toContain('Nuevos pedidos')
  await click('Actualizar pedidos')
  expect(panel.find('[role=alert]').exists()).toBe(false)
  await click('Me ocupo')
  expect(panel.text()).toContain('Necesitan respuesta · 1')
  expect(panel.text()).toContain('Cerrar pedido')
  await click('Actualizar pedidos')
  expect(panel.text()).toContain('Necesitan respuesta · 0')
  expect(panel.text()).toContain('Primera respuesta del equipo · 2 min')
  panel.unmount()
})
