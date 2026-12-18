import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import McpProposalSessions from '../src/components/McpProposalSessions.vue'

const base = '/api/v1/entities/2/outlets/7'
const proposals = base + '/pos-rename-proposals'
const keyPath = '/api/v1/auth/mcp-proposal-sessions'
const expires_at = () => new Date(Date.now() + 500_000).toISOString()
const session = () => ({ id: 3, expires_at: expires_at(), actions: ['pos_product_rename'] })
const token = 'X'.repeat(43)
const digest = 'a'.repeat(64)
const pending = () => ({ id: 8, expires_at: expires_at(), status: 'pending' })
const rename = {
  product_id: 4, expected_revision: 5, name: '<b>Pan nuevo</b>', current_name: ' Pan original ',
  unchanged_price_minor: 123456, unchanged_active: false,
}
const result = (data: unknown, status = 200) => new Response(JSON.stringify(data), { status })
const button = (panel: ReturnType<typeof mount>, name: string) => panel.findAll('button').find(b => b.text() === name)!
async function open(fetch: unknown, canRename = true) {
  vi.stubGlobal('fetch', fetch)
  const panel = mount(McpProposalSessions, { props: { entity: 2, outlet: 7, outletName: 'Centro de prueba', canRename } })
  await button(panel, 'Sesiones de propuestas').trigger('click')
  await flushPromises()
  return panel
}

afterEach(() => vi.unstubAllGlobals())

describe('Sesiones de propuestas', () => {
  it('uses one scoped GET on open and refresh, then DELETE and one GET on revoke', async () => {
    const groups = { pos_product_rename: [pending()], stock_minimum_change: [pending()] }
    const fetch = vi.fn()
      .mockResolvedValueOnce(result({ sessions: [], proposals: {} }))
      .mockResolvedValueOnce(result({ sessions: [session()], proposals: groups }))
      .mockResolvedValueOnce(new Response(null, { status: 204 }))
      .mockResolvedValueOnce(result({ sessions: [], proposals: { pos_product_rename: [{ ...pending(), status: 'revoked' }] } }))
    vi.stubGlobal('fetch', fetch)
    const panel = mount(McpProposalSessions, { props: {
      entity: 2, outlet: 7, outletName: 'Centro', businessName: 'Empresa', canRename: true,
      canReviewDocuments: true, canCreateReconciliationDraft: true, canEditDocuments: true,
      canCorrectDocumentNumber: true, canCorrectDocumentPointOfSale: true, canAdjustStock: true,
      canChangeCatalog: true, canConfirmReservations: true, canAddReservationTable: true,
      canAddReservationSlot: true, canChangeReservationPolicy: true, canChangeOutletDisplayLabel: true,
      canCancelReservations: true, canCreateProducts: true, canSetStockMinimum: true,
      canChangeStockTracking: true, canSetupStockProduct: true, canChangeSupplierName: true,
    } })
    const click = async (label: string) => {
      await button(panel, label).trigger('click')
      await flushPromises()
    }
    const get = [base + '/proposal-sessions', expect.objectContaining({ cache: 'no-store' })]
    await click('Sesiones de propuestas')
    expect(fetch.mock.calls).toEqual([get])
    expect(panel.text()).toContain('No hay sesiones activas')
    await click('Actualizar sesiones y propuestas')
    expect(fetch.mock.calls).toEqual([get, get])
    expect(button(panel, 'Ver propuesta 8')).toBeTruthy()
    expect(button(panel, 'Ver propuesta 8 de mínimo de stock')).toBeTruthy()
    await click('Revocar sesión 3')
    expect(fetch.mock.calls).toEqual([get, get, [keyPath + '/3', expect.objectContaining({ method: 'DELETE' })], get])
    expect(panel.text()).toContain('No hay sesiones activas')
    expect(button(panel, 'Ver propuesta 8')).toBeTruthy()
    expect(button(panel, 'Ver propuesta 8 de mínimo de stock')).toBeUndefined()
    panel.unmount()
  })

  it('requires an initially unchecked named action and never recovers the key after hiding it', async () => {
    const fetch = vi.fn()
      .mockResolvedValueOnce(result({ sessions: [], proposals: {} }))
      .mockResolvedValueOnce(result({ ...session(), token }, 201))
      .mockResolvedValueOnce(result({ sessions: [session()], proposals: {} }))
    const panel = await open(fetch)
    const checkbox = panel.get('input[type=checkbox]')
    expect((checkbox.element as HTMLInputElement).checked).toBe(false)
    expect(button(panel, 'Crear sesión de propuestas').attributes()).toHaveProperty('disabled')
    await button(panel, 'Crear sesión de propuestas').trigger('click')
    expect(fetch).toHaveBeenCalledTimes(1)
    await checkbox.setValue(true)
    await button(panel, 'Crear sesión de propuestas').trigger('click')
    await flushPromises()
    expect(fetch).toHaveBeenLastCalledWith(keyPath, expect.objectContaining({
      method: 'POST', body: JSON.stringify({ entity_id: 2, outlet_id: 7, actions: ['pos_product_rename'] }),
    }))
    expect(panel.text()).not.toContain(token)
    await button(panel, 'Mostrar clave una vez').trigger('click')
    expect(panel.text()).toContain(token)
    window.dispatchEvent(new Event('pagehide'))
    await flushPromises()
    expect(panel.text()).not.toContain(token)
    await button(panel, 'Sesiones de propuestas').trigger('click')
    await flushPromises()
    expect(panel.text()).not.toContain(token)
    expect(button(panel, 'Revocar sesión 3')).toBeTruthy()
    panel.unmount()
  })

  it('allows the same actor to revoke through management even with no rename capability', async () => {
    const fetch = vi.fn()
      .mockResolvedValueOnce(result({ sessions: [session()], proposals: {} }))
      .mockResolvedValueOnce(new Response(null, { status: 204 }))
      .mockResolvedValueOnce(result({ sessions: [], proposals: {} }))
    const panel = await open(fetch, false)
    expect(fetch).toHaveBeenCalledTimes(1)
    expect(panel.find('input[type=checkbox]').exists()).toBe(false)
    await button(panel, 'Revocar sesión 3').trigger('click')
    await flushPromises()
    expect(fetch.mock.calls[1]).toEqual([keyPath + '/3', expect.objectContaining({ method: 'DELETE' })])
    expect(panel.text()).toContain('Sesión revocada')
    panel.unmount()
  })

  it.each(['approve', 'reject', 'stale'] as const)('checks exact rename and requires an explicit %s', async outcome => {
    const success = outcome === 'approve'
    const fetch = vi.fn()
      .mockResolvedValueOnce(result({ sessions: [], proposals: { pos_product_rename: [pending()] } }))
      .mockResolvedValueOnce(result({ ...pending(), rename, digest }))
      .mockResolvedValueOnce(outcome === 'stale'
        ? result({ detail: token }, 409)
        : result({ ...pending(), status: success ? 'approved' : 'rejected', ...(success ? { product_id: 4, product_revision: 6 } : {}) }))
      .mockResolvedValueOnce(result({ sessions: [], proposals: {} }))
    const panel = await open(fetch)
    await button(panel, 'Ver propuesta 8').trigger('click')
    await flushPromises()
    expect(panel.get('[aria-label="Nombre actual"]').element.textContent).toBe(rename.current_name)
    expect(panel.get('[aria-label="Nombre propuesto"]').element.textContent).toBe(rename.name)
    expect(panel.find('pre b').exists()).toBe(false)
    expect(panel.text()).toContain('Centro de prueba · Producto 4 · Versión 5')
    expect(panel.text()).toContain('Precio sin cambios: ARS 1.234,56')
    expect(panel.text()).toContain('Estado sin cambios: Inactivo')
    const reject = outcome === 'reject'
    const begin = reject ? 'Rechazar propuesta' : 'Continuar con este cambio'
    await button(panel, begin).trigger('click')
    await button(panel, 'Volver sin cambios').trigger('click')
    expect(fetch).toHaveBeenCalledTimes(2)
    await button(panel, begin).trigger('click')
    await button(panel, reject ? 'Sí, rechazar' : 'Confirmar cambio de nombre').trigger('click')
    await flushPromises()
    expect(fetch.mock.calls[2]).toEqual([proposals + '/8/decision', expect.objectContaining({
      method: 'POST', body: JSON.stringify({ decision: reject ? 'reject' : 'approve', digest, confirm: true }),
    })])
    expect(fetch.mock.calls.filter(call => call[1].method === 'POST')).toHaveLength(1)
    expect(panel.text()).toContain(success ? 'Nombre del producto actualizado' : reject ? 'No se modificó el producto' : 'No se cambió el nombre')
    expect(panel.text()).not.toContain(token)
    expect(panel.find('pre').exists()).toBe(false)
    panel.unmount()
  })
})

describe('Propuestas para revisar comprobantes', () => {
  const reviewPath = base + '/document-review-proposals'
  const review = {
    document_id: 31, expected_revision: 2, type: 'invoice', total_minor: 5025, currency: 'USD', reason: '<b>Nota de prueba</b>\nSegunda línea',
  }
  async function openReview(fetch: unknown, canRename: boolean) {
    vi.stubGlobal('fetch', fetch)
    const panel = mount(McpProposalSessions, { props: { entity: 2, outlet: 7, outletName: 'Centro de prueba', canRename, canReviewDocuments: true } })
    await button(panel, 'Sesiones de propuestas').trigger('click')
    await flushPromises()
    return panel
  }

  it('offers two independent unchecked actions, but issues only the one selected', async () => {
    const fetch = vi.fn()
      .mockResolvedValueOnce(result({ sessions: [], proposals: {} }))
      .mockResolvedValueOnce(result({ ...session(), actions: ['document_draft_review'], token }, 201))
    const panel = await openReview(fetch, true)
    const [pos, doc] = panel.findAll<HTMLInputElement>('input[type=checkbox]')
    expect([pos.element.checked, doc.element.checked]).toEqual([false, false])
    await pos.setValue(true)
    expect(panel.text()).toContain('--proposal-session-action=pos_product_rename')
    await doc.setValue(true)
    expect(panel.text()).not.toContain('--proposal-session-action=pos_product_rename')
    expect(panel.text()).toContain('--proposal-session-action=document_draft_review')
    expect([pos.element.checked, doc.element.checked]).toEqual([false, true])
    await button(panel, 'Crear sesión de propuestas').trigger('click')
    await flushPromises()
    expect(fetch).toHaveBeenLastCalledWith(keyPath, expect.objectContaining({
      method: 'POST', body: JSON.stringify({ entity_id: 2, outlet_id: 7, actions: ['document_draft_review'] }),
    }))
    expect(panel.text()).not.toContain(token)
    expect(panel.text()).toContain('Marcar un comprobante como revisado')
    expect(panel.text()).toContain('--proposal-session-action=document_draft_review')
    panel.unmount()
  })

  it('can approve a legacy revision zero and checks the new revision is one', async () => {
    const fetch = vi.fn()
      .mockResolvedValueOnce(result({ sessions: [], proposals: { document_draft_review: [pending()] } }))
      .mockResolvedValueOnce(result({ ...pending(), review: { ...review, expected_revision: 0 }, digest }))
      .mockResolvedValueOnce(result({ ...pending(), status: 'approved', document_id: 31, document_revision: 1 }))
    const panel = await openReview(fetch, false)
    await button(panel, 'Ver propuesta 8 de revisión').trigger('click')
    await flushPromises()
    expect(panel.text()).toContain('Comprobante 31 · Versión 0')
    await button(panel, 'Continuar con la revisión').trigger('click')
    await button(panel, 'Marcar como revisado').trigger('click')
    await flushPromises()
    expect(panel.text()).toContain('Comprobante marcado como revisado')
    panel.unmount()
  })

  it.each([null, undefined, -1])('refuses invalid revision %s', async expected_revision => {
    const fetch = vi.fn()
      .mockResolvedValueOnce(result({ sessions: [], proposals: { document_draft_review: [pending()] } }))
      .mockResolvedValueOnce(result({ ...pending(), review: { ...review, expected_revision }, digest }))
    const panel = await openReview(fetch, false)
    await button(panel, 'Ver propuesta 8 de revisión').trigger('click')
    await flushPromises()
    expect(panel.get('[role=alert]').text()).toBe('No pude abrir la propuesta.')
    expect(button(panel, 'Continuar con la revisión')).toBeUndefined()
    panel.unmount()
  })

  it.each(['approve', 'reject', 'stale'] as const)('shows the exact safe preview and handles %s only for the document', async outcome => {
    const fetch = vi.fn()
      .mockResolvedValueOnce(result({ sessions: [], proposals: { pos_product_rename: [pending()], document_draft_review: [pending()] } }))
      .mockResolvedValueOnce(result({ ...pending(), review, digest }))
      .mockResolvedValueOnce(outcome === 'stale'
        ? result({ detail: token }, 409)
        : result({ ...pending(), status: outcome === 'approve' ? 'approved' : 'rejected',
          ...(outcome === 'approve' ? { document_id: 31, document_revision: 3 } : {}) }))
      .mockResolvedValueOnce(result({ sessions: [], proposals: { pos_product_rename: [pending()], document_draft_review: [pending()] } }))
    const panel = await openReview(fetch, true)
    await button(panel, 'Ver propuesta 8 de revisión').trigger('click')
    await flushPromises()
    expect(panel.get('[aria-label="Motivo de la revisión"]').element.textContent).toBe(review.reason)
    expect(panel.find('pre b').exists()).toBe(false)
    expect(panel.text()).toContain('Centro de prueba · Comprobante 31 · Versión 2')
    expect(panel.text()).toContain('Factura · Total: USD 50,25')
    expect(panel.text()).toContain('No se registra una deuda ni un pago')
    const reject = outcome === 'reject'
    const begin = reject ? 'Rechazar propuesta' : 'Continuar con la revisión'
    await button(panel, begin).trigger('click')
    await button(panel, 'Volver sin cambios').trigger('click')
    expect(fetch).toHaveBeenCalledTimes(2)
    await button(panel, begin).trigger('click')
    await button(panel, reject ? 'Sí, rechazar' : 'Marcar como revisado').trigger('click')
    await flushPromises()
    expect(fetch.mock.calls[2]).toEqual([reviewPath + '/8/decision', expect.objectContaining({
      method: 'POST', body: JSON.stringify({ decision: reject ? 'reject' : 'approve', digest, confirm: true }),
    })])
    expect(fetch.mock.calls.filter(call => call[1].method === 'POST')).toHaveLength(1)
    expect(panel.text()).toContain(reject ? 'No se modificó el comprobante' : outcome === 'stale' ? 'No se marcó como revisado' : 'Comprobante marcado como revisado')
    expect(panel.text()).not.toContain(token)
    expect(button(panel, 'Ver propuesta 8')).toBeTruthy()
    panel.unmount()
  })
})

