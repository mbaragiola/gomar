<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { request } from '../api'
import { ownReadAccessPage, readAccessDeadline, readAccessServerTime } from '../mcp-read-access'
import type { ReadAccess } from '../mcp-read-access'

const props = defineProps<{ entity: number; outlet: number; outletName: string; manageOnly?: boolean }>()
const opened = ref(false)
const busy = ref(false)
const notice = ref('')
const error = ref('')
const link = ref<{ id: number; expires: number; deadline: number } | null>(null)
const available = ref(false)
const revealed = ref('')
let secret = ''
let alive = true
let attempt = 0
let expiryTimer: ReturnType<typeof setTimeout> | undefined
let accessTimer: ReturnType<typeof setTimeout> | undefined
let accessRequest: AbortController | undefined
const accesses = ref<(ReadAccess & { deadline: number })[]>([])
const accessCursor = ref('')
const accessLoading = ref(false)
const accessError = ref('')
const revokeAccessID = ref('')
const recoveryRows = computed(() => accesses.value.filter(row => row.id !== String(link.value?.id)))
const clientInstall = 'mkdir -p "$HOME/.local/bin" && GOBIN="$HOME/.local/bin" go install github.com/mbaragiola/gomar/app/cmd/gomar-mcp@df5a2df6e47040499044a305390129e9bb340f6e'
const connection = computed(() => {
  const name = `gomar-${props.entity}-${props.outlet}`
  const tokenFile = `"$HOME/.config/gomar/${window.location.host}/${name}/read.token"`
  const launch = `"$HOME/.local/bin/gomar-mcp" --origin "${window.location.origin}" --token-file ${tokenFile}`
  return {
    saveKey: `bash -c 'umask 077; mkdir -p "$(dirname "$1")" && IFS= read -rsp "Pegá la clave y presioná Enter: " key && printf "\\n" && file=$(mktemp "$1.XXXXXXXX") && printf "%s\\n" "$key" > "$file" && mv -f "$file" "$1"' bash ${tokenFile}`,
    codex: `codex mcp add ${name} -- ${launch}`,
    claude: `claude mcp add --transport stdio --scope user ${name} -- ${launch}`,
  }
})

const timeLabel = (ms: number) => new Intl.DateTimeFormat('es-AR', {
  hour: '2-digit', minute: '2-digit', timeZoneName: 'short',
}).format(ms)
const dateLabel = (ms: number) => new Intl.DateTimeFormat('es-AR', {
  dateStyle: 'medium',
}).format(ms)
const expiry = computed(() => link.value ? timeLabel(link.value.expires) : '')

function hideSecret() {
  secret = ''
  available.value = false
  revealed.value = ''
}

function forgetLink() {
  if (expiryTimer !== undefined) clearTimeout(expiryTimer)
  expiryTimer = undefined
  hideSecret()
  link.value = null
}

function cancelAccessRead() {
  accessRequest?.abort()
  accessRequest = undefined
  accessLoading.value = false
}

function clearAccessList() {
  cancelAccessRead()
  if (accessTimer !== undefined) clearTimeout(accessTimer)
  accessTimer = undefined
  accesses.value = []
  accessCursor.value = ''
  accessError.value = ''
}

function pruneExpiredAccess() {
  if (accessTimer !== undefined) clearTimeout(accessTimer)
  accessTimer = undefined
  const now = performance.now()
  accesses.value = accesses.value.filter(row => row.deadline > now)
  if (accesses.value.length) {
    const next = accesses.value.reduce((end, row) => Math.min(end, row.deadline), Number.POSITIVE_INFINITY)
    accessTimer = setTimeout(pruneExpiredAccess, Math.min(next - now, 2_147_483_647))
  }
}

async function loadAccesses(more = false) {
  if (!opened.value || accessLoading.value || more && !accessCursor.value) return
  const before = more ? accessCursor.value : ''
  const controller = new AbortController()
  accessRequest = controller
  accessError.value = ''
  accessLoading.value = true
  try {
    const url = `/entities/${props.entity}/outlets/${props.outlet}/mcp-read-access`
    const where = before ? `${url}?before_id=${before}` : url
    const started = performance.now()
    let serverTime = NaN
    const raw = await request<unknown>(where, { signal: controller.signal, cache: 'no-store', referrerPolicy: 'no-referrer' },
      undefined, headers => { serverTime = readAccessServerTime(headers) })
    if (controller.signal.aborted || !alive || !opened.value) return
    const page = ownReadAccessPage(raw, before)
    if (!Number.isFinite(serverTime)) throw new Error('missing MCP server clock')
    const rows = page.access.map(row => ({ ...row, deadline: readAccessDeadline(row.expires, serverTime, started) }))
    accesses.value = more ? [...accesses.value, ...rows] : rows
    accessCursor.value = page.cursor
    pruneExpiredAccess()
  } catch {
    if (controller.signal.aborted || !alive || !opened.value) return
    clearAccessList()
    accessError.value = 'No pude recuperar los accesos activos. Probá de nuevo.'
  } finally {
    if (accessRequest === controller) {
      accessRequest = undefined
      accessLoading.value = false
    }
  }
}

