<script setup lang="ts">
import { vReturnFocus } from '../returnFocus'
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { ApiError, request } from '../api'
import ManualTender from './ManualTender.vue'
import { fiscalLabels, hasTableHandoffMarker, isTableCheck, tableHandoff, type TableCheck } from './tableSave'
import type { Context } from './model'

const props = defineProps<{
  scope: Context
  cartReady: boolean
  cartEmpty: boolean
  pendingTable?: number
  save: (table: number) => Promise<TableCheck | undefined>
  online: boolean
  allowed: () => boolean
  formatMoney: (amount: number) => string
  allowTender?: boolean
  allowFinalization: boolean
}>()

const number = ref('')
const loaded = ref<TableCheck | null>(null)
const saveReceipt = ref<{ hash: string; check: TableCheck }>()
const receipt = computed(() => loaded.value ?? saveReceipt.value?.check)
const handoffCheck = ref<string>()
const legacyLink = ref(false)
const error = ref('')
const retiring = ref(false)
const reason = ref('')
const busy = ref(false)
let controller: AbortController | undefined
let reading = false
let active = true
let deferredHandoff = false
let navigationDirty = false
let appliedHash: string | undefined
const table = computed(() => /^[1-9][0-9]{0,3}$/.test(number.value) ? Number(number.value) : 0)

const invalidTable = computed(() => !props.pendingTable && !!number.value && !table.value)

function linkTable() {
  if (busy.value && !reading) return
  if ((!props.pendingTable || navigationDirty) && !props.allowed()) {
    deferredHandoff = true
    return
  }
  deferredHandoff = false
  const hash = window.location.hash
  if (hash === appliedHash && !navigationDirty) return
  const match = tableHandoff(hash)
  const link = match?.entity === props.scope.entity && match.outlet === props.scope.outlet ? match : undefined
  if (props.pendingTable && Number(link?.number) !== props.pendingTable) return
  appliedHash = hash
  navigationDirty = false
  if (reading) {
    controller?.abort()
    controller = undefined
    reading = false
    busy.value = false
  }
  // Keep a save acknowledgment visible while the new selection awaits consultation.
  clearReceipt(hash)
  if (!link && !handoffCheck.value && !legacyLink.value && !hasTableHandoffMarker(hash)) return
  number.value = link?.number ?? ''
  handoffCheck.value = link?.check
  legacyLink.value = !!link && !link.check
}

function onHashChange() {
  navigationDirty = true
  linkTable()
}

function editTable(event: Event) {
  number.value = (event.target as HTMLInputElement).value
  handoffCheck.value = undefined
  legacyLink.value = false
  clearReceipt()
}

function clearReceipt(hash?: string) {
  error.value = ''
  retiring.value = false
  reason.value = ''
  loaded.value = null
  if (saveReceipt.value?.hash !== hash) saveReceipt.value = undefined
}

async function act(action: "save" | "read" | "retire") {
  const save = action === "save"
  const retire = action === "retire"
  const reviewed = loaded.value
  const motive = reason.value
  if (retire && (!retiring.value || reviewed?.estado !== "sin_cobro" || !motive)) return
  if (!active || !props.online || busy.value) return
  const picked = props.pendingTable ?? table.value
  if (!picked || (save ? !props.pendingTable && (!props.allowed() || !props.cartReady) : !props.allowed())) return
  busy.value = true
  clearReceipt()
  if (save) {
    try {
      const response = await props.save(picked)
      if (active && response) {
        if (!navigationDirty && table.value === picked) loaded.value = response
        saveReceipt.value = { hash: window.location.hash, check: response }
      }
    } finally {
      busy.value = false
      if (active) linkTable()
    }
    return
  }
  const path = `/entities/${props.scope.entity}/outlets/${props.scope.outlet}/pos/table-checks/${picked}`
  const next = new AbortController()
  controller = next
  reading = !retire
  const hash = window.location.hash
  const current = () => active && !next.signal.aborted && !navigationDirty && props.allowed()
    && table.value === picked && window.location.hash === hash
  const suffix = retire ? '/retire' : handoffCheck.value ? '?check=' + handoffCheck.value : ''
  try {
    const response = await request<TableCheck>(path + suffix, {
      ...(retire ? { method: 'POST', body: JSON.stringify({ id_cuenta: reviewed?.id_cuenta, motivo: motive }) } : {}),
      cache: 'no-store', signal: AbortSignal.any([next.signal, AbortSignal.timeout(8000)]),
    })
    if (!current()) return
    if (!isTableCheck(response, picked)
      || retire && (response.id_cuenta !== reviewed?.id_cuenta || response.estado !== 'retirada')) throw new Error('Respuesta no válida')
    loaded.value = response
  } catch (err) {
    if (!current()) return
    error.value = err instanceof ApiError ? err.message : 'No se pudo verificar la cuenta. Consultá la mesa antes de volver a actuar.'
  } finally {
    if (controller === next) {
      controller = undefined
      reading = false
      busy.value = false
      if (active && (navigationDirty || retire && window.location.hash !== hash)) linkTable()
    }
  }
}

watch(() => props.pendingTable, (pending, previous) => {
  if (pending) {
    if (!handoffCheck.value && !legacyLink.value && !hasTableHandoffMarker(window.location.hash)) number.value = String(pending)
    clearReceipt()
  } else if (previous) linkTable()
}, { immediate: true })