describe('Borradores vacíos de conciliación', () => {
  const draftPath = base + '/reconciliation-draft-proposals'
  const action = 'reconciliation_draft_create'
  async function openDraft(fetch: unknown, otherActions = false) {
    vi.stubGlobal('fetch', fetch)
    const panel = mount(McpProposalSessions, { props: { entity: 2, outlet: 7, outletName: 'Centro de prueba', canRename: otherActions, canReviewDocuments: otherActions, canCreateReconciliationDraft: true } })
    await button(panel, 'Sesiones de propuestas').trigger('click')
    await flushPromises()
    return panel
  }

  it('starts unchecked and issues only the explicitly chosen reconciliation action', async () => {
    const fetch = vi.fn()
      .mockResolvedValueOnce(result({ sessions: [], proposals: {} }))
      .mockResolvedValueOnce(result({ ...session(), actions: [action], token }, 201))
    const panel = await openDraft(fetch, true)
    const [pos, review, draft] = panel.findAll<HTMLInputElement>('input[type=checkbox]')
    expect([pos, review, draft].map(option => option.element.checked)).toEqual([false, false, false])
    expect(button(panel, 'Crear sesión de propuestas').attributes()).toHaveProperty('disabled')
    await pos.setValue(true)
    await review.setValue(true)
    await draft.setValue(true)
    expect([pos, review, draft].map(option => option.element.checked)).toEqual([false, false, true])
    expect(panel.text()).toContain('--proposal-session-action=reconciliation_draft_create')
    await button(panel, 'Crear sesión de propuestas').trigger('click')
    await flushPromises()
    expect(panel.text()).toContain('--proposal-session-action=reconciliation_draft_create')
    expect(panel.text()).not.toContain(token)
    expect(fetch).toHaveBeenLastCalledWith(keyPath, expect.objectContaining({
      method: 'POST', body: JSON.stringify({ entity_id: 2, outlet_id: 7, actions: [action] }),
    }))
    panel.unmount()
  })

  it.each([
    { match_reference: false, outcome: 'approve' },
    { match_reference: true, outcome: 'reject' },
    { match_reference: false, outcome: 'stale' },
  ])('shows exact match-reference $match_reference and handles $outcome deliberately', async ({ match_reference, outcome }) => {
    const approved = outcome === 'approve'
    const rejected = outcome === 'reject'
    const fetch = vi.fn()
      .mockResolvedValueOnce(result({ sessions: [], proposals: { reconciliation_draft_create: [pending()] } }))
      .mockResolvedValueOnce(result({ ...pending(), draft: { match_reference }, digest }))
      .mockResolvedValueOnce(outcome === 'stale'
        ? result({ detail: token }, 409)
        : result({ ...pending(), status: approved ? 'approved' : 'rejected', ...(approved ? { run_id: 42 } : {}) }))
      .mockResolvedValueOnce(result({ sessions: [], proposals: { reconciliation_draft_create: [pending()] } }))
    const panel = await openDraft(fetch)
    await button(panel, 'Ver propuesta 8 de conciliación').trigger('click')
    await flushPromises()
    expect(panel.text()).toContain('Local: Centro de prueba')
    expect(panel.text()).toContain('Usar la referencia para buscar coincidencias: ' + (match_reference ? 'Sí' : 'No'))
    expect(panel.text()).toContain('No se importan archivos ni movimientos')
    const begin = rejected ? 'Rechazar propuesta' : 'Continuar con el borrador'
    await button(panel, begin).trigger('click')
    await button(panel, 'Volver sin cambios').trigger('click')
    expect(fetch).toHaveBeenCalledTimes(2)
    await button(panel, begin).trigger('click')
    await button(panel, rejected ? 'Sí, rechazar' : 'Crear borrador vacío').trigger('click')
    await flushPromises()
    expect(fetch.mock.calls[2]).toEqual([draftPath + '/8/decision', expect.objectContaining({
      method: 'POST', body: JSON.stringify({ decision: rejected ? 'reject' : 'approve', digest, confirm: true }),
    })])
    expect(fetch.mock.calls.filter(call => call[1].method === 'POST')).toHaveLength(1)
    expect(panel.text()).toContain(approved ? 'Borrador vacío de conciliación creado' : rejected ? 'No se creó un borrador' : 'No se creó el borrador')
    expect(panel.text()).not.toContain(token)
    panel.unmount()
  })

  it.each([null, undefined, 'false'])('refuses a non-boolean match-reference %s', async match_reference => {
    const fetch = vi.fn()
      .mockResolvedValueOnce(result({ sessions: [], proposals: { reconciliation_draft_create: [pending()] } }))
      .mockResolvedValueOnce(result({ ...pending(), draft: { match_reference }, digest }))
    const panel = await openDraft(fetch)
    await button(panel, 'Ver propuesta 8 de conciliación').trigger('click')
    await flushPromises()
    expect(panel.get('[role=alert]').text()).toBe('No pude abrir la propuesta.')
    expect(button(panel, 'Continuar con el borrador')).toBeUndefined()
    panel.unmount()
  })
})

describe('Editar fechas e importes de un borrador', () => {
  const editPath = base + '/document-edit-proposals'
  const edit = {
    document_id: 14, expected_revision: 0, reason: '<b>Motivo de prueba</b>\nSin HTML.', currency: 'USD',
    before: { issue_date: '2026-11-01', due_date: null, net_minor: null, tax_minor: null, total_minor: 120 },
    after: { issue_date: '2026-11-02', due_date: '2026-11-23', net_minor: 0, tax_minor: 190, total_minor: 190 },
  }
  async function openEdit(fetch: unknown) {
    vi.stubGlobal('fetch', fetch)
    const panel = mount(McpProposalSessions, { props: { entity: 2, outlet: 7, outletName: 'Centro de prueba', canRename: false, canEditDocuments: true } })
    await button(panel, 'Sesiones de propuestas').trigger('click')
    await flushPromises()
    return panel
  }

  it('starts unchecked and issues only the edit action with its exact flag', async () => {
    const action = 'document_draft_edit'
    const fetch = vi.fn()
      .mockResolvedValueOnce(result({ sessions: [], proposals: {} }))
      .mockResolvedValueOnce(result({ ...session(), actions: [action], token }, 201))
    const panel = await openEdit(fetch)
    const checkbox = panel.get<HTMLInputElement>('input[type=checkbox]')
    expect(checkbox.element.checked).toBe(false)
    expect(button(panel, 'Crear sesión de propuestas').attributes()).toHaveProperty('disabled')
    await checkbox.setValue(true)
    expect(panel.text()).toContain('--proposal-session-action=document_draft_edit')
    await button(panel, 'Crear sesión de propuestas').trigger('click')
    await flushPromises()
    expect(fetch).toHaveBeenLastCalledWith(keyPath, expect.objectContaining({
      method: 'POST', body: JSON.stringify({ entity_id: 2, outlet_id: 7, actions: [action] }),
    }))
    expect(panel.text()).toContain('--proposal-session-action=document_draft_edit')
    expect(panel.text()).not.toContain(token)
    panel.unmount()
  })

  it.each(['approve', 'reject', 'stale'] as const)('shows exact nulls, zero, and both dates before %s', async outcome => {
    const approved = outcome === 'approve'
    const rejected = outcome === 'reject'
    const fetch = vi.fn()
      .mockResolvedValueOnce(result({ sessions: [], proposals: { document_draft_edit: [pending()] } }))
      .mockResolvedValueOnce(result({ ...pending(), edit, digest }))
      .mockResolvedValueOnce(outcome === 'stale'
        ? result({ detail: token }, 409)
        : result({ ...pending(), status: approved ? 'approved' : 'rejected', ...(approved ? { document_id: 14, document_revision: 1 } : {}) }))
      .mockResolvedValueOnce(result({ sessions: [], proposals: { document_draft_edit: [pending()] } }))
    const panel = await openEdit(fetch)
    await button(panel, 'Ver propuesta 8 de edición').trigger('click')
    await flushPromises()
    const before = panel.get('[aria-label="Antes de la edición"]')
    const after = panel.get('[aria-label="Después de la edición"]')
    expect(before.findAll('dd').map(e => e.text())).toEqual(['2026-11-01', 'No informado', 'No informado', 'No informado', 'USD 1,20'])
    expect(after.findAll('dd').map(e => e.text())).toEqual(['2026-11-02', '2026-11-23', '0,00', '1,90', 'USD 1,90'])
    expect(panel.get('[aria-label="Motivo de la edición"]').element.textContent).toBe(edit.reason)
    expect(panel.find('pre b').exists()).toBe(false)
    expect(panel.text()).toContain('Centro de prueba · Comprobante 14 · Versión 0')
    expect(panel.text()).toContain('El comprobante sigue en borrador')
    const begin = rejected ? 'Rechazar propuesta' : 'Continuar con la edición'
    await button(panel, begin).trigger('click')
    await button(panel, 'Volver sin cambios').trigger('click')
    expect(fetch).toHaveBeenCalledTimes(2)
    await button(panel, begin).trigger('click')
    await button(panel, rejected ? 'Sí, rechazar' : 'Guardar fechas e importes').trigger('click')
    await flushPromises()
    expect(fetch.mock.calls[2]).toEqual([editPath + '/8/decision', expect.objectContaining({
      method: 'POST', body: JSON.stringify({ decision: rejected ? 'reject' : 'approve', digest, confirm: true }),
    })])
    expect(fetch.mock.calls.filter(call => call[1].method === 'POST')).toHaveLength(1)
    expect(panel.text()).toContain(approved ? 'Fechas e importes del borrador guardados' : rejected ? 'No se modificó el borrador' : 'No se guardó la edición')
    expect(panel.text()).not.toContain(token)
    panel.unmount()
  })

  it('does not confuse absent values with explicit nulls in a pending preview', async () => {
    const fetch = vi.fn()
      .mockResolvedValueOnce(result({ sessions: [], proposals: { document_draft_edit: [pending()] } }))
      .mockResolvedValueOnce(result({ ...pending(), edit: { ...edit, after: { ...edit.after, tax_minor: undefined } }, digest }))
    const panel = await openEdit(fetch)
    await button(panel, 'Ver propuesta 8 de edición').trigger('click')
    await flushPromises()
    expect(panel.get('[role=alert]').text()).toBe('No pude abrir la propuesta.')
    expect(button(panel, 'Continuar con la edición')).toBeUndefined()
    panel.unmount()
  })
})

