import type { Change, Database, Key, Problem, RecordRow } from './db'
import { calculate } from './hive'
import type { Input, RecordType, Stored } from './types'
import { sameContent, toInput } from './types'
import { newId } from './uuid'
import { resultOf, timesOf } from './varroa'

/** What an edit is based on. A form keeps this from when it was opened, so that a
 * change arriving from another device meanwhile is not overwritten silently. */
export interface Basis {
  version?: number
  revision?: string
}

/** A record as shown to the user, including unsent changes. */
export type View<T extends RecordType> = Omit<Stored<T>, 'version' | 'createdAt' | 'updatedAt' | 'createdBy' | 'updatedBy'> & {
  basis: Basis
  pending: boolean
  problem?: Problem
}

export const keyOf = (c: { tenantId: string; type: RecordType; id: string }): Key => [c.tenantId, c.type, c.id]

/** Reads all records of a type with the local changes applied. */
export async function list<T extends RecordType>(db: Database, tenantId: string, type: T): Promise<View<T>[]> {
  return db.transaction('r', db.records, db.changes, async () => {
    const views = await overlay(db, tenantId, type)
    // What the server calculates is also needed for unsent changes.
    if (type === 'varroa_count') return views.map((v) => ({ ...v, result: resultOf(v as unknown as Input<'varroa_count'>) }))
    if (type === 'treatment') return views.map((v) => ({ ...v, ...timesOf(v as unknown as Input<'treatment'>) }))
    if (type !== 'hive') return views
    // The layers and frames follow from the inspections, which can have unsent changes too.
    const inspections = Map.groupBy(await overlay(db, tenantId, 'inspection'), (i) => i.hiveId)
    return views.map((v) => ({ ...v, ...calculate(v as unknown as Input<'hive'>, inspections.get(v.id) ?? []) }))
  })
}

async function overlay<T extends RecordType>(db: Database, tenantId: string, type: T): Promise<View<T>[]> {
  const rows = await db.records.where({ tenantId, type }).toArray()
  const changes = new Map((await db.changes.where({ tenantId, type }).toArray()).map((c) => [c.id, c]))
  const views = rows.map((row) => {
    const change = changes.get(row.id)
    changes.delete(row.id)
    return show<T>(row, change)
  })
  return [...views, ...[...changes.values()].map((change) => show<T>(undefined, change))].filter((v) => v !== undefined)
}

function show<T extends RecordType>(row: RecordRow | undefined, change: Change | undefined): View<T> | undefined {
  if (!change || change.op === 'delete') {
    // A refused deletion must not hide the record.
    if (!row || (change && !change.problem)) return undefined
    const basis = { version: row.data.version, revision: row.revision }
    return { ...row.data, basis, pending: change !== undefined, problem: change?.problem } as unknown as View<T>
  }
  const basis = { version: change.version, revision: change.revision }
  return { ...change.input, id: change.id, basis, pending: true, problem: change.problem } as unknown as View<T>
}

/** Stores a new record locally and returns its ID. */
export async function create<T extends RecordType>(db: Database, tenantId: string, type: T, input: Input<T>): Promise<string> {
  const id = newId()
  await db.changes.add({ tenantId, type, id, op: 'create', input, revision: newId(), sent: [], changedAt: Date.now() })
  return id
}

/** Stores a changed record locally. */
export async function update<T extends RecordType>(db: Database, tenantId: string, type: T, id: string, input: Input<T>, basis: Basis): Promise<void> {
  const key: Key = [tenantId, type, id]
  await db.transaction('rw', db.records, db.changes, async () => {
    const change = await db.changes.get(key)
    const row = await db.records.get(key)
    const next = { tenantId, type, id, input, revision: newId(), changedAt: Date.now() }
    if (change) {
      const op = change.op === 'create' ? 'create' : 'update'
      await db.changes.put({ ...next, op, version: change.version, sent: change.sent })
      return
    }
    const version = currentVersion(row, basis)
    if (row && row.data.version === version && sameContent(toInput(type, row.data as Stored<T>), input)) return
    if (version === undefined) await db.changes.put({ ...next, op: 'create', sent: [] })
    else await db.changes.put({ ...next, op: 'update', version, sent: [] })
  })
}

/** Deletes a record locally. */
export async function remove(db: Database, tenantId: string, type: RecordType, id: string, basis: Basis): Promise<void> {
  const key: Key = [tenantId, type, id]
  await db.transaction('rw', db.records, db.changes, async () => {
    const change = await db.changes.get(key)
    if (change?.op === 'create' && change.sent.length === 0) {
      await db.changes.delete(key)
      // What belongs to this record has not been sent either: first the tasks of an apiary,
      // or the inspections and the like of a hive, then the photos of all of them.
      const gone = new Set([id])
      for (const field of ['apiaryId', 'hiveId', 'ownerId'] as const) {
        const parts = await db.changes
          .where({ tenantId })
          .filter((c) => gone.has((c.input as Partial<Record<typeof field, string>> | undefined)?.[field] ?? ''))
          .toArray()
        for (const part of parts) gone.add(part.id)
        await db.changes.bulkDelete(parts.map(keyOf))
      }
      return
    }
    const row = await db.records.get(key)
    // A record that may have arrived has version 1 on the server.
    const version = change ? (change.version ?? 1) : currentVersion(row, basis)
    const input = change?.input ?? (row && toInput(type, row.data))
    await db.changes.put({ tenantId, type, id, op: 'delete', input, version, sent: change?.sent ?? [], revision: newId(), changedAt: Date.now() })
  })
}

/** If the change a form is based on has been sent since, its result is the basis. */
function currentVersion(row: RecordRow | undefined, basis: Basis): number | undefined {
  if (row && row.revision !== undefined && row.revision === basis.revision) return row.data.version
  return basis.version
}

/** Drops a local change; the record is then as on the server. */
export async function discard(db: Database, key: Key): Promise<void> {
  await db.changes.delete(key)
}

/** Sends a refused change again. After a conflict, it replaces the newer version. */
export async function retry(db: Database, key: Key): Promise<void> {
  await db.transaction('rw', db.records, db.changes, async () => {
    const change = await db.changes.get(key)
    if (!change) return
    const row = await db.records.get(key)
    const version = change.op === 'create' ? undefined : (row?.data.version ?? change.version)
    await db.changes.put({ ...change, version, problem: undefined, sent: change.op === 'create' ? change.sent : [], revision: newId() })
  })
}
