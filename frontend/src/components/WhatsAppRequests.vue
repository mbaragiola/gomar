<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { request } from '../api'

type Entry = {
  id: string, suffix: string, requested: number, assigned: string, mine: boolean,
  answered: number, closed: number, closed_by: string, revision: number
}
const props = defineProps<{ path: string }>()
const rows = ref<Entry[]>([])
const error = ref('')
const busy = ref(false)
const now = ref(Date.now())
const waiting = computed(() => rows.value.filter(r => !r.closed && !r.answered))
const alert = ref('')
const seen = new Set<string>()
let timer: number
onMounted(() => {
  void refresh()
  timer = window.setInterval(() => { if (!document.hidden) void refresh() }, 30000)
})
onUnmounted(() => window.clearInterval(timer))

async function refresh(entry?: Entry, action?: string) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    rows.value = await request<Entry[]>(props.path + '/staff-requests', entry
      ? { method: 'POST', body: JSON.stringify({ id: entry.id, revision: entry.revision, action }) }
      : { cache: 'no-store' })
    now.value = Date.now()
    const pending = waiting.value.filter(r => !seen.has(r.id))
    alert.value = pending.length ? 'Nuevos pedidos de atención · ' + pending.length : ''
    pending.forEach(r => seen.add(r.id))
  } catch {
    rows.value = []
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
    <h3>Necesitan respuesta · {{ waiting.length }}</h3>
    <p v-if="alert" role="alert">{{ alert }}</p>
    <p v-if="error" role="alert">{{ error }}</p>
    <button type="button" class="secondary" :disabled="busy" @click="refresh()">Actualizar pedidos</button>
    <p v-if="rows.length">Buscá la hora y la terminación en WhatsApp Business. Verificá el chat antes de responder. Cerrar el pedido no reactiva el bot.</p>
    <article v-for="r in rows" :key="r.id">
      <strong>{{ new Date(r.requested * 1000).toLocaleString('es-AR') }} · {{ r.closed ? 'Cerrado' : r.answered ? 'Equipo respondiendo' : 'En espera' }}</strong>
      <p v-if="r.answered">Primera respuesta del equipo · {{ minutes(r.answered - r.requested) }}</p>
      <p v-if="r.closed">{{ r.closed_by ? 'Cerró ' + r.closed_by : 'El cliente volvió al bot' }}</p>
      <template v-else>
        <p>Terminación · {{ r.suffix || 'Sin datos' }} · {{ r.assigned || 'Sin asignar' }} <span v-if="!r.answered">· Espera {{ minutes(now / 1000 - r.requested) }}</span></p>
        <button v-if="!r.assigned" type="button" :disabled="busy" @click="refresh(r, 'claim')">Me ocupo</button>
        <button v-else type="button" class="secondary" :disabled="busy" @click="refresh(r, 'release')">Dejar para otro turno</button>
        <button v-if="r.mine" type="button" :disabled="busy" @click="refresh(r, 'close')">Cerrar pedido</button>
      </template>
    </article>
  </section>
</template>

<style scoped>
article { padding-block: 1rem; border-top: 1px solid currentColor; overflow-wrap: anywhere; }
button { margin: .25rem; }
</style>
