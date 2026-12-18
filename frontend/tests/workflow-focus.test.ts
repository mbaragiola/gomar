import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, expect, it, vi } from 'vitest'
import StaffInbox from '../src/components/StaffInbox.vue'
import WhatsAppBudget from '../src/components/WhatsAppBudget.vue'
import WhatsAppConnection from '../src/components/WhatsAppConnection.vue'
import WhatsAppRequests from '../src/components/WhatsAppRequests.vue'
import WhatsAppSettings from '../src/components/WhatsAppSettings.vue'
import ZiggyAnswers from '../src/components/ZiggyAnswers.vue'
import SavedTableCheck from '../src/pos/SavedTableCheck.vue'

const options = { attachTo: document.body, props: { path: '/fixture' } }
const json = (value: unknown) => new Response(JSON.stringify(value))
const button = (panel: VueWrapper, text: string) => panel.findAll('button').find(b => b.text() === text)!.element
async function press(panel: VueWrapper, text: string) {
  const control = button(panel, text)
  control.focus()
  control.click()
  await flushPromises()
}
function responses(...values: unknown[]) {
  const fetch = vi.fn()
  for (const value of values) fetch.mockResolvedValueOnce(json(value))
  vi.stubGlobal('fetch', fetch)
  return fetch
}
afterEach(() => {
  vi.unstubAllGlobals()
  document.body.replaceChildren()
})

it('announces inbox reads without disclosing fields and focuses the level-two count after removal', async () => {
  const inbox = { members: [], items: [{ id: 'one', received: 123 }], total: 1, review: true }
  const fetch = responses(inbox)
  vi.stubGlobal('confirm', () => true)
  const panel = mount(StaffInbox, { ...options, props: { path: '/fixture', open: false } })
  const details = panel.get('details').element
  details.open = true
  await new Promise(resolve => setTimeout(resolve, 0))
  await flushPromises()
  expect(panel.get('h2').text()).toBe('Pendientes de revisión · 1')
  let finish!: (response: Response) => void
  fetch.mockReturnValueOnce(new Promise<Response>(resolve => { finish = resolve }))
  await press(panel, 'Leer datos')
  expect(panel.get('[role=status]').text()).toContain('Leyendo')
  finish(json({ proveedor: 'Privado' }))
  await flushPromises()
  expect(panel.get('[role=status]').text()).toContain('Lectura lista')
  expect(panel.get('[role=status]').text()).not.toContain('Privado')
  expect(document.activeElement).toBe(button(panel, 'Leer datos'))
  fetch.mockResolvedValueOnce(json({})).mockResolvedValueOnce(json({ ...inbox, total: 0, items: [] }))
  await press(panel, 'Marcar revisado y retirar')
  expect(document.activeElement).toBe(panel.get('h2').element)
  expect(panel.get('h2').text()).toContain('· 0')
  expect(panel.get('[role=status]').text()).toContain('Archivo revisado')
  panel.unmount()
})

it('focuses the budget review and returns to the editable amount after approval', async () => {
  responses({ cents: 100 }, { cents: 200 })
  const panel = mount(WhatsAppBudget, options)
  await flushPromises()
  await panel.get('input').setValue('2')
  await press(panel, 'Revisar límite')
  expect(document.activeElement?.textContent).toContain('Autorizás')
  await press(panel, 'Aprobar límite')
  expect(document.activeElement).toBe(panel.get('input').element)
  expect(panel.get('[role=status]').text()).toBe('Límite guardado.')
  panel.unmount()
})

it('returns to the connection refresh when no action remains', async () => {
  responses({ action: 'pause', state: 'Activo' }, { action: '', state: 'Pausado' })
  const panel = mount(WhatsAppConnection, options)
  await flushPromises()
  await press(panel, 'Pausar asistente')
  expect(document.activeElement).toBe(button(panel, 'Revisar conexión'))
  expect(panel.get('[role=status]').text()).toBe('Pausado')
  panel.unmount()
})

it('keeps focus on the same request and respects navigation during a late reply', async () => {
  const item = { id: 'one', requested: 123, assigned: '', revision: 1 }
  const page = { waiting_ids: ['one'], items: [item], total: 1, offset: 0, waiting: 1 }
  const fetch = responses(page, { ...page, items: [{ ...item, assigned: 'QA', mine: true }] })
  const panel = mount(WhatsAppRequests, options)
  await flushPromises()
  await press(panel, 'Me ocupo')
  expect(document.activeElement).toBe(button(panel, 'Dejar para otro turno'))
  let finish!: (response: Response) => void
  fetch.mockReturnValueOnce(new Promise<Response>(resolve => { finish = resolve }))
  await press(panel, 'Dejar para otro turno')
  const pause = button(panel, 'Pausar actualización automática')
  pause.focus()
  finish(json(page))
  await flushPromises()
  expect(document.activeElement).toBe(pause)
  panel.unmount()
})

it('moves between WhatsApp review and editing without losing focus', async () => {
  responses({ options: { contacts: [] }, greeting: 'QA', first_contact: 3, staff_hint: '' })
  const panel = mount(WhatsAppSettings, { ...options, global: { stubs: { WhatsAppConnection: true, WhatsAppBudget: true } } })
  await flushPromises()
  await press(panel, 'Revisar cambios')
  expect(document.activeElement?.textContent).toContain('Guardar opciones')
  await press(panel, 'Seguir editando')
  expect(document.activeElement).toBe(button(panel, 'Revisar cambios'))
  panel.unmount()
})

it('focuses the answers legend across review and publication', async () => {
  responses({ facts: {} }, { facts: {}, revision: 1 })
  const panel = mount(ZiggyAnswers, options)
  for (const label of ['Revisar respuestas', 'Revisar borrador', 'Publicar respuestas']) {
    await press(panel, label)
    expect(document.activeElement).toBe(panel.get('legend').element)
  }
  expect(panel.get('[role=status]').text()).toBe('Respuestas publicadas.')
  panel.unmount()
})

it('moves to the retirement reason and restores the initiating button on cancel', async () => {
  responses({ id_cuenta: '42', estado: 'sin_cobro', estado_fiscal: 'pending', mesa: 7, total_centavos: 750, items: [{}] })
  const panel = mount(SavedTableCheck, { attachTo: document.body, props: {
    scope: { actor: 3, entity: 1, outlet: 2 }, online: true, allowFinalization: false,
    allowed: () => true, formatMoney: String, cartReady: false, cartEmpty: true, save: async () => undefined,
  } })
  await panel.get('input').setValue('7')
  await press(panel, 'Consultar mesa')
  await press(panel, 'Retirar cuenta sin cobro')
  expect(document.activeElement).toBe(panel.get('select').element)
  await press(panel, 'Volver')
  expect(document.activeElement).toBe(button(panel, 'Retirar cuenta sin cobro'))
  panel.unmount()
})