watch(() => props.allowed(), (allowed) => {
  if (allowed && deferredHandoff) linkTable()
})

onMounted(() => {
  linkTable()
  window.addEventListener('hashchange', onHashChange)
})
onUnmounted(() => {
  active = false
  if (reading) controller?.abort()
  window.removeEventListener('hashchange', onHashChange)
})
</script>

<template>
  <section v-return-focus="busy" class="card gomar-feature" aria-labelledby="saved-table-check-heading">
    <h2 id="saved-table-check-heading" tabindex="-1" data-focus-fallback>Cuentas guardadas de mesa</h2>
    <p>Al guardar, los productos pasan del carrito a la cuenta de mesa. Podés consultarla en otra caja del mismo local. No se registra una venta ni un pago.</p>
    <p>Podés retirar una cuenta guardada por error o cancelada. Eso libera la mesa sin cobrar ni facturar.</p>
    <p v-if="!online">Conectate para guardar o consultar cuentas.</p>
    <label>Número de mesa
      <input
        :value="pendingTable ?? number" :aria-invalid="invalidTable || undefined"
        :aria-describedby="invalidTable ? 'table-number-error' : undefined" type="text" inputmode="numeric" pattern="[1-9][0-9]{0,3}" maxlength="4" :disabled="!online || busy || !!pendingTable" @input="editTable"
      />
    </label>
    <p v-if="invalidTable" id="table-number-error" class="error" role="alert">Ingresá un número de mesa del 1 al 9999, sin ceros al principio.</p>
    <div class="gomar-feature-actions">
      <button type="button" :disabled="!online || busy || !!pendingTable || !table || !allowed()" @click="act('read')">Consultar mesa</button>
      <button type="button" :disabled="!online || busy || (!pendingTable && (!table || !cartReady))" @click="act('save')">
        {{ pendingTable && !busy ? 'Reintentar guardar la misma cuenta' : 'Guardar cuenta sin cobro' }}
      </button>
    </div>
    <p v-if="legacyLink">Este enlace solo identifica la mesa. Si la consultás, vas a ver la cuenta actual.</p>
    <p v-if="error" role="alert" class="error">{{ error }}</p>
    <div aria-live="polite">
      <p v-if="busy">Actualizando cuenta de mesa…</p>
      <h3 v-else-if="receipt && online" data-focus-next tabindex="-1">
        {{ receipt.estado === 'retirada' ? 'Cuenta retirada' : receipt.estado === 'finalizada' ? 'Venta registrada' : 'Cuenta guardada' }}: mesa {{ receipt.mesa }}
      </h3>
    </div>
    <div v-if="receipt && online">
      <ul aria-label="Productos de la cuenta guardada">
        <li v-for="item in receipt.items" :key="item.producto_id">{{ item.cantidad }} × {{ item.nombre }} · {{ formatMoney(item.precio_centavos * item.cantidad) }}</li>
      </ul>
      <strong>Total de la cuenta: {{ formatMoney(receipt.total_centavos) }}</strong>
      <p>No es una factura ni acredita un pago.</p>
      <p v-if="receipt.estado !== 'retirada'">
        comprobante fiscal: <strong>{{ fiscalLabels[receipt.estado_fiscal] }}</strong>
        <span v-if="receipt.estado_fiscal === 'needs_reconciliation'"> · verificá la autorización antes de volver a emitir.</span>
      </p>
      <ManualTender
        v-if="allowTender && loaded && (loaded.estado === 'sin_cobro' || loaded.estado === 'con_registros')"
        :key="loaded.id_cuenta" :scope="scope" :table="loaded.mesa" :check="loaded.id_cuenta"
        :total="loaded.total_centavos" :allowed="allowed" :format-money="formatMoney"
        :allow-finalization="allowFinalization" :cart-empty="cartEmpty"
        @active-tender="loaded.estado = $event ? 'con_registros' : 'sin_cobro'"
        @finalized="loaded.estado = 'finalizada'"
      />
      <p v-if="receipt.estado === 'finalizada'" role="status">La mesa quedó libre. Esta acción no emite una factura.</p>
      <p v-if="receipt.estado === 'con_registros'">No se puede retirar una cuenta con registros de pago vigentes.</p>
      <div v-if="loaded?.estado === 'sin_cobro'" data-focus-group>
        <button v-if="!retiring" data-focus-next type="button" :disabled="busy" @click="retiring = true">Retirar cuenta sin cobro</button>
        <fieldset v-else>
          <legend>Confirmá el retiro</legend>
          <p>Retirala solo si se guardó por error o se canceló. Si hubo consumo o pago, no uses esta opción.</p>
          <label>Motivo del retiro
            <select v-model="reason" data-focus-next>
              <option disabled value="">Elegí un motivo</option>
              <option value="saved_in_error">Se guardó por error</option>
              <option value="cancelled">Se canceló sin consumo ni pago</option>
            </select>
          </label>
          <button type="button" :disabled="!reason || busy" @click="act('retire')">Confirmar retiro</button>
          <button type="button" @click="retiring = false; reason = ''">Volver</button>
        </fieldset>
      </div>
    </div>
  </section>
</template>