describe('Ajustes de stock', () => {
  const waste = { product_id: 21, product_name: '<b>Pan</b>', revision: 3, stock_minimum: 2, latest_movement: 8, before: 7, after: 4, delta: -3, quantity: 3 }
  const count = { ...waste, quantity: 0, before: 7, after: 0, delta: -7 }
  const issuePath = '/api/v1/auth/mcp-proposal-sessions'
  const wastePath = base + '/stock-waste-proposals'
  const countPath = base + '/stock-physical-count-proposals'
  async function openStock(fetch: unknown) {
    vi.stubGlobal('fetch', fetch)
    const panel = mount(McpProposalSessions, { props: { entity: 2, outlet: 7, outletName: 'Centro de prueba', canRename: false, canAdjustStock: true } })
    await button(panel, 'Sesiones de propuestas').trigger('click')
    await flushPromises()
    return panel
  }

  it('offers two unchecked actions and issues only the selected stock action', async () => {
    const fetch = vi.fn()
      .mockResolvedValueOnce(result({ sessions: [], proposals: {} }))
      .mockResolvedValueOnce(result({ ...session(), actions: ['stock_physical_count'], token }, 201))
    const panel = await openStock(fetch)
    const [merma, conteo] = panel.findAll<HTMLInputElement>('input[type=checkbox]')
    expect([merma.element.checked, conteo.element.checked]).toEqual([false, false])
    await merma.setValue(true)
    expect(panel.text()).toContain('--proposal-session-action=stock_waste_record')
    await conteo.setValue(true)
    expect([merma.element.checked, conteo.element.checked]).toEqual([false, true])
    await button(panel, 'Crear sesión de propuestas').trigger('click')
    await flushPromises()
    expect(panel.text()).toContain('--proposal-session-action=stock_physical_count')
    expect(fetch).toHaveBeenLastCalledWith(issuePath, expect.objectContaining({
      method: 'POST', body: JSON.stringify({ entity_id: 2, outlet_id: 7, actions: ['stock_physical_count'] }),
    }))
    expect(panel.text()).not.toContain(token)
    panel.unmount()
  })

  it.each([
    { physical: true, outcome: 'approve' },
    { physical: false, outcome: 'approve' },
    { physical: false, outcome: 'reject' },
    { physical: true, outcome: 'stale' },
  ])('shows exact product and delta; physical=$physical, outcome=$outcome', async ({ physical, outcome }) => {
    const approved = outcome === 'approve'
    const rejected = outcome === 'reject'
    const fetch = vi.fn()
      .mockResolvedValueOnce(result({ sessions: [], proposals: { stock_waste_record: [pending()], stock_physical_count: [pending()] } }))
      .mockResolvedValueOnce(result({ ...pending(), adjustment: physical ? count : waste, digest }))
      .mockResolvedValueOnce(outcome === 'stale'
        ? result({ detail: token }, 409)
        : result({ ...pending(), status: approved ? 'approved' : 'rejected', ...(approved ? { movement_id: 23 } : {}) }))
      .mockResolvedValueOnce(result({ sessions: [], proposals: { stock_waste_record: [pending()], stock_physical_count: [pending()] } }))
    const panel = await openStock(fetch)
    await button(panel, 'Ver propuesta 8 de ' + (physical ? 'conteo' : 'merma')).trigger('click')
    await flushPromises()
    const preview = panel.get('[aria-label="Vista previa de la propuesta"]')
    expect(preview.text()).toContain('Centro de prueba')
    expect(preview.text()).toContain('Producto: <b>Pan</b> (21)')
    expect(preview.find('b').exists()).toBe(false)
    expect(preview.text()).toContain(physical ? 'Unidades contadas: 0' : 'Unidades de merma: 3')
    expect(preview.text()).toContain(physical ? 'Saldo: 7 → 0' : 'Saldo: 7 → 4')
    expect(preview.text()).toContain(physical ? 'Cambio: -7' : 'Cambio: -3')
    const begin = rejected ? 'Rechazar propuesta' : physical ? 'Continuar con el conteo' : 'Continuar con la merma'
    await button(panel, begin).trigger('click')
    await button(panel, 'Volver sin cambios').trigger('click')
    expect(fetch).toHaveBeenCalledTimes(2)
    await button(panel, begin).trigger('click')
    await button(panel, rejected ? 'Sí, rechazar' : physical ? 'Registrar conteo físico' : 'Registrar merma').trigger('click')
    await flushPromises()
    expect(fetch.mock.calls[2]).toEqual([(physical ? countPath : wastePath) + '/8/decision', expect.objectContaining({
      method: 'POST', body: JSON.stringify({ decision: rejected ? 'reject' : 'approve', digest, confirm: true }),
    })])
    expect(fetch.mock.calls.filter(call => call[1].method === 'POST')).toHaveLength(1)
    expect(panel.text()).toContain(approved ? physical ? 'Conteo físico registrado' : 'Merma registrada' : rejected ? 'El stock no cambió' : 'El stock o la propuesta cambiaron')
    expect(panel.text()).not.toContain(token)
    panel.unmount()
  })

  it.each([
    { physical: false, adjustment: { ...waste, quantity: 0, after: 7, delta: 0 } },
    { physical: true, adjustment: { ...count, quantity: null } },
    { physical: true, adjustment: { ...count, delta: 7 } },
  ])('refuses mismatched or invalid pending stock previews', async ({ physical, adjustment }) => {
    const fetch = vi.fn()
      .mockResolvedValueOnce(result({ sessions: [], proposals: { stock_waste_record: [pending()], stock_physical_count: [pending()] } }))
      .mockResolvedValueOnce(result({ ...pending(), adjustment, digest }))
    const panel = await openStock(fetch)
    await button(panel, 'Ver propuesta 8 de ' + (physical ? 'conteo' : 'merma')).trigger('click')
    await flushPromises()
    expect(panel.get('[role=alert]').text()).toBe('No pude abrir la propuesta.')
    expect(panel.find('[aria-label="Vista previa de la propuesta"]').exists()).toBe(false)
    panel.unmount()
  })
})

describe('Precio y disponibilidad de caja', () => {
  const price = {
    product_id: 17, expected_revision: 5, name: '<b>Pan</b>', current_price_minor: 200, price_minor: 350, current_active: true, active: true,
  }
  const availability = { ...price, price_minor: 200, active: false }
  async function openCatalog(fetch: unknown) {
    vi.stubGlobal('fetch', fetch)
    const panel = mount(McpProposalSessions, { props: { entity: 2, outlet: 7, outletName: 'Centro de prueba', canRename: false, canChangeCatalog: true } })
    await button(panel, 'Sesiones de propuestas').trigger('click')
    await flushPromises()
    return panel
  }

  it('requires one explicit named action and shows the exact per-action CLI switch', async () => {
    const action = 'pos_product_availability_change'
    const fetch = vi.fn()
      .mockResolvedValueOnce(result({ sessions: [], proposals: {} }))
      .mockResolvedValueOnce(result({ ...session(), actions: [action], token }, 201))
    const panel = await openCatalog(fetch)
    const [priceChoice, availabilityChoice] = panel.findAll<HTMLInputElement>('input[type=checkbox]')
    expect([priceChoice.element.checked, availabilityChoice.element.checked]).toEqual([false, false])
    expect(button(panel, 'Crear sesión de propuestas').attributes()).toHaveProperty('disabled')
    await priceChoice.setValue(true)
    expect(panel.text()).toContain('--proposal-session-action=pos_product_price_change')
    await availabilityChoice.setValue(true)
    expect([priceChoice.element.checked, availabilityChoice.element.checked]).toEqual([false, true])
    await button(panel, 'Crear sesión de propuestas').trigger('click')
    await flushPromises()
    expect(fetch).toHaveBeenLastCalledWith(keyPath, expect.objectContaining({
      method: 'POST', body: JSON.stringify({ entity_id: 2, outlet_id: 7, actions: [action] }),
    }))
    expect(panel.text()).toContain('--proposal-session-action=pos_product_availability_change')
    expect(panel.text()).not.toContain(token)
    panel.unmount()
  })

  it.each([
    { changePrice: true, outcome: 'approve' },
    { changePrice: false, outcome: 'approve' },
    { changePrice: true, outcome: 'reject' },
    { changePrice: false, outcome: 'stale' },
  ])('shows exact before and after, price=$changePrice, outcome=$outcome', async ({ changePrice, outcome }) => {
    const approved = outcome === 'approve'
    const rejected = outcome === 'reject'
    const kind = changePrice ? 'precio' : 'disponibilidad'
    const fetch = vi.fn()
      .mockResolvedValueOnce(result({ sessions: [], proposals: { pos_product_price_change: [pending()], pos_product_availability_change: [pending()] } }))
      .mockResolvedValueOnce(result({ ...pending(), change: changePrice ? price : availability, digest }))
      .mockResolvedValueOnce(outcome === 'stale' ? result({ detail: token }, 409)
        : result({ ...pending(), status: approved ? 'approved' : 'rejected', ...(approved ? { product_id: 17, product_revision: 6 } : {}) }))
      .mockResolvedValueOnce(result({ sessions: [], proposals: { pos_product_price_change: [pending()], pos_product_availability_change: [pending()] } }))
    const panel = await openCatalog(fetch)
    await button(panel, 'Ver propuesta 8 de ' + kind).trigger('click')
    await flushPromises()
    const preview = panel.get('[aria-label="Vista previa de la propuesta"]')
    expect(preview.text()).toContain('Centro de prueba · Producto 17 · Versión 5')
    expect(preview.text()).toContain('Nombre sin cambios: <b>Pan</b>')
    expect(preview.find('b').exists()).toBe(false)
    expect(preview.text()).toContain(changePrice ? 'Precio actual: ARS 2,00' : 'Disponibilidad actual: Activo')
    expect(preview.text()).toContain(changePrice ? 'Precio propuesto: ARS 3,50' : 'Disponibilidad propuesta: Inactivo')
    expect(preview.text()).toContain(changePrice ? 'Disponibilidad sin cambios: Activo' : 'Precio sin cambios: ARS 2,00')
    const proceed = rejected ? 'Rechazar propuesta' : changePrice ? 'Continuar con el precio' : 'Continuar con la disponibilidad'
    await button(panel, proceed).trigger('click')
    await button(panel, 'Volver sin cambios').trigger('click')
    expect(fetch).toHaveBeenCalledTimes(2)
    await button(panel, proceed).trigger('click')
    await button(panel, rejected ? 'Sí, rechazar' : changePrice ? 'Confirmar nuevo precio' : 'Confirmar disponibilidad').trigger('click')
    await flushPromises()
    expect(fetch.mock.calls[2]).toEqual([base + (changePrice ? '/pos-price-proposals' : '/pos-availability-proposals') + '/8/decision', expect.objectContaining({
      method: 'POST', body: JSON.stringify({ decision: rejected ? 'reject' : 'approve', digest, confirm: true }),
    })])
    expect(fetch.mock.calls.filter(call => call[1].method === 'POST')).toHaveLength(1)
    expect(panel.text()).toContain(approved ? changePrice ? 'Precio actualizado' : 'Disponibilidad actualizada'
      : rejected ? 'El producto no cambió' : 'No se cambió la disponibilidad')
    expect(panel.text()).not.toContain(token)
    panel.unmount()
  })

  it.each([
    { change: { ...price, active: false }, kind: 'precio' },
    { change: { ...price, price_minor: 2.5 }, kind: 'precio' },
    { change: { ...availability, active: undefined }, kind: 'disponibilidad' },
  ])('refuses incomplete or mixed changes in $kind', async ({ change, kind }) => {
    const fetch = vi.fn()
      .mockResolvedValueOnce(result({ sessions: [], proposals: { pos_product_price_change: [pending()], pos_product_availability_change: [pending()] } }))
      .mockResolvedValueOnce(result({ ...pending(), change, digest }))
    const panel = await openCatalog(fetch)
    await button(panel, 'Ver propuesta 8 de ' + kind).trigger('click')
    await flushPromises()
    expect(panel.get('[role=alert]').text()).toBe('No pude abrir la propuesta.')
    panel.unmount()
  })
})

describe('Confirmación de una reserva', () => {
  const path = base + '/reservation-confirm-proposals'
  const reference = '4'.repeat(32)
  const confirmation = {
    reservation_reference: reference, start_utc: '2027-09-03T01:30:00Z',
    start_local: '2027-09-02T22:30:00-03:00', timezone: 'America/Argentina/Buenos_Aires',
    party_size: 3, status: 'pending', table_label: 'Mesa de prueba', table_capacity: 4,
  }
  async function reservationPanel(fetch: unknown, allowed = true) {
    vi.stubGlobal('fetch', fetch)
    const panel = mount(McpProposalSessions, {
      props: { entity: 2, outlet: 7, outletName: 'Centro de prueba', canRename: false, canConfirmReservations: allowed },
    })
    await button(panel, 'Sesiones de propuestas').trigger('click')
    await flushPromises()
    return panel
  }
  function fakeFetch(reply: Response, preview = confirmation) {
    return vi.fn((url: string) => {
      if (url.endsWith('/proposal-sessions')) return Promise.resolve(result({ sessions: [], proposals: { reservation_confirm: [pending()] } }))
      if (url === path + '/8') return Promise.resolve(result({
        ...pending(), digest, confirmation: { ...preview, guest_name: 'name sentinel', guest_phone: 'phone sentinel' },
      }))
      if (url === path + '/8/decision') return Promise.resolve(reply)
      throw Error('unexpected test request')
    })
  }

  it('previews the exact scoped reservation, with a separate confirmation and no guest data', async () => {
    const fetch = fakeFetch(result({ ...pending(), status: 'approved', reservation_reference: reference }))
    const panel = await reservationPanel(fetch)
    await panel.get('input[type=checkbox]').setValue(true)
    expect(panel.text()).toContain('--proposal-session-action=reservation_confirm')
    await button(panel, 'Ver propuesta 8 de reserva').trigger('click')
    await flushPromises()
    for (const text of ['Centro de prueba', reference, '2027-09-02 · 22:30', 'Personas: 3', 'Mesa de prueba', 'Capacidad: 4']) {
      expect(panel.text()).toContain(text)
    }
    expect(panel.text()).not.toContain('sentinel')
    await button(panel, 'Continuar con la reserva').trigger('click')
    expect(fetch.mock.calls.some(([url]) => url.endsWith('/decision'))).toBe(false)
    await button(panel, 'Confirmar reserva').trigger('click')
    await flushPromises()
    expect(fetch).toHaveBeenLastCalledWith(path + '/8/decision', expect.objectContaining({
      method: 'POST', body: JSON.stringify({ decision: 'approve', digest, confirm: true }),
    }))
    expect(panel.text()).toContain('Reserva confirmada.')
    panel.unmount()
  })

  it.each([409, 410])('does not retry a stale or expired decision (%s) even if it still lists as pending', async status => {
    const fetch = fakeFetch(result({}, status))
    const panel = await reservationPanel(fetch)
    await button(panel, 'Ver propuesta 8 de reserva').trigger('click')
    await flushPromises()
    await button(panel, 'Continuar con la reserva').trigger('click')
    await button(panel, 'Confirmar reserva').trigger('click')
    await flushPromises()
    expect(panel.get('[role=alert]').text()).toMatch(/No se confirmó|venció/)
    await button(panel, 'Ver propuesta 8 de reserva').trigger('click')
    await flushPromises()
    expect(button(panel, 'Continuar con la reserva').attributes()).toHaveProperty('disabled')
    expect(fetch.mock.calls.filter(([url]) => url.endsWith('/decision'))).toHaveLength(1)
    panel.unmount()
  })

  it('rejects without confirming a booking and rejects a mismatched approval receipt', async () => {
    for (const decision of ['reject', 'approve']) {
      const fetch = fakeFetch(result(decision === 'reject'
        ? { ...pending(), status: 'rejected' }
        : { ...pending(), status: 'approved', reservation_reference: 'f'.repeat(32) }))
      const panel = await reservationPanel(fetch)
      await button(panel, 'Ver propuesta 8 de reserva').trigger('click')
      await flushPromises()
      await button(panel, decision === 'reject' ? 'Rechazar propuesta' : 'Continuar con la reserva').trigger('click')
      await button(panel, decision === 'reject' ? 'Sí, rechazar' : 'Confirmar reserva').trigger('click')
      await flushPromises()
      expect(fetch).toHaveBeenLastCalledWith(path + '/8/decision', expect.objectContaining({
        method: 'POST', body: JSON.stringify({ decision, digest, confirm: true }),
      }))
      expect(panel.text()).toContain(decision === 'reject' ? 'No se modificó la reserva.' : 'No pude resolver la propuesta.')
      expect(panel.text()).not.toContain('Reserva confirmada.')
      panel.unmount()
    }
  })

  it('does not advertise the operation without its capability or accept inconsistent local time', async () => {
    const hidden = fakeFetch(result({}))
    const absent = await reservationPanel(hidden, false)
    expect(hidden.mock.calls.some(([url]) => url === path)).toBe(false)
    expect(absent.text()).not.toContain('reservation_confirm')
    absent.unmount()
    const fetch = fakeFetch(result({}), { ...confirmation, start_local: '2027-09-03T01:30:00+00:00' })
    const panel = await reservationPanel(fetch)
    await button(panel, 'Ver propuesta 8 de reserva').trigger('click')
    await flushPromises()
    expect(panel.get('[role=alert]').text()).toContain('No pude abrir la propuesta.')
    expect(button(panel, 'Continuar con la reserva')).toBeUndefined()
    panel.unmount()
  })
})

