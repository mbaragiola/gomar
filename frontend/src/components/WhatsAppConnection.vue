<script setup lang="ts">
import { vReturnFocus } from '../returnFocus'
import { ref, onMounted } from 'vue'
import { ApiError, request } from '../api'

const labels = {
  review: 'Ya vinculé el teléfono', cancel: 'Cancelar este paso', test: 'Preparar prueba',
  active: 'Aprobar y activar', pause: 'Pausar asistente',
}
type View = {
  state: string; next: string; checked: number; code: string
  action: keyof typeof labels | ''; test: boolean
}
const props = defineProps<{ path: string }>()
const state = ref<View>()
const busy = ref(false)
const error = ref('')
async function sync(change = false) {
  busy.value = true
  error.value = ''
  try {
    state.value = await request<View>(props.path + '/connection', change
      ? { method: 'PUT', body: JSON.stringify({ action: state.value?.action, code: state.value?.code }) }
      : { cache: 'no-store' })
  } catch (err) {
    error.value = err instanceof ApiError ? err.message : 'No se pudo revisar la conexión.'
  } finally {
    busy.value = false
  }
}
onMounted(() => sync())
</script>

<template>
  <section v-return-focus="busy" aria-label="Conexión de WhatsApp">
    <h3>Conexión de WhatsApp</h3>
    <div role="status">
      <span v-if="busy">Revisando conexión…</span>
      <strong v-else-if="state">{{ state.state }}</strong>
    </div>
    <template v-if="state">
      <p v-if="state.test">Número de prueba · No recibe consultas reales.</p>
      <p>{{ state.next }}</p>
      <p v-if="state.action === 'review'">Pedile a soporte que confirme si tu número admite la coexistencia. En el registro oficial de Meta, elegí usar tu WhatsApp Business actual y seguí los pasos en el teléfono. Conservá el registro y omití la importación del historial. Si cancelaste, retomá con soporte.</p>
      <p v-if="state.code">Código privado · <code>{{ state.code }}</code></p>
      <p>Podés seguir atendiendo desde el teléfono aunque pauses el asistente.</p>
      <p>Última verificación · {{ state.checked ? new Date(state.checked * 1000).toLocaleString('es-AR') : 'Sin verificar' }}</p>
      <button v-if="state.action" type="button" :disabled="busy" @click="sync(true)">{{ labels[state.action] }}</button>
    </template>
    <button data-focus-next type="button" class="secondary" :disabled="busy" @click="sync()">Revisar conexión</button>
    <p v-if="error" role="alert">{{ error }}</p>
  </section>
</template>

<style scoped>
section { border-left: .25rem solid currentColor; padding: 0 1rem; margin: 1rem 0; }
button { margin: .4rem .4rem .4rem 0; }
</style>
