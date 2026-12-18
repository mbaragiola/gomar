<script setup lang="ts">
import { vReturnFocus } from '../returnFocus'
import WhatsAppConnection from './WhatsAppConnection.vue'
import WhatsAppBudget from './WhatsAppBudget.vue'
import ZiggyAnswers from './ZiggyAnswers.vue'
import ReservationMenu from './ReservationMenu.vue'
import { computed, onMounted, ref } from 'vue'
import { ApiError, request } from '../api'

type Contact = { Label: string; Phone: string }
type Settings = {
  delivery: { delayed: boolean, accepted: number, delivered: number, read: number, failed: number, unknown: number, last_failure: number }
  configured: boolean
  greeting: string
  first_contact: number
  staff_hint: string
  ziggy: boolean
  options: { revision: number; share_pdf: boolean; menu_url: string; contacts: Contact[] }
}

const props = defineProps<{ path: string }>()
const state = ref<Settings>()
const busy = ref(false)
const error = ref('')
const saved = ref(false)
const reviewing = ref(false)

const external = ref(false)
const upload = ref<InstanceType<typeof ReservationMenu>>()
const uploadPending = computed(() => Boolean(upload.value?.pending))
const previewURL = computed(() => {
  const raw = state.value?.options.menu_url
  if (!raw || !external.value || !/^https:\/\/([a-z0-9-]+\.)+[a-z]{2,63}([/?#]|$)/i.test(raw) || /[\s\\<>"]/.test(raw)) return ''
  try {
    const url = new URL(raw)
    return /\.(local|localhost)$/.test(url.hostname) ? '' : url.href
  } catch {
    return ''
  }
})

const greeting = computed(() => {
  const current = state.value
  if (!current) return ''
  const destinations = current.options.contacts.map((row, i) =>
    '\n' + (current.first_contact + i) + ' · ' + (row.Label || '…'))
  return current.greeting + destinations.join('') + current.staff_hint
})

function review() {
  if (uploadPending.value) return
  if (state.value?.options.share_pdf && external.value && !previewURL.value) {
    error.value = 'Ingresá un enlace público que empiece con https://.'
    return
  }
  error.value = ''
  reviewing.value = true
}

async function sync(save = false) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  saved.value = false
  try {
    state.value = await request<Settings>(props.path + '/whatsapp', save
      ? { method: 'PUT', body: JSON.stringify({ ...state.value!.options, menu_url: state.value!.options.share_pdf && external.value ? state.value!.options.menu_url : '' }) }
      : { cache: 'no-store' })
    external.value = Boolean(state.value.options.menu_url)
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
  <WhatsAppConnection :key="path + '-connection'" :path="path" />
  <section v-return-focus="busy" class="wa" aria-label="WhatsApp del local">
    <h3>WhatsApp del local</h3>
    <p v-if="error" role="alert">{{ error }}</p>
    <div role="status">{{ busy ? 'Actualizando…' : saved ? 'Opciones guardadas.' : '' }}</div>
    <section v-if="state?.delivery" aria-label="Entrega de respuestas">
      <p v-if="state.delivery.delayed" role="alert">Hay respuestas demoradas. Revisá los chats en WhatsApp Business antes de volver a escribir.</p>
      <h4>Respuestas de las últimas 24 horas</h4>
      <p v-if="state.delivery.failed"><strong>No se pudo entregar · {{ state.delivery.failed }}</strong>. Último intento · {{ new Date(state.delivery.last_failure * 1000).toLocaleString('es-AR') }}. Revisá el chat en WhatsApp Business antes de contactar al cliente.</p>
      <p v-if="state.delivery.unknown">Sin confirmar · {{ state.delivery.unknown }}. Verificá si llegaron antes de volver a escribir.</p>
      <p>Aceptadas por WhatsApp · {{ state.delivery.accepted }} · Entregadas · {{ state.delivery.delivered }} · Leídas · {{ state.delivery.read }}</p>
      <p>La entrega del mensaje no cambia el estado de la reserva.</p>
    </section>
    <form v-if="state" @submit.prevent="review" @input="saved = false">
      <p>{{ state.configured ? 'Número configurado. Verificá la conexión en Meta.' : 'Sin número configurado. Podés preparar las opciones antes de conectar WhatsApp.' }}</p>
      <p v-if="state.ziggy"><strong>Ziggy configurado.</strong> La opción 3 permite consultar por el local y buscar mesas disponibles. El equipo confirma las reservas.</p>
      <fieldset :disabled="busy || reviewing">
        <legend>Mensaje de bienvenida</legend>
        <label class="pdf"><input v-model="state.options.share_pdf" type="checkbox"> Compartir el enlace público a la carta PDF</label>
        <div v-if="state.options.share_pdf" class="source">
          <fieldset class="pdf">
            <legend>Origen de la carta PDF</legend>
            <label class="pdf"><input v-model="external" type="radio" name="menu-source" :value="false"> Subir carta PDF</label>
            <label class="pdf"><input v-model="external" type="radio" name="menu-source" :value="true"> Usar enlace externo</label>
          </fieldset>
          <template v-if="external">
            <label>Enlace a la carta PDF
              <input v-model.trim="state.options.menu_url" required type="url" maxlength="1024" placeholder="https://tulocal.com/carta.pdf" autocomplete="off">
            </label>
            <p>Usá un enlace público que se abra sin iniciar sesión. Verificá que muestre la carta correcta.</p>
            <a v-if="previewURL" :href="previewURL" target="_blank" rel="noopener noreferrer">Vista previa de la carta ↗</a>
          </template>
          <ReservationMenu v-else ref="upload" :path="path" />
        </div>
        <p>Si el cliente escribe <strong>0</strong>, el bot se pausa y tu equipo puede responder en el mismo chat.</p>
      </fieldset>
      <fieldset v-return-focus="busy" :disabled="busy || reviewing">
        <legend>Links a otros números de WhatsApp</legend>
        <p>Agregá una opción como «Eventos». Cuando el cliente la elige, el bot le manda un link para abrir un chat con ese número. No se reenvían mensajes.</p>
        <div v-for="(row, i) in state.options.contacts" :key="i" class="dest">
          <label>Opción {{ state.first_contact + i }} · Nombre en el menú<input v-model.trim="row.Label" :data-focus-next="i === state.options.contacts.length - 1 ? true : undefined" required maxlength="32" placeholder="Eventos"></label>
          <label>WhatsApp con código de país<input v-model.trim="row.Phone" required type="tel" autocomplete="off" placeholder="+54 9 …"></label>
          <button v-if="i" type="button" class="secondary" :aria-label="`Subir en el menú · opción ${state.first_contact + i} · ${row.Label || 'Sin nombre'}`" @click="move(state.options.contacts, i)">Subir en el menú</button>
          <button type="button" class="secondary" :aria-label="`Quitar · opción ${state.first_contact + i} · ${row.Label || 'Sin nombre'}`" @click="state.options.contacts.splice(i, 1); saved = false">Quitar</button>
        </div>
        <button v-if="state.options.contacts.length < 8" data-focus-next class="secondary" type="button" @click="state.options.contacts.push({ Label: '', Phone: '' }); saved = false">Agregar opción al menú</button>
      </fieldset>
      <section class="preview" aria-label="Vista previa del mensaje">
        <h4>Así se verá el mensaje de bienvenida</h4>
        <p>Esta vista previa no envía mensajes ni comprueba los enlaces.</p>
        <p v-if="!state.options.contacts.length">Sin destinos adicionales. Agregá uno para ver cómo aparece en el menú.</p>
        <p class="greeting">{{ greeting }}</p>
        <template v-if="state.options.share_pdf">
          <p v-if="external && previewURL">Ver la carta (PDF): {{ state.options.menu_url }}</p>
          <p v-else-if="external">Ingresá un enlace válido para incluir la carta.</p>
          <p v-else-if="upload?.available">Cuando el local esté publicado, se incluirá el enlace al PDF.</p>
          <p v-else-if="upload?.available === false">Sin un PDF disponible, el mensaje sale sin carta.</p>
          <p v-else>No sabemos si hay un PDF disponible. Volvé a consultar la carta.</p>
        </template>
      </section>
      <p v-if="uploadPending">Confirmá o descartá el cambio de archivo antes de revisar las opciones.</p>
      <button v-if="!reviewing" data-focus-next :disabled="busy || uploadPending">Revisar cambios</button>
      <div v-else data-focus-next tabindex="-1">
        <p v-if="!state.options.share_pdf">Se dejará de compartir la carta por WhatsApp y se quitará el enlace externo guardado. El PDF subido se conserva.</p>
        <p v-else-if="external">El mensaje incluirá el enlace externo que revisaste.</p>
        <p v-else>El mensaje incluirá la carta cuando haya un PDF publicado.</p>
        <template v-if="state.options.contacts.length">
          <p>Al elegir una opción, el cliente verá el número de WhatsApp correspondiente.</p>
          <ul>
            <li v-for="(row, i) in state.options.contacts" :key="i"><strong>{{ row.Label }}</strong> · Link a WhatsApp {{ row.Phone }}</li>
          </ul>
        </template>
        <p v-else>El menú no incluirá links a otros números de WhatsApp.</p>
        <button type="button" :disabled="busy" @click="sync(true)">Guardar opciones</button>
        <button class="secondary" type="button" :disabled="busy" @click="reviewing = false">Seguir editando</button>
      </div>
    </form>
    <button type="button" class="secondary" :disabled="busy" @click="sync()">Volver a cargar</button>
  </section>
  <ZiggyAnswers v-if="state" :key="path" :path="path" />
  <WhatsAppBudget v-if="state" :key="path + '-budget'" :path="path" />
</template>

<style scoped>
.preview { padding: 1rem; border-inline-start: .25rem solid currentColor; overflow-wrap: anywhere; margin-block: 1rem; }
.preview h4 { margin: 0; }
.greeting { white-space: pre-line; }
.wa { border-block: 1px solid currentColor; padding: 1rem 0; margin-block: 1rem; }
.wa fieldset { min-width: 0; padding: 1rem; margin: 1rem 0; border: 1px solid #8894a580; border-radius: .6rem; }
.wa legend { font-weight: 700; }
.wa li { overflow-wrap: anywhere; }
.wa .pdf, .dest { display: flex; align-items: center; flex-wrap: wrap; gap: .75rem; }
.source { padding: .9rem 0; display: grid; gap: .8rem; min-width: 0; }
.source label { min-width: 0; }
.source input[type=url] { display: block; width: 100%; margin-top: .4rem; }
.source p { margin: 0; }
.wa input[type=radio], .wa input[type=checkbox] { width: 1.2rem; min-height: 1.2rem; }
.dest { align-items: flex-end; margin-bottom: .75rem; }
.dest label { flex: 1 1 14rem; min-width: 0; }
.dest input { display: block; width: 100%; }
.wa button { margin: .25rem .25rem .25rem 0; }
</style>
