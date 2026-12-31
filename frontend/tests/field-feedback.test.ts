import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { afterEach, expect, it, vi } from 'vitest'
import App from '../src/App.vue'
import EmployeeSignIn from '../src/components/EmployeeSignIn.vue'
import PublicReservations from '../src/components/PublicReservations.vue'
import ManageBarcodes from '../src/pos/ManageBarcodes.vue'
import ManualTender from '../src/pos/ManualTender.vue'

enableAutoUnmount(afterEach)
afterEach(() => vi.unstubAllGlobals())

function description(control: Element) {
  return control.getAttribute('aria-describedby')?.split(' ').map(id => {
    const targets = document.querySelectorAll(`[id="${id}"]`)
    expect(targets).toHaveLength(1)
    return targets[0].textContent
  }).join(' ')
}

function expectInvalid(input: Element, message: string) {
  expect(input.getAttribute('aria-invalid')).toBe('true')
  expect(description(input)).toContain(message)
  expect(document.activeElement).toBe(input)
}

it('targets the employee organization, confirmation and new password separately', async () => {
  const fetch = vi.fn().mockResolvedValueOnce(Response.json({ status: 'change_password' }))
    .mockResolvedValueOnce(Response.json({ detail: 'Elegí una contraseña distinta.' }, { status: 422 }))
    .mockResolvedValueOnce(Response.json({}, { status: 401 }))
  vi.stubGlobal('fetch', fetch)
  const page = mount(EmployeeSignIn, { attachTo: document.body })
  const organization = page.get('input[inputmode=numeric]')
  await organization.setValue('0')
  await page.get('[autocomplete=username]').setValue('prueba')
  await page.get('[autocomplete=current-password]').setValue('temporal')
  await page.get('form').trigger('submit')
  await flushPromises()
  expectInvalid(organization.element, 'número de organización')
  expect(fetch).not.toHaveBeenCalled()
  await organization.setValue('12')
  expect(page.find('[role=alert]').exists()).toBe(false)
  await page.get('form').trigger('submit')
  await flushPromises()
  const [password, repeated] = page.findAll('input')
  await password.setValue('una de prueba')
  await repeated.setValue('otra de prueba')
  await page.get('form').trigger('submit')
  await flushPromises()
  expectInvalid(repeated.element, 'no coinciden')
  expect(password.attributes('aria-invalid')).toBeUndefined()
  expect(fetch).toHaveBeenCalledTimes(1)
  await password.setValue('otra de prueba')
  expect(description(repeated.element)).toBeUndefined()
  await page.get('form').trigger('submit')
  await flushPromises()
  expectInvalid(password.element, 'distinta')
  expect(description(password.element)).toContain('12 caracteres')
  expect(password.element.value).toBe('')
  await password.setValue('nuevo intento')
  await repeated.setValue('nuevo intento')
  await page.get('form').trigger('submit')
  await flushPromises()
  expect(page.get('[role=alert]').text()).toContain('venció')
  expect(page.find('[aria-invalid]').exists()).toBe(false)
})

it('checks organization before the employee handle, then keeps credential rejection generic', async () => {
  const fetch = vi.fn().mockResolvedValueOnce(Response.json({ detail: 'Usuario o contraseña incorrectos.' }, { status: 401 }))
  vi.stubGlobal('fetch', fetch)
  const page = mount(EmployeeSignIn, { attachTo: document.body })
  const [organization, username, password] = page.findAll('input')
  const submit = async () => {
    await page.get('form').trigger('submit')
    await flushPromises()
  }
  await organization.setValue('0')
  await username.setValue('qa')
  await password.setValue('prueba')
  await submit()
  expectInvalid(organization.element, 'número de organización')
  await organization.setValue('12')
  for (const invalid of ['qa', '  xy ', '_inicial', 'a b', 'a'.repeat(49)]) {
    await username.setValue(invalid)
    await submit()
    expectInvalid(username.element, '3 a 48')
    expect(description(password.element)).toBeUndefined()
  }
  expect(fetch).not.toHaveBeenCalled()
  await username.setValue('  QA.1-_  ')
  expect(page.find('[role=alert]').exists()).toBe(false)
  await submit()
  expect(fetch).toHaveBeenCalledTimes(1)
  expectInvalid(username.element, 'incorrectos')
  expect(description(password.element)).toEqual(description(username.element))
  await password.setValue('otro intento')
  expect(page.find('[role=alert]').exists()).toBe(false)
})

