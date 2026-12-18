import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, expect, it, vi } from 'vitest'
import BookingNotice from '../src/components/BookingNotice.vue'

afterEach(() => { vi.unstubAllGlobals() })

it('requires a separate click on the reviewed decision and reads its receipt', async () => {
  const preview = { text: 'Reserva cancelada en Centro', review: 'fixture', status: '' }
  const fetch = vi.fn()
    .mockResolvedValueOnce(new Response(JSON.stringify(preview)))
    .mockResolvedValueOnce(new Response('{}'))
    .mockResolvedValueOnce(new Response(JSON.stringify({ ...preview, review: '', status: 'Aviso entregado.' })))
  vi.stubGlobal('fetch', fetch)
  const panel = mount(BookingNotice, { props: { path: '/reservations/1/notice', booking: 'Reserva de prueba' } })
  expect(fetch).not.toHaveBeenCalled()
  await panel.get('button').trigger('click')
  await flushPromises()
  expect(panel.text()).toContain(preview.text)
  expect(fetch).toHaveBeenCalledTimes(1)
  const approve = panel.findAll('button')[1]!
  await Promise.all([approve.trigger('click'), approve.trigger('click')])
  await flushPromises()
  expect(fetch).toHaveBeenCalledTimes(3)
  expect(fetch.mock.calls[1]![1]).toMatchObject({ method: 'POST', body: '{"review":"fixture"}' })
  expect(panel.text()).toContain('Aviso entregado.')
  expect(panel.text()).not.toContain('Aprobar')
})