describe('Cancelación de una reserva', () => {
  const path = base + '/reservation-cancel-proposals'
  const confirmPath = base + '/reservation-confirm-proposals'
  const reference = '5'.repeat(32)
  const cancellation = {
    reservation_reference: reference, start_utc: '2027-09-03T01:30:00Z',
    start_local: '2027-09-02T22:30:00-03:00', timezone: 'America/Argentina/Buenos_Aires',
    party_size: 4, status: 'confirmed', table_label: 'Mesa de prueba',
  }
  function fakeFetch(reply: () => Promise<Response>, data: object = cancellation) {
    return vi.fn((url: string) => {
      if (url.endsWith('/proposal-sessions')) return Promise.resolve(result({ sessions: [], proposals: { reservation_cancel: [pending()], reservation_confirm: [pending()] } }))
      if (url === path + '/8') return Promise.resolve(result({
        ...pending(), digest, cancellation: { ...data, guest_name: 'name sentinel', guest_phone: 'phone sentinel' },
      }))
      if (url === confirmPath + '/8') return Promise.resolve(result({
        ...pending(), digest, confirmation: { ...cancellation, status: 'pending', table_capacity: 4 },
      }))
      if (url === path + '/8/decision') return reply()
      throw Error('unexpected test request')
    })
  }
  async function show(fetch: unknown, canCancelReservations = true, canConfirmReservations = false) {
    vi.stubGlobal('fetch', fetch)
    const panel = mount(McpProposalSessions, {
      props: { entity: 2, outlet: 7, outletName: 'Centro de prueba', canRename: false, canCancelReservations, canConfirmReservations },
    })
    await button(panel, 'Sesiones de propuestas').trigger('click')
    await flushPromises()
    return panel
  }
  async function read(panel: ReturnType<typeof mount>) {
    await button(panel, 'Ver propuesta 8 de cancelación de reserva').trigger('click')
    await flushPromises()
  }
  const acknowledgement = '[aria-label="Confirmar decisión"] input[type="checkbox"]'
  async function decideCancellation(panel: ReturnType<typeof mount>) {
    await button(panel, 'Continuar con la cancelación').trigger('click')
    await panel.get(acknowledgement).setValue(true)
    await button(panel, 'Cancelar reserva definitivamente').trigger('click')
    await flushPromises()
  }

  it('shows the exact booking and requires a separate fresh acknowledgement before cancelling', async () => {
    const fetch = fakeFetch(async () => result({ ...pending(), status: 'approved', reservation_reference: reference }))
    const panel = await show(fetch)
    await panel.get('input[type=checkbox]').setValue(true)
    expect(panel.text()).toContain('--proposal-session-action=reservation_cancel')
    await read(panel)
    for (const text of ['Centro de prueba', reference, '2027-09-02 · 22:30', 'Personas: 4', 'Confirmada', 'Mesa de prueba', 'La mesa quedará libre.', 'no envía aviso']) {
      expect(panel.text()).toContain(text)
    }
    expect(panel.text()).not.toContain('sentinel')
    await button(panel, 'Continuar con la cancelación').trigger('click')
    expect((panel.get(acknowledgement).element as HTMLInputElement).checked).toBe(false)
    expect(button(panel, 'Cancelar reserva definitivamente').attributes()).toHaveProperty('disabled')
    await panel.get(acknowledgement).setValue(true)
    await button(panel, 'Volver sin cambios').trigger('click')
    await button(panel, 'Continuar con la cancelación').trigger('click')
    expect((panel.get(acknowledgement).element as HTMLInputElement).checked).toBe(false)
    expect(fetch.mock.calls.some(([url]) => url.endsWith('/decision'))).toBe(false)
    await panel.get(acknowledgement).setValue(true)
    await button(panel, 'Cancelar reserva definitivamente').trigger('click')
    await flushPromises()
    expect(fetch).toHaveBeenLastCalledWith(path + '/8/decision', expect.objectContaining({
      method: 'POST', body: JSON.stringify({ decision: 'approve', digest, confirm: true }),
    }))
    expect(panel.text()).toContain('Reserva cancelada. No se envió ningún aviso.')
    panel.unmount()
  })

  it('can reject a pending, unassigned reservation proposal without cancellation acknowledgement', async () => {
    const fetch = fakeFetch(async () => result({ ...pending(), status: 'rejected' }), { ...cancellation, status: 'pending', table_label: undefined })
    const panel = await show(fetch)
    await read(panel)
    expect(panel.text()).toContain('Estado actual: Pendiente.')
    expect(panel.text()).toContain('No hay mesa asignada.')
    expect(panel.text()).not.toContain('La mesa quedará libre.')
    await button(panel, 'Rechazar propuesta').trigger('click')
    expect(panel.find(acknowledgement).exists()).toBe(false)
    await button(panel, 'Sí, rechazar').trigger('click')
    await flushPromises()
    expect(fetch).toHaveBeenLastCalledWith(path + '/8/decision', expect.objectContaining({
      method: 'POST', body: JSON.stringify({ decision: 'reject', digest, confirm: true }),
    }))
    expect(panel.text()).toContain('No se modificó la reserva.')
    panel.unmount()
  })

  it.each(['stale', 'network', 'wrong receipt'])('blocks retries after %s without blocking a different confirmation action', async outcome => {
    const fetch = fakeFetch(async () => {
      if (outcome === 'network') throw Error('synthetic transport failure')
      return outcome === 'stale' ? result({}, 409)
        : result({ ...pending(), status: 'approved', reservation_reference: '6'.repeat(32) })
    })
    const panel = await show(fetch, true, true)
    await read(panel)
    await decideCancellation(panel)
    expect(panel.get('[role=alert]').text()).toMatch(/No se canceló|No pude verificar/)
    expect(panel.text()).not.toContain('Reserva cancelada.')
    await read(panel)
    expect(button(panel, 'Continuar con la cancelación').attributes()).toHaveProperty('disabled')
    await button(panel, 'Ver propuesta 8 de reserva').trigger('click')
    await flushPromises()
    expect(button(panel, 'Continuar con la reserva').attributes()).not.toHaveProperty('disabled')
    expect(fetch.mock.calls.filter(([url]) => url.endsWith('/decision'))).toHaveLength(1)
    panel.unmount()
  })

  it('hides the cancellation action without capability and refuses a confirmed preview without its table', async () => {
    const fetch = fakeFetch(async () => result({}), { ...cancellation, table_label: undefined })
    const absent = await show(fetch, false)
    expect(fetch.mock.calls.some(([url]) => url === path)).toBe(false)
    absent.unmount()
    const panel = await show(fetch)
    await read(panel)
    expect(panel.get('[role=alert]').text()).toContain('No pude abrir la propuesta.')
    expect(button(panel, 'Continuar con la cancelación')).toBeUndefined()
    panel.unmount()
  })
})

describe('Alta de un producto de caja', () => {
  const path = base + '/pos-create-proposals'
  const product = { name: '<b>Pan</b>', price_minor: 350, active: false, currency: 'ARS', catalog_count: 0, catalog_limit: 500 }

  async function openCreate(fetch: unknown) {
    vi.stubGlobal('fetch', fetch)
    const panel = mount(McpProposalSessions, {
      props: { entity: 2, outlet: 7, outletName: 'Centro de prueba', canRename: false, canCreateProducts: true },
    })
    await button(panel, 'Sesiones de propuestas').trigger('click')
    await flushPromises()
    return panel
  }

  it.each(['approve', 'reject', 'stale'] as const)('requires a deliberate decision: %s', async outcome => {
    const approved = outcome === 'approve'
    const reject = outcome === 'reject'
    const fetch = vi.fn()
      .mockResolvedValueOnce(result({ sessions: [], proposals: { pos_product_create: [pending()] } }))
      .mockResolvedValueOnce(result({ ...pending(), product, digest }))
      .mockResolvedValueOnce(outcome === 'stale' ? result({}, 409)
        : result({ ...pending(), status: approved ? 'approved' : 'rejected', ...(approved ? { product_id: 17, product_revision: 1 } : {}) }))
      .mockResolvedValueOnce(result({ sessions: [], proposals: { pos_product_create: [pending()] } }))
    const panel = await openCreate(fetch)
    const choice = panel.get('input[type=checkbox]')
    expect((choice.element as HTMLInputElement).checked).toBe(false)
    expect(button(panel, 'Crear sesión de propuestas').attributes()).toHaveProperty('disabled')
    await choice.setValue(true)
    expect(panel.text()).toContain('--proposal-session-action=pos_product_create')
    expect(fetch.mock.calls[0][0]).toBe(base + '/proposal-sessions')
    await button(panel, 'Ver propuesta 8 de nuevo producto').trigger('click')
    await flushPromises()
    const view = panel.get('[aria-label="Vista previa de la propuesta"]')
    for (const text of ['Centro de prueba', '<b>Pan</b>', 'ARS 3,50', 'Inactivo', '0 de 500']) expect(view.text()).toContain(text)
    expect(view.find('b').exists()).toBe(false)
    const proceed = reject ? 'Rechazar propuesta' : 'Continuar con el nuevo producto'
    await button(panel, proceed).trigger('click')
    await button(panel, 'Volver sin cambios').trigger('click')
    expect(fetch).toHaveBeenCalledTimes(2)
    await button(panel, proceed).trigger('click')
    await button(panel, reject ? 'Sí, rechazar' : 'Crear producto de caja').trigger('click')
    await flushPromises()
    expect(fetch.mock.calls.filter(([url]) => url === path + '/8/decision')).toEqual([
      [path + '/8/decision', expect.objectContaining({ method: 'POST', body: JSON.stringify({ decision: reject ? 'reject' : 'approve', digest, confirm: true }) })],
    ])
    expect(panel.text()).toContain(approved ? 'Producto agregado al catálogo.' : reject ? 'No se agregó ningún producto.' : 'No se agregó el producto.')
  })

  it.each([{ active: undefined }, { price_minor: 0 }, { currency: 'USD' }, { catalog_count: 500 }])('refuses an invalid preview %j', async overrides => {
    const panel = await openCreate(vi.fn()
      .mockResolvedValueOnce(result({ sessions: [], proposals: { pos_product_create: [pending()] } }))
      .mockResolvedValueOnce(result({ ...pending(), product: { ...product, ...overrides }, digest })))
    await button(panel, 'Ver propuesta 8 de nuevo producto').trigger('click')
    await flushPromises()
    expect(panel.find('[aria-label="Vista previa de la propuesta"]').exists()).toBe(false)
  })
})

