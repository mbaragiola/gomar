import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import App from '../src/App.vue'

const centro = { id: 10, nombre: 'Centro' }
const norte = { id: 11, nombre: 'Norte' }
const supplier = { id: 20, razon_social: 'Proveedor de prueba', cuit: '00000000020' }
const draft = {
  id: 55, outlet: centro, supplier, moneda: 'ARS', total: '30.00', metodo: 'cash', metodo_nombre: 'Efectivo',
  referencia: 'BORRADOR CENTRO', estado: 'draft', estado_nombre: 'Borrador', tipo: 'payment', reversion_de: null,
  motivo_reversion: '', creado: '2026-10-10T00:00:00Z', registrado: null, tiene_comprobante: false,
  idempotency_key: 'centre-draft-key', aplicaciones: [],
}
const northDraft = { ...draft, id: 56, outlet: norte, referencia: 'BORRADOR NORTE', idempotency_key: 'north-draft-key' }
const newerCentroDraft = { ...draft, id: 57, referencia: 'OTRO BORRADOR CENTRO', idempotency_key: 'other-draft-key' }
const payable = {
  id: 91, documento_id: 1, referencia: 'Factura 00001-00000002', outlet: norte, supplier, moneda: 'ARS',
  fecha_emision: '2026-10-09', fecha_vencimiento: null, importe_original: '50.00', saldo: '50.00',
  estado: 'open', estado_nombre: 'Pendiente', vencida: false, registrada: '2026-10-10T00:00:00Z',
}

function json(value: unknown, status = 200) {
  return new Response(JSON.stringify(value), { status, headers: { 'Content-Type': 'application/json' } })
}

function deferredResponse() {
  let resolve!: (value: Response) => void
  const promise = new Promise<Response>((done) => { resolve = done })
  return { promise, resolve }
}

async function treasury(extra?: (url: string, method: string) => Promise<Response> | undefined, entry = 'Pagos a proveedores') {
  const fetcher = vi.fn(async (url: string, options?: RequestInit) => {
    const method = options?.method ?? 'GET'
    const special = extra?.(url, method)
    if (special) return special
    if (method !== 'GET') throw new Error(`Unexpected write ${method} ${url}`)
    if (url.endsWith('/auth/csrf')) return json({})
    if (url.endsWith('/auth/me')) return json({ usuario: 'contable' })
    if (url.endsWith('/entities')) return json([
      { id: 1, nombre: 'Empresa', capacidades: ['read_business_data', 'record_supplier_payments'] },
    ])
    if (url.endsWith('/outlets')) return json([centro, norte])
    if (url.endsWith('/suppliers')) return json([supplier])
    if (url.endsWith('/ocr/config')) return json({ habilitado: false, version_aviso: '' })
    if (url.includes('/totals')) return json({ cantidad: 0, totales: [] })
    if (url.includes('/documents')) return json([])
    if (url.endsWith('/payables')) return json([payable])
    if (url.endsWith('/payments')) return json([draft, northDraft, newerCentroDraft])
    if (url.endsWith('/payments/55')) return json(draft)
    if (url.endsWith('/payments/56')) return json(northDraft)
    if (url.endsWith('/payments/57')) return json(newerCentroDraft)
    throw new Error(`Unexpected read ${url}`)
  })
  vi.stubGlobal('fetch', fetcher)
  const wrapper = mount(App)
  const workspace = () => wrapper.get('.payment-box')
  const button = (text: string) => wrapper.findAll('button').find((item) => item.text() === text)!
  const history = (reference: string) => wrapper.findAll('.ap-panel .subsection .ap-row')
    .find((row) => row.text().includes(reference))!
  const show = async () => {
    await button(entry).trigger('click')
    await flushPromises()
  }
  const change = async (outlet: number) => {
    await wrapper.get('select[aria-label="Local"]').setValue(String(outlet))
    await flushPromises()
    await show()
  }
  const open = async (reference: string) => {
    await history(reference).get('button').trigger('click')
    await flushPromises()
  }
  const file = async () => {
    const input = workspace().get('input[type="file"]')
    Object.defineProperty(input.element, 'files', { configurable: true, value: [
      new File(['synthetic'], 'centro-qa.png', { type: 'image/png' }),
    ] })
    await input.trigger('change')
  }
  await flushPromises()
  await show()
  return { fetcher, workspace, wrapper, button, history, change, open, file, show }
}

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

