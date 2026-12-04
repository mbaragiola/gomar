import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import App from '../src/App.vue'
import { localLease, posLockEvent, rememberLease } from '../src/pos/storage'
import { carryWorkspaceEntry, initialWorkspaceEntry, workspaceHref, workspaceQuery } from '../src/workspace-selection'

const accounts = [
  { id: 1, nombre: 'Comercio Uno', cuit: '00000000001', rol: 'read_only', rol_nombre: 'Consulta', capacidades: ['read_business_data'] },
  { id: 7, nombre: 'Comercio Dos', cuit: '00000000002', rol: 'administration', rol_nombre: 'Administración',
    capacidades: ['read_business_data', 'sell_pos', 'record_supplier_payments', 'reconcile_financial_data'] },
]
const loc = { entity: 7, outlet: 42 }
function dashboard(extra?: (url: string) => Response | Promise<Response> | undefined) {
  const fetch = vi.fn(async (url: string) => {
    const changed = extra?.(url)
    if (changed) return changed
    if (url.endsWith('/auth/me')) return Response.json({ usuario: 'local' })
    if (url.endsWith('/entities')) return Response.json(accounts)
    if (url.endsWith('/entities/1/outlets')) return Response.json([{ id: 19, nombre: 'Primera sucursal' }])
    if (url.endsWith('/entities/7/outlets')) return Response.json([{ id: 40, nombre: 'Galería' }, { id: 42, nombre: 'Cocina' }])
    if (url.includes('/totals')) return Response.json({ cantidad: 0, totales: [] })
    if (url.endsWith('/ocr/config')) return Response.json({ habilitado: false })
    return Response.json([])
  })
  vi.stubGlobal('fetch', fetch)
  return fetch
}
const link = (wrapper: ReturnType<typeof mount>) => wrapper.find('a[data-module="caja"]')

