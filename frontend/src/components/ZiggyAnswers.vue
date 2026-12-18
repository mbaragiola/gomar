<script setup lang="ts">
import { vReturnFocus } from '../returnFocus'
import { computed, ref } from 'vue'
import { ApiError, request } from '../api'

const questions = {
  hours: '¿Cuándo abren?',
  address: '¿Dónde están?',
  seating: '¿Cómo son las mesas?',
  vegan: '¿Hay opciones veganas?',
  vegetarian: '¿Hay opciones vegetarianas?',
}
type Field = keyof typeof questions
type Facts = Record<Field, string>
type Review = {
  revision: number; facts: Facts; previous?: Facts; menu: string
  reviewed: number; author: string; configured: boolean; changed: boolean
}
const props = defineProps<{ path: string }>()
const current = ref<Review>()
const draft = ref<Facts>()
const question = ref<Field | 'allergy'>('hours')
const answer = computed(() => question.value === 'allergy' ? '' : draft.value?.[question.value])
const busy = ref(false)
const review = ref(false)
const notice = ref('')
const error = ref('')

async function sync(publish = false) {
  busy.value = true
  notice.value = publish ? 'Publicando respuestas…' : 'Cargando respuestas…'
  error.value = ''
  const snapshot = current.value
  try {
    const result = await request<Review>(props.path + '/ziggy-answers', publish && snapshot
      ? { method: 'PUT', body: JSON.stringify({ revision: snapshot.revision, menu: snapshot.menu, facts: draft.value, approve: true }) }
      : { cache: 'no-store' })
    current.value = result
    draft.value = { ...result.facts }
    review.value = false
    notice.value = publish ? 'Respuestas publicadas.' : 'Respuestas cargadas.'
  } catch (err) {
    notice.value = ''
    error.value = err instanceof ApiError ? err.message : 'No se pudieron actualizar las respuestas.'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section v-return-focus="busy" aria-label="Respuestas de Ziggy">
    <h3>Respuestas de Ziggy</h3>
    <div role="status">{{ notice }}</div>
    <button v-if="!current" type="button" :disabled="busy" @click="sync()">Revisar respuestas</button>
    <template v-if="current && draft">
      <p v-if="current.revision">Versión {{ current.revision }} · Revisó {{ current.author }} el {{ new Date(current.reviewed * 1000).toLocaleString('es-AR') }}</p>
      <p v-else>Perfil inicial del servicio · Sin revisión del local</p>
      <p v-if="!current.configured">Ziggy está desactivado. Publicar no lo activa.</p>
      <p v-if="current.changed" role="alert">{{ current.revision ? "Cambió la carta." : "Falta revisar la carta." }} Hasta que revises y publiques, el equipo responde las consultas sobre el menú.</p>
      <p>Si cambiaste la carta, volvé a cargar. Revisá cada dato con la carta vigente. Solo Reservas confirma la disponibilidad.</p>
      <fieldset :disabled="busy">
        <legend data-focus-next tabindex="-1">{{ review ? 'Confirmá cada respuesta antes de publicar' : 'Borrador privado en este dispositivo' }}</legend>
        <div v-for="(label, key) in questions" :key="key">
          <label v-if="!review">{{ label }}<input v-model.trim="draft[key]" maxlength="120"></label>
          <template v-else>
            <strong>{{ label }}</strong>
            <div v-if="current.facts[key] !== draft[key]">Antes · {{ current.facts[key] || 'Derivar al equipo' }}</div>
            <div>Al publicar · {{ draft[key] || 'Derivar al equipo' }}</div>
          </template>
        </div>
        <template v-if="!review">
          <label>Probá una pregunta
            <select v-model="question">
              <option v-for="(label, key) in questions" :key="key" :value="key">{{ label }}</option>
              <option value="allergy">¿Puedo comer si tengo alergias?</option>
            </select>
          </label>
          <p aria-live="polite">Vista privada · {{ answer || 'Derivar al equipo' }}</p>
          <button type="button" @click="review = true">Revisar borrador</button>
          <button v-if="current.previous" class="secondary" type="button" @click="draft = { ...current.previous }">Usar versión anterior como borrador</button>
        </template>
        <template v-else>
          <button type="button" @click="sync(true)">Publicar respuestas</button>
          <button type="button" class="secondary" @click="review = false">Editar borrador</button>
        </template>
        <button type="button" class="secondary" @click="sync()">Descartar borrador y volver a cargar</button>
      </fieldset>
    </template>
    <p v-if="error" role="alert">{{ error }}</p>
  </section>
</template>

<style scoped>
fieldset { min-width: 0; padding: 1rem; border: 1px solid #8894a580; border-radius: .6rem; overflow-wrap: anywhere; }
input, select { display: block; width: 100%; margin: .2rem 0 .7rem; }
button { margin: .5rem .5rem 0 0; }
</style>
