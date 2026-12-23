import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import PosRoute from '../src/pos/PosRoute.vue'
import { disarm, localLease, pendingSalesFor, readGrant, readTableState, salesPage } from '../src/pos/storage'
import type { Grant } from '../src/pos/model'

vi.mock('../src/pos/storage', async (importOriginal) => ({
  ...await importOriginal<typeof import('../src/pos/storage')>(),
  localLease: vi.fn(() => ''), readGrant: vi.fn(), salesPage: vi.fn(), disarm: vi.fn(),
  pendingSalesFor: vi.fn(), readTableState: vi.fn(),
}))

const fetch = vi.fn()
const exact = { search: '?entidad=7&local=42', hash: '', emptyQuery: false }
const connection = { onLine: true }
const exactGrant = (): Grant => ({ entity: 7, outlet: 42, actor: 3, lease: 'saved-lease',
  label: 'Secreto de caja', catalog: [], expires: Date.now() + 10000 })

beforeEach(() => {
  connection.onLine = true
  vi.stubGlobal('navigator', connection)
  vi.stubGlobal('fetch', fetch)
  vi.mocked(localLease).mockReturnValue('')
  vi.mocked(readGrant).mockResolvedValue(undefined)
  vi.mocked(salesPage).mockResolvedValue({ sales: [], next: undefined })
  vi.mocked(readTableState).mockResolvedValue({})
  vi.mocked(pendingSalesFor).mockResolvedValue([])
  fetch.mockImplementation(async (url: string) => {
    if (url.endsWith('/entities')) return Response.json([
      { id: 1, nombre: 'Otra entidad', rol: 'administration', capacidades: ['sell_pos'] },
      { id: 7, nombre: 'Entidad elegida', rol: 'administration', capacidades: ['sell_pos'] },
    ])
    if (url.endsWith('/entities/7/outlets')) return Response.json([
      { id: 40, nombre: 'Otro local' }, { id: 42, nombre: 'Local elegido' },
    ])
    if (url.endsWith('/entities/7/outlets/42/pos/catalog')) return Response.json({ actor_id: 3, productos: [] })
    return Response.json({})
  })
})
afterEach(() => { vi.clearAllMocks(); vi.unstubAllGlobals() })

