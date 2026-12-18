<script setup lang="ts">
import { vReturnFocus } from '../returnFocus'
import { onMounted, onUnmounted, ref } from 'vue'
import { ApiError, request } from '../api'

type Entry = {
  id: string, suffix: string, requested: number, assigned: string, mine: boolean,
  answered: number, closed: number, closed_by: string, revision: number
}
const props = defineProps<{ path: string }>()
type Page = { items: Entry[], total: number, offset: number, waiting: number, waiting_ids: string[] }
const page = ref<Page>()
const notice = ref('')
const paused = ref(false)
const busy = ref(false)
const now = ref(Date.now())
let poll: AbortController | undefined
let seen = new Set<string>()
let timer: number

function startPolling() {
  timer = window.setInterval(() => {
    if (!document.hidden && !busy.value && !poll) {
      poll = new AbortController()
      void refresh({ signal: poll.signal })
    }
  }, 30000)
}

function stopPolling() {
  window.clearInterval(timer)
  poll?.abort()
  poll = undefined
}

function togglePolling() {
  paused.value = !paused.value
  if (paused.value) stopPolling()
  else startPolling()
}

onMounted(() => {
  void refresh()
  startPolling()
})
onUnmounted(stopPolling)

type RefreshOptions = { offset?: number, entry?: Entry, action?: string, signal?: AbortSignal }

async function refresh({ offset = page.value?.offset ?? 0, entry, action, signal }: RefreshOptions = {}) {
  if (busy.value) return
  if (!signal) {
    // A late poll must never overwrite an action or a different page.
    poll?.abort()
    poll = undefined
    busy.value = true
    notice.value = ''
  }
  try {
    const result = await request<Page>(props.path + '/staff-requests?offset=' + offset, entry
      ? { method: 'POST', body: JSON.stringify({ id: entry.id, revision: entry.revision, action }) }
      : { cache: 'no-store', signal })
    if (signal?.aborted) return
    page.value = result
    now.value = Date.now()
    const pending = result.waiting_ids.filter(id => !seen.has(id))
    notice.value = pending.length ? 'Nuevos pedidos de atención · ' + pending.length : ''
    if (action && !pending.length) notice.value = 'Pedido actualizado.'
    seen = new Set(result.waiting_ids)
  } catch (error) {
    if (signal?.aborted) return
    if (!signal || (error instanceof ApiError && [401, 403, 404].includes(error.status))) page.value = undefined
    notice.value = 'No se pudo actualizar la lista. Revisá los chats y volvé a intentar.'
  } finally {
    if (!signal) busy.value = false
    else if (poll?.signal === signal) poll = undefined
  }
}

function requestLabel(entry: Entry, index: number) {
  const position = (page.value?.offset ?? 0) + index + 1
  const suffix = entry.suffix ? 'terminación ' + entry.suffix : 'sin terminación'
  return `pedido ${position} · ${suffix} · ${new Date(entry.requested * 1000).toLocaleString('es-AR')}`
}

function minutes(seconds: number) {
  return Math.max(0, Math.floor(seconds / 60)) + ' min'
}
</script>

<template>
  <section v-return-focus="busy" aria-label="Atención por WhatsApp">
    <h3>Necesitan respuesta · {{ page?.waiting ?? "…" }}</h3>
    <div role="status">{{ busy ? 'Actualizando pedidos…' : notice }}</div>
    <button data-focus-next type="button" class="secondary" :disabled="busy" @click="refresh()">Actualizar pedidos</button>
    <button type="button" class="secondary" @click="togglePolling">
      {{ paused ? 'Reanudar actualización automática' : 'Pausar actualización automática' }}
    </button>
    <p>{{ paused ? 'Actualización automática pausada.' : 'La lista se actualiza cada 30 segundos.' }}</p>
    <p v-if="page?.items.length">Buscá la hora y la terminación en WhatsApp Business. Verificá el chat antes de responder. Cerrar el pedido no reactiva el bot.</p>
    <div v-if="page && page.total > 100">
      <button type="button" class="secondary" :disabled="busy || !page.offset" @click="refresh({ offset: page.offset - 100 })">Anteriores</button>
      {{ page.offset + 1 }}–{{ page.offset + page.items.length }} de {{ page.total }}
      <button type="button" class="secondary" :disabled="busy || page.offset + page.items.length >= page.total" @click="refresh({ offset: page.offset + 100 })">Siguientes</button>
    </div>
    <article v-for="(r, index) in page?.items" :key="r.id" data-focus-group>
      <strong>{{ new Date(r.requested * 1000).toLocaleString('es-AR') }} · {{ r.closed ? 'Cerrado' : r.answered ? 'Equipo respondiendo' : 'En espera' }}</strong>
      <p v-if="r.answered">Primera respuesta del equipo · {{ minutes(r.answered - r.requested) }}</p>
      <p v-if="r.closed">{{ r.closed_by ? 'Cerró ' + r.closed_by : 'El cliente volvió al bot' }}</p>
      <template v-else>
        <p>Terminación · {{ r.suffix || 'Sin datos' }} · {{ r.assigned || 'Sin asignar' }} <span v-if="!r.answered">· Espera {{ minutes(now / 1000 - r.requested) }}</span></p>
        <button v-if="!r.assigned" data-focus-next type="button" :disabled="busy" :aria-label="`Me ocupo · ${requestLabel(r, index)}`" @click="refresh({ entry: r, action: 'claim' })">Me ocupo</button>
        <button v-else data-focus-next type="button" class="secondary" :disabled="busy" :aria-label="`Dejar para otro turno · ${requestLabel(r, index)}`" @click="refresh({ entry: r, action: 'release' })">Dejar para otro turno</button>
        <button v-if="r.mine" type="button" :disabled="busy" :aria-label="`Cerrar pedido · ${requestLabel(r, index)}`" @click="refresh({ entry: r, action: 'close' })">Cerrar pedido</button>
      </template>
    </article>
  </section>
</template>

<style scoped>
article { padding-block: 1rem; border-top: 1px solid currentColor; overflow-wrap: anywhere; }
button { margin: .25rem; }
</style>