afterEach(() => {
  window.history.replaceState(null, '', '/')
  window.sessionStorage.clear()
  window.localStorage.removeItem(posLockEvent)
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

describe('enlace exacto al negocio y local', () => {
  it('acepta solo un par canónico y nunca un destino absoluto', () => {
    expect(workspaceQuery('?entidad=7&local=42')).toEqual(loc)
    expect(workspaceQuery('?local=42&entidad=7')).toEqual(loc)
    expect(workspaceQuery('?otra=7')).toBeUndefined()
    for (const bad of [
      '?entidad=7', '?local=42', '?entidad=07&local=42', '?entidad=0&local=42', '?entidad=-7&local=42',
      '?entidad=7&local=42&local=43', '?entidad=7&local=42&return=https://invalid.test', '?%65ntidad=7&local=42',
      '?entidad=7&local=9007199254740992', '?entidad=7&local=42&',
    ]) expect(workspaceQuery(bad)).toBe('invalid')
    expect(workspaceQuery('?entidad=7&local=42', '#attachment')).toBe('invalid')
    expect(workspaceHref(loc)).toBe('/?entidad=7&local=42')
    expect(workspaceHref(loc, true)).toBe('/pos?entidad=7&local=42')
  })

  it('acepta referencias uuid y las conserva al volver a la misma pestaña', () => {
    const uuid = { entity: '11111111-1111-7111-8111-111111111111', outlet: '22222222-2222-8222-8222-222222222222' }
    const link = `?entidad=${uuid.entity}&local=${uuid.outlet}`
    expect(workspaceQuery(link)).toEqual(uuid)
    expect(workspaceQuery(`${link}&local=42`)).toBe('invalid')
    expect(workspaceHref(uuid, true)).toBe('/pos' + link)
    expect(carryWorkspaceEntry(window, uuid, 1_000_000)).toBe(true)
    expect(initialWorkspaceEntry(window, 1_000_020)).toEqual(uuid)
  })

  it('retiene en la misma pestaña cinco minutos, solo consume al volver a la raíz', () => {
    expect(carryWorkspaceEntry(window, loc, 1_000_000)).toBe(true)
    window.history.replaceState(null, '', '/?otra=1')
    expect(initialWorkspaceEntry(window, 1_000_020)).toBeUndefined()
    window.history.replaceState(null, '', '/')
    expect(initialWorkspaceEntry(window, 1_000_040)).toEqual(loc)
    expect(initialWorkspaceEntry(window, 1_000_040)).toBeUndefined()
    expect(carryWorkspaceEntry(window, loc, 1_000_000)).toBe(true)
    expect(initialWorkspaceEntry(window, 1_300_000)).toBe('invalid')
  })

  it('el inicio muestra negocios autorizados y oculta Caja en uno con consulta', async () => {
    dashboard()
    const app = mount(App)
    await flushPromises()
    expect(app.get('ul[aria-labelledby="staff-legal-names"]').text()).toContain('Comercio Uno')
    expect(app.get('ul[aria-labelledby="staff-legal-names"]').text()).toContain('Comercio Dos')
    expect(link(app).exists()).toBe(false)
    await app.get('ul[aria-labelledby="staff-legal-names"] li:nth-child(2) button').trigger('click')
    await flushPromises()
    expect(app.get('ul[aria-labelledby="staff-outlet-names"]').text()).toContain('Cocina')
    expect(link(app).attributes('href')).toBe('/pos?entidad=7&local=40')
    expect(app.get('.staff-modules').text()).toContain('Pagos a proveedores')
    expect(app.get('.staff-modules').text()).toContain('Conciliación financiera')
    app.unmount()
  })

  it('selecciona el par exacto, incluso si no es el primer negocio ni la primera sucursal', async () => {
    window.history.replaceState(null, '', workspaceHref(loc))
    const fetch = dashboard()
    const app = mount(App)
    await flushPromises()
    expect(link(app).attributes('href')).toBe('/pos?entidad=7&local=42')
    expect(fetch.mock.calls.some(([url]) => url.includes('/entities/1/'))).toBe(false)
    expect(app.get('#staff-legal-names').text()).toBe('Razones sociales')
    expect(app.get('#staff-outlet-names').text()).toBe('Locales comerciales')
    expect(app.get('select[aria-label="Razón social"] option:checked').text()).toBe('Comercio Dos')
    expect(app.get('select[aria-label="Local"] option:checked').text()).toBe('Cocina')
    expect(app.get('[aria-labelledby="staff-outlet-names"] [aria-current="true"]').text()).toBe('Cocina')
    await app.get('[aria-labelledby="staff-outlet-names"] li:first-child button').trigger('click')
    await flushPromises()
    expect(window.location.search).toBe('')
    expect(link(app).attributes('href')).toBe('/pos?entidad=7&local=40')
    app.unmount()
  })

  it('restaura la intención desde una devolución OAuth limpia, luego la consume', async () => {
    carryWorkspaceEntry(window, loc)
    const fetch = dashboard()
    const app = mount(App)
    await flushPromises()
    expect(link(app).attributes('href')).toBe('/pos?entidad=7&local=42')
    expect(fetch.mock.calls.some(([url]) => url.includes('/entities/1/'))).toBe(false)
    expect(window.location.search).toBe('?entidad=7&local=42')
    app.unmount()
    window.history.replaceState(null, '', '/')
    const normal = mount(App)
    await flushPromises()
    expect(link(normal).exists()).toBe(false)
    normal.unmount()
  })

  it.each([
    { target: '?entidad=8&local=42', attempted: '' },
    { target: '?entidad=7&local=99', attempted: '/entities/7/outlets' },
    { target: '?entidad=7&local=42&local=99', attempted: '' },
  ])('niega sin elegir otro negocio ni cargar datos operativos: $target', async ({ target, attempted }) => {
    window.history.replaceState(null, '', '/' + target)
    const fetch = dashboard()
    const app = mount(App)
    await flushPromises()
    expect(app.get('h1').text()).toBe('Este local no está disponible')
    expect(link(app).exists()).toBe(false)
    expect(app.text()).not.toContain('Comercio Uno')
    expect(app.text()).not.toContain('Cocina')
    const details = fetch.mock.calls.map(([url]) => url).filter(url => url.includes('/entities/'))
    expect(details).toEqual(attempted ? ['/api/v1' + attempted] : [])
    await app.get('main button').trigger('click')
    await flushPromises()
    expect(app.get('ul[aria-labelledby="staff-legal-names"]').text()).toContain('Comercio Uno')
    app.unmount()
  })

  it.each([200, 500])('ignora descubrimiento anterior al volver al mismo negocio (%s)', async (status) => {
    let finishOldA!: (response: Response) => void
    let finishOldB!: (response: Response) => void
    const oldA = new Promise<Response>(resolve => { finishOldA = resolve })
    const oldB = new Promise<Response>(resolve => { finishOldB = resolve })
    let aVisits = 0
    let bVisits = 0
    dashboard(url => {
      if (url.endsWith('/entities/7/outlets') && ++aVisits === 1) return oldA
      if (url.endsWith('/entities/1/outlets') && ++bVisits === 2) return oldB
    })
    const app = mount(App)
    await flushPromises()
    const business = app.get('select[aria-label="Razón social"]')
    expect(app.get('.staff-modules').text()).toContain('Primera sucursal')
    await business.setValue('7')
    await flushPromises()
    expect(aVisits).toBe(1)
    expect(app.get('[role="status"]').text()).toBe('Cargando locales…')
    expect(app.find('.staff-modules').exists()).toBe(false)
    await business.setValue('1')
    await flushPromises()
    expect(bVisits).toBe(2)
    await business.setValue('7')
    await flushPromises()
    expect(link(app).attributes('href')).toBe('/pos?entidad=7&local=40')
    expect(app.get('.staff-modules').text()).toContain('Galería')
    finishOldB(Response.json(status === 200 ? [{ id: 88, nombre: 'Local anterior B' }] : { detail: 'Error anterior B' }, { status }))
    finishOldA(Response.json([{ id: 99, nombre: 'Local anterior A' }]))
    await flushPromises()
    expect(app.find('[role="alert"]').exists()).toBe(false)
    expect(app.text()).not.toContain('Local anterior')
    expect(link(app).attributes('href')).toBe('/pos?entidad=7&local=40')
    await app.get('select[aria-label="Local"]').setValue('42')
    await flushPromises()
    expect(link(app).attributes('href')).toBe('/pos?entidad=7&local=42')
    app.unmount()
  })

  it('vuelve de Caja al mismo local, recupera el foco y vuelve a verificar el permiso', async () => {
    const uuid = { entity: '11111111-1111-7111-8111-111111111111', outlet: '22222222-2222-8222-8222-222222222222' }
    let allowed = true
    dashboard(url => {
      if (url.endsWith('/entities')) return Response.json([{ ...accounts[1], uuid: uuid.entity }, accounts[0]])
      if (url.endsWith('/entities/7/outlets')) return Response.json([
        { id: 40, nombre: 'Galería' },
        ...(allowed ? [{ id: 42, uuid: uuid.outlet, nombre: 'Cocina' }] : []),
      ])
    })
    const app = mount(App, { attachTo: document.body })
    await flushPromises()
    await app.get('select[aria-label="Local"]').setValue('42')
    await flushPromises()
    expect(link(app).attributes('href')).toBe(workspaceHref(uuid, true))
    // Keep jsdom on this page after the normal click handler records the return destination.
    app.element.addEventListener('click', (event: Event) => event.preventDefault(), { once: true })
    await link(app).trigger('click')
    const restore = () => window.dispatchEvent(new PageTransitionEvent('pageshow', { persisted: true }))
    restore()
    await flushPromises()
    expect(link(app).attributes('href')).toBe(workspaceHref(uuid, true))
    expect(document.activeElement).toBe(link(app).element)
    expect(window.location.search).toBe('')

    allowed = false
    restore()
    await flushPromises()
    expect(app.get('h1').text()).toBe('Este local no está disponible')
    expect(link(app).exists()).toBe(false)
    expect(app.text()).not.toContain('Cocina')
    expect(app.text()).not.toContain('Galería')
    app.unmount()
  })

  it.each([false, true])('bloquea Caja tras un 401 al volver (página conservada: %s)', async (persisted) => {
    window.history.replaceState({ staffWorkspaceReturn: { query: '?entidad=7&local=42', module: 'caja' } }, '', workspaceHref(loc))
    let signedIn = persisted
    const fetch = dashboard(url => {
      if (url.endsWith('/auth/me') && !signedIn) return Response.json({ detail: 'Sesión vencida' }, { status: 401 })
    })
    const restored = persisted ? mount(App) : undefined
    if (restored) {
      await flushPromises()
      expect(link(restored).attributes('href')).toBe('/pos?entidad=7&local=42')
    }
    rememberLease('synthetic-lease')
    window.localStorage.setItem(posLockEvent, 'previous-lock')
    expect(localLease()).toBe('synthetic-lease')

    signedIn = false
    const beforeRestore = fetch.mock.calls.length
    const app = restored ?? mount(App)
    if (persisted) window.dispatchEvent(new PageTransitionEvent('pageshow', { persisted: true }))
    await flushPromises()
    expect(app.find('.login-card').exists()).toBe(true)
    expect(app.text()).toContain('Tu sesión venció')
    expect(app.text()).not.toContain('Comercio Dos')
    expect(localLease()).toBe('')
    expect(window.localStorage.getItem(posLockEvent)).not.toBe('previous-lock')
    expect(window.localStorage.getItem(posLockEvent)).toBeTruthy()
    expect(window.history.state?.staffWorkspaceReturn).toBeUndefined()
    expect(window.location.search).toBe('')
    expect(fetch.mock.calls.slice(beforeRestore).some(([url]) => url.includes('/entities'))).toBe(false)
    app.unmount()
  })

  it('conserva el permiso local de Caja cuando falla la red al volver', async () => {
    const marker = { query: '?entidad=7&local=42', module: 'caja' }
    window.history.replaceState({ staffWorkspaceReturn: marker }, '', '/')
    rememberLease('synthetic-lease')
    window.localStorage.setItem(posLockEvent, 'previous-lock')
    const fetch = dashboard(url => {
      if (url.endsWith('/auth/me')) return Promise.reject(new TypeError('Failed to fetch'))
    })
    const app = mount(App)
    await flushPromises()
    expect(app.find('.login-card').exists()).toBe(true)
    expect(app.find('.staff-modules').exists()).toBe(false)
    expect(fetch.mock.calls.some(([url]) => url.includes('/entities'))).toBe(false)
    expect(localLease()).toBe('synthetic-lease')
    expect(window.localStorage.getItem(posLockEvent)).toBe('previous-lock')
    expect(window.history.state?.staffWorkspaceReturn).toEqual(marker)
    app.unmount()
  })

  it('espera el rol y los locales vigentes y conserva la selección de un local autorizado', async () => {
    const admin = { ...accounts[1], capacidades: [...accounts[1].capacidades, 'export_financial_reports'] }
    const demoted = { ...admin, rol: 'read_only', rol_nombre: 'Consulta', capacidades: ['read_business_data'] }
    let finishEntities!: (response: Response) => void
    let finishOutlets!: (response: Response) => void
    const pendingEntities = new Promise<Response>(resolve => { finishEntities = resolve })
    const pendingOutlets = new Promise<Response>(resolve => { finishOutlets = resolve })
    let selecting = false
    const fetch = dashboard(url => {
      if (url.endsWith('/entities')) return selecting ? pendingEntities : Response.json([admin])
      if (selecting && url.endsWith('/entities/7/outlets')) return pendingOutlets
    })
    const app = mount(App)
    await flushPromises()
    expect(link(app).attributes('href')).toBe('/pos?entidad=7&local=40')
    expect(app.get('[data-module="ventas"]').attributes('href')).toBe('/exportaciones/ventas/7/40')

    selecting = true
    const before = fetch.mock.calls.length
    await app.get('select[aria-label="Local"]').setValue('42')
    await flushPromises()
    expect(app.find('.staff-modules').exists()).toBe(false)
    expect(app.find('ul[aria-labelledby="staff-outlet-names"]').exists()).toBe(false)
    expect(fetch.mock.calls.slice(before).map(([url]) => url)).toEqual(['/api/v1/entities'])
    finishEntities(Response.json([demoted]))
    await flushPromises()
    expect(fetch.mock.calls.slice(before).map(([url]) => url)).toEqual(['/api/v1/entities', '/api/v1/entities/7/outlets'])
    expect(app.find('.staff-modules').exists()).toBe(false)

    finishOutlets(Response.json([{ id: 40, nombre: 'Galería' }, { id: 42, nombre: 'Cocina nueva' }]))
    await flushPromises()
    expect(app.get('select[aria-label="Local"] option:checked').text()).toBe('Cocina nueva')
    expect(app.get('.staff-role').text()).toContain('Consulta')
    expect(app.findAll('[data-module]').map(tile => tile.attributes('data-module'))).toEqual(['documentos', 'manual'])
    app.unmount()
  })

  it.each([true, false])('descarta el local elegido si se revoca el permiso (negocio vigente: %s)', async (membership) => {
    let selecting = false
    const fetch = dashboard(url => {
      if (url.endsWith('/entities')) return Response.json(!selecting || membership ? [accounts[1], accounts[0]] : [accounts[0]])
      if (selecting && url.endsWith('/entities/7/outlets')) return Response.json([{ id: 40, nombre: 'Galería' }])
    })
    const app = mount(App)
    await flushPromises()
    expect(link(app).exists()).toBe(true)

    selecting = true
    const before = fetch.mock.calls.length
    await app.get('[aria-labelledby="staff-outlet-names"] li:nth-child(2) button').trigger('click')
    await flushPromises()
    expect(fetch.mock.calls.slice(before).map(([url]) => url)).toEqual(membership
      ? ['/api/v1/entities', '/api/v1/entities/7/outlets'] : ['/api/v1/entities'])
    expect(app.get('[role="alert"]').text()).toContain('Este local no está disponible.')
    expect(app.text()).not.toContain('Cocina')
    expect(app.find('.staff-modules').exists()).toBe(false)
    expect(link(app).exists()).toBe(false)
    if (membership) {
      expect(app.get('select[aria-label="Local"] option:checked').text()).toBe('Elegí un local')
      await app.get('select[aria-label="Local"]').setValue('40')
      await flushPromises()
      expect(link(app).attributes('href')).toBe('/pos?entidad=7&local=40')
    } else {
      expect(app.text()).not.toContain('Comercio Dos')
    }
    app.unmount()
  })

  it('usa el rol vigente al volver al negocio e ignora un descubrimiento anterior', async () => {
    const admin = { ...accounts[1], capacidades: [...accounts[1].capacidades, 'manage_entity_access'] }
    const readOnly = { ...admin, rol: 'read_only', rol_nombre: 'Consulta', capacidades: ['read_business_data'] }
    let finishOld!: (response: Response) => void
    const oldDiscovery = new Promise<Response>(resolve => { finishOld = resolve })
    let discoveries = 0
    dashboard(url => {
      if (!url.endsWith('/entities')) return
      discoveries += 1
      if (discoveries === 2) return oldDiscovery
      return Response.json([discoveries === 1 ? admin : readOnly, accounts[0]])
    })
    const app = mount(App)
    await flushPromises()
    const business = app.get('select[aria-label="Razón social"]')
    expect(link(app).exists()).toBe(true)
    expect(app.find('[data-module="accesos"]').exists()).toBe(true)

    await business.setValue('1')
    expect(app.find('.staff-modules').exists()).toBe(false)
    expect(discoveries).toBe(2)
    await business.setValue('7')
    await flushPromises()
    expect(app.get('.staff-modules').text()).toContain('Galería')
    expect(app.get('.staff-role').text()).toContain('Consulta')
    expect(app.find('[data-module="documentos"]').exists()).toBe(true)
    expect(link(app).exists()).toBe(false)
    expect(app.find('[data-module="accesos"]').exists()).toBe(false)

    finishOld(Response.json([admin, { ...accounts[0], nombre: 'Nombre anterior' }]))
    await flushPromises()
    expect(app.text()).not.toContain('Nombre anterior')
    expect(link(app).exists()).toBe(false)
    expect(app.find('[data-module="accesos"]').exists()).toBe(false)
    app.unmount()
  })

  it('no muestra Caja con un permiso de venta pero sin locales, o sin la función anunciada', async () => {
    window.history.replaceState(null, '', '/')
    dashboard(url => {
      if (url.endsWith('/entities')) return Response.json([accounts[1]])
      if (url.endsWith('/outlets')) return Response.json([])
    })
    const app = mount(App)
    await flushPromises()
    expect(link(app).exists()).toBe(false)
    expect(app.text()).toContain('No tenés locales asignados en este negocio')
    app.unmount()
  })
})
