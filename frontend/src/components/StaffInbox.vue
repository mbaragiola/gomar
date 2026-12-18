<script setup lang="ts">
import { vReturnFocus } from '../returnFocus'
import { computed, onUnmounted, ref } from 'vue'
import { download, request } from '../api'

type Member = { suspended: boolean, revoke_only: boolean, id: string, name: string, phone: string, email: string, self: boolean, linked: boolean, alias?: string }
type Item = { duplicate: boolean, conflict: boolean, id: string, source: string, kind: string, mime: string, received: number }
type Inbox = { blocked: number, receipts: boolean, total: number, admin: boolean, review: boolean, email_ready: boolean, whatsapp_ready: boolean, members: Member[], items: Item[] }
const props = defineProps<{ path: string, open: boolean }>()
const data = ref<Inbox>()
const me = computed(() => data.value?.members.find(m => m.self))
const member = ref('')
const revokeOnly = computed(() => data.value?.members.find(m => m.id === member.value)?.revoke_only)
const email = ref('')
const phone = ref('')
const code = ref('')
const error = ref('')
const busy = ref(false)
const status = ref('')
const selected = computed(() => data.value?.members.find(m => m.id === member.value))
const reading = ref<{ id: string, fields: Record<string, string> }>()
function description(item: Item) {
  const kind = item.kind === 'invoice' ? 'Factura' : 'Comprobante de pago'
  const source = item.source === 'email' ? 'Correo sin verificar' : 'WhatsApp'
  return `${kind} · ${source} · ${new Date(item.received * 1000).toLocaleString('es-AR')}`
}

async function read(item: Item) {
  busy.value = true
  error.value = ''
  reading.value = undefined
  status.value = 'Leyendo datos del archivo…'
  try {
    const fields = await request<Record<string, string> | null>(`${props.path}/${item.id}?suggestions=1`, { cache: 'no-store' })
    if (!active) return
    reading.value = { id: item.id, fields: fields ?? {} }
    status.value = fields && Object.keys(fields).length ? 'Lectura lista. Compará los datos con el original.' : 'Sin datos reconocidos. Revisá el original.'
  } catch {
    status.value = ''
    error.value = 'No se pudo leer el archivo.'
  } finally { busy.value = false }
}
let active = true
let timer: number | undefined
onUnmounted(() => { active = false; window.clearTimeout(timer) })

function select() {
  const person = data.value?.members.find(m => m.id === member.value)
  email.value = person?.email ?? ''
  phone.value = person?.phone ?? ''
}

async function update(method = 'GET', body?: object) {
  if (busy.value) return
  busy.value = true
  status.value = method === 'GET' ? 'Cargando bandeja…' : 'Guardando cambios…'
  reading.value = undefined
  error.value = code.value = ''
  window.clearTimeout(timer)
  try {
    if (method !== 'GET') {
      const result = await request<{ code?: string }>(props.path, { method, body: JSON.stringify(body) })
      if (!active) return
      if (result.code) {
        code.value = result.code
        status.value = 'Código de vinculación listo.'
        timer = window.setTimeout(() => {
          code.value = ''
          status.value = 'El código de vinculación venció.'
        }, 600000)
        return
      }
    }
    data.value = await request<Inbox>(props.path, { cache: 'no-store' })
    if (!data.value.members.some(m => m.id === member.value)) member.value = me.value?.id ?? ''
    select()
    status.value = method === 'PUT' ? 'Canales actualizados.' : method === 'POST' && body && 'action' in body && body.action === 'review'
      ? 'Archivo revisado y retirado.' : 'Bandeja actualizada.'
  } catch (e) {
    status.value = ''
    data.value = undefined
    error.value = e instanceof Error ? e.message : 'No se pudo abrir la bandeja.'
  } finally {
    busy.value = false
  }
}

function toggle(event: Event) {
  if ((event.target as HTMLDetailsElement).open) void update()
  else code.value = ''
}
function save(revoke: boolean) {
  if (window.confirm(revoke ? '¿Retirar los dos canales de esta persona en este local?' : '¿Verificaste la identidad, el local y los datos con esta persona? Al confirmar se reemplazará la dirección privada y habrá que volver a vincular WhatsApp.')) {
    void update('PUT', { member: member.value, phone: phone.value, email: email.value, verified: true, revoke })
  }
}
function review(id: string) {
  if (window.confirm('¿Marcar como revisado y eliminar el archivo de la bandeja? Guardá antes una copia si la necesitás.')) void update('POST', { action: 'review', id })
}
async function getFile(item: Item) {
  try {
    await download(`${props.path}/${item.id}`, `comprobante-${item.id}.${item.mime.split('/')[1]}`, () => active)
  } catch { error.value = 'No se pudo descargar el archivo.' }
}
</script>

