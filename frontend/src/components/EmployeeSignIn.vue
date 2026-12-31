<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { useFieldFeedback } from '../fieldFeedback'
import { ApiError, request } from '../api'

const emit = defineEmits<{ cancel: []; authenticated: [] }>()
const organization = ref('')
const username = ref('')
const password = ref('')
const repeated = ref('')
const changing = ref(false)
const busy = ref(false)
const error = ref('')
const notice = ref('')
const { fieldForm, fieldId, fieldError, fieldAttrs, clearField, rejectField } =
  useFieldFeedback<'organization' | 'username' | 'credentials' | 'password' | 'repeated'>()
let attempt = 0
function clear() {
  attempt++
  clearField()
  notice.value = error.value = ''
  password.value = ''
  repeated.value = ''
  changing.value = false
  busy.value = false
}
onMounted(() => window.addEventListener('pagehide', clear))
onBeforeUnmount(() => {
  window.removeEventListener('pagehide', clear)
  clear()
})
async function submit() {
  if (busy.value) return
  clearField()
  error.value = ''
  notice.value = ''
  const replacing = changing.value
  if (replacing && password.value !== repeated.value) {
    rejectField('repeated', 'Las contraseñas no coinciden.')
    return
  }
  const org = Number(organization.value)
  if (!replacing && (!/^\d+$/.test(organization.value) || !Number.isSafeInteger(org) || org <= 0)) {
    rejectField('organization', 'Ingresá el número de organización que te dieron.')
    return
  }
  // Match employeeHandle after the server's trim and lowercase step.
  if (!replacing && !/^[a-z0-9][a-z0-9._-]{2,47}$/.test(username.value.trim().toLowerCase())) {
    rejectField('username', 'Usá de 3 a 48 caracteres. Empezá con una letra de la A a la Z o un número. Después también podés usar punto, guion o guion bajo.')
    return
  }
  const body = replacing ? { password: password.value } : { organization: org, username: username.value, password: password.value }
  password.value = ''
  repeated.value = ''
  busy.value = true
  const generation = ++attempt
  try {
    const result = await request<{ status: string }>('/auth/employee/' + (replacing ? 'password' : 'login'), {
      method: 'POST', cache: 'no-store', body: JSON.stringify(body),
    })
    if (generation !== attempt) return
    if (!replacing && result.status === 'change_password') changing.value = true
    else if (replacing && result.status === 'password_changed') {
      changing.value = false
      notice.value = 'Guardaste la contraseña. Ingresá con tu nueva contraseña.'
    } else if (!replacing && result.status === 'authenticated') emit('authenticated')
    else error.value = 'No pude comprobar el resultado.'
  } catch (cause) {
    if (generation !== attempt) return
    if (replacing && cause instanceof ApiError && cause.status === 401) {
      changing.value = false
      error.value = 'El permiso para cambiar la contraseña venció. Pedile una nueva contraseña temporal a tu administrador.'
    } else if (replacing && cause instanceof ApiError && cause.status === 422) {
      rejectField('password', cause.message)
    } else if (!replacing && cause instanceof ApiError && cause.status === 401) {
      rejectField('credentials', cause.message)
    } else error.value = cause instanceof ApiError ? cause.message : 'No pude completar el ingreso.'
  } finally {
    if (generation === attempt) busy.value = false
  }
}
</script>

<template>
  <form ref="fieldForm" class="stack" aria-label="Ingreso de empleados" @submit.prevent="submit">
    <h2>{{ changing ? 'Elegí tu nueva contraseña' : 'Ingresá como empleado' }}</h2>
    <template v-if="changing">
      <p>Por ahora solo podés cambiar la contraseña. Después vas a ingresar con la nueva.</p>
      <label>Nueva contraseña
        <input
          v-model="password" v-bind="fieldAttrs('password', 'employee-password-help')" type="password" autocomplete="new-password"
          minlength="12" maxlength="256" required :disabled="busy" @input="clearField()"
        />
      </label>
      <p id="employee-password-help">Usá al menos 12 caracteres y una contraseña distinta de la temporal.</p>
      <label>Repetí la contraseña
        <input
          v-model="repeated" v-bind="fieldAttrs('repeated')" type="password" autocomplete="new-password"
          minlength="12" maxlength="256" required :disabled="busy" @input="clearField('repeated')"
        />
      </label>
    </template>
    <template v-else>
      <label>Número de organización<input v-model="organization" v-bind="fieldAttrs('organization')" :disabled="busy" inputmode="numeric" autocomplete="off" required @input="clearField('organization', 'credentials')" /></label>
      <label>Usuario de empleado
        <input
          v-model="username" v-bind="fieldAttrs(['username', 'credentials'])" :disabled="busy"
          autocomplete="username" maxlength="48" required @input="clearField('username', 'credentials')"
        />
      </label>
      <label>Contraseña de empleado<input v-model="password" v-bind="fieldAttrs('credentials')" :disabled="busy" type="password" autocomplete="current-password" maxlength="256" required @input="clearField('credentials')" /></label>
    </template>
    <p v-if="notice" role="status">{{ notice }}</p>
    <p v-if="fieldError" :id="fieldId" class="error" role="alert">{{ fieldError }}</p>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <button class="primary" :disabled="busy">{{ changing ? 'Guardar nueva contraseña' : 'Ingresar al trabajo' }}</button>
    <button type="button" class="secondary" :disabled="busy" @click="emit('cancel')">Volver a opciones de ingreso</button>
  </form>
</template>
