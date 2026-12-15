<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ApiError, request } from '../api'

type Contact = { Label: string; Phone: string }
type Settings = {
  configured: boolean
  options: { revision: number; share_pdf: boolean; contacts: Contact[] }
}

const props = defineProps<{ path: string }>()
const state = ref<Settings>()
const busy = ref(false)
const error = ref('')
const saved = ref(false)
const reviewing = ref(false)

async function sync(save = false) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  saved.value = false
  try {
    state.value = await request<Settings>(props.path + '/whatsapp', save
      ? { method: 'PUT', body: JSON.stringify(state.value!.options) }
      : { cache: 'no-store' })
    saved.value = save
    reviewing.value = false
  } catch (err) {
    error.value = err instanceof ApiError ? err.message : 'No se pudo actualizar WhatsApp.'
  } finally {
    busy.value = false
  }
}

function move(rows: Contact[], i: number) {
  rows.splice(i - 1, 0, ...rows.splice(i, 1))
  saved.value = false
}

onMounted(() => sync())
</script>

<template>
  <section class="wa" aria-label="WhatsApp del local">
    <h3>WhatsApp del local</h3>
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-if="saved" role="status">Opciones guardadas.</p>
    <p v-if="busy" role="status">Actualizando…</p>
    <form v-if="state" @submit.prevent="reviewing = true" @input="saved = false">
      <p>{{ state.configured ? 'Número configurado. Verificá la conexión en Meta.' : 'Sin número configurado. Podés preparar las opciones antes de conectar WhatsApp.' }}</p>
      <fieldset :disabled="busy || reviewing">
        <legend>Mensaje de bienvenida</legend>
        <label class="pdf"><input v-model="state.options.share_pdf" type="checkbox"> Compartir el enlace público a la carta PDF</label>
        <p>Subí o retirá la carta en Configurar reservas. El enlace aparece cuando el local está publicado y tiene una carta.</p>
        <h4>Otros chats</h4>
        <p>Cada opción abre otro chat sin reenviar la conversación. El 0 siempre deja al cliente con el equipo del local.</p>
        <div v-for="(row, i) in state.options.contacts" :key="i" class="dest">
          <label>Opción {{ i + 1 }}<input v-model.trim="row.Label" required maxlength="32" placeholder="Eventos"></label>
          <label>WhatsApp con código de país<input v-model.trim="row.Phone" required type="tel" autocomplete="off" placeholder="+54 9 …"></label>
          <button v-if="i" type="button" class="secondary" @click="move(state.options.contacts, i)">Subir</button>
          <button type="button" class="secondary" @click="state.options.contacts.splice(i, 1); saved = false">Quitar</button>
        </div>
        <button v-if="state.options.contacts.length < 8" class="secondary" type="button" @click="state.options.contacts.push({ Label: '', Phone: '' }); saved = false">Agregar destino</button>
      </fieldset>
      <button v-if="!reviewing" :disabled="busy">Revisar cambios</button>
      <div v-else>
        <p>Los clientes verán los números indicados. Los destinos que quitaste dejarán de aparecer en los próximos mensajes.</p>
        <button type="button" :disabled="busy" @click="sync(true)">Guardar opciones</button>
        <button class="secondary" type="button" :disabled="busy" @click="reviewing = false">Seguir editando</button>
      </div>
    </form>
    <button type="button" class="secondary" :disabled="busy" @click="sync()">Volver a cargar</button>
  </section>
</template>

<style scoped>
.wa { border-block: 1px solid currentColor; padding: 1rem 0; margin-block: 1rem; }
.wa fieldset { min-width: 0; padding: 1rem; margin: 1rem 0; border: 1px solid #8894a580; border-radius: .6rem; }
.wa .pdf, .dest { display: flex; align-items: center; flex-wrap: wrap; gap: .75rem; }
.wa input[type=checkbox] { width: 1.2rem; min-height: 1.2rem; }
.dest { align-items: flex-end; margin-bottom: .75rem; }
.dest label { flex: 1 1 14rem; min-width: 0; }
.dest input { display: block; width: 100%; }
.wa button { margin: .25rem .25rem .25rem 0; }
</style>
