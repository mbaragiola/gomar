import { nextTick, type ObjectDirective } from 'vue'

// A native disabled button can lose focus before a request finishes. Remember
// it across renders, but leave focus alone if the user has moved elsewhere.
type Origin = { button: HTMLButtonElement, group: HTMLElement | null }
const origins = new WeakMap<HTMLElement, Origin>()

const openers = new WeakMap<HTMLElement, HTMLButtonElement>()

export const vReturnFocus: ObjectDirective<HTMLElement, boolean> = {
  mounted(root) {
    root.dataset.focusScope = ''
  },
  beforeUpdate(root) {
    const button = document.activeElement
    if (button instanceof HTMLButtonElement && button.closest('[data-focus-scope]') === root) {
      origins.set(root, { button, group: button.closest('[data-focus-group], [data-focus-scope]') })
    } else if (button !== document.body) {
      origins.delete(root)
    }
  },
  updated(root, { value: busy }) {
    if (busy) return
    const origin = origins.get(root)
    origins.delete(root)
    if (!origin || (document.activeElement !== document.body && document.activeElement !== origin.button)) return
    const panel = root.querySelector<HTMLElement>('[data-focus-panel]')
    if (origin.button.hasAttribute('data-focus-open') && panel) {
      openers.set(root, origin.button)
      panel.focus()
      return
    }
    if (!panel && openers.has(root)) {
      const opener = openers.get(root)!
      openers.delete(root)
      if (opener.isConnected && !opener.disabled) {
        opener.focus()
        return
      }
    }
    if (origin.button.isConnected && !origin.button.matches(':disabled')) {
      origin.button.focus()
      return
    }
    const selector = '[data-focus-next]:not(:disabled)'
    const local = origin.group !== root && origin.group?.isConnected && origin.group.querySelector<HTMLElement>(selector)
    const target = local || Array.from(root.querySelectorAll<HTMLElement>(selector))
      .find(el => el.closest('[data-focus-scope]') === root)
    const destination = target ?? root.querySelector<HTMLElement>('[data-focus-fallback]')
    destination?.focus()
  },
  beforeUnmount(root) {
    // A successful table finalization removes the entire payment panel.
    if (!root.hasAttribute('data-focus-parent') || !origins.has(root)) return
    const parent = root.parentElement?.closest('[data-focus-scope]')
    if (!parent) return
    void nextTick(() => {
      if (parent.isConnected && document.activeElement === document.body) {
        parent.querySelector<HTMLElement>('[data-focus-next]')?.focus()
      }
    })
  },
}
