<script setup lang="ts">
import { vReturnFocus } from '../returnFocus'
import { computed, onMounted, ref } from 'vue'
import { ApiError, request } from '../api'

type Budget = {
  enabled: boolean; priced: boolean; exhausted: boolean; cents: number
  nanos: number; pending: number; reset: number; revision: number
}
const props = defineProps<{ path: string }>()
const state = ref<Budget>()
const amount = ref(0)
const cents = computed(() => Math.round(amount.value * 100))
const busy = ref(false)
const review = ref(false)
const notice = ref('')
const error = ref('')
async function sync(approve = false) {
  busy.value = true
  notice.value = approve ? 'Guardando límite…' : 'Cargando consumo…'
  error.value = ''
  try {
    state.value = await request<Budget>(props.path + '/ai-budget', approve
      ? { method: 'PUT', body: JSON.stringify({ cents: cents.value, revision: state.value?.revision, approve }) }
      : { cache: 'no-store' })
    amount.value = state.value.cents / 100
    review.value = false
    notice.value = approve ? 'Límite guardado.' : 'Consumo actualizado.'
  } catch (err) {
    notice.value = ''
    error.value = err instanceof ApiError ? err.message : 'No se pudo actualizar el límite de IA.'
  } finally {
    busy.value = false
  }
}
onMounted(() => sync())
</script>

<template>
  <section v-return-focus="busy" aria-label="Consumo de IA">
    <h3>Consumo de IA del local</h3>
    <div role="status">{{ notice }}</div>
    <template v-if="state">
      <p v-if="!state.enabled">IA desactivada</p>
      <p v-else-if="!state.priced">IA en pausa. Pedile al equipo técnico que revise las tarifas.</p>
      <p v-else-if="state.exhausted" role="alert">Alcanzaste el límite de IA. Las reservas, la carta y la atención del equipo siguen disponibles.</p>
      <p v-else>IA disponible · Hasta 12 consultas por chat al mes</p>
      <p>Consumo estimado USD {{ (state.nanos / 1e9).toFixed(6) }} de USD {{ (state.cents / 100).toFixed(2) }}.
        Se renueva el {{ new Date(state.reset * 1000).toLocaleDateString('es-AR', { timeZone: 'America/Argentina/Buenos_Aires' }) }}.</p>
      <p v-if="state.pending">Consultas sin liquidar · {{ state.pending }}. Reservamos el costo máximo.</p>
      <p>Este límite local no incluye los cargos de WhatsApp. El importe final figura en la factura del proveedor de IA. Cambiar el límite no compra crédito.</p>
      <form @submit.prevent="review = true">
        <label>Límite mensual en USD
          <input v-model.number="amount" data-focus-next :disabled="busy || review" type="number" min="0" max="1000000" step="0.01" required>
        </label>
        <button v-if="!review" :disabled="busy || cents === state.cents">Revisar límite</button>
        <template v-else>
          <p data-focus-next tabindex="-1">Autorizás un límite mensual de USD {{ (cents / 100).toFixed(2) }} para este local.</p>
          <button type="button" :disabled="busy" @click="sync(true)">Aprobar límite</button>
          <button type="button" class="secondary" @click="review = false">Editar límite</button>
        </template>
      </form>
    </template>
    <p v-if="error" role="alert">{{ error }}</p>
    <button type="button" class="secondary" :disabled="busy" @click="sync()">Actualizar consumo</button>
  </section>
</template>

<style scoped>
input, button { margin: .5rem .5rem .5rem 0; }
input { display: block; max-width: 100%; }
</style>
