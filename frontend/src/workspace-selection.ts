export interface WorkspaceSelection { entity: number; outlet: number }
export type WorkspaceEntry = WorkspaceSelection | 'invalid' | undefined

const slot = 'gomar.workspace-entry.v1'
const lifetime = 5 * 60 * 1000
const positiveID = (text: string) => /^[1-9][0-9]{0,15}$/.test(text) && Number.isSafeInteger(Number(text))

// Only these two exact numeric labels are a possible workspace link. This
// isn't a redirect target, bearer credential, tenant assignment or slug.
export function workspaceQuery(search: string, hash = ''): WorkspaceEntry {
  const params = new URLSearchParams(search)
  if (!params.has('entidad') && !params.has('local')) return undefined
  const match = /^\?(?:entidad=([1-9][0-9]*)&local=([1-9][0-9]*)|local=([1-9][0-9]*)&entidad=([1-9][0-9]*))$/.exec(search)
  const entity = match?.[1] ?? match?.[4] ?? ''
  const outlet = match?.[2] ?? match?.[3] ?? ''
  if (hash || !positiveID(entity) || !positiveID(outlet)) return 'invalid'
  return { entity: Number(entity), outlet: Number(outlet) }
}

export function workspaceHref(target: WorkspaceSelection, register = false): string {
  return `${register ? '/pos' : '/'}?entidad=${target.entity}&local=${target.outlet}`
}

export function initialWorkspaceEntry(win: Window, now = Date.now()): WorkspaceEntry {
  if (win.location.pathname !== '/') return undefined
  const entry = workspaceQuery(win.location.search, win.location.hash)
  if (entry || win.location.search || win.location.hash) return entry
  try {
    const stored = win.sessionStorage.getItem(slot)
    win.sessionStorage.removeItem(slot)
    if (!stored) return undefined
    const parts = /^([0-9]{1,16}):(\?entidad=[0-9]+&local=[0-9]+)$/.exec(stored)
    if (!parts || Number(parts[1]) <= now || Number(parts[1]) > now + lifetime) return 'invalid'
    return workspaceQuery(parts[2]) ?? 'invalid'
  } catch {
    return undefined
  }
}

export function carryWorkspaceEntry(win: Window, target: WorkspaceSelection, now = Date.now()): boolean {
  try {
    const hint = `${now + lifetime}:${workspaceHref(target).slice(1)}`
    win.sessionStorage.setItem(slot, hint)
    return win.sessionStorage.getItem(slot) === hint
  } catch {
    return false
  }
}

export function clearWorkspaceEntry(win: Window) {
  try { win.sessionStorage.removeItem(slot) } catch { /* storage may be disabled */ }
  if (win.location.pathname === '/' && workspaceQuery(win.location.search, win.location.hash)) {
    win.history.replaceState(win.history.state, '', '/')
  }
}
