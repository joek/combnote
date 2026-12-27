import type { Request, Schemas } from '../api/client'
import { ApiError } from '../api/client'
import type { Change, Database, Key, RecordRow } from './db'
import { keyOf } from './store'
import type { Input, Stored } from './types'
import { recordTypes, sameContent, toInput, typeOrder } from './types'

const pageSize = 500

/** Loads what is new on the server and sends the local changes. */
export async function syncTenant(db: Database, request: Request, tenantId: string): Promise<void> {
  // Loading first: after the server was restored from a backup, new changes could
  // otherwise make the outdated cursor look valid.
  await pull(db, request, tenantId)
  if ((await db.changes.where({ tenantId }).count()) === 0) return
  await push(db, request, tenantId)
  await pull(db, request, tenantId)
}

/** Removes the local data of tenants the user no longer belongs to. */
export async function forgetTenants(db: Database, keep: string[]): Promise<void> {
  const tables = [db.records, db.changes, db.tenants, db.drafts, db.draftPhotos, db.uploads, db.thumbnails]
  await db.transaction('rw', tables, async () => {
    for (const table of tables) await table.where('tenantId').noneOf(keep).delete()
  })
}

async function pull(db: Database, request: Request, tenantId: string): Promise<void> {
  let cursor = (await db.tenants.get(tenantId))?.cursor
  let restart = false
  for (let hasMore = true; hasMore; ) {
    const query = new URLSearchParams({ limit: String(pageSize) })
    if (cursor !== undefined) query.set('cursor', cursor)
    let page: Schemas['Changes']
    try {
      page = (await request<Schemas['Changes']>('GET', `/api/v1/tenants/${tenantId}/changes?${query}`)).body
    } catch (error) {
      if (!(error instanceof ApiError) || error.code !== 'cursor_gone' || cursor === undefined) throw error
      cursor = undefined
      restart = true
      continue
    }
    await db.transaction('rw', db.records, db.tenants, async () => {
      if (restart) await db.records.where({ tenantId }).delete()
      await store(db, tenantId, page)
      const syncedAt = page.hasMore ? (await db.tenants.get(tenantId))?.syncedAt : Date.now()
      await db.tenants.put({ tenantId, cursor: page.nextCursor, syncedAt })
    })
    restart = false
    cursor = page.nextCursor
    hasMore = page.hasMore
  }
}

async function store(db: Database, tenantId: string, page: Schemas['Changes']): Promise<void> {
  const rows: RecordRow[] = typeOrder.flatMap((type) =>
    page[recordTypes[type].list].map((data) => ({ tenantId, type, id: data.id, data: data as Stored })),
  )
  const old = await db.records.bulkGet(rows.map(keyOf))
  rows.forEach((row, i) => {
    if (old[i]?.data.version === row.data.version) row.revision = old[i].revision
  })
  await db.records.bulkPut(rows)
  await db.records.bulkDelete(page.deleted.map((d): Key => [tenantId, d.type, d.id]))
}

async function push(db: Database, request: Request, tenantId: string): Promise<void> {
  for (;;) {
    const change = next(await db.changes.where({ tenantId }).toArray())
    if (!change) return
    await send(db, request, change)
  }
}

/** Selects the change to send next: first new records, those that others refer to
 * before the others, then changed ones, and deletions last. */
export function next(changes: Change[]): Change | undefined {
  const created = new Set(changes.filter((c) => c.op === 'create').map((c) => c.id))
  const deleted = changes.filter((c) => c.op === 'delete' && !c.problem)
  const ready = changes.filter((c) => {
    if (c.problem) return false
    if (c.op === 'delete') return true
    if (references(c).some((id) => created.has(id))) return false
    const target = mergeTarget(c)
    return c.op === 'create' || target === undefined || !created.has(target)
  })
  const rank = (c: Change) => {
    const type = typeOrder.indexOf(c.type)
    if (c.op === 'create') return type
    if (c.op === 'update') return 100 + type
    // The other way round: first what refers to others.
    const referredTo = deleted.some((d) => d.id !== c.id && d.input && [...references(d), mergeTarget(d)].includes(c.id))
    return 200 - 2 * type + (referredTo ? 1 : 0)
  }
  return ready.sort((a, b) => rank(a) - rank(b) || (a.id < b.id ? -1 : 1))[0]
}

/** IDs of the records that must exist before this one. */
function references(change: Change): string[] {
  const input = (change.input ?? {}) as Partial<
    Record<'hiveId' | 'apiaryId' | 'productId' | 'ownerId' | 'splitFromHiveId', string> & { placements: Schemas['Placement'][] }
  >
  const ids = [input.hiveId, input.apiaryId, input.productId, input.ownerId, input.splitFromHiveId]
  return [...ids, ...(input.placements ?? []).map((p) => p.apiaryId)].filter((id) => id !== undefined)
}

const mergeTarget = (change: Change) => (change.type === 'hive' ? (change.input as Input<'hive'> | undefined)?.mergedIntoHiveId : undefined)

