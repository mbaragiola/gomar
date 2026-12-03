export interface WorkspaceSelection { entity: number; outlet: number }
export type WorkspaceReference = number | string
export interface WorkspaceLink { entity: WorkspaceReference; outlet: WorkspaceReference }
export type WorkspaceEntry = WorkspaceLink | 'invalid' | undefined

const slot = 'gomar.workspace-entry.v1'
const lifetime = 5 * 60 * 1000
const positiveID = (text: string) => /^[1-9][0-9]{0,15}$/.test(text) && Number.isSafeInteger(Number(text))

function workspaceReference(value: string): WorkspaceReference | undefined {
  if (positiveID(value)) return Number(value)
  if (/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(value)) return value.toLowerCase()
}

export function matchesWorkspaceReference(row: { id: number; uuid?: string }, reference: WorkspaceReference): boolean {
  return typeof reference === 'number' ? row.id === reference : row.uuid === reference
}

export function workspaceQuery(search: string, hash = ''): WorkspaceEntry {
  const params = new URLSearchParams(search)
  if (!params.has('entidad') && !params.has('local')) return undefined
  const match = /^\?(?:entidad=([0-9A-Fa-f-]+)&local=([0-9A-Fa-f-]+)|local=([0-9A-Fa-f-]+)&entidad=([0-9A-Fa-f-]+))$/.exec(search)
  const entity = workspaceReference(match?.[1] ?? match?.[4] ?? '')
  const outlet = workspaceReference(match?.[2] ?? match?.[3] ?? '')
  if (hash || entity === undefined || outlet === undefined) return 'invalid'
  return { entity, outlet }
}

export function workspaceHref(target: WorkspaceLink, register = false): string {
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
    const parts = /^([0-9]{1,16}):(\?[0-9a-f=&a-z-]+)$/i.exec(stored)
    if (!parts || Number(parts[1]) <= now || Number(parts[1]) > now + lifetime) return 'invalid'
    return workspaceQuery(parts[2]) ?? 'invalid'
  } catch {
    return undefined
  }
}

export function carryWorkspaceEntry(win: Window, target: WorkspaceLink, now = Date.now()): boolean {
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
