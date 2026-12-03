import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import App from '../src/App.vue'
import StockPanel from '../src/components/StockPanel.vue'

const reply = (body: unknown) => Promise.resolve(new Response(JSON.stringify(body)))
const product = { producto_id: 1, nombre: 'Pan de prueba', activo: true, minimo: 1, saldo: -2, aviso: 'negativo' }
const low = { producto_id: 2, nombre: 'Café de prueba', activo: false, minimo: 2000, saldo: 1000, aviso: 'bajo' }

afterEach(() => vi.unstubAllGlobals())

describe('stock estimado del local', () => {
  it('muestra cantidades locales, alertas y ningún movimiento editable', async () => {
    const fetch = vi.fn(() => reply({ activo: true, productos: [product, low] }))
    vi.stubGlobal('fetch', fetch)
    const panel = mount(StockPanel, { props: { entity: 1, outlet: 2 } })
    await flushPromises()
    expect(panel.text()).toContain('El saldo es estimado')
    expect(panel.text()).toContain('Stock negativo')
    expect(panel.text()).toContain('Stock por debajo del mínimo')
    expect(panel.text()).toContain('Inactivo')
    expect(panel.findAll('button').map((button) => button.text())).toEqual(['Actualizar stock', 'Buscar'])
    expect(fetch).toHaveBeenCalledWith('/api/v1/entities/1/outlets/2/pos/stock', expect.objectContaining({ cache: 'no-store' }))
    panel.unmount()
  })

  it('busca por nombre, distingue el resultado vacío y limpia la búsqueda al cambiar de local', async () => {
    const fetch = vi.fn((url: string) => reply({ activo: true, productos: url.includes('?') ? [] : [product] }))
    vi.stubGlobal('fetch', fetch)
    const panel = mount(StockPanel, { props: { entity: 1, outlet: 2 } })
    await flushPromises()
    await panel.get('input[type=search]').setValue(' Café + Pan ')
    await panel.get('form').trigger('submit')
    await flushPromises()
    expect(fetch).toHaveBeenLastCalledWith('/api/v1/entities/1/outlets/2/pos/stock?q=Caf%C3%A9+%2B+Pan', expect.anything())
    expect(panel.text()).toContain('No encontramos productos')
    await panel.setProps({ outlet: 3 })
    await flushPromises()
    expect(fetch).toHaveBeenLastCalledWith('/api/v1/entities/1/outlets/3/pos/stock', expect.anything())
    expect(panel.text()).toContain(product.nombre)
    panel.unmount()
  })

  it('distingue nombres idénticos y cuenta puntos de código para el límite', async () => {
    const fetch = vi.fn(() => reply({ activo: true, productos: [product, { ...product, producto_id: 3 }] }))
    vi.stubGlobal('fetch', fetch)
    const panel = mount(StockPanel, { props: { entity: 1, outlet: 2 } })
    await flushPromises()
    expect(panel.text()).toContain('Producto 1')
    expect(panel.text()).toContain('Producto 3')
    await panel.get('input[type=search]').setValue('x'.repeat(119) + '🍋')
    expect(panel.get('button[type=submit]').attributes('disabled')).toBeUndefined()
    await panel.get('form').trigger('submit')
    await flushPromises()
    expect(fetch).toHaveBeenCalledTimes(2)
    await panel.get('input[type=search]').setValue('x'.repeat(120) + '🍋')
    expect(panel.get('button[type=submit]').attributes('disabled')).toBeDefined()
    await panel.get('form').trigger('submit')
    expect(fetch).toHaveBeenCalledTimes(2)
    panel.unmount()
  })

  it('distingue un local desactivado de un local vacío y descarta respuestas demoradas', async () => {
    let resolve!: (value: Response) => void
    const deferred = new Promise<Response>((done) => { resolve = done })
    const fetch = vi.fn()
      .mockImplementationOnce(() => deferred)
      .mockImplementationOnce(() => reply({ activo: false, productos: [] }))
      .mockImplementationOnce(() => reply({ activo: true, productos: [] }))
    vi.stubGlobal('fetch', fetch)
    const panel = mount(StockPanel, { props: { entity: 1, outlet: 2 } })
    await panel.setProps({ outlet: 3 })
    await flushPromises()
    expect(fetch.mock.calls[0][1].signal.aborted).toBe(true)
    expect(panel.text()).toContain('desactivado para este local')
    resolve(await reply({ activo: true, productos: [product] }))
    await flushPromises()
    expect(panel.text()).not.toContain(product.nombre)
    await panel.get('button').trigger('click')
    await flushPromises()
    expect(panel.text()).toContain('Todavía no hay productos')
    panel.unmount()
  })

  it.each([false, true])('no consulta stock si está cerrado (capacidad %s)', async (visible) => {
    const fetch = vi.fn((url: string) => {
      const path = url.split('?')[0]
      if (path === '/api/v1/auth/me') return reply({ usuario: 'personal-demo' })
      if (path === '/api/v1/entities') return reply([{ id: 1, nombre: 'Demo', capacidades: visible ? ['read_pos_stock'] : [] }])
      if (path.endsWith('/outlets')) return reply([{ id: 2, nombre: 'Centro' }])
      if (path.endsWith('/totals')) return reply({ cantidad: 0, totales: [] })
      if (path.endsWith('/pos/stock')) return reply({ activo: true, productos: [] })
      return reply([])
    })
    vi.stubGlobal('fetch', fetch)
    const app = mount(App)
    await flushPromises()
    const count = () => fetch.mock.calls.filter(([url]) => url.endsWith('/pos/stock')).length
    expect(count()).toBe(0)
    const button = app.findAll('button').find((candidate) => candidate.text() === 'Ver stock del local')
    expect(Boolean(button)).toBe(visible)
    if (button) {
      await button.trigger('click')
      await flushPromises()
      expect(count()).toBe(1)
    }
    app.unmount()
  })
})
