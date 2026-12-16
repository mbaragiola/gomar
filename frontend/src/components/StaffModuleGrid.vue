<script setup lang="ts">
interface StaffModule {
  readonly id: string;
  readonly label: string;
  readonly detail?: string;
  readonly href?: string;
}

defineProps<{
  branch: string;
  modules: readonly StaffModule[];
}>();

const emit = defineEmits<{
  select: [id: string];
}>();

function hasHref(href?: string): href is string {
  return typeof href === 'string' && href.length > 0;
}

function handleSelect(id: string): void {
  emit('select', id);
}
</script>

<template>
  <section class="staff-modules" aria-labelledby="staff-modules-heading">
    <header class="modules-header">
      <h2 id="staff-modules-heading" class="section-heading" tabindex="-1">
        Módulos del local
      </h2>
      <p v-if="branch" class="branch-badge">
        <span class="branch-prefix">Local activo</span>
        <span class="branch-separator" aria-hidden="true">·</span>
        <span class="branch-name">{{ branch }}</span>
      </p>
    </header>

    <ul v-if="modules.length > 0" class="module-grid" role="list">
      <li v-for="mod in modules" :key="mod.id" class="module-item">
        <component
          :is="hasHref(mod.href) ? 'a' : 'button'"
          :href="hasHref(mod.href) ? mod.href : undefined"
          :type="hasHref(mod.href) ? undefined : 'button'"
          class="module-tile"
          :data-module="mod.id"
          @click="!hasHref(mod.href) && handleSelect(mod.id)"
        >
          <span class="module-icon" aria-hidden="true">
            <svg
              width="40"
              height="40"
              viewBox="0 0 40 40"
              fill="none"
              stroke="currentColor"
              stroke-width="1.75"
              stroke-linecap="round"
              stroke-linejoin="round"
              aria-hidden="true"
              focusable="false"
            >
              <template v-if="mod.id === 'caja'">
                <rect x="5" y="24" width="30" height="10" rx="2" />
                <line x1="16" y1="29" x2="24" y2="29" />
                <path d="M8 24L10.5 14C10.8 12.8 11.8 12 13 12H27C28.2 12 29.2 12.8 29.5 14L32 24" />
                <rect x="14" y="6" width="12" height="6" rx="1.2" />
                <line x1="14" y1="16.5" x2="16" y2="16.5" />
                <line x1="19" y1="16.5" x2="21" y2="16.5" />
                <line x1="24" y1="16.5" x2="26" y2="16.5" />
                <line x1="14" y1="20" x2="16" y2="20" />
                <line x1="19" y1="20" x2="21" y2="20" />
                <line x1="24" y1="20" x2="26" y2="20" />
              </template>

              <template v-else-if="mod.id === 'documentos'">
                <path d="M11 6H23L31 14V32C31 33.1 30.1 34 29 34H11C9.9 34 9 33.1 9 32V8C9 6.9 9.9 6 11 6Z" />
                <path d="M23 6V12C23 13.1 23.9 14 25 14H31" />
                <line x1="14" y1="19" x2="26" y2="19" />
                <line x1="14" y1="24" x2="26" y2="24" />
                <line x1="14" y1="29" x2="21" y2="29" />
              </template>

              <template v-else-if="mod.id === 'pagos'">
                <rect x="5" y="9" width="30" height="22" rx="3" />
                <line x1="5" y1="16" x2="35" y2="16" />
                <rect x="10" y="21" width="6" height="4.5" rx="1" />
                <line x1="21" y1="24.5" x2="29" y2="24.5" />
              </template>

              <template v-else-if="mod.id === 'conciliacion'">
                <circle cx="20" cy="8.5" r="1.5" />
                <line x1="20" y1="10" x2="20" y2="33" />
                <line x1="13" y1="33" x2="27" y2="33" />
                <line x1="9" y1="13" x2="31" y2="13" />
                <path d="M10 13L6.5 22.5M10 13L13.5 22.5" />
                <path d="M5.5 22.5C5.5 25.5 7.5 27 10 27C12.5 27 14.5 25.5 14.5 22.5H5.5Z" />
                <path d="M30 13L26.5 22.5M30 13L33.5 22.5" />
                <path d="M25.5 22.5C25.5 25.5 27.5 27 30 27C32.5 27 34.5 25.5 34.5 22.5H25.5Z" />
              </template>

              <template v-else-if="mod.id === 'ventas'">
                <path d="M6 8V32H34" />
                <path d="M10 26L17 19L22 23L32 12" />
                <path d="M26 12H32V18" />
              </template>

              <template v-else-if="mod.id === 'stock'">
                <path d="M20 6L33 13V27L20 34L7 27V13L20 6Z" />
                <path d="M7 13L20 20L33 13" />
                <line x1="20" y1="20" x2="20" y2="34" />
                <line x1="13.5" y1="9.5" x2="26.5" y2="16.5" />
              </template>

              <template v-else-if="mod.id === 'delivery'">
                <path d="M9.3 28H7C5.9 28 5 27.1 5 26V12C5 10.9 5.9 10 7 10H23V28H15.7" />
                <path d="M23 15H29.5L34.5 20.5V26C34.5 27.1 33.6 28 32.5 28H31.4" />
                <line x1="23" y1="21" x2="34.5" y2="21" />
                <line x1="23" y1="28" x2="25" y2="28" />
                <circle cx="12.5" cy="28" r="3.2" />
                <circle cx="28.2" cy="28" r="3.2" />
              </template>

              <template v-else-if="mod.id === 'reservas'">
                <rect x="6" y="9" width="28" height="25" rx="3" />
                <line x1="6" y1="16.5" x2="34" y2="16.5" />
                <line x1="13" y1="6" x2="13" y2="12" />
                <line x1="27" y1="6" x2="27" y2="12" />
                <path d="M15.5 25.5L18.5 28.5L25 22" />
              </template>

              <template v-else-if="mod.id === 'empleados'">
                <circle cx="15.5" cy="13.5" r="4.5" />
                <path d="M6.5 32C6.5 26.5 10.5 23 15.5 23C20.5 23 24.5 26.5 24.5 32" />
                <circle cx="26" cy="15" r="3.5" />
                <path d="M25.5 23.5C29.8 23.8 33.5 26.8 33.5 32" />
              </template>

              <template v-else-if="mod.id === 'manual'">
                <path d="M20 11C16.5 9 11 8.5 6 9.5V30.5C11 29.5 16.5 30 20 32" />
                <path d="M20 11C23.5 9 29 8.5 34 9.5V30.5C29 29.5 23.5 30 20 32" />
                <line x1="20" y1="11" x2="20" y2="32" />
                <path d="M10.5 15.5C12.5 15.2 14.5 15.4 16 16" />
                <path d="M10.5 21.5C12.5 21.2 14.5 21.4 16 22" />
                <path d="M24 16C25.5 15.4 27.5 15.2 29.5 15.5" />
                <path d="M24 22C25.5 21.4 27.5 21.2 29.5 21.5" />
              </template>

              <template v-else-if="mod.id === 'proveedores'">
                <path d="M6 15L9 8H31L34 15" />
                <path d="M6 15C6 17.5 8.3 19 10.7 19C13 19 15.3 17.5 15.3 15C15.3 17.5 17.7 19 20 19C22.3 19 24.7 17.5 24.7 15C24.7 17.5 27 19 29.3 19C31.7 19 34 17.5 34 15" />
                <path d="M8.5 18.8V33H31.5V18.8" />
                <line x1="6" y1="33" x2="34" y2="33" />
                <path d="M16.5 33V24.5C16.5 23.7 17.2 23 18 23H22C22.8 23 23.5 23.7 23.5 24.5V33" />
              </template>

              <template v-else-if="mod.id === 'accesos'">
                <path d="M20 6L32 10.5V19.5C32 27 26.8 31.8 20 34.5C13.2 31.8 8 27 8 19.5V10.5L20 6Z" />
                <circle cx="20" cy="18" r="2.5" />
                <line x1="20" y1="20.5" x2="20" y2="25.5" />
              </template>

              <template v-else>
                <rect x="7" y="7" width="11" height="11" rx="2.5" />
                <rect x="22" y="7" width="11" height="11" rx="2.5" />
                <rect x="7" y="22" width="11" height="11" rx="2.5" />
                <rect x="22" y="22" width="11" height="11" rx="2.5" />
              </template>
            </svg>
          </span>

          <span class="module-content">
            <span class="module-label">{{ mod.label }}</span>
            <span v-if="mod.detail" class="module-detail">{{ mod.detail }}</span>
          </span>
        </component>
      </li>
    </ul>

    <div v-else class="empty-state">
      <p class="empty-message">No tenés módulos disponibles para este local.</p>
    </div>
  </section>