function toggle() {
  opened.value = !opened.value
  if (!opened.value) {
    attempt++
    hideSecret()
    clearAccessList()
    error.value = ''
    notice.value = ''
  } else {
    void loadAccesses()
  }
}

function invalidate(id: number | string) {
  return request<void>(`/auth/mcp-token/${id}`, { method: 'DELETE', cache: 'no-store' })
}

async function issue() {
  if (!opened.value || busy.value || revokeAccessID.value || link.value) return
  const thisAttempt = ++attempt
  busy.value = true
  notice.value = error.value = ''
  try {
    const started = performance.now()
    let serverTime = NaN
    const result = await request<{ id: number; token: string; expires_at: string }>('/auth/mcp-token', {
      method: 'POST',
      cache: 'no-store',
      body: JSON.stringify({ entity_id: props.entity, outlet_id: props.outlet }),
    }, undefined, headers => { serverTime = readAccessServerTime(headers) })
    if (!Number.isSafeInteger(result.id) || result.id < 1) throw new Error('unexpected link id')
    // Requests that finish after closing or navigation must not reveal their
    // result. The existing delete endpoint authorizes only the same actor.
    if (!alive || !opened.value || thisAttempt !== attempt) {
      void invalidate(result.id).catch(() => {})
      return
    }
    const expires = Date.parse(result.expires_at)
    const deadline = readAccessDeadline(expires, serverTime, started)
    if (!Number.isFinite(deadline) || deadline <= performance.now() || !/^[A-Za-z0-9_-]{43}$/.test(result.token)) {
      void invalidate(result.id).catch(() => {})
      throw new Error('unexpected link response')
    }
    secret = result.token
    available.value = true
    link.value = { id: result.id, expires, deadline }
    expiryTimer = setTimeout(() => {
      forgetLink()
      notice.value = 'El acceso venció. Si lo necesitás, podés crear otro.'
    }, Math.min(deadline - performance.now(), 2_147_483_647))
  } catch {
    if (alive && opened.value && thisAttempt === attempt) error.value = 'No pude crear el acceso. Probá de nuevo.'
  } finally {
    if (alive) busy.value = false
  }
}

async function copy() {
  if (!secret || !link.value || busy.value || link.value.deadline <= performance.now()) return
  const thisAttempt = attempt
  busy.value = true
  error.value = ''
  try {
    await navigator.clipboard.writeText(secret)
    if (alive && opened.value && thisAttempt === attempt) {
      hideSecret()
      notice.value = 'Clave copiada. Pegala en el archivo privado de tu equipo.'
    }
  } catch {
    if (alive && opened.value && thisAttempt === attempt) error.value = 'No pude copiarla. Podés mostrarla una vez y copiarla a mano.'
  } finally {
    if (alive) busy.value = false
  }
}

function reveal() {
  if (!secret || !link.value || busy.value || link.value.deadline <= performance.now()) return
  revealed.value = secret
  secret = ''
  available.value = false
}

async function revoke() {
  if (!link.value || busy.value || revokeAccessID.value) return
  const id = link.value.id
  busy.value = true
  error.value = ''
  try {
    await invalidate(id)
    if (alive) {
      cancelAccessRead()
      accesses.value = accesses.value.filter(row => row.id !== String(id))
      forgetLink()
      notice.value = 'Acceso revocado.'
    }
  } catch {
    if (alive && opened.value) error.value = 'No pude revocar el acceso. Probá de nuevo.'
  } finally {
    if (alive) busy.value = false
  }
}

async function revokeRecovered(id: string) {
  if (!opened.value || busy.value || revokeAccessID.value ||
    !accesses.value.some(row => row.id === id && row.deadline > performance.now())) return
  revokeAccessID.value = id
  error.value = ''
  const scope = attempt
  try {
    await invalidate(id)
    if (alive && opened.value) {
      cancelAccessRead()
      accesses.value = accesses.value.filter(row => row.id !== id)
      pruneExpiredAccess()
      if (scope === attempt) notice.value = 'Acceso revocado.'
    }
  } catch {
    if (alive && opened.value && scope === attempt) error.value = 'No pude revocar el acceso. Probá de nuevo.'
  } finally {
    if (alive) revokeAccessID.value = ''
  }
}

function pageHidden() {
  attempt++
  opened.value = false
  hideSecret()
  clearAccessList()
}
onMounted(() => window.addEventListener('pagehide', pageHidden))
onBeforeUnmount(() => {
  window.removeEventListener('pagehide', pageHidden)
  alive = false
  attempt++
  clearAccessList()
  forgetLink()
})
</script>

