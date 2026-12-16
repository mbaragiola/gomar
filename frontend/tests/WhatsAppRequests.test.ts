import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, expect, it, vi } from 'vitest'
import WhatsAppRequests from '../src/components/WhatsAppRequests.vue'

afterEach(() => { vi.unstubAllGlobals() })

it('alerts once for a waiting guest and distinguishes an actual reply from a claim', async () => {
  const item = { id: 'a', revision: 1, requested: 123, suffix: '1234', assigned: '', mine: false }
  const fetch = vi.fn()
  for (const row of [item, item, { ...item, mine: true, assigned: 'ana' }, { ...item, answered: 243 }]) {
    fetch.mockResolvedValueOnce(new Response(JSON.stringify({
      items: [row], total: 1, waiting: 'answered' in row ? 0 : 1, waiting_ids: 'answered' in row ? [] : [row.id], offset: 0,
    })))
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

it('alerts for a new guest beyond the first hundred and opens their page without a second alert', async () => {
  const ids = Array.from({ length: 101 }, (_, i) => String(i))
  const fetch = vi.fn()
  for (const [total, offset] of [[100, 0], [101, 0], [101, 100]] as const) {
    fetch.mockResolvedValueOnce(new Response(JSON.stringify({
      total, offset, waiting: total, waiting_ids: ids.slice(0, total),
      items: ids.slice(offset, offset + 100).map(id => ({ id, revision: 1, requested: 123, suffix: id.padStart(4, '0') })),
    })))
  }
  vi.stubGlobal('fetch', fetch)
  const panel = mount(WhatsAppRequests, { props: { path: '/reservations' } })
  await flushPromises()
  await panel.get('button').trigger('click')
  await flushPromises()
  expect(panel.get('h3').text()).toContain('101')
  expect(panel.get('[role=alert]').text()).toBe('Nuevos pedidos de atención · 1')
  await panel.findAll('button').find(b => b.text() === 'Siguientes')!.trigger('click')
  await flushPromises()
  expect(fetch.mock.calls[2]![0]).toContain('offset=100')
  expect(panel.get('article').text()).toContain('Terminación · 0100')
  expect(panel.find('[role=alert]').exists()).toBe(false)
  panel.unmount()
})