it('associates rejected staff credentials together and leaves subsequent session failures general', async () => {
  let accepted = false
  vi.stubGlobal('fetch', vi.fn(async (url: string) => {
    if (url.endsWith('/auth/providers')) return Response.json({ providers: [], local_password_enabled: true })
    if (url.endsWith('/auth/login')) return accepted ? Response.json({ usuario: 'prueba' }) :
      Response.json({ detail: 'Usuario o contraseña incorrectos.' }, { status: 401 })
    if (url.endsWith('/entities')) return Response.json({ detail: 'Sesión vencida.' }, { status: 401 })
    return Response.json({}, { status: url.endsWith('/auth/me') ? 401 : 200 })
  }))
  const page = mount(App, { attachTo: document.body })
  await flushPromises()
  const [username, password] = page.findAll<HTMLInputElement>('form input')
  await username.setValue('prueba')
  await password.setValue('clave')
  await page.get('form').trigger('submit')
  await flushPromises()
  expectInvalid(username.element, 'incorrectos')
  expect(description(password.element)).toEqual(description(username.element))
  expect(password.element.value).toBe('')
  accepted = true
  await username.setValue('prueba')
  expect(page.find('[role=alert]').exists()).toBe(false)
  await password.setValue('clave')
  await page.get('form').trigger('submit')
  await flushPromises()
  expect(page.get('[role=alert]').text()).toBe('Sesión vencida.')
  expect(page.find('[aria-invalid]').exists()).toBe(false)
})

async function booking(collect: boolean) {
  const start = '2030-11-20T15:00:00Z'
  const fetch = vi.fn().mockResolvedValueOnce(Response.json({ collect_contact: collect }))
    .mockResolvedValueOnce(Response.json({ slots: [{ start_at: start }] }))
  vi.stubGlobal('fetch', fetch)
  const page = mount(PublicReservations, { attachTo: document.body, props: { venue: 'fixture' } })
  await flushPromises()
  await page.get('form').trigger('submit')
  await flushPromises()
  const form = page.get('form.stack')
  await form.get('select').setValue(start)
  return { page, fetch, form, guest: form.get('[autocomplete=name]') }
}

it('keeps the phone hint and targets only the rejected guest field, including server validation', async () => {
  const { page, form, guest, fetch } = await booking(true)
  const phone = form.get('[type=tel]')
  const note = form.get('[maxlength="300"]')
  const help = description(phone.element)
  expect(help).toContain('+54 9')
  await guest.setValue(' ')
  await phone.setValue(' ')
  await form.trigger('submit')
  await flushPromises()
  expectInvalid(guest.element, 'nombre')
  await guest.setValue('Prueba')
  await form.trigger('submit')
  await flushPromises()
  expectInvalid(phone.element, 'Ingresá tu teléfono')
  expect(fetch).toHaveBeenCalledTimes(2)
  await phone.setValue('123')
  expect(description(phone.element)).toBe(help)
  fetch.mockResolvedValueOnce(Response.json({ field: 'phone', detail: 'Número inválido.' }, { status: 422 }))
  await form.trigger('submit')
  await flushPromises()
  expectInvalid(phone.element, 'Número inválido.')
  expect(description(phone.element)).toContain(help)
  await note.setValue('Mesa adentro')
  expect(description(phone.element)).toContain('Número inválido.')
  await phone.setValue('+12025550100')
  expect(description(phone.element)).toBe(help)
  fetch.mockResolvedValueOnce(Response.json({ field: 'note', detail: 'Revisá la nota.' }, { status: 422 }))
  await form.trigger('submit')
  await flushPromises()
  expectInvalid(note.element, 'Revisá la nota')
  await page.get('input[type=number]').setValue(3)
  expect(page.find('[role=alert]').exists()).toBe(false)
  expect(page.find('[aria-invalid]').exists()).toBe(false)
})