describe('Mínimo de stock', () => {
  const path = base + '/stock-minimum-proposals'
  const minimumChange = { product_id: 4, expected_revision: 5, name: 'Producto local', current_minimum: 1_000_000, minimum: 0 }
  function fakeFetch(decision: Response, change: unknown = minimumChange) {
    return vi.fn((url: string) => {
      if (url.endsWith('/proposal-sessions')) return Promise.resolve(result({ sessions: [], proposals: { stock_minimum_change: [pending()] } }))
      if (url === path + '/8') return Promise.resolve(result({ ...pending(), digest, minimum_change: change }))
      if (url === path + '/8/decision') return Promise.resolve(decision)
      throw Error('unexpected test request')
    })
  }
  async function show(fetch: unknown, canSetStockMinimum = true) {
    vi.stubGlobal('fetch', fetch)
    const panel = mount(McpProposalSessions, {
      props: { entity: 2, outlet: 7, outletName: 'Centro de prueba', canRename: false, canSetStockMinimum },
    })
    await button(panel, 'Sesiones de propuestas').trigger('click')
    await flushPromises()
    return panel
  }
  async function read(panel: ReturnType<typeof mount>) {
    await button(panel, 'Ver propuesta 8 de mínimo de stock').trigger('click')
    await flushPromises()
  }

  it('previews the exact native-unit change and separately approves a zero threshold', async () => {
    const fetch = fakeFetch(result({ ...pending(), status: 'approved', product_id: 4, minimum: 0 }))
    const panel = await show(fetch)
    const choice = panel.get('input[type=checkbox]')
    expect((choice.element as HTMLInputElement).checked).toBe(false)
    expect(button(panel, 'Crear sesión de propuestas').attributes()).toHaveProperty('disabled')
    await choice.setValue(true)
    expect(panel.text()).toContain('--proposal-session-action=stock_minimum_change')
    await read(panel)
    for (const text of ['Centro de prueba', 'Producto local', 'Versión 5', '1.000.000 unidades', '0 unidades', 'No se modifica el saldo, el seguimiento de stock ni la versión del catálogo']) {
      expect(panel.text()).toContain(text)
    }
    await button(panel, 'Continuar con el mínimo de stock').trigger('click')
    expect(fetch.mock.calls.some(([url]) => url.endsWith('/decision'))).toBe(false)
    await button(panel, 'Confirmar nuevo mínimo').trigger('click')
    await flushPromises()
    expect(fetch).toHaveBeenLastCalledWith(path + '/8/decision', expect.objectContaining({
      method: 'POST', body: JSON.stringify({ decision: 'approve', digest, confirm: true }),
    }))
    expect(panel.text()).toContain('Mínimo de stock actualizado.')
    panel.unmount()
  })

  it('offers explicit rejection without a product or threshold in its receipt', async () => {
    const fetch = fakeFetch(result({ ...pending(), status: 'rejected' }))
    const panel = await show(fetch)
    await read(panel)
    await button(panel, 'Rechazar propuesta').trigger('click')
    await button(panel, 'Sí, rechazar').trigger('click')
    await flushPromises()
    expect(fetch).toHaveBeenLastCalledWith(path + '/8/decision', expect.objectContaining({
      method: 'POST', body: JSON.stringify({ decision: 'reject', digest, confirm: true }),
    }))
    expect(panel.text()).toContain('No se cambió el mínimo.')
    panel.unmount()
  })

  it.each([null, -1, 1_000_001, 1.5, 1_000_000])('does not show an invalid preview threshold %s', async minimum => {
    const fetch = fakeFetch(result({}), { ...minimumChange, minimum })
    const panel = await show(fetch)
    await read(panel)
    expect(panel.get('[role=alert]').text()).toContain('No pude abrir la propuesta.')
    expect(button(panel, 'Continuar con el mínimo de stock')).toBeUndefined()
    panel.unmount()
  })

  it.each([409, 410, 200])('does not retry an unusable receipt or stale decision (%s)', async code => {
    const fetch = fakeFetch(result({ ...pending(), status: 'approved', product_id: 4, minimum: 1 }, code))
    const panel = await show(fetch)
    await read(panel)
    await button(panel, 'Continuar con el mínimo de stock').trigger('click')
    await button(panel, 'Confirmar nuevo mínimo').trigger('click')
    await flushPromises()
    expect(panel.get('[role=alert]').text()).toMatch(/No se cambió|venció|No pude verificar/)
    expect(panel.text()).not.toContain('Mínimo de stock actualizado.')
    await read(panel)
    expect(button(panel, 'Continuar con el mínimo de stock').attributes()).toHaveProperty('disabled')
    expect(fetch.mock.calls.filter(([url]) => url.endsWith('/decision'))).toHaveLength(1)
    panel.unmount()
  })

  it('does not offer or query stock minimum proposals without the capability', async () => {
    const fetch = fakeFetch(result({}))
    const panel = await show(fetch, false)
    expect(fetch.mock.calls.some(([url]) => url === path)).toBe(false)
    expect(panel.text()).not.toContain('Cambiar el mínimo de stock')
    panel.unmount()
  })
})

describe('Razón social de proveedores', () => {
  const path = base + '/supplier-legal-name-proposals'
  const supplier = {
    supplier_id: 48, expected_revision: 7, name: 'Almacén <b>del Río</b> S.A.', current_name: '  Almacén del río SRL  ',
    business_wide: true,
  }
  function fakeFetch(reply: Response, preview: unknown = supplier) {
    return vi.fn((url: string) => {
      if (url.endsWith('/proposal-sessions')) return Promise.resolve(result({ sessions: [], proposals: { supplier_legal_name_change: [pending()] } }))
      if (url === path + '/8') return Promise.resolve(result({
        ...pending(), digest, supplier: { ...preview as object, cuit: 'tax-sentinel', contact: 'contact-sentinel' },
      }))
      if (url === path + '/8/decision') return Promise.resolve(reply)
      throw Error('unexpected test request')
    })
  }

  async function show(fetch: unknown, businessName = 'Compradora del Litoral', canChangeSupplierName = true) {
    vi.stubGlobal('fetch', fetch)
    const panel = mount(McpProposalSessions, {
      props: { entity: 2, outlet: 7, outletName: 'Centro de prueba', businessName, canRename: false, canChangeSupplierName },
    })
    await button(panel, 'Sesiones de propuestas').trigger('click')
    await flushPromises()
    return panel
  }

  async function read(panel: ReturnType<typeof mount>) {
    await button(panel, 'Ver propuesta 8 de razón social').trigger('click')
    await flushPromises()
  }

  it('keeps the action unchecked and previews the exact company-wide name before a distinct approval', async () => {
    const fetch = fakeFetch(result({ ...pending(), status: 'approved', supplier_id: 48, supplier_revision: 8 }))
    const panel = await show(fetch)
    const choice = panel.get('input[type=checkbox]')
    expect((choice.element as HTMLInputElement).checked).toBe(false)
    expect(button(panel, 'Crear sesión de propuestas').attributes()).toHaveProperty('disabled')
    await choice.setValue(true)
    expect(panel.text()).toContain('--proposal-session-action=supplier_legal_name_change')
    await read(panel)
    for (const text of ['Empresa: Compradora del Litoral', 'Local que autoriza el acceso: Centro de prueba', 'todos los locales de esta empresa', 'Proveedor 48 · Versión 7']) {
      expect(panel.text()).toContain(text)
    }
    expect(panel.get('[aria-label="Razón social actual"]').element.textContent).toBe(supplier.current_name)
    expect(panel.get('[aria-label="Razón social propuesta"]').element.textContent).toBe(supplier.name)
    expect(panel.find('[aria-label="Razón social propuesta"] b').exists()).toBe(false)
    expect(panel.text()).not.toContain('sentinel')
    await button(panel, 'Continuar con el cambio de razón social').trigger('click')
    expect(panel.get('[aria-label="Confirmar decisión"]').text()).toContain('todos los locales')
    expect(fetch.mock.calls.some(([url]) => url.endsWith('/decision'))).toBe(false)
    await button(panel, 'Confirmar nueva razón social').trigger('click')
    await flushPromises()
    expect(fetch).toHaveBeenLastCalledWith(path + '/8/decision', expect.objectContaining({
      method: 'POST', body: JSON.stringify({ decision: 'approve', digest, confirm: true }),
    }))
    expect(panel.text()).toContain('Razón social del proveedor actualizada para toda la empresa.')
    panel.unmount()
  })

  it('rejects explicitly and expects no supplier fields in the rejection receipt', async () => {
    for (const leaked of [false, true]) {
      const fetch = fakeFetch(result({ ...pending(), status: 'rejected', ...(leaked ? { supplier_id: 48, supplier_revision: 8 } : {}) }))
      const panel = await show(fetch)
      await read(panel)
      await button(panel, 'Rechazar propuesta').trigger('click')
      await button(panel, 'Sí, rechazar').trigger('click')
      await flushPromises()
      expect(fetch).toHaveBeenLastCalledWith(path + '/8/decision', expect.objectContaining({
        method: 'POST', body: JSON.stringify({ decision: 'reject', digest, confirm: true }),
      }))
      expect(panel.text()).toContain(leaked ? 'No pude verificar el resultado.' : 'Propuesta rechazada. No se cambió el proveedor.')
      panel.unmount()
    }
  })

  it.each([409, 410, 200])('does not retry a stale or mismatched decision receipt (%s)', async code => {
    const fetch = fakeFetch(result({ ...pending(), status: 'approved', supplier_id: 48, supplier_revision: 9 }, code))
    const panel = await show(fetch)
    await read(panel)
    await button(panel, 'Continuar con el cambio de razón social').trigger('click')
    await button(panel, 'Confirmar nueva razón social').trigger('click')
    await flushPromises()
    expect(panel.get('[role=alert]').text()).toMatch(/No se cambió|venció|No pude verificar/)
    expect(panel.text()).not.toContain('actualizada para toda la empresa')
    await read(panel)
    expect(button(panel, 'Continuar con el cambio de razón social').attributes()).toHaveProperty('disabled')
    expect(fetch.mock.calls.filter(([url]) => url.endsWith('/decision'))).toHaveLength(1)
    panel.unmount()
  })

  it('does not review an invalid scope marker/revision or query without capability or an exact company label', async () => {
    const fetch = fakeFetch(result({}), { ...supplier, business_wide: false })
    for (const [name, caps] of [['', true], ['Empresa fixture', false]] as const) {
      const panel = await show(fetch, name, caps)
      expect(fetch.mock.calls.some(([url]) => url === path)).toBe(false)
      panel.unmount()
    }
    for (const change of [{ business_wide: false }, { expected_revision: 0 }]) {
      const fake = fakeFetch(result({}), { ...supplier, ...change })
      const panel = await show(fake)
      await read(panel)
      expect(panel.get('[role=alert]').text()).toContain('No pude abrir la propuesta.')
      expect(button(panel, 'Continuar con el cambio de razón social')).toBeUndefined()
      panel.unmount()
    }
  })
})

describe('Seguimiento de stock', () => {
  const path = base + '/stock-tracking-proposals'
  const disable = { product_id: 4, expected_revision: 5, name: 'Producto local', current_tracking_enabled: true, tracking_enabled: false, minimum: 0 }
  const enable = { ...disable, current_tracking_enabled: false, tracking_enabled: true }
  function fakeFetch(reply: Response, change: unknown = disable) {
    return vi.fn((url: string) => {
      if (url.endsWith('/proposal-sessions')) return Promise.resolve(result({ sessions: [], proposals: { stock_tracking_change: [pending()] } }))
      if (url === path + '/8') return Promise.resolve(result({ ...pending(), digest, tracking_change: change }))
      if (url === path + '/8/decision') return Promise.resolve(reply)
      throw Error('unexpected test request')
    })
  }
  async function show(fetch: unknown, canChangeStockTracking = true) {
    vi.stubGlobal('fetch', fetch)
    const panel = mount(McpProposalSessions, {
      props: { entity: 2, outlet: 7, outletName: 'Centro de prueba', canRename: false, canChangeStockTracking },
    })
    await button(panel, 'Sesiones de propuestas').trigger('click')
    await flushPromises()
    return panel
  }
  async function read(panel: ReturnType<typeof mount>) {
    await button(panel, 'Ver propuesta 8 de seguimiento de stock').trigger('click')
    await flushPromises()
  }
  it('requires explicit scoped selection, exact preview and an unchecked no-backfill acknowledgment before disabling', async () => {
    const fetch = fakeFetch(result({ ...pending(), status: 'approved', product_id: 4, tracking_enabled: false }))
    const panel = await show(fetch)
    const choice = panel.get('input[type=checkbox]')
    expect((choice.element as HTMLInputElement).checked).toBe(false)
    expect(button(panel, 'Crear sesión de propuestas').attributes()).toHaveProperty('disabled')
    await choice.setValue(true)
    expect(panel.text()).toContain('--proposal-session-action=stock_tracking_change')
    await read(panel)
    for (const text of ['Centro de prueba', 'Producto local', 'Versión 5', 'Activado → Desactivado', '0 unidades',
      'sincronicen después de vender sin conexión', 'no descuentan stock', 'no se recuperan']) {
      expect(panel.text()).toContain(text)
    }
    await button(panel, 'Continuar con el seguimiento de stock').trigger('click')
    const acknowledgment = panel.get('[aria-label="Confirmar decisión"] input[type=checkbox]')
    expect((acknowledgment.element as HTMLInputElement).checked).toBe(false)
    expect(button(panel, 'Confirmar seguimiento de stock').attributes()).toHaveProperty('disabled')
    expect(fetch.mock.calls.some(([url]) => url.endsWith('/decision'))).toBe(false)
    await acknowledgment.setValue(true)
    await button(panel, 'Confirmar seguimiento de stock').trigger('click')
    await flushPromises()
    expect(fetch).toHaveBeenLastCalledWith(path + '/8/decision', expect.objectContaining({
      method: 'POST', body: JSON.stringify({ decision: 'approve', digest, confirm: true, acknowledge_no_backfill: true }),
    }))
    expect(panel.text()).toContain('Seguimiento de stock actualizado.')
    panel.unmount()
  })
  it('explains resuming the previous balance and allows separate approval to turn back on', async () => {
    const fetch = fakeFetch(result({ ...pending(), status: 'approved', product_id: 4, tracking_enabled: true }), enable)
    const panel = await show(fetch)
    await read(panel)
    expect(panel.text()).toContain('Desactivado → Activado')
    expect(panel.text()).toContain('desde el saldo estimado anterior')
    expect(panel.text()).toContain('no deshace la pausa')
    await button(panel, 'Continuar con el seguimiento de stock').trigger('click')
    expect(panel.find('[aria-label="Confirmar decisión"] input').exists()).toBe(false)
    await button(panel, 'Confirmar seguimiento de stock').trigger('click')
    await flushPromises()
    expect(fetch).toHaveBeenLastCalledWith(path + '/8/decision', expect.objectContaining({
      method: 'POST', body: JSON.stringify({ decision: 'approve', digest, confirm: true }),
    }))
    panel.unmount()
  })
  it('rejects without acknowledgement or a tracking receipt', async () => {
    const fetch = fakeFetch(result({ ...pending(), status: 'rejected' }))
    const panel = await show(fetch)
    await read(panel)
    await button(panel, 'Rechazar propuesta').trigger('click')
    await button(panel, 'Sí, rechazar').trigger('click')
    await flushPromises()
    expect(fetch).toHaveBeenLastCalledWith(path + '/8/decision', expect.objectContaining({
      method: 'POST', body: JSON.stringify({ decision: 'reject', digest, confirm: true }),
    }))
    expect(panel.text()).toContain('No cambió el seguimiento.')
    panel.unmount()
  })
  it.each([409, 200])('never retries stale or inexact decision receipt %s', async code => {
    const fetch = fakeFetch(result({ ...pending(), status: 'approved', product_id: 4, tracking_enabled: true }, code))
    const panel = await show(fetch)
    await read(panel)
    await button(panel, 'Continuar con el seguimiento de stock').trigger('click')
    await panel.get('[aria-label="Confirmar decisión"] input').setValue(true)
    await button(panel, 'Confirmar seguimiento de stock').trigger('click')
    await flushPromises()
    expect(panel.get('[role=alert]').text()).toMatch(/No se cambió|No pude verificar/)
    await read(panel)
    expect(button(panel, 'Continuar con el seguimiento de stock').attributes()).toHaveProperty('disabled')
    expect(fetch.mock.calls.filter(([url]) => url.endsWith('/decision'))).toHaveLength(1)
    panel.unmount()
  })
  it.each([undefined, null, 0, true])('does not treat malformed or unchanged tracking %s as a proposal', async tracking_enabled => {
    const fetch = fakeFetch(result({}), { ...disable, tracking_enabled })
    const panel = await show(fetch)
    await read(panel)
    expect(panel.get('[role=alert]').text()).toContain('No pude abrir la propuesta.')
    expect(button(panel, 'Continuar con el seguimiento de stock')).toBeUndefined()
    panel.unmount()
  })
  it('hides the action without the exact capability', async () => {
    const fetch = fakeFetch(result({}))
    const panel = await show(fetch, false)
    expect(fetch.mock.calls.some(([url]) => url === path)).toBe(false)
    expect(panel.text()).not.toContain('Cambiar el seguimiento de stock')
    panel.unmount()
  })
})

