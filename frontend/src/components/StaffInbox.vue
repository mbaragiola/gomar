<script setup lang="ts">
import { computed, onUnmounted, ref } from 'vue'
import { download, request } from '../api'

type Member = { revoke_only: boolean, id: string, name: string, phone: string, email: string, self: boolean, linked: boolean, alias?: string }
type Item = { id: string, source: string, kind: string, mime: string, received: number }
type Inbox = { receipts: boolean, total: number, admin: boolean, review: boolean, email_ready: boolean, whatsapp_ready: boolean, members: Member[], items: Item[] }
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
  error.value = code.value = ''
  window.clearTimeout(timer)
  try {
    if (method !== 'GET') {
      const result = await request<{ code?: string }>(props.path, { method, body: JSON.stringify(body) })
      if (!active) return
      if (result.code) {
        code.value = result.code
        timer = window.setTimeout(() => { code.value = '' }, 600000)
        return
      }
    }
    data.value = await request<Inbox>(props.path, { cache: 'no-store' })
    if (!data.value.members.some(m => m.id === member.value)) member.value = me.value?.id ?? ''
    select()
  } catch (e) {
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
  if (window.confirm(revoke ? '¿Retirar los dos canales de esta persona en este local?' : '¿Guardar? Se reemplazará la dirección privada y habrá que volver a vincular WhatsApp.')) {
    void update('PUT', { member: member.value, phone: phone.value, email: email.value, revoke })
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
  <details class="card inbox" :open="open" @toggle="toggle">
    <summary>Facturas y pagos por correo y WhatsApp</summary>
    <p v-if="error" role="alert">{{ error }}</p>
    <button class="secondary" :disabled="busy" @click="update()">Actualizar bandeja</button>
    <template v-if="data">
      <p v-if="!data.email_ready">El reenvío de correos todavía no está conectado.</p>
      <p v-else-if="me?.alias">Reenviá desde {{ me.email }} a tu dirección privada de este local <code>{{ me.alias }}</code></p>
      <p v-if="!data.whatsapp_ready">WhatsApp del equipo todavía no está conectado.</p>
      <template v-else-if="me?.phone">
        <p v-if="me.linked">WhatsApp vinculado · {{ me.phone }}</p>
        <button v-else class="secondary" :disabled="busy" @click="update('POST', { action: 'pair' })">Vincular mi WhatsApp</button>
        <p v-if="code">Enviá desde {{ me.phone }} al WhatsApp del equipo en los próximos 10 minutos <code>vincular {{ code }}</code></p>
      </template>
      <p>Adjuntá la factura en PDF, JPG o PNG de hasta 4 MB. <span v-if="data.receipts">Para un comprobante de pago, empezá el asunto o la descripción con <code>[pago]</code>.</span></p>
      <form v-if="data.admin" @submit.prevent="save(false)">
        <label>Persona del equipo<select v-model="member" required :disabled="busy" @change="select">
          <option value="">Elegí una persona</option>
          <option v-for="m in data.members" :key="m.id" :value="m.id">{{ m.name }}{{ m.revoke_only ? ' (solo retirar)' : '' }}{{ m.self ? ' (vos)' : '' }}</option>
        </select></label>
        <label>Correo de origen<input v-model.trim="email" type="email" maxlength="254" :disabled="busy" /></label>
        <label>WhatsApp con código de país<input v-model.trim="phone" type="tel" placeholder="+54 9 …" :disabled="busy" /></label>
        <button class="primary" :disabled="busy || revokeOnly || !member || !(phone || email)">Guardar canales</button>
        <button type="button" class="secondary" :disabled="busy || !member" @click="save(true)">Retirar canales</button>
      </form>
      <h3>Pendientes de revisión · {{ data.total }}</h3>
      <p v-if="data.total > data.items.length">Se muestran los 100 más antiguos. Al retirar archivos aparecen los siguientes.</p>
      <p>Verificá el origen y los importes. Los archivos se retiran a los 7 días. La revisión no registra compras ni pagos.</p>
      <div v-for="item in data.items" :key="item.id" class="entry">
        <span>{{ item.kind === 'invoice' ? 'Factura' : 'Comprobante de pago' }} · {{ item.source === 'email' ? 'Correo sin verificar' : 'WhatsApp' }} · {{ new Date(item.received * 1000).toLocaleString('es-AR') }}</span>
        <button class="secondary" @click="getFile(item)">Descargar</button>
        <button v-if="data.review" class="secondary" :disabled="busy" @click="review(item.id)">Marcar revisado y retirar</button>
      </div>
    </template>
  </details>
</template>

<style scoped>
.inbox { padding: 1rem; overflow-wrap: anywhere; }
summary { font-weight: 700; cursor: pointer; margin-bottom: 1rem; }
form, .entry { display: flex; flex-wrap: wrap; gap: .75rem; align-items: end; margin-block: 1rem; }
label { display: grid; min-width: 0; flex: 1 1 13rem; gap: .35rem; }
select, input { width: 100%; min-width: 0; }
code { user-select: all; }
</style>
