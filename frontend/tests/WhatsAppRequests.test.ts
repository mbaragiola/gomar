import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, expect, it, vi } from 'vitest'
import WhatsAppRequests from '../src/components/WhatsAppRequests.vue'

afterEach(() => { vi.useRealTimers(); vi.unstubAllGlobals() })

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
  expect(panel.get('[role=status]').text()).toContain('Nuevos pedidos')
  await click('Actualizar pedidos')
  expect(panel.get('[role=status]').text()).toBe('')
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
  expect(panel.get('[role=status]').text()).toBe('Nuevos pedidos de atención · 1')
  await panel.findAll('button').find(b => b.text() === 'Siguientes')!.trigger('click')
  await flushPromises()
  expect(fetch.mock.calls[2]![0]).toContain('offset=100')
  expect(panel.get('article').text()).toContain('Terminación · 0100')
  expect(panel.get('[role=status]').text()).toBe('')
  panel.unmount()
})

function queue(suffix = '1111', offset = 0) {
  const row = { id: suffix, revision: 1, requested: 123, suffix, assigned: '', mine: false }
  return new Response(JSON.stringify({ items: [row], total: 101, waiting: 1, waiting_ids: [row.id], offset }))
}

async function openQueue() {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
  const fetch = vi.fn().mockResolvedValueOnce(queue())
  vi.stubGlobal('fetch', fetch)
  const panel = mount(WhatsAppRequests, { props: { path: '/reservations' } })
  const button = (name: string) => panel.findAll('button').find(b => b.text() === name)!
  await flushPromises()
  return { panel, button, fetch }
}

it('pauses even an outstanding poll, allows manual reads and resumes on a fresh interval', async () => {
  const { panel, button, fetch } = await openQueue()
  let resolve!: (response: Response) => void
  const late = new Promise<Response>(done => { resolve = done })
  fetch.mockReturnValueOnce(late).mockResolvedValueOnce(queue('2222')).mockResolvedValueOnce(queue('3333'))
  vi.advanceTimersByTime(30000)
  await button('Pausar actualización automática').trigger('click')
  resolve(queue('9999'))
  await flushPromises()
  expect(panel.text()).toContain('1111')
  vi.advanceTimersByTime(65000)
  expect(fetch).toHaveBeenCalledTimes(2)
  await button('Actualizar pedidos').trigger('click')
  await flushPromises()
  expect(panel.text()).toContain('2222')
  await button('Reanudar actualización automática').trigger('click')
  vi.advanceTimersByTime(29999)
  expect(fetch).toHaveBeenCalledTimes(3)
  vi.advanceTimersByTime(1)
  await flushPromises()
  expect(panel.text()).toContain('3333')
  expect(panel.get('[role=status]').text()).toContain('Nuevos pedidos')
  expect(panel.find('[role=alert]').exists()).toBe(false)
  panel.unmount()
  vi.advanceTimersByTime(30000)
  expect(fetch).toHaveBeenCalledTimes(4)
})

it.each(['Me ocupo', 'Siguientes'])('keeps %s available and ignores stale polls', async name => {
  const { panel, button, fetch } = await openQueue()
  let resolve!: (response: Response) => void
  const late = new Promise<Response>(done => { resolve = done })
  fetch.mockReturnValueOnce(late).mockResolvedValueOnce(queue('2222', name === 'Siguientes' ? 100 : 0))
  vi.advanceTimersByTime(60000)
  expect(fetch).toHaveBeenCalledTimes(2)
  for (const label of ['Actualizar pedidos', 'Me ocupo', 'Siguientes']) {
    expect(button(label).attributes('disabled')).toBeUndefined()
  }
  await button(name).trigger('click')
  await flushPromises()
  expect(fetch.mock.calls[1]![1].signal.aborted).toBe(true)
  if (name === 'Siguientes') expect(fetch.mock.calls[2]![0]).toContain('offset=100')
  else expect(fetch.mock.calls[2]![1].method).toBe('POST')
  resolve(queue('9999'))
  await flushPromises()
  expect(panel.get('article').text()).toContain('2222')
  panel.unmount()
})

it('keeps rows on network failure, recovers politely and clears them on revoked access', async () => {
  const { panel, fetch } = await openQueue()
  fetch.mockRejectedValueOnce(new TypeError('offline')).mockResolvedValueOnce(queue())
    .mockResolvedValueOnce(new Response(null, { status: 403 }))
  vi.advanceTimersByTime(30000)
  await flushPromises()
  expect(panel.get('article').text()).toContain('1111')
  expect(panel.get('[role=status]').text()).toContain('No se pudo actualizar')
  expect(panel.find('[role=alert]').exists()).toBe(false)
  vi.advanceTimersByTime(30000)
  await flushPromises()
  expect(panel.get('[role=status]').text()).toBe('')
  vi.advanceTimersByTime(30000)
  await flushPromises()
  expect(panel.find('article').exists()).toBe(false)
  panel.unmount()
})