<template>
  <div class="appearance-toolbar mcp-connect-launch">
    <button type="button" class="secondary" :aria-expanded="opened" aria-controls="mcp-connect" @click="toggle">
      {{ opened ? 'Cerrar accesos' : manageOnly ? 'Administrar accesos' : 'Conectar Claude o Codex' }}
    </button>
  </div>
  <section v-if="opened" id="mcp-connect" class="card subsection gomar-feature mcp-connect" aria-labelledby="mcp-connect-heading">
    <h2 id="mcp-connect-heading">{{ manageOnly ? 'Administrar accesos' : 'Conectar Claude o Codex' }}</h2>
    <template v-if="!manageOnly">
      <p>Sólo lectura para <strong>{{ outletName }}</strong>. No habilita cambios ni acceso a otros locales.</p>
      <p v-if="link">Vence a las {{ expiry }}. La clave se puede copiar o mostrar una sola vez.</p>
      <p v-else>El acceso vence en 15 minutos.</p>
      <p>Si cerrás el panel o cambiás de local, la clave se oculta y no se puede volver a mostrar. Si todavía no venció, podés volver a este local y revocar el acceso desde tu cuenta.</p>

      <details>
        <summary>Comandos para este local</summary>
        <ol>
          <li>En Linux o macOS, con Go 1.27 o posterior, instalá el conector una vez.
            <pre class="mcp-connect-secret"><code>{{ clientInstall }}</code></pre>
          </li>
          <li>Elegí <strong>Crear acceso</strong> y <strong>Copiar clave</strong>. Ejecutá este comando y pegá la clave sólo cuando la terminal te la pida.
            <pre class="mcp-connect-secret"><code>{{ connection.saveKey }}</code></pre>
          </li>
          <li>Ejecutá el comando de tu cliente y abrí una sesión nueva.
            <p><strong>Codex</strong></p>
            <pre class="mcp-connect-secret"><code>{{ connection.codex }}</code></pre>
            <p><strong>Claude Code</strong></p>
            <pre class="mcp-connect-secret"><code>{{ connection.claude }}</code></pre>
          </li>
        </ol>
        <p>Probá «¿A qué local tengo acceso en Gomar?». Cuando venza la clave, creá otra y repetí el paso 2. Reiniciá la sesión del cliente para que lea el archivo actualizado.</p>
      </details>

      <div class="gomar-feature-actions">
        <button v-if="!link" class="primary" type="button" :disabled="busy || !!revokeAccessID" @click="issue">Crear acceso</button>
        <template v-if="available">
          <button class="primary" type="button" :disabled="busy" @click="copy">Copiar clave</button>
          <button class="secondary" type="button" :disabled="busy" @click="reveal">Mostrar una vez</button>
        </template>
        <button v-if="revealed" class="secondary" type="button" @click="hideSecret">Ocultar clave</button>
        <button v-if="link" class="danger" type="button" :disabled="busy || !!revokeAccessID" @click="revoke">Revocar acceso</button>
      </div>
      <p v-if="revealed" class="mcp-connect-secret"><code>{{ revealed }}</code></p>
    </template>
    <div class="subsection">
      <h3>Tus accesos activos en este local</h3>
      <p v-if="accessLoading && !recoveryRows.length" role="status">Buscando accesos…</p>
      <p v-else-if="!accessError && !recoveryRows.length && !accessCursor">{{ link ? 'No hay otros accesos activos.' : 'No hay accesos activos.' }}</p>
      <p v-if="accessError" class="error" role="alert">{{ accessError }}</p>
      <button v-if="accessError" type="button" class="text-button" @click="loadAccesses()">Volver a buscar</button>
      <ul v-if="recoveryRows.length" class="attachment-list">
        <li v-for="row in recoveryRows" :key="row.id">
          <span v-if="row.client">{{ row.client }}<small>{{ row.canPropose ? 'Lectura y propuestas' : 'Lectura' }} · Vence el {{ dateLabel(row.expires) }} si no se renueva</small></span>
          <span v-else>Acceso {{ row.id }}<small>Creado a las {{ timeLabel(row.issued) }} · Vence a las {{ timeLabel(row.expires) }}</small></span>
          <button type="button" class="danger" :aria-label="`Revocar acceso ${row.id}`" :disabled="busy || !!revokeAccessID" @click="revokeRecovered(row.id)">Revocar acceso</button>
        </li>
      </ul>
      <button v-if="accessCursor" type="button" class="text-button" :disabled="accessLoading || !!revokeAccessID" @click="loadAccesses(true)">Ver más accesos</button>
    </div>
    <p v-if="notice" role="status">{{ notice }}</p>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
  </section>
</template>
