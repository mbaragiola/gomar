<script setup lang="ts">
import { computed, ref, watch } from 'vue'

const props = defineProps<{ client: 'claude' | 'codex'; outletName: string }>()
const label = computed(() => props.client === 'claude' ? 'Claude Code' : 'Codex')
const command = computed(() => {
  const url = new URL('/mcp', window.location.origin).href
  return props.client === 'claude'
    ? `claude mcp add --scope user --transport http --client-id turnate-claude turnate "${url}" && claude mcp login turnate`
    : `codex mcp add turnate --url "${url}" --oauth-client-id turnate-codex`
})
const notice = ref('')
watch(() => props.client, () => { notice.value = '' })

async function copy() {
  try {
    await navigator.clipboard.writeText(command.value)
    notice.value = 'Comando copiado.'
  } catch {
    notice.value = 'Seleccioná y copiá el comando.'
  }
}
</script>

<template>
  <section class="subsection mcp-connect" aria-labelledby="mcp-remote-heading">
    <h2 id="mcp-remote-heading">Conectar {{ label }}</h2>
    <p>Ejecutá el comando y autorizá la lectura de <strong>{{ outletName }}</strong> en el navegador.</p>
    <pre class="mcp-connect-secret"><code>{{ command }}</code></pre>
    <button type="button" class="primary" @click="copy">Copiar comando</button>
    <p v-if="notice" role="status">{{ notice }}</p>
  </section>
</template>