<template>
  <details v-return-focus="busy" class="card inbox" :open="open" @toggle="toggle">
    <summary>Facturas y pagos por correo y WhatsApp</summary>
    <div role="status">{{ status }}</div>
    <p v-if="error" role="alert">{{ error }}</p>
    <button data-focus-next class="secondary" :disabled="busy" @click="update()">Actualizar bandeja</button>
    <template v-if="data">
      <p v-if="me?.suspended">Tus canales están suspendidos.</p>
      <p v-else-if="!data.email_ready">El reenvío de correos todavía no está conectado.</p>
      <p v-else-if="me?.alias">Reenviá desde {{ me.email }} a tu dirección privada de este local <code>{{ me.alias }}</code></p>
      <p v-if="!data.whatsapp_ready">WhatsApp del equipo todavía no está conectado.</p>
      <template v-else-if="me?.phone && !me.suspended">
        <p v-if="me.linked">WhatsApp vinculado · {{ me.phone }}</p>
        <button v-else class="secondary" :disabled="busy" @click="update('POST', { action: 'pair' })">Vincular mi WhatsApp</button>
        <p v-if="code">Enviá desde {{ me.phone }} al WhatsApp del equipo en los próximos 10 minutos <code>vincular {{ code }}</code></p>
      </template>
      <p>Adjuntá la factura en PDF, JPG o PNG de hasta 4 MB. <span v-if="data.receipts">Para un comprobante de pago, empezá el asunto o la descripción con <code>[pago]</code>.</span></p>
      <p v-if="data.blocked">Último envío en cuarentena · {{ new Date(data.blocked * 1000).toLocaleString('es-AR') }}. No guardamos el archivo. Verificá los canales antes de pedir otro envío.</p>
      <form v-if="data.admin" data-focus-group @submit.prevent="save(false)">
        <label>Persona del equipo<select v-model="member" data-focus-next required :disabled="busy" @change="select">
          <option value="">Elegí una persona</option>
          <option v-for="m in data.members" :key="m.id" :value="m.id">{{ m.name }}{{ m.revoke_only ? ' (solo retirar)' : '' }}{{ m.self ? ' (vos)' : '' }}</option>
        </select></label>
        <label>Correo de origen<input v-model.trim="email" type="email" maxlength="254" :disabled="busy" /></label>
        <label>WhatsApp con código de país<input v-model.trim="phone" type="tel" placeholder="+54 9 …" :disabled="busy" /></label>
        <button class="primary" :disabled="busy || revokeOnly || !member || !(phone || email)">{{ selected?.suspended ? 'Verificar y reactivar' : 'Guardar canales' }}</button>
        <button v-if="selected && !selected.suspended && (selected.email || selected.phone)" type="button" class="secondary" :disabled="busy" @click="update('PUT', { member, suspend: true })">Suspender canales</button>
        <button type="button" class="secondary" :disabled="busy || !member" @click="save(true)">Retirar canales</button>
      </form>
      <section data-focus-group>
        <h2 data-focus-next tabindex="-1">Pendientes de revisión · {{ data.total }}</h2>
        <p v-if="data.total > data.items.length">Se muestran los 100 más antiguos. Al retirar archivos aparecen los siguientes.</p>
        <p>Verificá el origen y los importes. Los archivos se retiran a los 7 días. La revisión no registra compras ni pagos.</p>
        <ul v-if="data.items.length" aria-label="Archivos pendientes de revisión">
          <li v-for="(item, index) in data.items" :key="item.id" class="entry">
            <span>{{ description(item) }}</span>
            <strong v-if="item.conflict">Duplicado con conflicto entre factura y pago. Verificá el tipo.</strong>
            <span v-else-if="item.duplicate">Archivo duplicado</span>
            <button class="secondary" :disabled="busy" :aria-label="`Leer datos · archivo ${index + 1} · ${description(item)}`" @click="read(item)">Leer datos</button>
            <div v-if="reading?.id === item.id">
              <p>Primera página · {{ Object.keys(reading.fields).length ? 'Confianza baja. Compará los datos con el original.' : 'Sin datos reconocidos. Revisá el original.' }}</p>
              <p>Proveedor sugerido · {{ reading.fields.proveedor || 'Sin identificar' }}</p>
              <p>Fecha · {{ reading.fields.fecha || 'Sin identificar' }} · Vencimiento · {{ reading.fields.vencimiento || 'Sin identificar' }}</p>
              <p>Total · {{ reading.fields.total || 'Sin identificar' }} · Impuestos · {{ reading.fields.impuestos || 'Sin identificar' }}</p>
            </div>
            <button class="secondary" :aria-label="`Descargar · archivo ${index + 1} · ${description(item)}`" @click="getFile(item)">Descargar</button>
            <button v-if="data.review" class="secondary" :disabled="busy" :aria-label="`Marcar revisado y retirar · archivo ${index + 1} · ${description(item)}`" @click="review(item.id)">Marcar revisado y retirar</button>
          </li>
        </ul>
      </section>
    </template>
  </details>
</template>

<style scoped>
.inbox { padding: 1rem; overflow-wrap: anywhere; }
summary { font-weight: 700; cursor: pointer; margin-bottom: 1rem; }
ul { padding: 0; }
form, .entry { display: flex; flex-wrap: wrap; gap: .75rem; align-items: end; margin-block: 1rem; }
label { display: grid; min-width: 0; flex: 1 1 13rem; gap: .35rem; }
select, input { width: 100%; min-width: 0; }
code { user-select: all; }
</style>
