import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, expect, it, vi } from 'vitest'
import PurchaseTotals from '../src/components/PurchaseTotals.vue'

const allTime = { cantidad: 8, totales: [{ moneda: 'ARS', cantidad: 7, total: '170000.00' }] }
const ranged = { cantidad: 3, totales: [{ moneda: 'ARS', cantidad: 2, total: '85000.00' },
  { moneda: 'USD', cantidad: 1, total: '25.00' }] }
const response = (body: unknown) => new Response(JSON.stringify(body))
afterEach(() => vi.unstubAllGlobals())

it('shows an inclusive scoped date range without replacing all-time totals or combining currencies', async () => {
  const fetch = vi.fn(async () => response(ranged))
  vi.stubGlobal('fetch', fetch)
  const panel = mount(PurchaseTotals, { props: { entity: 1, outlet: 2, allTime } })
  expect(panel.text()).toContain('$ 170.000,00')
  await panel.findAll('input')[0].setValue('2027-11-01')
  await panel.findAll('input')[1].setValue('2027-11-30')
  await panel.get('form').trigger('submit')
  await flushPromises()
  expect(fetch).toHaveBeenCalledWith('/api/v1/entities/1/totals?outlet_id=2&from=2027-11-01&to=2027-11-30', expect.objectContaining({ cache: 'no-store' }))
  expect(panel.text()).toContain('$ 85.000,00')
  expect(panel.text()).toContain('US$ 25,00')
  expect(panel.text()).toContain('No son pagos.')
  await panel.get('button[type=button]').trigger('click')
  expect(panel.text()).toContain('$ 170.000,00')
  panel.unmount()
})

it('does not display a delayed total after a branch change', async () => {
  let resolve!: (value: Response) => void
  const fetch = vi.fn(() => new Promise<Response>(done => { resolve = done }))
  vi.stubGlobal('fetch', fetch)
  const panel = mount(PurchaseTotals, { props: { entity: 1, outlet: 2, allTime } })
  await panel.findAll('input')[0].setValue('2027-11-01')
  await panel.findAll('input')[1].setValue('2027-11-30')
  await panel.get('form').trigger('submit')
  await panel.setProps({ outlet: 3 })
  resolve(response(ranged))
  await flushPromises()
  expect(panel.text()).not.toContain('85.000')
  expect(panel.findAll('input').every(input => input.element.value === '')).toBe(true)
  panel.unmount()
})

it('refreshes the displayed period after rejecting a different date range', async () => {
  const fetch = vi.fn()
    .mockResolvedValueOnce(response(ranged))
    .mockResolvedValueOnce(new Response(null, { status: 400 }))
    .mockResolvedValueOnce(response({ cantidad: 2, totales: [{ moneda: 'ARS', cantidad: 2, total: '85000.00' }] }))
  vi.stubGlobal('fetch', fetch)
  const panel = mount(PurchaseTotals, { props: { entity: 1, outlet: 2, allTime } })
  const submit = async (from: string, to: string) => {
    await panel.findAll('input')[0].setValue(from)
    await panel.findAll('input')[1].setValue(to)
    await panel.get('form').trigger('submit')
    await flushPromises()
  }
  await submit('2027-11-01', '2027-11-30')
  expect(panel.text()).toContain('US$ 25,00')
  await submit('2027-11-01', '2029-11-30')
  expect(panel.get('[role=alert]').text()).toContain('366 días')
  expect(panel.text()).toContain('US$ 25,00')
  await panel.setProps({ allTime: { ...allTime, cantidad: 7 } })
  await flushPromises()
  expect(fetch).toHaveBeenLastCalledWith('/api/v1/entities/1/totals?outlet_id=2&from=2027-11-01&to=2027-11-30', expect.anything())
  expect(panel.text()).not.toContain('US$ 25,00')
  panel.unmount()
})
