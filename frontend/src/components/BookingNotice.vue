<script setup lang="ts">
import { vReturnFocus } from '../returnFocus'
import { computed, ref } from 'vue'
import { request } from '../api'

const props = defineProps<{ path: string, booking: string }>()
const preview = ref<{ text: string; status: string; review: string }>()
const action = computed(() => preview.value ? 'Actualizar aviso' : 'Avisar al cliente')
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
  <div v-return-focus="busy" role="group" :aria-label="`Aviso por WhatsApp · ${booking}`">
    <button data-focus-next type="button" :disabled="busy" :aria-label="`${action} · ${booking}`" @click="review()">{{ action }}</button>
    <p v-if="problem" role="alert">Revisá la reserva y el chat antes de volver a intentar.</p>
    <div role="status">{{ busy ? 'Actualizando aviso…' : preview?.status }}</div>
    <template v-if="preview">
      <p>{{ preview.text }}</p>
      <button v-if="!preview.status && preview.review" type="button" :disabled="busy" :aria-label="`Aprobar y enviar por WhatsApp · ${booking}`" @click="review(preview?.review)">Aprobar y enviar por WhatsApp</button>
    </template>
  </div>
</template>