describe('Configuración inicial de stock', () => {
  const path = base + '/stock-product-setup-proposals'
  const setup = { product_id: 4, expected_revision: 5, name: 'Producto local', minimum: 0, tracking_enabled: false }
  function fakeFetch(reply: Response, preview: unknown = setup) {
    return vi.fn((url: string) => {
      if (url.endsWith('/proposal-sessions')) return Promise.resolve(result({ sessions: [], proposals: { stock_product_setup: [pending()] } }))
      if (url === path + '/8') return Promise.resolve(result({ ...pending(), digest, stock_setup: preview }))
      if (url === path + '/8/decision') return Promise.resolve(reply)
      throw Error('unexpected test request')
    })
  }
  async function show(fetch: unknown, canSetupStockProduct = true) {
    vi.stubGlobal('fetch', fetch)
    const panel = mount(McpProposalSessions, {
      props: { entity: 2, outlet: 7, outletName: 'Centro de prueba', canRename: false, canSetupStockProduct },
    })
    await button(panel, 'Sesiones de propuestas').trigger('click')
    await flushPromises()
    return panel
  }
  async function read(panel: ReturnType<typeof mount>) {
    await button(panel, 'Ver propuesta 8 de configuración inicial de stock').trigger('click')
    await flushPromises()
  }
  it('separately reviews and creates a disabled configuration with explicit zero', async () => {
    const fetch = fakeFetch(result({ ...pending(), status: 'approved', product_id: 4, minimum: 0, tracking_enabled: false }))
    const panel = await show(fetch)
    const choice = panel.get('input[type=checkbox]')
    expect((choice.element as HTMLInputElement).checked).toBe(false)
    expect(button(panel, 'Crear sesión de propuestas').attributes()).toHaveProperty('disabled')
    await choice.setValue(true)
    expect(panel.text()).toContain('--proposal-session-action=stock_product_setup')
    await read(panel)
    for (const text of ['Centro de prueba', 'Producto local', 'Versión 5', '0 unidades', 'seguimiento queda desactivado',
      'avisos todavía no funcionan', 'Activar el seguimiento requiere otra aprobación']) {
      expect(panel.text()).toContain(text)
    }
    await button(panel, 'Continuar con la configuración inicial').trigger('click')
    expect(fetch.mock.calls.some(([url]) => url.endsWith('/decision'))).toBe(false)
    await button(panel, 'Crear configuración sin seguimiento').trigger('click')
    await flushPromises()
    expect(fetch).toHaveBeenLastCalledWith(path + '/8/decision', expect.objectContaining({
      method: 'POST', body: JSON.stringify({ decision: 'approve', digest, confirm: true }),
    }))
    expect(panel.text()).toContain('Configuración creada. El seguimiento sigue desactivado.')
    panel.unmount()
  })
  it.each([undefined, null, 0, true])('fails closed if disabled state is not explicit: %s', async tracking_enabled => {
    const fetch = fakeFetch(result({}), { ...setup, tracking_enabled })
    const panel = await show(fetch)
    await read(panel)
    expect(panel.get('[role=alert]').text()).toContain('No pude abrir la propuesta.')
    expect(button(panel, 'Continuar con la configuración inicial')).toBeUndefined()
    panel.unmount()
  })
  it.each([409, 200])('blocks retry after a stale or inconsistent receipt: %s', async code => {
    const fetch = fakeFetch(result({ ...pending(), status: 'approved', product_id: 4, minimum: 0, tracking_enabled: true }, code))
    const panel = await show(fetch)
    await read(panel)
    await button(panel, 'Continuar con la configuración inicial').trigger('click')
    await button(panel, 'Crear configuración sin seguimiento').trigger('click')
    await flushPromises()
    expect(panel.get('[role=alert]').text()).toMatch(/No se creó|No pude verificar/)
    await read(panel)
    expect(button(panel, 'Continuar con la configuración inicial').attributes()).toHaveProperty('disabled')
    expect(fetch.mock.calls.filter(([url]) => url.endsWith('/decision'))).toHaveLength(1)
    panel.unmount()
  })
  it('rejects a proposal without creating tracking data', async () => {
    const fetch = fakeFetch(result({ ...pending(), status: 'rejected' }))
    const panel = await show(fetch)
    await read(panel)
    await button(panel, 'Rechazar propuesta').trigger('click')
    await button(panel, 'Sí, rechazar').trigger('click')
    await flushPromises()
    expect(panel.text()).toContain('No se creó la configuración.')
    panel.unmount()
  })
  it('does not query the named action when the current role lacks the capability', async () => {
    const fetch = fakeFetch(result({}))
    const panel = await show(fetch, false)
    expect(fetch.mock.calls.some(([url]) => url === path)).toBe(false)
    expect(panel.text()).not.toContain('Configurar un producto para stock')
    panel.unmount()
  })
})

describe('Mesa para un local de reservas desactivado', () => {
  const path = base + '/reservation-table-add-proposals'
  const table = { table_number: 11, table_label: 'Mesa 11', capacity: 6, venue_enabled: false }
  function fakeFetch(reply: Response, preview: unknown = table) {
    return vi.fn((url: string) => {
      if (url.endsWith('/proposal-sessions')) return Promise.resolve(result({ sessions: [], proposals: { reservation_table_add: [pending()] } }))
      if (url === path + '/8') return Promise.resolve(result({ ...pending(), digest, table_add: preview }))
      if (url === path + '/8/decision') return Promise.resolve(reply)
      throw Error('unexpected test request')
    })
  }
  async function show(fetch: unknown, canAddReservationTable = true) {
    vi.stubGlobal('fetch', fetch)
    const panel = mount(McpProposalSessions, {
      props: { entity: 2, outlet: 7, outletName: 'Centro de prueba', canRename: false, canAddReservationTable },
    })
    await button(panel, 'Sesiones de propuestas').trigger('click')
    await flushPromises()
    return panel
  }
  async function read(panel: ReturnType<typeof mount>) {
    await button(panel, 'Ver propuesta 8 de mesa para reservas').trigger('click')
    await flushPromises()
  }
  it('requires an unchecked explicit no-remove acknowledgement after the exact preview', async () => {
    const fetch = fakeFetch(result({ ...pending(), status: 'approved', table_label: 'Mesa 11', capacity: 6 }))
    const panel = await show(fetch)
    const choice = panel.get('input[type=checkbox]')
    expect((choice.element as HTMLInputElement).checked).toBe(false)
    expect(button(panel, 'Crear sesión de propuestas').attributes()).toHaveProperty('disabled')
    await choice.setValue(true)
    expect(panel.text()).toContain('--proposal-session-action=reservation_table_add')
    await read(panel)
    for (const phrase of ['Centro de prueba', 'Mesa 11', '6 personas', 'están desactivadas y seguirán así', 'solo si alguien habilita las reservas',
      'no se puede retirar esta mesa desde Gomar', 'no se modifican solicitudes y no se envían avisos']) expect(panel.text()).toContain(phrase)
    await button(panel, 'Continuar con la mesa').trigger('click')
    const acknowledge = panel.get('[aria-label="Confirmar decisión"] input[type=checkbox]')
    expect((acknowledge.element as HTMLInputElement).checked).toBe(false)
    expect(button(panel, 'Agregar mesa sin habilitar reservas').attributes()).toHaveProperty('disabled')
    expect(fetch.mock.calls.some(([url]) => url.endsWith('/decision'))).toBe(false)
    await acknowledge.setValue(true)
    await button(panel, 'Agregar mesa sin habilitar reservas').trigger('click')
    await flushPromises()
    expect(fetch).toHaveBeenLastCalledWith(path + '/8/decision', expect.objectContaining({
      method: 'POST', body: JSON.stringify({ decision: 'approve', digest, confirm: true, acknowledge_no_remove: true }),
    }))
    expect(panel.text()).toContain('Mesa agregada. Las reservas del local siguen desactivadas.')
    panel.unmount()
  })
  it.each([{ venue_enabled: true }, { capacity: 13 }, { table_label: 'Mesa 12' }, { table_number: 0 }])(
    'does not approve an inconsistent, invalid or active venue preview %s', async patch => {
      const fetch = fakeFetch(result({}), { ...table, ...patch })
      const panel = await show(fetch)
      await read(panel)
      expect(panel.get('[role=alert]').text()).toContain('No pude abrir la propuesta.')
      expect(button(panel, 'Continuar con la mesa')).toBeUndefined()
      panel.unmount()
    },
  )
  it.each([409, 200])('never retries an enable race or inconsistent receipt: %s', async code => {
    const fetch = fakeFetch(result({ ...pending(), status: 'approved', table_label: 'Mesa 11', capacity: 7 }, code))
    const panel = await show(fetch)
    await read(panel)
    await button(panel, 'Continuar con la mesa').trigger('click')
    await panel.get('[aria-label="Confirmar decisión"] input').setValue(true)
    await button(panel, 'Agregar mesa sin habilitar reservas').trigger('click')
    await flushPromises()
    expect(panel.get('[role=alert]').text()).toMatch(/No se agregó|No pude verificar/)
    await read(panel)
    expect(button(panel, 'Continuar con la mesa').attributes()).toHaveProperty('disabled')
    expect(fetch.mock.calls.filter(([url]) => url.endsWith('/decision'))).toHaveLength(1)
    panel.unmount()
  })
  it('rejects without dismissing a request or adding a table', async () => {
    const fetch = fakeFetch(result({ ...pending(), status: 'rejected' }))
    const panel = await show(fetch)
    await read(panel)
    await button(panel, 'Rechazar propuesta').trigger('click')
    await button(panel, 'Sí, rechazar').trigger('click')
    await flushPromises()
    expect(panel.text()).toContain('No se agregó una mesa.')
    expect(fetch).toHaveBeenLastCalledWith(path + '/8/decision', expect.objectContaining({
      method: 'POST', body: JSON.stringify({ decision: 'reject', digest, confirm: true }),
    }))
    panel.unmount()
  })
  it('does not query this action without the current capability', async () => {
    const fetch = fakeFetch(result({}))
    const panel = await show(fetch, false)
    expect(fetch.mock.calls.some(([url]) => url === path)).toBe(false)
    expect(panel.text()).not.toContain('Preparar una mesa para reservas')
    panel.unmount()
  })
})

