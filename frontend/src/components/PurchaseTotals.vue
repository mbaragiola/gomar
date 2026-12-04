<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { request } from '../api'
import { localDate, money } from '../format'

type Totals = { cantidad: number; totales: { moneda: string; cantidad: number; total: string }[] }
type Range = { from: string; to: string }

const props = defineProps<{ entity: number | null; outlet: number | null; allTime: Totals }>()
const from = ref('')
const to = ref('')
const applied = ref<Range>()
let requested: Range | undefined
const filtered = ref<Totals>()
const busy = ref(false)
const error = ref('')
const shown = computed(() => filtered.value ?? props.allTime)
let pending: AbortController | undefined

function clear() {
  pending?.abort()
  pending = undefined
  requested = undefined
  from.value = to.value = error.value = ''
  applied.value = filtered.value = undefined
  busy.value = false
}

async function load(range: Range) {
  if (!props.entity || !props.outlet) return
  requested = range
  pending?.abort()
  const controller = new AbortController()
  pending = controller
  busy.value = true
  error.value = ''
  const query = new URLSearchParams({ outlet_id: String(props.outlet), ...range })
  try {
    const result = await request<Totals>(`/entities/${props.entity}/totals?${query}`, {
      cache: 'no-store', signal: controller.signal,
    })
    if (pending !== controller || controller.signal.aborted) return
    filtered.value = result
    applied.value = range
  } catch {
    if (pending === controller && !controller.signal.aborted) {
      requested = applied.value
      error.value = 'No se pudo calcular el total. Revisá las fechas y elegí un período de hasta 366 días.'
    }
  } finally {
    if (pending === controller) {
      pending = undefined
      busy.value = false
    }
  }
}

function filter() {
  if (!from.value || !to.value || from.value > to.value) {
    error.value = 'Indicá una fecha de inicio y fin, en ese orden.'
    return
  }
  void load({ from: from.value, to: to.value })
}

watch(() => [props.entity, props.outlet], clear)
watch(() => props.allTime, () => {
  if (requested) void load(requested)
})
onBeforeUnmount(() => pending?.abort())
</script>

<template>
  <section class="staff-totals" aria-label="Totales de comprobantes de compras">
    <form v-if="outlet" class="card" @submit.prevent="filter">
      <fieldset>
        <legend>Filtrar totales por fecha de emisión</legend>
        <label>Desde <input v-model="from" type="date" required /></label>
        <label>Hasta <input v-model="to" type="date" required /></label>
        <button type="submit" :disabled="busy">Ver totales</button>
        <button v-if="from || to || applied" type="button" @click="clear">Ver todo</button>
      </fieldset>
      <p>Las fechas incluyen inicio y fin. El período no incluye comprobantes sin fecha.</p>
    </form>
    <p v-if="busy" role="status">Calculando totales…</p>
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-if="applied">Emitidos del {{ localDate(applied.from) }} al {{ localDate(applied.to) }}.</p>
    <p>Incluye borradores y comprobantes revisados. No son pagos.</p>
    <div class="summary-grid">
      <article class="metric card"><span>{{ applied ? 'Comprobantes del período' : 'Todos los comprobantes' }}</span><strong>{{ shown.cantidad }}</strong></article>
      <article v-for="row in shown.totales" :key="row.moneda" class="metric card">
        <span>Total {{ row.moneda }}</span><strong>{{ money(row.total, row.moneda) }}</strong>
      </article>
    </div>
  </section>
</template>
