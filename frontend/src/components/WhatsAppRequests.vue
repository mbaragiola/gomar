<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { request } from '../api'

type Entry = {
  id: string, suffix: string, requested: number, assigned: string, mine: boolean,
  answered: number, closed: number, closed_by: string, revision: number
}
const props = defineProps<{ path: string }>()
type Page = { items: Entry[], total: number, offset: number, waiting: number, waiting_ids: string[] }
const page = ref<Page>()
const error = ref('')
const busy = ref(false)
const now = ref(Date.now())
const alert = ref('')
let seen = new Set<string>()
let timer: number
onMounted(() => {
  void refresh()
  timer = window.setInterval(() => { if (!document.hidden) void refresh() }, 30000)
})
onUnmounted(() => window.clearInterval(timer))

async function refresh(offset = page.value?.offset ?? 0, entry?: Entry, action?: string) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    page.value = await request<Page>(props.path + '/staff-requests?offset=' + offset, entry
      ? { method: 'POST', body: JSON.stringify({ id: entry.id, revision: entry.revision, action }) }
      : { cache: 'no-store' })
    now.value = Date.now()
    const pending = page.value.waiting_ids.filter(id => !seen.has(id))
    alert.value = pending.length ? 'Nuevos pedidos de atención · ' + pending.length : ''
    seen = new Set(page.value.waiting_ids)
  } catch {
    page.value = undefined
    alert.value = ''
    error.value = 'No se pudo actualizar la lista. Revisá los chats y volvé a intentar.'
  } finally { busy.value = false }
}

function minutes(seconds: number) {
  return Math.max(0, Math.floor(seconds / 60)) + ' min'
}
</script>

<template>
  <section aria-label="Atención por WhatsApp">
    <h3>Necesitan respuesta · {{ page?.waiting ?? "…" }}</h3>
    <p v-if="alert" role="alert">{{ alert }}</p>
    <p v-if="error" role="alert">{{ error }}</p>
    <button type="button" class="secondary" :disabled="busy" @click="refresh()">Actualizar pedidos</button>
    <p v-if="page?.items.length">Buscá la hora y la terminación en WhatsApp Business. Verificá el chat antes de responder. Cerrar el pedido no reactiva el bot.</p>
    <div v-if="page && page.total > 100">
      <button type="button" class="secondary" :disabled="busy || !page.offset" @click="refresh(page.offset - 100)">Anteriores</button>
      {{ page.offset + 1 }}–{{ page.offset + page.items.length }} de {{ page.total }}
      <button type="button" class="secondary" :disabled="busy || page.offset + page.items.length >= page.total" @click="refresh(page.offset + 100)">Siguientes</button>
    </div>
    <article v-for="r in page?.items" :key="r.id">
      <strong>{{ new Date(r.requested * 1000).toLocaleString('es-AR') }} · {{ r.closed ? 'Cerrado' : r.answered ? 'Equipo respondiendo' : 'En espera' }}</strong>
      <p v-if="r.answered">Primera respuesta del equipo · {{ minutes(r.answered - r.requested) }}</p>
      <p v-if="r.closed">{{ r.closed_by ? 'Cerró ' + r.closed_by : 'El cliente volvió al bot' }}</p>
      <template v-else>
        <p>Terminación · {{ r.suffix || 'Sin datos' }} · {{ r.assigned || 'Sin asignar' }} <span v-if="!r.answered">· Espera {{ minutes(now / 1000 - r.requested) }}</span></p>
        <button v-if="!r.assigned" type="button" :disabled="busy" @click="refresh(page?.offset, r, 'claim')">Me ocupo</button>
        <button v-else type="button" class="secondary" :disabled="busy" @click="refresh(page?.offset, r, 'release')">Dejar para otro turno</button>
        <button v-if="r.mine" type="button" :disabled="busy" @click="refresh(page?.offset, r, 'close')">Cerrar pedido</button>
      </template>
    </article>
  </section>
</template>

<style scoped>
article { padding-block: 1rem; border-top: 1px solid currentColor; overflow-wrap: anywhere; }
button { margin: .25rem; }
</style>