describe('local del borrador de tesorería', () => {
  it.each([false, true])('abre el historial con locales cerrados sin controles de pago (al cambiar de local: %s)', async (switching) => {
    const archivedPayable = { ...payable, archivada: true, movimientos: [
      { tipo_nombre: 'Alta inicial', variacion: '50.00', saldo: '50.00', fecha: payable.registrada, actor: 'Operador de prueba' },
    ] }
    const archivedPayment = { ...draft, archivado: true, estado: 'posted', estado_nombre: 'Registrado',
      referencia: 'PAGO ARCHIVADO', tiene_comprobante: true, aplicaciones: [{ referencia: payable.referencia, importe: '30.00' }] }
    let closed = !switching
    const { fetcher, wrapper } = await treasury((url, method) => {
      if (method !== 'GET') return
      if (closed && url.endsWith('/outlets')) return Promise.resolve(json([]))
      if (url.endsWith('/payables')) return Promise.resolve(json([archivedPayable]))
      if (url.endsWith('/payments')) return Promise.resolve(json([archivedPayment]))
      if (url.endsWith('/payables/91')) return Promise.resolve(json(archivedPayable))
      if (url.endsWith('/payments/55')) return Promise.resolve(json(archivedPayment))
    }, switching ? 'Pagos a proveedores' : 'Historial de tesorería')
    if (switching) {
      fetcher.mockClear()
      closed = true
      await wrapper.get('select[aria-label="Local"]').setValue(String(norte.id))
      await flushPromises()
      expect(wrapper.get('[role="alert"]').text()).toContain('Este local no está disponible.')
      await wrapper.get('[data-module="pagos"]').trigger('click')
      await flushPromises()
    }
    expect(wrapper.get('select[aria-label="Local"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('.ap-panel').text()).toContain('PAGO ARCHIVADO')
    expect(wrapper.find('.payment-box').exists()).toBe(false)
    expect(wrapper.find('.ap-panel form').exists()).toBe(false)

    await wrapper.get('button[aria-label="Ver movimientos · Local cerrado (Factura 00001-00000002)"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[aria-label="Movimientos de la factura archivada"]').text()).toContain('Alta inicial')
    await wrapper.get('button[aria-label="Ver · Local cerrado (pago #55)"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[aria-label="Detalle del pago archivado"]').text()).toContain(payable.referencia)
    expect(fetcher.mock.calls.filter(([url, options]) =>
      url.endsWith('/suppliers') || url.endsWith('/receipt') || options?.method === 'POST')).toEqual([])
    wrapper.unmount()
  })

  it('abre los detalles archivados mientras espera proveedores y después de una denegación', async () => {
    const pending = deferredResponse()
    const archivedPayable = { ...payable, archivada: true, movimientos: [
      { tipo_nombre: 'Alta inicial', variacion: '50.00', saldo: '50.00', fecha: payable.registrada, actor: 'Operador de prueba' },
    ] }
    const archivedPayment = { ...northDraft, archivado: true, estado: 'posted', estado_nombre: 'Registrado',
      referencia: 'PAGO ARCHIVADO', tiene_comprobante: true, aplicaciones: [{ payable_id: payable.id, referencia: payable.referencia, importe: '30.00' }] }
    const postedPayment = { ...newerCentroDraft, estado: 'posted', estado_nombre: 'Registrado' }
    let supplierReads = 0
    const { fetcher, workspace, wrapper, open } = await treasury((url, method) => {
      if (method !== 'GET') return
      if (url.endsWith('/entities')) return Promise.resolve(json([
        { id: 1, nombre: 'Empresa', capacidades: ['read_business_data', 'record_supplier_payments', 'reverse_supplier_payments'] },
      ]))
      if (url.endsWith('/suppliers') && ++supplierReads === 2) return pending.promise
      if (url.endsWith('/payables')) return Promise.resolve(json([archivedPayable]))
      if (url.endsWith('/payments')) return Promise.resolve(json([archivedPayment, draft, postedPayment]))
      if (url.endsWith('/payables/91')) return Promise.resolve(json(archivedPayable))
      if (url.endsWith('/payments/56')) return Promise.resolve(json(archivedPayment))
    })
    const reverse = 'button[aria-label^="Revertir pago #57"]'
    expect(workspace().get('select').text()).toContain(supplier.razon_social)
    expect(wrapper.find(reverse).exists()).toBe(true)
    await wrapper.get('.staff-home').trigger('click')
    fetcher.mockClear()
    await wrapper.get('[data-module="pagos"]').trigger('click')
    await flushPromises()

    expect(fetcher.mock.calls.map(([url]) => url)).toEqual(expect.arrayContaining([
      '/api/v1/entities/1/suppliers', '/api/v1/entities/1/payables', '/api/v1/entities/1/payments',
    ]))
    expect(workspace().get('[role="status"]').text()).toContain('Cargando proveedores para el pago')
    expect(workspace().find('select').exists()).toBe(false)
    expect(wrapper.find(reverse).exists()).toBe(false)
    expect(wrapper.get('.ap-panel').text()).toContain('PAGO ARCHIVADO')
    await wrapper.get('button[aria-label="Ver movimientos · Local cerrado (Factura 00001-00000002)"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[aria-label="Movimientos de la factura archivada"]').text()).toContain('Alta inicial')
    await open(draft.referencia)
    expect(workspace().text()).toContain('Borrador #55')
    expect(workspace().text()).not.toContain('Registrar pago')
    expect(workspace().find('form').exists()).toBe(false)

    pending.resolve(json({ detail: 'Ya no hay locales activos autorizados.' }, 403))
    await flushPromises()
    expect(workspace().get('[role="alert"]').text()).toContain('No se pudieron cargar los proveedores')
    expect(workspace().find('select, form').exists()).toBe(false)
    expect(workspace().text()).not.toMatch(/Crear borrador|Registrar pago/)
    expect(wrapper.find(reverse).exists()).toBe(false)
    await wrapper.get('button[aria-label="Ver · Local cerrado (pago #56)"]').trigger('click')
    await flushPromises()
    const detail = wrapper.get('[aria-label="Detalle del pago archivado"]')
    expect(detail.text()).toContain('Solo lectura')
    expect(detail.text()).toContain(payable.referencia)
    expect(fetcher.mock.calls.filter(([url, options]) => url.endsWith('/receipt') || options?.method === 'POST')).toEqual([])
    wrapper.unmount()
  })

  it('permite limpiar la selección y preparar otro borrador aunque falle el historial al volver', async () => {
    const pending = deferredResponse()
    const pendingDetail = deferredResponse()
    let paymentReads = 0
    let detailReads = 0
    const { fetcher, wrapper, workspace, button, open } = await treasury((url, method) => {
      if (url.endsWith('/payments') && method === 'GET' && ++paymentReads === 2) return pending.promise
      if (url.endsWith('/payments/55') && ++detailReads === 2) return pendingDetail.promise
    })
    await open(draft.referencia)
    expect(workspace().text()).toContain('Borrador #55')
    await wrapper.get('.staff-home').trigger('click')
    await wrapper.get('[data-module="pagos"]').trigger('click')
    await flushPromises()
    const panel = wrapper.get('.ap-panel')
    expect(panel.text()).toContain('Cargando facturas y pagos')
    expect(panel.find('.ap-row').exists()).toBe(false)
    expect(workspace().text()).toContain('Cargando pago')

    pending.resolve(json({ detail: 'No se pudo cargar el historial.' }, 503))
    await flushPromises()
    expect(panel.get('[role="alert"]').text()).toContain('No se pudieron cargar las facturas y los pagos')
    expect(panel.find('.ap-row').exists()).toBe(false)
    expect(panel.text()).not.toContain('Todavía no hay pagos')
    await button('Preparar otro pago').trigger('click')
    expect(workspace().get('select').text()).toContain(supplier.razon_social)
    const total = workspace().get<HTMLInputElement>('input[placeholder="0,00"]')
    await total.setValue('12,50')
    pendingDetail.resolve(json(draft))
    await flushPromises()
    expect(total.element.value).toBe('12,50')
    expect(workspace().text()).not.toContain('Borrador #55')
    expect(fetcher.mock.calls.filter(([, options]) => options?.method === 'POST')).toEqual([])
    wrapper.unmount()
  })

  it.each(['history', 'detail', 'neither'])('vuelve durante una reversión y falla la recarga de %s', async (failure) => {
    const pendingReverse = deferredResponse()
    const pendingHistory = deferredResponse()
    const { aplicaciones, ...summary } = draft
    const posted = { ...summary, estado: 'posted', estado_nombre: 'Registrado', registrado: '2026-10-10T00:01:00Z' }
    const reversed = { ...posted, estado: 'reversed', estado_nombre: 'Revertido' }
    const reversal = { ...posted, id: 58, tipo: 'reversal', reversion_de: posted.id, motivo_reversion: 'Corrección de prueba' }
    let paymentReads = 0
    let reverseCommitted = false
    const prompt = vi.spyOn(window, 'prompt').mockReturnValueOnce(null).mockReturnValue(reversal.motivo_reversion)
    const { fetcher, workspace, wrapper, button, history, open, show, file } = await treasury((url, method) => {
      if (url.endsWith('/entities')) return Promise.resolve(json([
        { id: 1, nombre: 'Empresa', capacidades: ['record_supplier_payments', 'reverse_supplier_payments'] },
      ]))
      if (url.endsWith('/payments/55/reverse') && method === 'POST') return pendingReverse.promise
      if (url.endsWith('/payments/55')) return Promise.resolve(reverseCommitted && failure === 'detail'
        ? json({ detail: 'No se pudo cargar el pago.' }, 503)
        : json({ ...(reverseCommitted ? reversed : posted), aplicaciones }))
      if (url.endsWith('/payments')) {
        if (++paymentReads === 2 && failure === 'neither') return pendingHistory.promise
        if (reverseCommitted && failure !== 'neither') return Promise.resolve(json({ detail: 'Historial no disponible.' }, 503))
        return Promise.resolve(json(reverseCommitted ? [reversal, reversed, northDraft] : [posted, northDraft]))
      }
    })
    await open(posted.referencia)
    expect(workspace().text()).toContain('Pago registrado')
    const reverse = () => wrapper.get('[aria-label^="Revertir pago #55"]')
    await reverse().trigger('click')
    expect(fetcher.mock.calls.some(([, options]) => options?.method === 'POST')).toBe(false)
    await reverse().trigger('click')
    expect(prompt).toHaveBeenCalledTimes(2)
    expect(fetcher.mock.calls.find(([url]) => url.endsWith('/payments/55/reverse'))?.[1]).toMatchObject({
      method: 'POST', body: JSON.stringify({ motivo: reversal.motivo_reversion }),
    })

    await wrapper.get('.staff-home').trigger('click')
    await show()
    expect(workspace().text()).toContain('Pago registrado')
    expect(wrapper.find('[aria-label^="Revertir pago #55"]').exists()).toBe(false)
    await file()
    expect(workspace().get('.upload button').attributes('disabled')).toBeDefined()
    reverseCommitted = true
    pendingReverse.resolve(json({ ...reversal, aplicaciones }, 201))
    await flushPromises()
    pendingHistory.resolve(json([posted, northDraft]))
    await flushPromises()

    expect(workspace().text()).not.toContain('Pago registrado')
    expect(workspace().text()).not.toContain('Borrador #58')
    expect(wrapper.find('[aria-label^="Revertir pago #55"]').exists()).toBe(false)
    expect(wrapper.find('[aria-label^="Abrir pago #56"]').exists()).toBe(false)
    if (failure === 'detail') {
      expect(workspace().find('input[type="file"]').exists()).toBe(false)
      expect(workspace().text()).not.toContain('Registrar pago')
      expect(workspace().get('select').text()).toContain(supplier.razon_social)
    } else {
      expect(workspace().text()).toContain('Borrador #55')
      expect(workspace().text()).toContain('Pago revertido')
      if (failure === 'neither') {
        expect(history('Reversión de #55').text()).toContain('#58')
        expect(history('#55 ·').text()).toContain('Revertido')
      }
      await button('Preparar otro pago').trigger('click')
      expect(workspace().get('select').text()).toContain(supplier.razon_social)
    }
    if (failure !== 'neither') {
      expect(wrapper.get('.ap-panel [role="alert"]').text()).toContain('No se pudieron cargar las facturas y los pagos')
    }
    expect(fetcher.mock.calls.filter(([, options]) => options?.method === 'POST')).toHaveLength(1)
    wrapper.unmount()
  })

  it('conserva la reversión que confirma el historial tras guardar otro pago', async () => {
    const pendingCreate = deferredResponse()
    const pendingHistory = deferredResponse()
    const posted = { ...draft, referencia: 'PAGO REGISTRADO CENTRO', estado: 'posted', estado_nombre: 'Registrado' }
    const reversed = { ...posted, estado: 'reversed', estado_nombre: 'Revertido' }
    let paymentReads = 0
    const { workspace, wrapper, button, history, open, show } = await treasury((url, method) => {
      if (url.endsWith('/entities')) return Promise.resolve(json([
        { id: 1, nombre: 'Empresa', capacidades: ['record_supplier_payments', 'reverse_supplier_payments'] },
      ]))
      if (url.endsWith('/payments')) {
        if (method === 'POST') return pendingCreate.promise
        switch (++paymentReads) {
          case 1: return Promise.resolve(json([posted]))
          case 2: return pendingHistory.promise
          default: return Promise.resolve(json([newerCentroDraft]))
        }
      }
      if (url.endsWith('/payments/55')) return Promise.resolve(json(posted))
    })
    await workspace().get('input[placeholder="0,00"]').setValue('30,00')
    await workspace().get('form.stack').trigger('submit')
    await open(posted.referencia)
    const reverse = '[aria-label^="Revertir pago #55"]'
    expect(workspace().text()).toContain('Pago registrado')
    expect(wrapper.find(reverse).exists()).toBe(true)

    pendingCreate.resolve(json(newerCentroDraft, 201))
    await flushPromises()
    pendingHistory.resolve(json([reversed, newerCentroDraft]))
    await flushPromises()

    expect(workspace().text()).toContain('Pago revertido')
    expect(history(posted.referencia).text()).toContain('Revertido')
    expect(wrapper.find(reverse).exists()).toBe(false)
    await button('Preparar otro pago').trigger('click')
    expect(history(posted.referencia).text()).toContain('Revertido')
    await open(posted.referencia)
    expect(workspace().text()).toContain('Pago revertido')
    expect(wrapper.find(reverse).exists()).toBe(false)

    await button('Preparar otro pago').trigger('click')
    await wrapper.get('.staff-home').trigger('click')
    await show()
    expect(history(posted.referencia)).toBeUndefined()
    wrapper.unmount()
  })

  it.each(['history first', 'detail first'])('conserva la reversión que confirma el detalle cuando responde %s', async (order) => {
    const pendingHistory = deferredResponse()
    const pendingDetail = deferredResponse()
    const posted = { ...draft, estado: 'posted', estado_nombre: 'Registrado' }
    const reversed = { ...posted, estado: 'reversed', estado_nombre: 'Revertido', tiene_comprobante: true }
    let paymentReads = 0
    const { workspace, wrapper, button, history, open } = await treasury((url, method) => {
      if (url.endsWith('/entities')) return Promise.resolve(json([
        { id: 1, nombre: 'Empresa', capacidades: ['record_supplier_payments', 'reverse_supplier_payments'] },
      ]))
      if (url.endsWith('/payments')) {
        if (method === 'POST') return Promise.resolve(json(newerCentroDraft, 201))
        return ++paymentReads === 1 ? Promise.resolve(json([posted])) : pendingHistory.promise
      }
      if (url.endsWith('/payments/55')) return pendingDetail.promise
    })
    await workspace().get('input[placeholder="0,00"]').setValue('30,00')
    await workspace().get('form.stack').trigger('submit')
    await flushPromises()
    await open(posted.referencia)
    if (order === 'history first') {
      pendingHistory.resolve(json([posted, newerCentroDraft]))
      await flushPromises()
    }
    pendingDetail.resolve(json(reversed))
    await flushPromises()
    pendingHistory.resolve(json([posted, newerCentroDraft]))
    await flushPromises()

    expect(workspace().text()).toContain('Pago revertido')
    expect(workspace().text()).toContain('Descargar comprobante')
    expect(workspace().text()).not.toMatch(/Pago registrado|Adjuntar comprobante/)
    expect(history(posted.referencia).text()).toContain('Revertido')
    expect(wrapper.find('[aria-label^="Revertir pago #55"]').exists()).toBe(false)

    await button('Preparar otro pago').trigger('click')
    expect(history(posted.referencia).text()).toContain('Revertido')
    expect(wrapper.find('[aria-label^="Revertir pago #55"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it.each(['seleccionado', 'deseleccionado'])('conserva la reversión confirmada al reintentar el registro de un pago %s', async (selection) => {
    const pendingPost = deferredResponse()
    const posted = { ...draft, estado: 'posted', estado_nombre: 'Registrado' }
    const reversed = { ...posted, estado: 'reversed', estado_nombre: 'Revertido' }
    let replayed = false
    let receiptAttached = false
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    const { fetcher, workspace, wrapper, button, history, open, file } = await treasury((url, method) => {
      if (url.endsWith('/entities')) return Promise.resolve(json([
        { id: 1, nombre: 'Empresa', capacidades: ['record_supplier_payments', 'reverse_supplier_payments'] },
      ]))
      if (url.endsWith('/payments/55/post') && method === 'POST') return pendingPost.promise
      if (url.endsWith('/payments/55/receipt') && method === 'POST') {
        receiptAttached = true
        return Promise.resolve(json({ nombre: 'centro-qa.png', tipo: 'image/png', tamano: 9 }, 201))
      }
      if (url.endsWith('/payments')) return Promise.resolve(json([posted]))
      if (url.endsWith('/payments/55')) return Promise.resolve(json(replayed
        ? { ...posted, tiene_comprobante: receiptAttached }
        : draft))
    })
    await open(draft.referencia)
    await workspace().get('input[placeholder="Importe a aplicar"]').setValue('30,00')
    await button('Registrar pago').trigger('click')
    const post = fetcher.mock.calls.find(([url, options]) => url.endsWith('/payments/55/post') && options?.method === 'POST')
    expect(post?.[1]?.body).toContain(draft.idempotency_key)
    if (selection === 'deseleccionado') await button('Preparar otro pago').trigger('click')

    replayed = true
    pendingPost.resolve(json(reversed))
    await flushPromises()

    expect(history(draft.referencia).text()).toContain('Revertido')
    if (selection === 'deseleccionado') {
      expect(workspace().text()).toContain('Crear borrador')
      await open(draft.referencia)
    }
    expect(workspace().text()).toContain('Pago revertido')
    await file()
    await workspace().get('form.upload').trigger('submit')
    await flushPromises()
    expect(workspace().text()).toContain('Descargar comprobante')
    expect(workspace().text()).toContain('Pago revertido')
    expect(wrapper.find('[aria-label^="Revertir pago #55"]').exists()).toBe(false)

    await button('Preparar otro pago').trigger('click')
    expect(history(draft.referencia).text()).toContain('Revertido')
    wrapper.unmount()
  })

  it.each(['post', 'receipt'])('mantiene el estado confirmado de %s cuando falla el historial en la misma visita', async (action) => {
    const posted = { ...draft, estado: 'posted', estado_nombre: 'Registrado' }
    const withReceipt = { ...draft, tiene_comprobante: true }
    let committed = false
    let detailReads = 0
    const { workspace, wrapper, open, file, button } = await treasury((url, method) => {
      if (url.endsWith(`/payments/55/${action}`) && method === 'POST') {
        committed = true
        return Promise.resolve(action === 'post' ? json(posted) : json({ nombre: 'centro-qa.png', tipo: 'image/png', tamano: 9 }, 201))
      }
      if (url.endsWith('/payments') && committed) return Promise.resolve(json({ detail: 'Historial no disponible.' }, 503))
      if (url.endsWith('/payments/55')) {
        detailReads += 1
        return Promise.resolve(json(committed ? withReceipt : draft))
      }
    })
    await open(draft.referencia)
    if (action === 'post') {
      vi.spyOn(window, 'confirm').mockReturnValue(true)
      await workspace().get('input[placeholder="Importe a aplicar"]').setValue('30,00')
      await button('Registrar pago').trigger('click')
    } else {
      await file()
      await workspace().get('form.upload').trigger('submit')
    }
    await flushPromises()

    expect(wrapper.get('.ap-panel [role="alert"]').text()).toContain('No se pudieron cargar las facturas y los pagos')
    expect(workspace().text()).not.toContain('Registrar pago')
    if (action === 'post') {
      expect(detailReads).toBe(1)
      expect(workspace().text()).toContain('Pago registrado')
    } else {
      expect(detailReads).toBe(2)
      expect(workspace().text()).toContain('Descargar comprobante')
      expect(workspace().find('form.upload').exists()).toBe(false)
    }
    await button('Preparar otro pago').trigger('click')
    expect(workspace().text()).toContain('Crear borrador')
    wrapper.unmount()
  })

  it.each(['post', 'receipt'])('refleja %s en el detalle y el historial después de volver al panel', async (action) => {
    const pending = deferredResponse()
    const updated = action === 'post'
      ? { ...draft, estado: 'posted', estado_nombre: 'Registrado' }
      : { ...draft, tiene_comprobante: true }
    let committed = false
    const { workspace, wrapper, history, open, file, show } = await treasury((url, method) => {
      if (url.endsWith(`/payments/55/${action}`) && method === 'POST') return pending.promise
      if (url.endsWith('/payments')) return Promise.resolve(json([committed ? updated : draft]))
      if (url.endsWith('/payments/55')) return Promise.resolve(json(committed ? updated : draft))
    })
    await open(draft.referencia)
    if (action === 'post') {
      vi.spyOn(window, 'confirm').mockReturnValue(true)
      await workspace().get('input[placeholder="Importe a aplicar"]').setValue('30,00')
      await workspace().get('button.primary').trigger('click')
    } else {
      await file()
      await workspace().get('form.upload').trigger('submit')
    }
    await wrapper.get('.staff-home').trigger('click')
    await show()
    committed = true
    pending.resolve(action === 'post' ? json(updated) : json({ nombre: 'centro-qa.png', tipo: 'image/png', tamano: 9 }, 201))
    await flushPromises()

    expect(workspace().text()).toContain('Borrador #55')
    if (action === 'post') {
      expect(workspace().text()).toContain('Pago registrado')
      expect(history(draft.referencia).text()).toContain('Registrado')
      expect(workspace().text()).not.toContain('Registrar pago')
    } else {
      expect(workspace().text()).toContain('Descargar comprobante')
      expect(workspace().find('form.upload').exists()).toBe(false)
      expect(history(draft.referencia).find('[aria-label^="Comprobante del pago #55"]').exists()).toBe(true)
    }
    wrapper.unmount()
  })

  it.each(['archived', 'missing'])('oculta el detalle seleccionado cuando una nueva lectura devuelve el pago como %s', async (visibility) => {
    let reopened = false
    const archived = { ...draft, archivado: true, idempotency_key: '' }
    const { workspace, wrapper, open, show } = await treasury((url) => {
      if (!reopened) return
      if (url.endsWith('/payments')) return Promise.resolve(json(visibility === 'archived' ? [archived] : []))
      if (url.endsWith('/payments/55')) return Promise.resolve(visibility === 'archived'
        ? json(archived) : json({ detail: 'No se encontró el pago.' }, 404))
    })
    await open(draft.referencia)
    expect(workspace().text()).toContain('Borrador #55')
    await wrapper.get('.staff-home').trigger('click')
    reopened = true
    await show()

    expect(workspace().text()).not.toMatch(/Borrador #55|Registrar pago|Adjuntar comprobante/)
    expect(wrapper.find('[aria-label="Ver · Local cerrado (pago #55)"]').exists()).toBe(visibility === 'archived')
    wrapper.unmount()
  })

  it('descarta el formulario, el borrador, los importes y el archivo al cambiar de local', async () => {
    const { fetcher, workspace, wrapper, history, change, open, file } = await treasury()
    await workspace().get('input[placeholder="0,00"]').setValue('31,45')
    await workspace().get('input[maxlength="200"]').setValue('Referencia de Centro')
    await change(norte.id)
    expect(workspace().get<HTMLInputElement>('input[placeholder="0,00"]').element.value).toBe('')
    expect(workspace().get<HTMLInputElement>('input[maxlength="200"]').element.value).toBe('')
    await change(centro.id)
    await open(draft.referencia)
    expect(workspace().text()).toContain('Borrador #55')
    expect(workspace().text()).toContain('Local del pago: Centro')
    // Allocation across authorized outlets remains deliberate and is labeled.
    expect(workspace().get('input[placeholder="Importe a aplicar"]').element.closest('label')?.textContent).toContain('Norte')
    await workspace().get('input[placeholder="Importe a aplicar"]').setValue('30,00')
    await file()
    expect(workspace().text()).toContain('centro-qa.png')

    await change(norte.id)
    expect(workspace().text()).not.toMatch(/Borrador #55|Registrar pago|centro-qa\.png/)
    expect(workspace().find('input[type="file"]').exists()).toBe(false)
    expect(history(draft.referencia).text()).toContain('Seleccioná Centro para abrir')
    expect(history(draft.referencia).find('button').exists()).toBe(false)
    await open(northDraft.referencia)
    expect(workspace().text()).toContain('Borrador #56')
    expect(workspace().text()).toContain('Local del pago: Norte')
    expect(workspace().get<HTMLInputElement>('input[placeholder="Importe a aplicar"]').element.value).toBe('')
    expect(workspace().get<HTMLInputElement>('input[type="file"]').element.value).toBe('')
    await change(centro.id)
    await open(draft.referencia)
    expect(workspace().get<HTMLInputElement>('input[placeholder="Importe a aplicar"]').element.value).toBe('')
    expect(workspace().text()).not.toContain('centro-qa.png')
    expect(fetcher.mock.calls.filter(([, options]) => options?.method === 'POST')).toEqual([])
    wrapper.unmount()
  })

  it('no permite adjuntar al pago previo mientras abre otro borrador del mismo local', async () => {
    const pending = deferredResponse()
    const { fetcher, workspace, wrapper, open, file } = await treasury((url, method) => {
      if (url.endsWith('/payments/57') && method === 'GET') return pending.promise
      if (url.endsWith('/payments/57/receipt') && method === 'POST') return Promise.resolve(json({ detalle: 'ok' }))
    })
    await open(draft.referencia)
    await file()
    const oldInput = workspace().get('input[type="file"]').element
    const oldForm = workspace().get('form.upload').element
    await open(newerCentroDraft.referencia)
    expect(workspace().text()).toContain('Cargando pago…')
    expect(workspace().text()).not.toMatch(/Borrador #55|Registrar pago|centro-qa\.png|Crear borrador/)
    expect(workspace().find('input[type="file"]').exists()).toBe(false)
    oldInput.dispatchEvent(new Event('change', { bubbles: true }))
    oldForm.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))

    pending.resolve(json(newerCentroDraft))
    await flushPromises()
    expect(workspace().text()).toContain('Borrador #57')
    expect(workspace().text()).not.toContain('centro-qa.png')
    oldInput.dispatchEvent(new Event('change', { bubbles: true }))
    await flushPromises()
    expect(workspace().get('.upload button').attributes('disabled')).toBeDefined()
    expect(fetcher.mock.calls.filter(([, options]) => options?.method === 'POST')).toEqual([])

    await file()
    oldForm.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    expect(fetcher.mock.calls.filter(([, options]) => options?.method === 'POST')).toEqual([])
    await workspace().get('form.upload').trigger('submit')
    await flushPromises()
    const uploads = fetcher.mock.calls.filter(([, options]) => options?.method === 'POST')
    expect(uploads).toHaveLength(1)
    expect(uploads[0]?.[0]).toMatch(/\/payments\/57\/receipt$/)
    const sentFile = (uploads[0]?.[1]?.body as FormData).get('archivo') as File
    expect(sentFile.name).toBe('centro-qa.png')
    wrapper.unmount()
  })

  it('no restaura el borrador ni los datos previos si falla la apertura del siguiente', async () => {
    const pending = deferredResponse()
    const { fetcher, workspace, wrapper, open, file } = await treasury((url) =>
      url.endsWith('/payments/57') ? pending.promise : undefined)
    await open(draft.referencia)
    await file()
    await open(newerCentroDraft.referencia)
    pending.resolve(json({ detail: 'No se encontró el pago.' }, 404))
    await flushPromises()
    expect(wrapper.text()).toContain('No se encontró el pago.')
    expect(workspace().text()).not.toMatch(/Cargando pago|Borrador #55|Registrar pago|centro-qa\.png/)
    expect(workspace().get<HTMLInputElement>('input[placeholder="0,00"]').element.value).toBe('')
    expect(workspace().get<HTMLInputElement>('input[maxlength="200"]').element.value).toBe('')
    expect(fetcher.mock.calls.filter(([, options]) => options?.method === 'POST')).toEqual([])
    wrapper.unmount()
  })

  it('no vuelve a abrir el borrador demorado aunque el operador regrese al mismo local', async () => {
    const pending = deferredResponse()
    const { fetcher, workspace, wrapper, change, open } = await treasury((url) =>
      url.endsWith('/payments/55') ? pending.promise : undefined)
    await open(draft.referencia)
    expect(fetcher.mock.calls.some(([url]) => url.endsWith('/payments/55'))).toBe(true)
    await change(norte.id)
    await open(northDraft.referencia)
    expect(workspace().text()).toContain('Borrador #56')
    await change(centro.id)
    await open(newerCentroDraft.referencia)
    pending.resolve(json(draft))
    await flushPromises()
    expect(workspace().text()).toContain('Borrador #57')
    expect(workspace().text()).not.toContain('Borrador #55')
    wrapper.unmount()
  })

  it('no activa el borrador creado para el local anterior si el alta todavía estaba pendiente', async () => {
    const pending = deferredResponse()
    const { fetcher, workspace, wrapper, change, open } = await treasury((url, method) =>
      url.endsWith('/payments') && method === 'POST' ? pending.promise : undefined)
    await workspace().get('input[placeholder="0,00"]').setValue('30,00')
    await workspace().get('form.stack').trigger('submit')
    const create = fetcher.mock.calls.find(([url, options]) => url.endsWith('/payments') && options?.method === 'POST')
    expect(JSON.parse(create?.[1]?.body as string)).toMatchObject({ outlet_id: centro.id, total: '30,00' })
    await change(norte.id)
    await open(northDraft.referencia)
    pending.resolve(json(draft, 201))
    await flushPromises()
    expect(workspace().text()).toContain('Borrador #56')
    expect(workspace().text()).not.toContain('Borrador #55')
    wrapper.unmount()
  })

  it.each(['post', 'receipt'])('ignora un resultado tardío de %s para un borrador de otro local', async (action) => {
    const pending = deferredResponse()
    const endpoint = `/payments/55/${action}`
    const { fetcher, workspace, wrapper, change, open, file } = await treasury((url, method) =>
      url.endsWith(endpoint) && method === 'POST' ? pending.promise : undefined)
    await open(draft.referencia)
    if (action === 'post') {
      vi.spyOn(window, 'confirm').mockReturnValue(true)
      await workspace().get('input[placeholder="Importe a aplicar"]').setValue('30,00')
      await workspace().get('button.primary').trigger('click')
      expect(window.confirm).toHaveBeenCalledWith(expect.stringContaining('Centro'))
    } else {
      await file()
      await workspace().get('form.upload').trigger('submit')
    }
    expect(fetcher.mock.calls.some(([url, options]) => url.endsWith(endpoint) && options?.method === 'POST')).toBe(true)
    await change(norte.id)
    await open(northDraft.referencia)
    await workspace().get('input[placeholder="Importe a aplicar"]').setValue('19,00')
    pending.resolve(action === 'post'
      ? json({ ...draft, estado: 'posted', tiene_comprobante: true })
      : json({ detalle: 'ok' }))
    await flushPromises()
    expect(workspace().text()).toContain('Borrador #56')
    expect(workspace().text()).not.toContain('Borrador #55')
    expect(workspace().get<HTMLInputElement>('input[placeholder="Importe a aplicar"]').element.value).toBe('19,00')
    expect(workspace().get<HTMLInputElement>('input[type="file"]').element.value).toBe('')
    expect(fetcher.mock.calls.some(([url, options]) => url.includes('/payments/56/') && options?.method === 'POST')).toBe(false)
    wrapper.unmount()
  })
})
