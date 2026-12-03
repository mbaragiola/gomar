<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { ApiError, request } from '../api'

interface ProductStock {
  producto_id: number
  nombre: string
  activo: boolean
  minimo: number
  saldo: number
  aviso?: 'negativo' | 'bajo'
}

interface Stock {
  activo: boolean
  productos: ProductStock[]
}

const props = defineProps<{ entity: number; outlet: number }>()
const current = ref<Stock | null>(null)
const pending = ref(false)
const error = ref('')
const name = ref('')
const appliedName = ref('')
const nameTooLong = computed(() => Array.from(name.value.trim()).length > 120)
const nameCounts = computed(() => {
  const counts = new Map<string, number>()
  for (const product of current.value?.productos ?? []) {
    const key = product.nombre.toLocaleLowerCase('es-AR')
    counts.set(key, (counts.get(key) ?? 0) + 1)
  }
  return counts
})
let task: AbortController | null = null
const format = new Intl.NumberFormat('es-AR')

async function readStock() {
  task?.abort()
  const next = new AbortController()
  task = next
  current.value = null
  error.value = ''
  pending.value = true
  try {
    const query = appliedName.value ? `?${new URLSearchParams({ q: appliedName.value })}` : ''
    const view = await request<Stock>(`/entities/${props.entity}/outlets/${props.outlet}/pos/stock${query}`, {
      cache: 'no-store', signal: next.signal,
    })
    if (task !== next || next.signal.aborted) return
    if (typeof view.activo !== 'boolean' || !Array.isArray(view.productos)) throw new Error('Invalid stock view.')
    current.value = view
  } catch (err) {
    if (task !== next || next.signal.aborted) return
    error.value = err instanceof ApiError && err.status === 404
      ? 'El stock no está habilitado para este local.'
      : 'No se pudo cargar el stock. Volvé a intentar.'
  } finally {
    if (task === next) {
      task = null
      pending.value = false
    }
  }
}

function searchStock() {
  if (nameTooLong.value) return
  appliedName.value = name.value.trim()
  void readStock()
}

watch(() => [props.entity, props.outlet], () => {
  name.value = ''
  appliedName.value = ''
  void readStock()
}, { immediate: true })
onBeforeUnmount(() => {
  task?.abort()
  task = null
})
</script>

<template>
  <section class="card gomar-feature" aria-label="Stock del local">
    <div class="section-heading">
      <div><p class="eyebrow">MOSTRADOR</p><h2>Stock del local</h2></div>
      <button type="button" :disabled="pending" @click="readStock">{{ error ? 'Reintentar' : 'Actualizar stock' }}</button>
    </div>
    <p class="muted">El saldo es estimado. Puede no incluir ventas de caja que todavía no se sincronizaron.</p>
    <form role="search" @submit.prevent="searchStock">
      <label for="stock-product-name">Nombre del producto</label>
      <input id="stock-product-name" v-model="name" type="search" :aria-invalid="nameTooLong" :aria-describedby="nameTooLong ? 'stock-name-length' : undefined" />
      <button type="submit" :disabled="nameTooLong">Buscar</button>
      <p v-if="nameTooLong" id="stock-name-length" role="alert">Escribí hasta 120 caracteres.</p>
    </form>
    <p v-if="pending" role="status">Cargando stock…</p>
    <p v-else-if="error" role="alert">{{ error }}</p>
    <p v-else-if="current && !current.activo">El seguimiento de stock está desactivado para este local.</p>
    <p v-else-if="current && !current.productos.length">{{ appliedName ? 'No encontramos productos con ese nombre.' : 'Todavía no hay productos con seguimiento de stock.' }}</p>
    <ul v-else-if="current" class="gomar-feature-list">
      <li v-for="item in current.productos" :key="item.producto_id" class="gomar-feature-article">
        <div class="section-heading">
          <h3>{{ item.nombre }}<small v-if="(nameCounts.get(item.nombre.toLocaleLowerCase('es-AR')) ?? 0) > 1"> · Producto {{ item.producto_id }}</small></h3>
          <span v-if="!item.activo">Inactivo</span>
        </div>
        <p>Saldo estimado: {{ format.format(item.saldo) }} · Mínimo: {{ format.format(item.minimo) }}</p>
        <p v-if="item.aviso === 'negativo'" class="error">Stock negativo. Revisá el saldo.</p>
        <p v-else-if="item.aviso === 'bajo'" class="error">Stock por debajo del mínimo.</p>
      </li>
    </ul>
  </section>
</template>
