import { useSyncExternalStore } from 'react'
import type { Schemas } from '../api/client'
import { ApiError, NetworkError, get, getImage, request } from '../api/client'
import { Database } from './db'
import { syncPhotos } from './photos'
import { forgetTenants, syncTenant } from './sync'

export type Me = Schemas['Me']

export interface Session {
  /** `start`: not known yet. `login`: nobody is logged in. `unreachable`: first start without a connection. */
  phase: 'start' | 'login' | 'unreachable' | 'ready'
  me?: Me
  db?: Database
  sync: 'idle' | 'running' | 'offline' | 'expired' | 'failed'
  /** Error code if `sync` is `failed`. */
  error?: string
}

/** The server returns here with an error code if a login fails. */
export const loginError = new URLSearchParams(location.search).get('loginError')
if (loginError) history.replaceState(null, '', location.pathname)

const storageKey = 'beekeeper.me'
const interval = 2 * 60_000

let state: Session = { phase: 'start', sync: 'idle' }
const listeners = new Set<() => void>()

function set(change: Partial<Session>) {
  state = { ...state, ...change }
  for (const listener of listeners) listener()
}

export function useSession(): Session {
  return useSyncExternalStore(
    (listener) => {
      listeners.add(listener)
      return () => listeners.delete(listener)
    },
    () => state,
  )
}

/** Starts with the user known from last time, so that the app opens without a connection. */
export function start() {
  const stored = localStorage.getItem(storageKey)
  if (stored) open(JSON.parse(stored) as Me)
  void sync()
  window.addEventListener('storage', (event) => {
    if (event.key === storageKey && event.newValue === null) location.assign('/') // logged out in another tab
  })
  window.addEventListener('online', () => void sync())
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'visible') void sync()
  })
  setInterval(() => {
    if (document.visibilityState === 'visible') void sync()
  }, interval)
}

let loggingOut = false

function open(me: Me) {
  if (loggingOut) return // a synchronisation was still running
  localStorage.setItem(storageKey, JSON.stringify(me))
  if (state.me && state.me.user.id !== me.user.id) {
    location.assign('/') // somebody else logged in, in another tab
    return
  }
  set({ phase: 'ready', me, db: state.db ?? new Database(me.user.id) })
}

let running: Promise<void> | undefined
let again = false

/** Synchronises with the server. During a run, asks for another one afterwards. */
export function sync(): Promise<void> {
  if (running) {
    again = true
    return running
  }
  running = (async () => {
    do {
      again = false
      await locked(run)
    } while (again && state.sync === 'idle')
    running = undefined
  })()
  return running
}

/** Only one tab synchronises at a time. Browsers offer locks only with HTTPS and on localhost. */
async function locked(run: () => Promise<void>): Promise<void> {
  if ('locks' in navigator) await navigator.locks.request('beekeeper-sync', run)
  else await run()
}

async function run() {
  set({ sync: 'running' })
  try {
    const me = await get<Me>('/api/v1/me')
    const user = state.me?.user.id
    open(me)
    if (user !== undefined && user !== me.user.id) return
    const tenants = me.memberships.map((m) => m.tenant.id)
    await forgetTenants(state.db!, tenants)
    await loadAvatar(state.db!, me)
    for (const id of tenants) await syncTenant(state.db!, request, id)
    for (const id of tenants) await syncPhotos(state.db!, request, getImage, id, () => again)
    set({ sync: 'idle', error: undefined })
  } catch (error) {
    if (error instanceof NetworkError) {
      set({ sync: 'offline', phase: state.db ? 'ready' : 'unreachable' })
    } else if (error instanceof ApiError && error.status === 401) {
      set({ sync: 'expired', phase: state.db ? 'ready' : 'login' })
    } else {
      console.error(error)
      set({ sync: 'failed', error: error instanceof ApiError ? error.code : 'internal' })
    }
  }
}

async function loadAvatar(db: Database, me: Me) {
  if (!me.avatar) {
    await db.images.delete('avatar')
    return
  }
  if ((await db.images.get('avatar'))?.checksum === me.avatar) return
  const blob = await getImage('/api/v1/me/avatar')
  if (blob) await db.images.put({ id: 'avatar', checksum: me.avatar, blob })
}

/** Loads the user's memberships and roles after they were changed on this device. */
export async function refreshMe(): Promise<void> {
  open(await get<Me>('/api/v1/me'))
}

/** Changes the user's own profile. This needs a connection. */
export async function changeProfile(method: 'PUT' | 'DELETE', path: '' | '/avatar', body?: unknown): Promise<void> {
  await request(method, `/api/v1/me${path}`, { body })
  const me = await get<Me>('/api/v1/me')
  await loadAvatar(state.db!, me)
  open(me)
}

export function logIn(returnTo = location.pathname) {
  location.assign(`/auth/login?${new URLSearchParams({ returnTo })}`)
}

/** Ends the session, also at the login provider, and removes the user's data from this device. */
export async function logOut() {
  let next = '/'
  try {
    const { body } = await request<Schemas['LogoutResult']>('POST', '/auth/logout')
    next = body.providerLogoutUrl ?? next
  } catch (error) {
    if (!(error instanceof ApiError) || error.status !== 401) throw error
  }
  loggingOut = true
  localStorage.removeItem(storageKey)
  await state.db?.delete()
  location.assign(next)
}
