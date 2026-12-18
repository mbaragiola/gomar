<script setup lang="ts">
import { vReturnFocus } from '../returnFocus'
import { computed, onMounted, ref, watch } from 'vue'
import { ApiError, request } from '../api'

const props = defineProps<{ path: string }>()
const busy = ref(false)
const loading = ref(false)
const problem = ref('')
const notice = ref('')
interface Menu {
  disponible: boolean
  nombre?: string
}
const menu = ref<Menu | null>(null)
const menuFile = ref<File | null>(null)
const menuInputKey = ref(0)
const menuIntent = ref<'write' | 'remove' | null>(null)

defineExpose({ available: computed(() => menu.value?.disponible), pending: computed(() => busy.value || !!menuFile.value || !!menuIntent.value) })
const preview = ref('')
watch(menuFile, (file, _, onCleanup) => {
  preview.value = file ? URL.createObjectURL(file.slice(0, file.size, 'application/pdf')) : ''
  if (preview.value) {
    const url = preview.value
    onCleanup(() => URL.revokeObjectURL(url))
  }
})

async function loadMenu() {
  loading.value = true
  menu.value = null
  try {
    menu.value = await request<Menu>(`${props.path}/menu`)
  } catch {
    // The rest of the settings are usable when menu support is not enabled.
  } finally {
    loading.value = false
  }
}

function pickMenu(event: Event) {
  menuIntent.value = null
  problem.value = ''
  notice.value = ''
  const file = (event.target as HTMLInputElement).files?.[0]
  menuFile.value = null
  if (!file) return
  if (!/\.pdf$/i.test(file.name) || (file.type && file.type !== 'application/pdf')
      || file.size === 0 || file.size > 4 * 1024 * 1024) {
    menuInputKey.value++
    problem.value = 'Elegí un archivo PDF de hasta 4 MB.'
    return
  }
  menuFile.value = file
}

async function changeMenu() {
  if (!menu.value || !menuIntent.value || busy.value) return
  const upload = menuIntent.value === 'write'
  if (upload && !menuFile.value) return
  busy.value = true
  problem.value = ''
  notice.value = ''
  try {
    menu.value = await request<Menu>(`${props.path}/menu`, upload ? {
      method: 'PUT', body: menuFile.value, headers: { 'Content-Type': 'application/pdf' },
    } : { method: 'DELETE' })
    notice.value = upload ? 'Menú guardado.' : 'Menú retirado.'
    menuFile.value = null
    menuInputKey.value++
    menuIntent.value = null
  } catch (err) {
    problem.value = err instanceof ApiError ? err.message : 'No se pudo actualizar el menú.'
  } finally {
    busy.value = false
  }
}

onMounted(loadMenu)
</script>

<template>
  <div aria-live="polite">{{ loading ? 'Cargando menú…' : busy ? 'Actualizando menú…' : notice }}</div>
  <p v-if="problem" role="alert">{{ problem }}</p>
  <section v-if="menu" v-return-focus="busy" class="gomar-feature-article gomar-feature">
    <div>
      <h3>Menú público (PDF)</h3>
      <p>El archivo será público cuando las reservas del local estén habilitadas. No subas archivos con datos privados.</p>
      <p>{{ menu.disponible ? 'Hay un menú guardado.' : 'No hay un menú guardado.' }}</p>
    </div>
    <label>Archivo PDF<input :key="menuInputKey" data-focus-next type="file" accept=".pdf,application/pdf" :disabled="busy" @change="pickMenu" /></label>
    <a v-if="preview" :href="preview" target="_blank" rel="noopener noreferrer">Vista previa del PDF ↗</a>
    <div class="gomar-feature-actions">
      <button type="button" :disabled="busy || !menuFile" @click="menuIntent = 'write'">
        {{ menu.disponible ? 'Reemplazar menú PDF' : 'Subir menú PDF' }}
      </button>
      <button v-if="menuFile" type="button" :disabled="busy" @click="menuFile = null; menuInputKey++; menuIntent = null">Descartar archivo</button>
      <button v-if="menu.disponible" type="button" :disabled="busy" @click="menuIntent = 'remove'">Retirar menú PDF</button>
    </div>
    <div v-if="menuIntent" role="group" aria-label="Confirmar cambio de menú">
      <p>{{ menuIntent === 'write' ? '¿Confirmás que este PDF es para el público?' : '¿Querés retirar el PDF público?' }}</p>
      <div class="gomar-feature-actions">
        <button type="button" class="primary" :disabled="busy" @click="changeMenu">Confirmar cambio de menú</button>
        <button type="button" :disabled="busy" @click="menuIntent = null">Volver sin cambiar</button>
      </div>
    </div>
  </section>
  <p v-else-if="!loading">Si todavía no configuraste el local, abrí Configurar reservas para habilitar la carga de la carta.</p>
</template>