describe('entrada de Caja desde el local', () => {
  it('espera ambas consultas en paralelo antes de cargar la entidad', async () => {
    let release!: (response: Response) => void
    fetch.mockImplementationOnce(() => new Promise<Response>(resolve => { release = resolve }))
    const pos = mount(PosRoute, { props: exact })
    await flushPromises()
    expect(fetch.mock.calls.map(([url]) => url)).toEqual(['/api/v1/auth/csrf', '/api/v1/auth/me'])
    release(Response.json({}))
    await flushPromises()
    expect(pos.find('select').exists()).toBe(true)
    pos.unmount()
  })

  it('preselecciona el par y no abre ni sincroniza automáticamente una venta', async () => {
    const pos = mount(PosRoute, { props: exact })
    await flushPromises()
    expect(pos.get('select:first-of-type').attributes('disabled')).toBeDefined()
    expect(pos.findAll('select option').map(v => v.text())).toEqual(['Entidad elegida', 'Local elegido'])
    expect(fetch.mock.calls.map(([url]) => url)).toEqual(['/api/v1/auth/csrf','/api/v1/auth/me','/api/v1/entities','/api/v1/entities/7/outlets'])
    expect(salesPage).not.toHaveBeenCalled()
    pos.unmount()
  })

  it('niega un local no concedido sin elegir otro ni abrir catálogo', async () => {
    const pos = mount(PosRoute, { props: { ...exact, search: '?entidad=7&local=99' } })
    await flushPromises()
    expect(pos.get('h2').text()).toBe('No pudimos abrir esta Caja')
    expect(pos.find('select').exists()).toBe(false)
    expect(fetch.mock.calls.some(([url]) => url.endsWith('/catalog'))).toBe(false)
    pos.unmount()
  })

  it('no toca el otro turno guardado ni revela su nombre', async () => {
    const grant: Grant = { entity: 1, outlet: 20, actor: 3, lease: 'foreign-lease',
      label: 'Secreto de caja', catalog: [], expires: Date.now() + 10000 }
    vi.mocked(localLease).mockReturnValue('foreign-lease')
    vi.mocked(readGrant).mockResolvedValue(grant)
    const pos = mount(PosRoute, { props: exact })
    await flushPromises()
    expect(pos.get('[role=alert]').text()).toContain('No pudimos verificar esta Caja')
    expect(pos.text()).not.toContain('Secreto de caja')
    expect(fetch.mock.calls.some(([url]) => url.includes('/entities/1/'))).toBe(false)
    expect(salesPage).not.toHaveBeenCalled()
    expect(disarm).not.toHaveBeenCalled()
    pos.unmount()
  })

  it.each(['offline', 'transport'])('no inspecciona IndexedDB sin verificación en línea: %s', async failure => {
    vi.mocked(localLease).mockReturnValue('saved-lease')
    vi.mocked(readGrant).mockResolvedValue({ ...exactGrant(), actor: 18 })
    if (failure === 'offline') connection.onLine = false
    else fetch.mockRejectedValueOnce(new TypeError('fixture transport'))
    const pos = mount(PosRoute, { props: exact })
    await flushPromises()
    expect(pos.get('[role=alert]').text()).toContain('No pudimos verificar esta Caja')
    expect(pos.text()).not.toContain('Secreto de caja')
    expect(localLease).not.toHaveBeenCalled()
    expect(readGrant).not.toHaveBeenCalled()
    expect(salesPage).not.toHaveBeenCalled()
    expect(readTableState).not.toHaveBeenCalled()
    expect(pendingSalesFor).not.toHaveBeenCalled()
    expect(disarm).not.toHaveBeenCalled()
    pos.unmount()
  })

  it('rechaza el turno del mismo local pero de otra cuenta aun estando en línea', async () => {
    vi.mocked(localLease).mockReturnValue('saved-lease')
    vi.mocked(readGrant).mockResolvedValue({ ...exactGrant(), actor: 18 })
    const pos = mount(PosRoute, { props: exact })
    await flushPromises()
    expect(pos.get('[role=alert]').text()).toContain('No pudimos verificar esta Caja')
    expect(pos.text()).not.toContain('Secreto de caja')
    expect(readGrant).toHaveBeenCalledOnce()
    expect(salesPage).not.toHaveBeenCalled()
    expect(readTableState).not.toHaveBeenCalled()
    expect(pendingSalesFor).not.toHaveBeenCalled()
    expect(disarm).not.toHaveBeenCalled()
    pos.unmount()
  })

  it('solo restaura el turno de la cuenta vigente después del catálogo y lo oculta si se desconecta', async () => {
    const grant = exactGrant()
    vi.mocked(localLease).mockReturnValue('saved-lease')
    vi.mocked(readGrant).mockImplementation(async () => {
      expect(fetch.mock.calls.map(([url]) => url)).toContain('/api/v1/entities/7/outlets/42/pos/catalog')
      return grant
    })
    const pos = mount(PosRoute, { props: exact })
    await flushPromises()
    expect(pos.text()).toContain('Secreto de caja')
    expect(pendingSalesFor).toHaveBeenCalledOnce()
    expect(fetch.mock.calls.filter(([url]) => url.endsWith('/catalog'))).toHaveLength(1)
    expect(fetch.mock.calls.filter(([url]) => url.endsWith('/entities'))).toHaveLength(1)
    expect(salesPage).toHaveBeenCalledWith(grant, undefined)
    expect(readTableState).toHaveBeenCalledWith(grant)
    const reads = vi.mocked(readGrant).mock.calls.length
    connection.onLine = false
    window.dispatchEvent(new Event('offline'))
    await flushPromises()
    expect(pos.text()).not.toContain('Secreto de caja')
    expect(pos.get('[role=alert]').text()).toContain('No pudimos verificar esta Caja')
    expect(readGrant).toHaveBeenCalledTimes(reads)
    expect(disarm).not.toHaveBeenCalled()
    pos.unmount()
  })

})