it('does not link to absent contact fields or treat service failures as invalid bookings', async () => {
  const { page, form, guest, fetch } = await booking(false)
  await guest.setValue('Prueba')
  expect(form.find('[type=tel]').exists()).toBe(false)
  for (const status of [422, 503]) {
    fetch.mockResolvedValueOnce(Response.json({ field: 'phone', detail: 'Revisá la solicitud.' }, { status }))
    await form.trigger('submit')
    await flushPromises()
    expect(page.get('[role=alert]').text()).toContain('Revisá')
    expect(form.find('[aria-invalid], [aria-describedby]').exists()).toBe(false)
  }
  fetch.mockResolvedValueOnce(Response.json({ field: 'start_at', detail: 'Horario no disponible.' }, { status: 409 }))
  await form.trigger('submit')
  await flushPromises()
  expectInvalid(form.get('select').element, 'Horario no disponible')
  expect(JSON.parse(fetch.mock.calls.at(-1)![1].body)).not.toHaveProperty('phone')
  fetch.mockResolvedValueOnce(Response.json({ id: 'prueba', status: 'pending' }))
  await form.trigger('submit')
  await flushPromises()
  expect(page.get('[role=status]').text()).toContain('Solicitud recibida')
  expect(page.find('[role=alert]').exists()).toBe(false)
})

it('retains the barcode instructions after an invalid catalog code is corrected', async () => {
  const fetch = vi.fn().mockResolvedValueOnce(Response.json({ productos: [
    { id: 7, revision: 1, activo: true, nombre: 'Prueba', precio_centavos: 10 },
  ] }))
  vi.stubGlobal('fetch', fetch)
  const page = mount(ManageBarcodes, { attachTo: document.body, props: { entity: 1, outlet: 2, outletName: 'Centro' } })
  await flushPromises()
  await page.get('select').setValue(7)
  const code = page.get('input')
  const help = description(code.element)
  expect(help).toContain('80 caracteres')
  await code.setValue('mal escrito')
  expect(description(code.element)).toContain(page.get('[role=alert]').text())
  expect(description(code.element)).toContain(help)
  expect(code.attributes('aria-invalid')).toBe('true')
  await page.get('form').trigger('submit')
  expect(fetch).toHaveBeenCalledTimes(1)
  await code.setValue('0007')
  expect(description(code.element)).toBe(help)
  expect(code.attributes('aria-invalid')).toBeUndefined()
})

it('explains malformed and excessive tender amounts without submitting them', async () => {
  const fetch = vi.fn().mockResolvedValueOnce(Response.json({ id_cuenta: '42', registrado_centavos: 0, saldo_centavos: 1000, registros: [] }))
  vi.stubGlobal('fetch', fetch)
  const page = mount(ManualTender, { attachTo: document.body, props: {
    scope: { actor: 1, entity: 1, outlet: 2 }, table: 7, check: '42', total: 1000,
    allowed: () => true, allowFinalization: false, cartEmpty: true, formatMoney: String,
  } })
  await flushPromises()
  const amount = page.get('input')
  await page.get('select').setValue('efectivo')
  for (const [value, message] of [['0', 'mayor que cero'], ['1.2', 'coma'], ['10,01', 'supera el saldo']]) {
    await amount.setValue(value)
    expect(description(amount.element)).toContain(message)
    expect(amount.attributes('aria-invalid')).toBe('true')
    await page.get('form').trigger('submit')
  }
  expect(fetch).toHaveBeenCalledTimes(1)
  await amount.setValue('10,00')
  expect(description(amount.element)).toBeUndefined()
  expect(amount.attributes('aria-invalid')).toBeUndefined()
  expect(page.get('form button').attributes('disabled')).toBeUndefined()
})
