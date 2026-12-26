import type { Me } from '../data/session'

const storageKey = 'beekeeper.tenant'

/** The tenant that was used last on this device, or the first one. */
export function currentTenant(me: Me) {
  const id = localStorage.getItem(storageKey)
  return me.memberships.find((m) => m.tenant.id === id) ?? me.memberships[0]
}

export const rememberTenant = (id: string) => localStorage.setItem(storageKey, id)