</template>

<style scoped>
.staff-modules {
  --_text: var(--ink, currentColor);
  --_surface: var(--dashboard-paper, var(--paper, transparent));
  --_line: var(--line, rgba(128, 128, 128, 0.28));
  --_control-line: var(--dashboard-control-line, var(--control-line, rgba(110, 133, 119, 1)));
  --_line-strong: var(--line, rgba(128, 128, 128, 0.5));
  --_muted: var(--_text);
  --_surface-hover: rgba(128, 128, 128, 0.06);
  --_surface-active: rgba(128, 128, 128, 0.11);

  color: var(--_text);
  font-family: inherit;
  width: 100%;
  max-width: 78rem;
  margin-inline: auto;
  padding: clamp(1.25rem, 3vw, 2.5rem) 0;
  box-sizing: border-box;
}

@supports (color: color-mix(in srgb, currentColor 10%, transparent)) {
  .staff-modules {
    --_line: var(--dashboard-line, var(--line, color-mix(in srgb, var(--_text) 16%, transparent)));
    --_control-line: var(--dashboard-control-line, var(--control-line, color-mix(in srgb, var(--_text) 52%, transparent)));
    --_line-strong: var(--dashboard-accent, color-mix(in srgb, var(--_text) 34%, transparent));
    --_muted: var(--muted, var(--_text));
    --_surface-hover: color-mix(in srgb, var(--_text) 4%, var(--_surface));
    --_surface-active: color-mix(in srgb, var(--_text) 8%, var(--_surface));
  }
}