const pathOf = (c: Change) => `/api/v1/tenants/${c.tenantId}/${recordTypes[c.type].path}`

/** Sends one change and stores the result. Errors that are not about this change,
 * such as a lost connection, are thrown. */
async function send(db: Database, request: Request, selected: Change): Promise<void> {
  const key = keyOf(selected)
  const change = await db.transaction('rw', db.changes, async () => {
    const current = await db.changes.get(key)
    if (!current || current.problem) return undefined
    if (current.op !== 'delete' && !current.sent.some((s) => sameContent(s, current.input))) {
      await db.changes.update(key, { sent: [...current.sent, current.input!] })
    }
    return current
  })
  if (!change) return
  try {
    if (change.op === 'create') await sendCreate(db, request, change)
    else if (change.op === 'update') {
      const { body } = await request<Stored>('PUT', `${pathOf(change)}/${change.id}`, { body: change.input, version: change.version })
      await confirm(db, change, body)
    } else {
      await sendDelete(db, request, change)
    }
  } catch (error) {
    if (!(error instanceof ApiError) || error.status === 401 || error.code === 'wrong_origin') throw error
    if (error.code === 'version_mismatch' && (await rebase(db, request, change))) return
    await refuse(db, change, error)
  }
}

async function sendCreate(db: Database, request: Request, change: Change): Promise<void> {
  let input = change.input!
  // Two new hives can refer to each other: B was split from A, and A was later merged
  // into B. A is then created as active, and the merge follows as an update.
  const target = mergeTarget(change)
  const provisional = target !== undefined && (await db.changes.get([change.tenantId, 'hive', target]))?.op === 'create'
  if (provisional) {
    input = { ...(input as Input<'hive'>), status: 'active', statusChangedAt: undefined, mergedIntoHiveId: undefined }
  }
  const { status, body } = await request<Stored>('POST', pathOf(change), { body: { id: change.id, ...input } })
  if (!provisional && (status === 201 || sameContent(toInput(change.type, body), change.input))) {
    await confirm(db, change, body)
    return
  }
  // An earlier attempt arrived with other content, so the rest is an update of what it created.
  await toUpdate(db, change, body, status === 201 ? body.version : 1)
}

async function sendDelete(db: Database, request: Request, change: Change): Promise<void> {
  try {
    await request('DELETE', `${pathOf(change)}/${change.id}`, { version: change.version })
  } catch (error) {
    if (!(error instanceof ApiError) || error.code !== 'not_found') throw error
  }
  await db.transaction('rw', db.records, db.changes, async () => {
    await db.records.delete(keyOf(change))
    await db.changes.delete(keyOf(change))
  })
}

/** Stores the confirmed version, and keeps what was edited during the transfer. */
async function confirm(db: Database, sent: Change, data: Stored): Promise<void> {
  const key = keyOf(sent)
  await db.transaction('rw', db.records, db.changes, async () => {
    await db.records.put({ tenantId: sent.tenantId, type: sent.type, id: sent.id, data, revision: sent.revision })
    const current = await db.changes.get(key)
    if (!current) return
    if (current.revision === sent.revision) await db.changes.delete(key)
    else await db.changes.put({ ...current, op: current.op === 'delete' ? 'delete' : 'update', version: data.version, sent: [] })
  })
}

async function toUpdate(db: Database, sent: Change, data: Stored, version: number): Promise<void> {
  const key = keyOf(sent)
  await db.transaction('rw', db.records, db.changes, async () => {
    await db.records.put({ tenantId: sent.tenantId, type: sent.type, id: sent.id, data })
    const current = await db.changes.get(key)
    if (current) await db.changes.put({ ...current, op: current.op === 'delete' ? 'delete' : 'update', version })
  })
}

/** After a version conflict, checks whether the newer version is our own earlier
 * attempt, whose response was lost. Then the change can be sent again. */
async function rebase(db: Database, request: Request, change: Change): Promise<boolean> {
  let data: Stored
  try {
    data = (await request<Stored>('GET', `${pathOf(change)}/${change.id}`)).body
  } catch (error) {
    if (error instanceof ApiError && error.code === 'not_found') return false
    throw error
  }
  const own = change.sent.some((s) => sameContent(s, toInput(change.type, data)))
  await db.transaction('rw', db.records, db.changes, async () => {
    await db.records.put({ tenantId: change.tenantId, type: change.type, id: change.id, data })
    if (own) await db.changes.update(keyOf(change), { version: data.version, sent: [] })
  })
  return own
}

async function refuse(db: Database, change: Change, error: ApiError): Promise<void> {
  const fields = error.fields.map((f) => f.pointer)
  // The record that a photo belongs to has been deleted.
  const orphaned = change.type === 'photo' && fields.includes('/ownerId')
  const problem = { code: orphaned ? 'not_found' : error.code, fields }
  await db.transaction('rw', db.changes, async () => {
    // Content edited during the transfer has not been refused.
    const current = await db.changes.get(keyOf(change))
    if (current?.revision === change.revision) await db.changes.put({ ...current, problem })
  })
}

