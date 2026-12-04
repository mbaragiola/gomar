<script setup lang="ts">
import { computed, ref, watch } from 'vue'

const props = defineProps<{ client: 'claude' | 'codex' | 'antigravity'; outletName: string }>()
const labels = { claude: 'Claude Code', codex: 'Codex', antigravity: 'Antigravity Desktop' }
const label = computed(() => labels[props.client])
const command = computed(() => {
  const url = new URL('/mcp', window.location.origin).href
  if (props.client === 'antigravity') {
    return JSON.stringify({ mcpServers: { turnate: { serverUrl: url } } }, null, 2)
  }
  return props.client === 'claude'
    ? `claude mcp add --scope user --transport http --client-id turnate-claude turnate "${url}" && claude mcp login turnate`
    : `codex mcp add turnate --url "${url}" --oauth-client-id turnate-codex`
})
const notice = ref('')
watch(() => props.client, () => { notice.value = '' })

async function copy() {
  try {
    await navigator.clipboard.writeText(command.value)
    notice.value = 'Copiado.'
  } catch {
    notice.value = 'Seleccioná y copiá el texto.'
  }
}
</script>

<template>
  <section class="subsection mcp-connect" aria-labelledby="mcp-remote-heading">
    <h2 id="mcp-remote-heading">Conectar {{ label }}</h2>
    <ol v-if="client === 'antigravity'">
      <li>En Antigravity Desktop, abrí <strong>Plugins → Installed → MCP Servers</strong>. Elegí <strong>Copy Config File Path</strong> para ubicar el archivo <code>mcp_config.json</code>.</li>
      <li>Si el archivo está vacío, pegá esta configuración completa. Si ya lo usás, agregá la entrada <code>turnate</code> dentro de <code>mcpServers</code>. Volvé a abrir Antigravity.</li>
      <li>Elegí <strong>Authenticate</strong> junto a Turnate y autorizá la lectura de <strong>{{ outletName }}</strong> en el navegador.</li>
      <li>Copiá el código que muestra Google, pegalo en Antigravity y elegí <strong>Submit</strong>.</li>
    </ol>
    <p v-else>Ejecutá el comando y autorizá la lectura de <strong>{{ outletName }}</strong> en el navegador.</p>
    <pre class="mcp-connect-secret"><code>{{ command }}</code></pre>
    <button type="button" class="primary" @click="copy">{{ client === 'antigravity' ? 'Copiar configuración' : 'Copiar comando' }}</button>
    <p v-if="notice" role="status">{{ notice }}</p>
  </section>
</template>