describe('Turno para un local de reservas desactivado', () => {
  const path = base + '/reservation-slot-add-proposals'
  const slot = { start_at: '2030-05-21T01:30:00Z', start_local: '2030-05-20T22:30:00-03:00', timezone: 'America/Argentina/Buenos_Aires', venue_enabled: false }
  function fakeFetch(reply: Response, preview: unknown = slot) {
    return vi.fn((url: string) => {
      if (url.endsWith('/proposal-sessions')) return Promise.resolve(result({ sessions: [], proposals: { reservation_slot_add: [pending()] } }))
      if (url === path + '/8') return Promise.resolve(result({ ...pending(), digest, slot_add: preview }))
      if (url === path + '/8/decision') return Promise.resolve(reply)
      throw Error('unexpected test request')
    })
  }
  async function show(fetch: unknown, canAddReservationSlot = true) {
    vi.stubGlobal('fetch', fetch)
    const panel = mount(McpProposalSessions, {
      props: { entity: 2, outlet: 7, outletName: 'Centro de prueba', canRename: false, canAddReservationSlot },
    })
    await button(panel, 'Sesiones de propuestas').trigger('click')
    await flushPromises()
    return panel
  }
  async function read(panel: ReturnType<typeof mount>) {
    await button(panel, 'Ver propuesta 8 de turno para reservas').trigger('click')
    await flushPromises()
  }
  it('requires separate acknowledgement and shows the previous Buenos Aires day, not UTC date', async () => {
    const fetch = fakeFetch(result({ ...pending(), status: 'approved', start_at: slot.start_at }))
    const panel = await show(fetch)
    const choice = panel.get('input[type=checkbox]')
    expect((choice.element as HTMLInputElement).checked).toBe(false)
    expect(button(panel, 'Crear sesión de propuestas').attributes()).toHaveProperty('disabled')
    await choice.setValue(true)
    expect(panel.text()).toContain('--proposal-session-action=reservation_slot_add')
    await read(panel)
    for (const phrase of ['Centro de prueba', 'Horario de Buenos Aires', '2030-05-20 · 22:30',
      'si alguien habilita', 'hay una mesa adecuada', 'no se puede retirar este turno desde Gomar', 'no se envían avisos']) {
      expect(panel.text()).toContain(phrase)
    }
    expect(panel.text()).not.toContain('2030-05-21')
    await button(panel, 'Continuar con el turno').trigger('click')
    const acknowledgement = panel.get('[aria-label="Confirmar decisión"] input[type=checkbox]')
    expect((acknowledgement.element as HTMLInputElement).checked).toBe(false)
    expect(button(panel, 'Agregar turno sin habilitar reservas').attributes()).toHaveProperty('disabled')
    expect(fetch.mock.calls.some(([url]) => url.endsWith('/decision'))).toBe(false)
    await acknowledgement.setValue(true)
    await button(panel, 'Agregar turno sin habilitar reservas').trigger('click')
    await flushPromises()
    expect(fetch).toHaveBeenLastCalledWith(path + '/8/decision', expect.objectContaining({
      method: 'POST', body: JSON.stringify({ decision: 'approve', digest, confirm: true, acknowledge_no_remove: true }),
    }))
    expect(panel.text()).toContain('Turno agregado. Las reservas del local siguen desactivadas.')
    panel.unmount()
  })
  it.each([{ venue_enabled: true }, { timezone: 'UTC' }, { start_local: '2030-05-21T01:30:00-03:00' }, { start_at: '2030-05-21T01:30:01Z' }])(
    'will not confirm a mismatched or active-venue preview %s', async patch => {
      const fetch = fakeFetch(result({}), { ...slot, ...patch })
      const panel = await show(fetch)
      await read(panel)
      expect(panel.get('[role=alert]').text()).toContain('No pude abrir la propuesta.')
      expect(button(panel, 'Continuar con el turno')).toBeUndefined()
      panel.unmount()
    },
  )
  it.each([409, 410, 200])('never retries an expired, stale or inconsistent result: %s', async code => {
    const fetch = fakeFetch(result({ ...pending(), status: 'approved', start_at: '2030-05-21T03:00:00Z' }, code))
    const panel = await show(fetch)
    await read(panel)
    await button(panel, 'Continuar con el turno').trigger('click')
    await panel.get('[aria-label="Confirmar decisión"] input').setValue(true)
    await button(panel, 'Agregar turno sin habilitar reservas').trigger('click')
    await flushPromises()
    expect(panel.get('[role=alert]').text()).toMatch(/No se agregó|venció|No pude verificar/)
    await read(panel)
    expect(button(panel, 'Continuar con el turno').attributes()).toHaveProperty('disabled')
    expect(fetch.mock.calls.filter(([url]) => url.endsWith('/decision'))).toHaveLength(1)
    panel.unmount()
  })
  it('rejects without creating a slot', async () => {
    const fetch = fakeFetch(result({ ...pending(), status: 'rejected' }))
    const panel = await show(fetch)
    await read(panel)
    await button(panel, 'Rechazar propuesta').trigger('click')
    await button(panel, 'Sí, rechazar').trigger('click')
    await flushPromises()
    expect(panel.text()).toContain('No se agregó un turno.')
    expect(fetch).toHaveBeenLastCalledWith(path + '/8/decision', expect.objectContaining({
      method: 'POST', body: JSON.stringify({ decision: 'reject', digest, confirm: true }),
    }))
    panel.unmount()
  })
  it('does not query this action without the current capability', async () => {
    const fetch = fakeFetch(result({}))
    const panel = await show(fetch, false)
    expect(fetch.mock.calls.some(([url]) => url === path)).toBe(false)
    expect(panel.text()).not.toContain('Preparar un turno para reservas')
    panel.unmount()
  })
})

describe('Nombre para mostrar de un local', () => {
  const path = base + '/outlet-display-label-proposals'
  const change = { outlet_id: 7, current_name: 'Centro de prueba', name: 'Centro renovado', active: true }
  function fakeFetch(reply: Response, preview: unknown = change) {
    return vi.fn((url: string) => {
      if (url.endsWith('/proposal-sessions')) return Promise.resolve(result({ sessions: [], proposals: { outlet_display_label_change: [pending()] } }))
      if (url === path + '/8') return Promise.resolve(result({ ...pending(), digest, label_change: preview }))
      if (url === path + '/8/decision') return Promise.resolve(reply)
      throw Error('unexpected test request')
    })
  }
  async function show(fetch: unknown, canChangeOutletDisplayLabel = true) {
    vi.stubGlobal('fetch', fetch)
    const panel = mount(McpProposalSessions, {
      props: { entity: 2, outlet: 7, outletName: 'Centro de prueba', businessName: 'Entidad de prueba', canRename: false, canChangeOutletDisplayLabel },
    })
    await button(panel, 'Sesiones de propuestas').trigger('click')
    await flushPromises()
    return panel
  }
  async function read(panel: ReturnType<typeof mount>) {
    await button(panel, 'Ver propuesta 8 de nombre del local').trigger('click')
    await flushPromises()
  }
  it('requires separate scoped confirmation and emits only an exact matching approved label', async () => {
    const fetch = fakeFetch(result({ ...pending(), status: 'approved', name: change.name }))
    const panel = await show(fetch)
    const choice = panel.get('input[type=checkbox]')
    expect((choice.element as HTMLInputElement).checked).toBe(false)
    expect(button(panel, 'Crear sesión de propuestas').attributes()).toHaveProperty('disabled')
    await choice.setValue(true)
    expect(panel.text()).toContain('--proposal-session-action=outlet_display_label_change')
    await read(panel)
    expect(panel.get('[aria-label="Nombre actual del local"]').text()).toBe(change.current_name)
    expect(panel.get('[aria-label="Nombre propuesto del local"]').text()).toBe(change.name)
    for (const phrase of ['Entidad de prueba', 'Local #7', 'Activo, sin cambios', 'la app y los reportes',
      'Los registros históricos conservan su ID de local', 'No cambian el acceso, el estado del local']) expect(panel.text()).toContain(phrase)
    await button(panel, 'Continuar con el nombre del local').trigger('click')
    expect(fetch.mock.calls.some(([url]) => url.endsWith('/decision'))).toBe(false)
    await button(panel, 'Confirmar nombre para mostrar').trigger('click')
    await flushPromises()
    expect(fetch).toHaveBeenLastCalledWith(path + '/8/decision', expect.objectContaining({
      method: 'POST', body: JSON.stringify({ decision: 'approve', digest, confirm: true }),
    }))
    expect(panel.text()).toContain('Nombre para mostrar actualizado.')
    expect(panel.emitted('outletLabelApplied')).toEqual([[7, change.name]])
    panel.unmount()
  })
  it.each([{ outlet_id: 8 }, { active: false }, { name: 'Centro de prueba' }, { name: ' Nombre sin recortar' }, { name: 'Nuevo\u202e' }])(
    'will not present a mismatched or invalid rename preview %s', async patch => {
      const fetch = fakeFetch(result({}), { ...change, ...patch })
      const panel = await show(fetch)
      await read(panel)
      expect(panel.get('[role=alert]').text()).toContain('No pude abrir la propuesta.')
      expect(button(panel, 'Continuar con el nombre del local')).toBeUndefined()
      panel.unmount()
    },
  )
  it.each([409, 200])('never retries stale state or an inexact receipt: %s', async code => {
    const fetch = fakeFetch(result({ ...pending(), status: 'approved', name: 'A different result' }, code))
    const panel = await show(fetch)
    await read(panel)
    await button(panel, 'Continuar con el nombre del local').trigger('click')
    await button(panel, 'Confirmar nombre para mostrar').trigger('click')
    await flushPromises()
    expect(panel.get('[role=alert]').text()).toMatch(/No se cambió|No pude verificar/)
    expect(panel.emitted('outletLabelApplied')).toBeUndefined()
    await read(panel)
    expect(button(panel, 'Continuar con el nombre del local').attributes()).toHaveProperty('disabled')
    expect(fetch.mock.calls.filter(([url]) => url.endsWith('/decision'))).toHaveLength(1)
    panel.unmount()
  })
  it('rejects without a name in the receipt', async () => {
    const fetch = fakeFetch(result({ ...pending(), status: 'rejected' }))
    const panel = await show(fetch)
    await read(panel)
    await button(panel, 'Rechazar propuesta').trigger('click')
    await button(panel, 'Sí, rechazar').trigger('click')
    await flushPromises()
    expect(panel.text()).toContain('El nombre del local no cambió.')
    expect(panel.emitted('outletLabelApplied')).toBeUndefined()
    panel.unmount()
  })
  it('does not query this action without the current capability', async () => {
    const fetch = fakeFetch(result({}))
    const panel = await show(fetch, false)
    expect(fetch.mock.calls.some(([url]) => url === path)).toBe(false)
    expect(panel.text()).not.toContain('Cambiar el nombre para mostrar de un local')
    panel.unmount()
  })
})

describe('Número impreso de un comprobante', () => {
  const path = base + '/document-number-proposals'
  const preview = { document_id: 4, expected_revision: 2, current_reference: 'Factura A 00001-00000008', reference: 'Factura A 00001-00000017' }
  function fakeFetch(reply: Response, change: unknown = preview) {
    return vi.fn((url: string) => {
      if (url.endsWith('/proposal-sessions')) return Promise.resolve(result({ sessions: [], proposals: { document_draft_number_change: [pending()] } }))
      if (url === path + '/8') return Promise.resolve(result({ ...pending(), digest, number_change: change }))
      if (url === path + '/8/decision') return Promise.resolve(reply)
      throw Error('unexpected test request')
    })
  }
  async function show(fetch: unknown, canCorrectDocumentNumber = true) {
    vi.stubGlobal('fetch', fetch)
    const panel = mount(McpProposalSessions, {
      props: { entity: 2, outlet: 7, outletName: 'Centro de prueba', canRename: false, canCorrectDocumentNumber },
    })
    await button(panel, 'Sesiones de propuestas').trigger('click')
    await flushPromises()
    return panel
  }
  async function read(panel: ReturnType<typeof mount>) {
    await button(panel, 'Ver propuesta 8 de corrección del número').trigger('click')
    await flushPromises()
  }
  it('requires separate scoped confirmation and accepts only the exact document revision', async () => {
    const fetch = fakeFetch(result({ ...pending(), status: 'approved', document_id: 4, document_revision: 3 }))
    const panel = await show(fetch)
    const choice = panel.get('input[type=checkbox]')
    expect((choice.element as HTMLInputElement).checked).toBe(false)
    expect(button(panel, 'Crear sesión de propuestas').attributes()).toHaveProperty('disabled')
    await choice.setValue(true)
    expect(panel.text()).toContain('--proposal-session-action=document_draft_number_change')
    await read(panel)
    for (const phrase of ['Centro de prueba', 'Comprobante 4 · Versión 2', preview.current_reference,
      preview.reference, 'no se registra una deuda ni un pago', 'Motivo de auditoría']) expect(panel.text()).toContain(phrase)
    await button(panel, 'Continuar con la corrección').trigger('click')
    expect(fetch.mock.calls.some(([url]) => url.endsWith('/decision'))).toBe(false)
    await button(panel, 'Guardar número corregido').trigger('click')
    await flushPromises()
    expect(fetch).toHaveBeenLastCalledWith(path + '/8/decision', expect.objectContaining({
      method: 'POST', body: JSON.stringify({ decision: 'approve', digest, confirm: true }),
    }))
    expect(panel.text()).toContain('Número corregido. El comprobante sigue en borrador.')
    panel.unmount()
  })
  it.each([{ reference: 'Factura A 00002-00000017' }, { reference: 'Factura A 00001-00000008' }, { expected_revision: 0 }])(
    'refuses to show a mismatched or invalid change %s', async patch => {
      const fetch = fakeFetch(result({}), { ...preview, ...patch })
      const panel = await show(fetch)
      await read(panel)
      expect(panel.get('[role=alert]').text()).toContain('No pude abrir la propuesta.')
      expect(button(panel, 'Continuar con la corrección')).toBeUndefined()
      panel.unmount()
    },
  )
  it.each([409, 200])('does not retry a conflict or an inexact approval receipt %s', async code => {
    const fetch = fakeFetch(result({ ...pending(), status: 'approved', document_id: 4, document_revision: 4 }, code))
    const panel = await show(fetch)
    await read(panel)
    await button(panel, 'Continuar con la corrección').trigger('click')
    await button(panel, 'Guardar número corregido').trigger('click')
    await flushPromises()
    expect(panel.get('[role=alert]').text()).toMatch(/No se guardó|No pude verificar/)
    await read(panel)
    expect(button(panel, 'Continuar con la corrección').attributes()).toHaveProperty('disabled')
    expect(fetch.mock.calls.filter(([url]) => url.endsWith('/decision'))).toHaveLength(1)
    panel.unmount()
  })
  it('rejects without any document data in the receipt', async () => {
    const fetch = fakeFetch(result({ ...pending(), status: 'rejected' }))
    const panel = await show(fetch)
    await read(panel)
    await button(panel, 'Rechazar propuesta').trigger('click')
    await button(panel, 'Sí, rechazar').trigger('click')
    await flushPromises()
    expect(panel.text()).toContain('El comprobante no cambió.')
    panel.unmount()
  })
  it('does not query the named action without the current capability', async () => {
    const fetch = fakeFetch(result({}))
    const panel = await show(fetch, false)
    expect(fetch.mock.calls.some(([url]) => url === path)).toBe(false)
    expect(panel.text()).not.toContain('Corregir el número impreso de un comprobante')
    panel.unmount()
  })
})

