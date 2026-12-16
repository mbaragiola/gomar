import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, expect, it, vi } from 'vitest'
import WhatsAppSettings from '../src/components/WhatsAppSettings.vue'

afterEach(() => { vi.unstubAllGlobals() })

it.each([
  [3, 'Hola'],
  [4, 'Hola\n3 · Consultar disponibilidad con IA (opcional)'],
  [4, 'Hola\n3 · Hablar con Ziggy (IA de OpenAI)'],
] as const)('previews draft destinations starting at %i for %s', async (first, greeting) => {
  const fetch = vi.fn().mockResolvedValue(new Response(JSON.stringify({
    configured: true, ziggy: greeting.includes('Ziggy'), greeting, first_contact: first,
    staff_hint: '\n0 · Hablar con una persona',
    options: { revision: 1, share_pdf: false, menu_url: '', contacts: [] },
  })))
  vi.stubGlobal('fetch', fetch)
  const panel = mount(WhatsAppSettings, { props: { path: '/reservations' }, global: { stubs: { WhatsAppConnection: true, WhatsAppBudget: true } } })
  await flushPromises()
  const preview = () => panel.get('.greeting').text()
  const click = (name: string) => panel.findAll('button').find(b => b.text() === name)!.trigger('click')
  expect(preview()).toBe(greeting + '\n0 · Hablar con una persona')
  expect(panel.text()).toContain('Sin destinos adicionales.')
  expect(panel.text()).toContain('no envía mensajes ni comprueba los enlaces.')
  for (let i = 0; i < 8; i++) {
    await click('Agregar opción al menú')
    const row = panel.findAll('.dest')[i]!
    expect(row.text()).toContain('Opción ' + (first + i))
    await row.get('input').setValue('Destino' + i)
    expect(preview()).toContain((first + i) + ' · Destino' + i)
  }
  await click('Subir en el menú')
  expect(preview()).toContain(first + ' · Destino1')
  await click('Quitar')
  expect(preview()).toContain(first + ' · Destino0')
  expect(preview()).not.toContain('Destino1')
  expect(fetch).toHaveBeenCalledTimes(1)
  panel.unmount()
})

it('keeps availability unknown while loading the PDF and after a failed lookup', async () => {
  let finish!: (response: Response) => void
  const menu = new Promise<Response>(resolve => { finish = resolve })
  vi.stubGlobal('fetch', vi.fn()
    .mockResolvedValueOnce(new Response(JSON.stringify({
      greeting: 'Hola', first_contact: 3, staff_hint: '',
      options: { revision: 1, share_pdf: true, menu_url: '', contacts: [] },
    })))
    .mockReturnValueOnce(menu))
  const panel = mount(WhatsAppSettings, { props: { path: '/reservations' }, global: { stubs: { WhatsAppConnection: true, WhatsAppBudget: true } } })
  await flushPromises()
  const preview = panel.get('.preview')
  expect(preview.text()).toContain('No sabemos si hay un PDF disponible')
  finish(new Response('', { status: 503 }))
  await flushPromises()
  expect(preview.text()).toContain('No sabemos si hay un PDF disponible')
  expect(preview.text()).not.toContain('el mensaje sale sin carta')
  panel.unmount()
})
