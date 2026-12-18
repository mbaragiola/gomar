import { enableAutoUnmount, flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, expect, it, vi } from 'vitest'
import StaffInbox from '../src/components/StaffInbox.vue'
import StaffReservations from '../src/components/StaffReservations.vue'
import WhatsAppRequests from '../src/components/WhatsAppRequests.vue'
import WhatsAppSettings from '../src/components/WhatsAppSettings.vue'
import ManualTender from '../src/pos/ManualTender.vue'

enableAutoUnmount(afterEach)
afterEach(() => vi.unstubAllGlobals())

const props = { path: '/fixture' }

function respond(value: unknown) {
  vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify(value))))
}

function names(panel: VueWrapper, action: string) {
  const labels = panel.findAll('button').filter(b => b.text() === action).map(b => b.attributes('aria-label'))
  expect(labels.length).toBeGreaterThan(1)
  expect(new Set(labels).size).toBe(labels.length)
  for (const label of labels) expect(label).toMatch(new RegExp('^' + action + ' · '))
  return labels
}

it('lists inbox files semantically and distinguishes identical invoice timestamps', async () => {
  respond({ members: [], total: 2, review: true, items: ['a', 'b'].map(id => ({
    id, kind: 'invoice', source: 'email', received: 123,
  })) })
  const panel = mount(StaffInbox, { props: { ...props, open: false } })
  await panel.get('button').trigger('click')
  await flushPromises()
  expect(panel.findAll('ul[aria-label="Archivos pendientes de revisión"] > li')).toHaveLength(2)
  for (const action of ['Leer datos', 'Descargar', 'Marcar revisado y retirar']) {
    expect(names(panel, action)[1]).toContain('archivo 2 · Factura · Correo sin verificar')
  }
})

it('identifies queue actions by position across pages even for matching or missing suffixes', async () => {
  const items = [1, 2, 3, 4].map(id => ({
    id: String(id), requested: 123, suffix: id <= 2 ? '1234' : '', assigned: id <= 2 ? '' : 'QA', mine: id > 2,
  }))
  respond({ items, waiting_ids: [], offset: 100, total: 104 })
  const panel = mount(WhatsAppRequests, { props })
  await flushPromises()
  expect(names(panel, 'Me ocupo')[0]).toContain('pedido 101 · terminación 1234')
  for (const action of ['Dejar para otro turno', 'Cerrar pedido']) {
    expect(names(panel, action)[1]).toContain('pedido 104 · sin terminación')
  }
})

it('uses menu numbers and labels without including private destination numbers', async () => {
  const contacts = ['Eventos', 'Eventos', ''].map(Label => ({ Label, Phone: 'private-phone' }))
  respond({ first_contact: 4, options: { contacts }, greeting: 'Hola', staff_hint: '' })
  const panel = mount(WhatsAppSettings, { props, global: { stubs: { WhatsAppConnection: true, WhatsAppBudget: true } } })
  await flushPromises()
  expect(names(panel, 'Quitar')[1]).toBe('Quitar · opción 5 · Eventos')
  expect(names(panel, 'Subir en el menú')[1]).toBe('Subir en el menú · opción 6 · Sin nombre')
  expect(panel.find('[aria-label*="private-phone"]').exists()).toBe(false)
})

it('keeps the reservation context through WhatsApp preview and approval', async () => {
  const requests = ['pending', 'pending', 'confirmed', 'confirmed'].map((status, id) => ({
    id: String(id), status, guest_name: 'QA Grupo', start_at: '2026-12-18T20:00:00Z', party_size: 2,
  }))
  respond({ requests, truncated: false })
  const panel = mount(StaffReservations, { props: { entity: 1, outlet: 1, canEdit: true },
    global: { stubs: { WhatsAppRequests: true } } })
  await flushPromises()
  for (const action of ['Confirmar reserva', 'Cancelar reserva', 'Avisar al cliente']) {
    expect(names(panel, action)[0]).toContain('QA Grupo')
  }
  respond({ text: 'Mensaje privado', review: 'private-token', status: '' })
  for (const b of panel.findAll('button').filter(b => b.text() === 'Avisar al cliente')) await b.trigger('click')
  await flushPromises()
  for (const action of ['Actualizar aviso', 'Aprobar y enviar por WhatsApp']) {
    expect(names(panel, action)[1]).toMatch(/QA Grupo · .+ · reserva 4$/)
  }
})

it('distinguishes identical tender legs by payment position and table', async () => {
  respond({ id_cuenta: '42', registrado_centavos: 1000, saldo_centavos: 0,
    registros: ['11', '12'].map(id_registro => ({ id_registro, medio: 'efectivo', tipo: 'record', importe_centavos: 500 })) })
  const panel = mount(ManualTender, { props: {
    scope: { actor: 1, entity: 1, outlet: 1 }, table: 7, check: '42', total: 1000,
    allowed: () => true, allowFinalization: false, cartEmpty: true, formatMoney: String,
  } })
  await flushPromises()
  expect(names(panel, 'Corregir registro')[1]).toContain('pago 2 de mesa 7 · Efectivo · 500')
})