describe('Aviso previo de cancelación para un local desactivado', () => {
  const path = base + '/reservation-policy-notice-proposals'
  const current = '<a href="https://example.test">Texto actual privado</a>'
  const policy = 'Por favor, avisá al local con al menos 24 horas de anticipación si no podés asistir.'
  const change = { current_policy: current, policy, notice_hours: 24, venue_enabled: false }

  function fakeFetch(reply: Response, preview: unknown = change) {
    return vi.fn((url: string) => {
      if (url.endsWith('/proposal-sessions')) return Promise.resolve(result({ sessions: [], proposals: { reservation_cancellation_policy_change: [pending()] } }))
      if (url === path + '/8') return Promise.resolve(result({ ...pending(), digest, policy_change: preview }))
      if (url === path + '/8/decision') return Promise.resolve(reply)
      throw Error('unexpected test request')
    })
  }
  async function show(fetch: unknown, canChangeReservationPolicy = true) {
    vi.stubGlobal('fetch', fetch)
    const panel = mount(McpProposalSessions, {
      props: { entity: 2, outlet: 7, outletName: 'Centro de prueba', canRename: false, canChangeReservationPolicy },
    })
    await button(panel, 'Sesiones de propuestas').trigger('click')
    await flushPromises()
    return panel
  }
  async function read(panel: ReturnType<typeof mount>) {
    await button(panel, 'Ver propuesta 8 de política de cancelación').trigger('click')
    await flushPromises()
  }
  it('reviews literal old and fixed new text and requires the separate approval acknowledgement', async () => {
    const fetch = fakeFetch(result({ ...pending(), status: 'approved' }))
    const panel = await show(fetch)
    const choice = panel.get('input[type=checkbox]')
    expect((choice.element as HTMLInputElement).checked).toBe(false)
    expect(button(panel, 'Crear sesión de propuestas').attributes()).toHaveProperty('disabled')
    await choice.setValue(true)
    expect(panel.text()).toContain('--proposal-session-action=reservation_cancellation_policy_change')
    await read(panel)
    expect(panel.get('[aria-label="Política actual"]').text()).toBe(current)
    expect(panel.get('[aria-label="Aviso propuesto"]').text()).toBe(policy)
    expect(panel.find('pre a').exists()).toBe(false)
    expect(panel.text()).toContain('Centro de prueba · Reservas desactivadas')
    expect(panel.text()).toContain('No cambia solicitudes anteriores, no cancela reservas ni envía avisos.')
    await button(panel, 'Continuar con el aviso').trigger('click')
    const apply = button(panel, 'Guardar aviso sin habilitar reservas')
    expect(apply.attributes()).toHaveProperty('disabled')
    expect(fetch.mock.calls.some(([url]) => url.endsWith('/decision'))).toBe(false)
    const ack = panel.get('[role=group][aria-label="Confirmar decisión"] input')
    expect((ack.element as HTMLInputElement).checked).toBe(false)
    await ack.setValue(true)
    await apply.trigger('click')
    await flushPromises()
    expect(fetch).toHaveBeenLastCalledWith(path + '/8/decision', expect.objectContaining({
      method: 'POST', body: JSON.stringify({ decision: 'approve', digest, confirm: true, acknowledge_future_requests_only: true }),
    }))
    expect(panel.text()).toContain('Aviso guardado. Las reservas del local siguen desactivadas.')
    panel.unmount()
  })
  it('lets the browser reject an identical notice but not approve it', async () => {
    const fetch = fakeFetch(result({ ...pending(), status: 'rejected' }), { ...change, current_policy: policy })
    const panel = await show(fetch)
    await read(panel)
    expect(panel.text()).toContain('El aviso ya coincide con la política actual')
    expect(button(panel, 'Continuar con el aviso').attributes()).toHaveProperty('disabled')
    await button(panel, 'Rechazar propuesta').trigger('click')
    await button(panel, 'Sí, rechazar').trigger('click')
    await flushPromises()
    expect(fetch).toHaveBeenLastCalledWith(path + '/8/decision', expect.objectContaining({
      method: 'POST', body: JSON.stringify({ decision: 'reject', digest, confirm: true }),
    }))
    expect(panel.text()).toContain('No se cambió la política.')
    panel.unmount()
  })
  it.each([{ venue_enabled: true }, { notice_hours: 0 }, { notice_hours: 25 }, { policy: '<a>texto no permitido</a>' }])(
    'does not review mismatched or untyped values %s', async patch => {
      const panel = await show(fakeFetch(result({}), { ...change, ...patch }))
      await read(panel)
      expect(panel.get('[role=alert]').text()).toContain('No pude abrir la propuesta.')
      expect(button(panel, 'Continuar con el aviso')).toBeUndefined()
      panel.unmount()
    },
  )
  it.each([409, 200])('blocks retry after a stale or nonminimal received decision: %s', async status => {
    const fetch = fakeFetch(result({ ...pending(), status: 'approved', policy_change: change }, status))
    const panel = await show(fetch)
    await read(panel)
    await button(panel, 'Continuar con el aviso').trigger('click')
    await panel.get('[role=group][aria-label="Confirmar decisión"] input').setValue(true)
    await button(panel, 'Guardar aviso sin habilitar reservas').trigger('click')
    await flushPromises()
    expect(panel.get('[role=alert]').text()).toMatch(/No se guardó|No pude verificar/)
    await read(panel)
    expect(button(panel, 'Continuar con el aviso').attributes()).toHaveProperty('disabled')
    expect(fetch.mock.calls.filter(([url]) => url.endsWith('/decision'))).toHaveLength(1)
    panel.unmount()
  })
  it('does not query this action without the current capability', async () => {
    const fetch = fakeFetch(result({}))
    const panel = await show(fetch, false)
    expect(fetch.mock.calls.some(([url]) => url === path)).toBe(false)
    expect(panel.text()).not.toContain('Preparar aviso previo de cancelación')
    panel.unmount()
  })
})

describe('Punto de venta impreso de un comprobante', () => {
  const path = base + '/document-point-of-sale-proposals'
  const preview = { document_id: 4, expected_revision: 2, current_reference: 'Factura A 00001-00000008', reference: 'Factura A 00017-00000008' }
  function fakeFetch(reply: Response, change: unknown = preview) {
    return vi.fn((url: string) => {
      if (url.endsWith('/proposal-sessions')) return Promise.resolve(result({ sessions: [], proposals: { document_draft_point_of_sale_change: [pending()] } }))
      if (url === path + '/8') return Promise.resolve(result({ ...pending(), digest, point_of_sale_change: change }))
      if (url === path + '/8/decision') return Promise.resolve(reply)
      throw Error('unexpected test request')
    })
  }
  async function show(fetch: unknown, canCorrectDocumentPointOfSale = true) {
    vi.stubGlobal('fetch', fetch)
    const panel = mount(McpProposalSessions, {
      props: { entity: 2, outlet: 7, outletName: 'Centro de prueba', canRename: false, canCorrectDocumentPointOfSale },
    })
    await button(panel, 'Sesiones de propuestas').trigger('click')
    await flushPromises()
    return panel
  }
  async function read(panel: ReturnType<typeof mount>) {
    await button(panel, 'Ver propuesta 8 de punto de venta impreso').trigger('click')
    await flushPromises()
  }
  it('requires separate scoped confirmation and accepts only the exact document revision', async () => {
    const fetch = fakeFetch(result({ ...pending(), status: 'approved', document_id: 4, document_revision: 3 }))
    const panel = await show(fetch)
    const choice = panel.get('input[type=checkbox]')
    expect((choice.element as HTMLInputElement).checked).toBe(false)
    expect(button(panel, 'Crear sesión de propuestas').attributes()).toHaveProperty('disabled')
    await choice.setValue(true)
    expect(panel.text()).toContain('--proposal-session-action=document_draft_point_of_sale_change')
    await read(panel)
    for (const phrase of ['Centro de prueba', 'Comprobante 4 · Versión 2', preview.current_reference,
      preview.reference, 'sin registrar deudas ni pagos', 'Motivo de auditoría']) expect(panel.text()).toContain(phrase)
    await button(panel, 'Continuar con el punto de venta').trigger('click')
    expect(fetch.mock.calls.some(([url]) => url.endsWith('/decision'))).toBe(false)
    await button(panel, 'Guardar punto de venta corregido').trigger('click')
    await flushPromises()
    expect(fetch).toHaveBeenLastCalledWith(path + '/8/decision', expect.objectContaining({
      method: 'POST', body: JSON.stringify({ decision: 'approve', digest, confirm: true }),
    }))
    expect(panel.text()).toContain('Punto de venta corregido. El comprobante sigue en borrador.')
    panel.unmount()
  })
  it.each([{ reference: 'Factura A 00002-00000017' }, { reference: 'Factura B 00017-00000008' }, { reference: 'Factura A 00000-00000008' }, { expected_revision: 0 }])(
    'refuses to show a mismatched or invalid change %s', async patch => {
      const fetch = fakeFetch(result({}), { ...preview, ...patch })
      const panel = await show(fetch)
      await read(panel)
      expect(panel.get('[role=alert]').text()).toContain('No pude abrir la propuesta.')
      expect(button(panel, 'Continuar con el punto de venta')).toBeUndefined()
      panel.unmount()
    },
  )
  it.each([409, 200])('does not retry a conflict or an inexact approval receipt %s', async code => {
    const fetch = fakeFetch(result({ ...pending(), status: 'approved', document_id: 4, document_revision: 4 }, code))
    const panel = await show(fetch)
    await read(panel)
    await button(panel, 'Continuar con el punto de venta').trigger('click')
    await button(panel, 'Guardar punto de venta corregido').trigger('click')
    await flushPromises()
    expect(panel.get('[role=alert]').text()).toMatch(/No se guardó|No pude verificar/)
    await read(panel)
    expect(button(panel, 'Continuar con el punto de venta').attributes()).toHaveProperty('disabled')
    expect(fetch.mock.calls.filter(([url]) => url.endsWith('/decision'))).toHaveLength(1)
    panel.unmount()
  })
  it('rejects without any document data in the receipt', async () => {
    const fetch = fakeFetch(result({ ...pending(), status: 'rejected' }))
    const panel = await show(fetch)
    await read(panel)
    await button(panel, 'Rechazar propuesta').trigger('click')
    await button(panel, 'Sí, rechazar').trigger('click')
    await flushPromises()
    expect(panel.text()).toContain('El comprobante no cambió.')
    panel.unmount()
  })
  it('does not approve an identical prefix but permits explicit rejection', async () => {
    const fetch = fakeFetch(result({ ...pending(), status: 'rejected' }), { ...preview, reference: preview.current_reference })
    const panel = await show(fetch)
    await read(panel)
    expect(panel.text()).toContain('El punto de venta ya coincide con el borrador.')
    expect(button(panel, 'Continuar con el punto de venta').attributes()).toHaveProperty('disabled')
    await button(panel, 'Rechazar propuesta').trigger('click')
    await button(panel, 'Sí, rechazar').trigger('click')
    await flushPromises()
    expect(fetch).toHaveBeenLastCalledWith(path + '/8/decision', expect.objectContaining({
      method: 'POST', body: JSON.stringify({ decision: 'reject', digest, confirm: true }),
    }))
    panel.unmount()
  })
  it('does not query the named action without the current capability', async () => {
    const fetch = fakeFetch(result({}))
    const panel = await show(fetch, false)
    expect(fetch.mock.calls.some(([url]) => url === path)).toBe(false)
    expect(panel.text()).not.toContain('Corregir el punto de venta impreso de un comprobante')
    panel.unmount()
  })
})
