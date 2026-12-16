import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, expect, it, vi } from 'vitest'
import WhatsAppSettings from '../src/components/WhatsAppSettings.vue'

afterEach(() => { vi.unstubAllGlobals() })

it('distinguishes a staff reply from opening a new chat and reviews only current links', async () => {
  const fetch = vi.fn().mockResolvedValue(new Response(JSON.stringify({
    configured: false, ziggy: false,
    options: { revision: 1, share_pdf: false, menu_url: '', contacts: [{ Label: 'Eventos', Phone: '+12025550100' }] },
  })))
  vi.stubGlobal('fetch', fetch)
  const panel = mount(WhatsAppSettings, { props: { path: '/reservations' }, global: { stubs: { WhatsAppConnection: true, WhatsAppBudget: true, ZiggyAnswers: true } } })
  await flushPromises()
  const click = (name: string) => panel.findAll('button').find(b => b.text() === name)!.trigger('click')
  expect(panel.text()).toContain('tu equipo puede responder en el mismo chat')
  expect(panel.text()).toContain('No se reenvían mensajes.')
  await panel.get('form').trigger('submit')
  expect(panel.get('li').text()).toBe('Eventos · Link a WhatsApp +12025550100')
  await click('Seguir editando')
  await click('Quitar')
  await panel.get('form').trigger('submit')
  expect(panel.text()).toContain('El menú no incluirá links a otros números de WhatsApp.')
  expect(panel.text()).not.toContain('+12025550100')
  expect(fetch).toHaveBeenCalledTimes(1)
  panel.unmount()
})