.modules-header {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  justify-content: space-between;
  gap: 0.75rem 1.25rem;
  padding-bottom: 1.25rem;
  margin-bottom: 1.5rem;
  border-bottom: 1px solid var(--_line);
}

.section-heading {
  margin: 0;
  font-size: clamp(1.375rem, 1.15rem + 0.8vw, 1.875rem);
  font-weight: 650;
  line-height: 1.2;
  letter-spacing: -0.02em;
  color: var(--_text);
  border-radius: 0.25rem;
}

.section-heading:focus {
  outline: none;
}

.section-heading:focus-visible {
  outline: 2px solid var(--_text);
  outline-offset: 4px;
}

.branch-badge {
  margin: 0;
  display: inline-flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 0.375rem;
  padding: 0.375rem 0.75rem;
  border: 1px solid var(--_line);
  border-radius: 999px;
  background-color: var(--_surface);
  font-size: 0.875rem;
  line-height: 1.3;
  max-width: 100%;
}

.branch-prefix,
.branch-separator {
  color: var(--_muted);
}

.branch-name {
  font-weight: 600;
  color: var(--_text);
  overflow-wrap: anywhere;
}

.module-grid {
  list-style: none;
  margin: 0;
  padding: 0;
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0.875rem;
}

.module-item {
  min-width: 0;
  display: flex;
}

.module-tile {
  appearance: none;
  -webkit-appearance: none;
  box-sizing: border-box;
  width: 100%;
  position: relative;
  min-height: 8.5rem;
  margin: 0;
  padding: 1.25rem;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  justify-content: flex-start;
  gap: 0.9375rem;
  border: 1px solid var(--_control-line);
  border-radius: 0.875rem;
  background-color: var(--_surface);
  color: var(--_text);
  font: inherit;
  text-align: left;
  text-decoration: none;
  cursor: pointer;
}

@media (hover: hover) {
  .module-tile:hover {
    background-color: var(--_surface-hover);
    border-color: var(--_line-strong);
  }
}

.module-tile:active {
  background-color: var(--_surface-active);
  border-color: var(--_line-strong);
}

.module-tile:focus-visible {
  outline: 2px solid var(--_text);
  outline-offset: 2px;
  border-color: var(--_line-strong);
}

@media (forced-colors: active) {
  .module-tile {
    border-color: ButtonBorder;
  }

  .module-tile:focus-visible {
    outline: 2px solid Highlight;
    outline-offset: 2px;
  }
}

.module-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 40px;
  height: 40px;
  flex-shrink: 0;
  border-radius: 9px;
  background: var(--dashboard-icon-bg, var(--panel));
  color: var(--dashboard-accent, var(--green));
}

.module-icon svg {
  display: block;
  width: 31px;
  height: 31px;
}

.module-tile::after {
  content: "";
  position: absolute;
  inset: 1.2rem 1.2rem auto auto;
  width: .45rem;
  height: .45rem;
  border: solid var(--_muted);
  border-width: 1.5px 1.5px 0 0;
  transform: rotate(45deg);
}

.module-content {
  display: flex;
  flex-direction: column;
  gap: 0.3125rem;
  min-width: 0;
  width: 100%;
}

.module-label {
  display: block;
  font-size: 1rem;
  font-weight: 600;
  line-height: 1.3;
  letter-spacing: -0.01em;
  color: var(--_text);
  overflow-wrap: break-word;
}

.module-detail {
  display: block;
  font-size: 0.875rem;
  font-weight: 400;
  line-height: 1.45;
  color: var(--_muted);
  overflow-wrap: break-word;
}

.empty-state {
  padding: 2.5rem 1.5rem;
  border: 1px solid var(--_line);
  border-radius: 0.875rem;
  background-color: var(--_surface);
}

.empty-message {
  margin: 0;
  font-size: 0.9375rem;
  line-height: 1.5;
  color: var(--_muted);
}

@media (max-width: 345px) {
  .module-tile { padding: .875rem; }
}

@media (min-width: 768px) {
  .modules-header {
    margin-bottom: 1.75rem;
  }

  .module-grid {
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 1.125rem;
  }

  .module-tile {
    min-height: 10rem;
    padding: 1.375rem 1.5rem;
    gap: 1.0625rem;
  }
}

</style>
