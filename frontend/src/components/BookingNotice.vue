<script setup lang="ts">
import { vReturnFocus } from '../returnFocus'
import { ref } from 'vue'
import { request } from '../api'

const props = defineProps<{ path: string }>()
const preview = ref<{ text: string; status: string; review: string }>()
const busy = ref(false)
const problem = ref(false)

async function review(token?: string) {
  if (busy.value) return
  busy.value = true
  problem.value = false
  preview.value = undefined
  try {
    if (token) await request(props.path, { method: 'POST', body: JSON.stringify({ review: token }) })
    preview.value = await request(props.path)
  } catch {
    problem.value = true
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div v-return-focus="busy" role="group" aria-label="Aviso por WhatsApp">
    <button data-focus-next type="button" :disabled="busy" @click="review()">{{ preview ? 'Actualizar aviso' : 'Avisar al cliente' }}</button>
    <p v-if="problem" role="alert">Revisá la reserva y el chat antes de volver a intentar.</p>
    <div role="status">{{ busy ? 'Actualizando aviso…' : preview?.status }}</div>
    <template v-if="preview">
      <p>{{ preview.text }}</p>
      <button v-if="!preview.status && preview.review" type="button" :disabled="busy" @click="review(preview?.review)">Aprobar y enviar por WhatsApp</button>
    </template>
  </div>
</template>
