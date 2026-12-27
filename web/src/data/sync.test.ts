import 'fake-indexeddb/auto'
import { afterEach, beforeEach, expect, test } from 'vitest'
import { ApiError, NetworkError } from '../api/client'
import type { Request, Schemas } from '../api/client'
import { Database } from './db'
import { addDraftPhoto, addPhoto, discardUpload, finishDraft, retryUpload, syncPhotos, unsent } from './photos'
import { create, discard, keyOf, list, remove, retry, update } from './store'
import { forgetTenants, syncTenant } from './sync'
import type { Input, RecordType, Stored } from './types'
import { recordTypes, sameContent, toInput, typeOrder } from './types'
import { newId } from './uuid'

const tenant = 't1'

/** Behaves like the server's record endpoints, as far as synchronisation needs it. */
class FakeServer {
  records = new Map<string, { type: RecordType; data?: Stored; seq: number }>()
  seq = 0
  log: string[] = []
  /** The next writing request arrives, but its response is lost. */
  loseResponse = false
  /** Called before a writing request is answered. */
  during?: () => Promise<unknown>
  offline = false
  images = new Map<string, unknown>()
  /** Answer to the next upload. */
  refuseImage?: ApiError

  request: Request = async (method, path, options = {}) => {
    if (this.offline) throw new NetworkError('offline')
    const url = new URL(path, 'http://server')
    const [name, id, part] = url.pathname.split('/').slice(5)
    if (part === 'content') {
      this.log.push('PUT image')
      if (this.refuseImage) throw this.refuseImage
      const photo = this.records.get(id!)
      if (!photo?.data) throw new ApiError(404, 'not_found')
      this.images.set(id!, options.body)
      Object.assign(photo, { data: { ...photo.data, state: 'uploaded' }, seq: ++this.seq })
      return this.reply(200, photo.data)
    }
    if (name === 'changes') return this.reply(200, this.changes(url.searchParams))
    const type = typeOrder.find((t) => recordTypes[t].path === name)!
    if (method !== 'GET') this.log.push(`${method} ${type}`)
    const result = this.handle(method, type, id, options.body as Record<string, unknown>, options.version)
    if (method !== 'GET') {
      const during = this.during
      this.during = undefined
      await during?.()
      if (this.loseResponse) {
        this.loseResponse = false
        throw new NetworkError('lost')
      }
    }
    return result
  }

  private reply = (status: number, body: unknown) => ({ status, body: structuredClone(body) as never })

  private handle(method: string, type: RecordType, id: string | undefined, body: Record<string, unknown>, version?: number) {
    if (method === 'POST') {
      const existing = this.records.get(body.id as string)
      if (existing?.data) return this.reply(200, existing.data)
      if (existing) throw new ApiError(409, 'id_deleted')
      this.check(body)
      return this.reply(201, this.put(type, body.id as string, body, 1))
    }
    const record = this.records.get(id!)
    if (method === 'DELETE' && record && !record.data) return this.reply(204, undefined)
    if (!record?.data) throw new ApiError(404, 'not_found')
    if (method === 'GET') return this.reply(200, record.data)
    if (method === 'PUT' && sameContent(toInput(type, record.data), body)) return this.reply(200, record.data)
    if (record.data.version !== version) throw new ApiError(412, 'version_mismatch')
    if (method === 'DELETE') {
      const inUse = [...this.records.values()].some((r) => r.data && JSON.stringify(toInput(r.type, r.data)).includes(id!))
      if (inUse) throw new ApiError(409, `${type}_in_use`)
      this.records.set(id!, { type, seq: ++this.seq })
      return this.reply(204, undefined)
    }
    this.check(body)
    return this.reply(200, this.put(type, id!, body, version + 1))
  }

  private check(body: Record<string, unknown>) {
    if (body.name === 'refused') throw new ApiError(422, 'invalid', [{ pointer: '/name', code: 'x', detail: '' }])
    const hive = body as Partial<Input<'hive'>>
    const ids = [hive.splitFromHiveId, hive.mergedIntoHiveId, ...(hive.placements ?? []).map((p) => p.apiaryId)]
    for (const id of ids) if (id && !this.records.get(id)?.data) throw new ApiError(422, 'invalid')
  }

  put(type: RecordType, id: string, input: object, version: number): Stored {
    const placements = (input as Partial<Input<'hive'>>).placements
    const calculated = placements ? { apiaryId: placements.at(-1)!.apiaryId } : {}
    const at = '2026-01-01T00:00:00Z'
    const data = { ...input, ...calculated, id, version, createdAt: at, updatedAt: at, createdBy: 'u', updatedBy: 'u' } as Stored
    this.records.set(id, { type, data, seq: ++this.seq })
    return data
  }

  private changes(query: URLSearchParams): Schemas['Changes'] {
    const cursor = query.get('cursor')
    const after = Number(cursor ?? 0)
    if (after > this.seq) throw new ApiError(410, 'cursor_gone')
    const pending = [...this.records].filter(([, r]) => r.seq > after).sort((a, b) => a[1].seq - b[1].seq)
    const page = pending.slice(0, 2) // small pages, to test that all are loaded
    const lists = Object.fromEntries(
      typeOrder.map((t) => [recordTypes[t].list, page.flatMap(([, r]) => (r.type === t && r.data ? [r.data] : []))]),
    )
    return {
      ...lists,
      deleted: page.flatMap(([id, r]) => (r.data || cursor === null ? [] : [{ type: r.type, id }])),
      nextCursor: String(page.at(-1)?.[1].seq ?? after),
      hasMore: pending.length > page.length,
    } as Schemas['Changes']
  }
}

let db: Database
let server: FakeServer

beforeEach(() => {
  db = new Database(newId())
  server = new FakeServer()
})
afterEach(() => db.delete())

const sync = () => syncTenant(db, server.request, tenant)
const apiaries = async () => (await list(db, tenant, 'apiary')).sort((a, b) => a.name.localeCompare(b.name))
const apiary = async () => (await apiaries())[0]!
const hiveIn = (apiaryId: string, more: Partial<Input<'hive'>> = {}): Input<'hive'> => ({
  name: 'H',
  status: 'active',
  placements: [{ apiaryId, since: '2026-04-01T10:00:00.000Z' }],
  ...more,
})
const nameOnServer = (id: string) => (server.records.get(id)?.data as Stored<'apiary'> | undefined)?.name

test('records created offline are shown at once and sent in a possible order', async () => {
  const place = await create(db, tenant, 'apiary', { name: 'Garden' })
  const mother = await create(db, tenant, 'hive', hiveIn(place, { name: 'A' }))
  const child = await create(db, tenant, 'hive', hiveIn(place, { name: 'B', splitFromHiveId: mother }))
  // The mother was merged into her own split later.
  const view = (await list(db, tenant, 'hive')).find((h) => h.id === mother)!
  expect(view).toMatchObject({ pending: true, apiaryId: place })
  await update(db, tenant, 'hive', mother, hiveIn(place, { name: 'A', status: 'merged', statusChangedAt: '2026-08-01T00:00:00Z', mergedIntoHiveId: child }), view.basis)

  await sync()
  expect(server.log).toEqual(['POST apiary', 'POST hive', 'POST hive', 'PUT hive'])
  expect(server.records.get(mother)?.data).toMatchObject({ status: 'merged', mergedIntoHiveId: child })
  expect(await db.changes.count()).toBe(0)
  expect((await list(db, tenant, 'hive')).every((h) => !h.pending)).toBe(true)
})

test('changes and deletions from other devices arrive, over several pages', async () => {
  const ids = Array.from({ length: 5 }, () => newId())
  ids.forEach((id, i) => server.put('apiary', id, { name: `P${i}` }, 1))
  await sync()
  expect(await apiaries()).toHaveLength(5)
  server.put('apiary', ids[0]!, { name: 'P0 new' }, 2)
  server.records.set(ids[1]!, { type: 'apiary', seq: ++server.seq })
  await sync()
  expect((await apiaries()).map((a) => a.name)).toEqual(['P0 new', 'P2', 'P3', 'P4'])
})

test('a lost response does not lead to duplicates, conflicts or lost edits', async () => {
  const id = await create(db, tenant, 'apiary', { name: 'one' })
  server.loseResponse = true
  await expect(sync()).rejects.toThrow(NetworkError)
  await update(db, tenant, 'apiary', id, { name: 'two' }, (await apiary()).basis)
  await sync()
  expect(nameOnServer(id)).toBe('two')
  await update(db, tenant, 'apiary', id, { name: 'two and a half' }, (await apiary()).basis)
  server.loseResponse = true
  await expect(sync()).rejects.toThrow(NetworkError)
  await update(db, tenant, 'apiary', id, { name: 'three' }, (await apiary()).basis)
  await sync()
  expect(nameOnServer(id)).toBe('three')
  expect(await db.changes.count()).toBe(0)

  await update(db, tenant, 'apiary', id, { name: 'four' }, (await apiary()).basis)
  server.loseResponse = true
  await expect(sync()).rejects.toThrow(NetworkError)
  await remove(db, tenant, 'apiary', id, (await apiary()).basis)
  await sync()
  expect(server.records.get(id)?.data).toBeUndefined()
  expect(await apiaries()).toEqual([])
})

test('edits made during a transfer are kept', async () => {
  const id = await create(db, tenant, 'apiary', { name: 'one' })
  server.during = async () => update(db, tenant, 'apiary', id, { name: 'two' }, (await apiary()).basis)
  await sync()
  expect(nameOnServer(id)).toBe('two')
  expect(await db.changes.count()).toBe(0)
})

test('a deletion made during the transfer of a new record is carried out', async () => {
  const id = await create(db, tenant, 'apiary', { name: 'one' })
  server.during = async () => remove(db, tenant, 'apiary', id, (await apiary()).basis)
  await sync()
  expect(server.records.has(id)).toBe(true)
  expect(server.records.get(id)?.data).toBeUndefined()
  expect(await db.changes.count()).toBe(0)
})

test('a form opened before the transfer can still be saved after it', async () => {
  const id = await create(db, tenant, 'apiary', { name: 'one' })
  const { basis } = await apiary()
  await sync()
  await update(db, tenant, 'apiary', id, { name: 'two' }, basis)
  await sync()
  expect(nameOnServer(id)).toBe('two')
})

test('a conflict is not resolved without the user', async () => {
  const id = newId()
  server.put('apiary', id, { name: 'one' }, 1)
  await sync()
  const { basis } = await apiary()
  server.put('apiary', id, { name: 'theirs' }, 2)
  await sync() // arrives while the form is open
  await update(db, tenant, 'apiary', id, { name: 'mine' }, basis)
  await sync()
  expect(nameOnServer(id)).toBe('theirs')
  expect(await apiary()).toMatchObject({ name: 'mine', pending: true, problem: { code: 'version_mismatch' } })

  const key = keyOf((await db.changes.toArray())[0]!)
  await retry(db, key)
  await sync()
  expect(nameOnServer(id)).toBe('mine')

  const old = (await apiary()).basis
  server.put('apiary', id, { name: 'theirs again' }, 4)
  await update(db, tenant, 'apiary', id, { name: 'mine again' }, old)
  await sync()
  await discard(db, key)
  expect(await apiary()).toMatchObject({ name: 'theirs again', pending: false })
})

test('a refused change does not hold up others, but what depends on it', async () => {
  const bad = await create(db, tenant, 'apiary', { name: 'refused' })
  await create(db, tenant, 'hive', hiveIn(bad))
  const good = await create(db, tenant, 'apiary', { name: 'good' })
  await sync()
  expect(nameOnServer(good)).toBe('good')
  expect(server.log).toEqual(['POST apiary', 'POST apiary'])
  const view = (await apiaries()).find((a) => a.id === bad)!
  expect(view.problem).toEqual({ code: 'invalid', fields: ['/name'] })
  await update(db, tenant, 'apiary', bad, { name: 'corrected' }, view.basis)
  await sync()
  expect(await db.changes.count()).toBe(0)
  expect(server.log.at(-1)).toBe('POST hive')
})

test('a refused deletion shows the record again', async () => {
  const place = newId()
  server.put('apiary', place, { name: 'Garden' }, 1)
  await sync()
  await remove(db, tenant, 'apiary', place, (await apiary()).basis)
  expect(await apiaries()).toEqual([])
  server.put('hive', newId(), hiveIn(place), 1)
  await sync()
  expect(await apiary()).toMatchObject({ name: 'Garden', problem: { code: 'apiary_in_use' } })
})

test('deletions are sent in a possible order', async () => {
  const [place, mother, child] = [newId(), newId(), newId()]
  server.put('apiary', place, { name: 'Garden' }, 1)
  server.put('hive', mother, hiveIn(place), 1)
  server.put('hive', child, hiveIn(place, { splitFromHiveId: mother }), 1)
  await sync()
  await remove(db, tenant, 'apiary', place, { version: 1 })
  await remove(db, tenant, 'hive', mother, { version: 1 })
  await remove(db, tenant, 'hive', child, { version: 1 })
  await sync()
  expect(await db.changes.count()).toBe(0)
  expect(await db.records.count()).toBe(0)
})

test('unsent inspections count for the frames of a hive', async () => {
  const place = await create(db, tenant, 'apiary', { name: 'Garden' })
  const setup = { framesPerLayer: 10, initialLayers: 1, initialFrames: 10 }
  const id = await create(db, tenant, 'hive', hiveIn(place, { broodSetup: setup }))
  await sync()
  await create(db, tenant, 'inspection', { hiveId: id, inspectedAt: '2026-05-01T10:00:00Z', broodSection: { layersAdded: 1, foundationFramesAdded: 10 } })
  const states = async () => (await list(db, tenant, 'hive'))[0]!.broodState
  expect(await states()).toEqual({ layers: 2, frames: 20, status: 'ok' })
  await sync()
  expect(await states()).toEqual({ layers: 2, frames: 20, status: 'ok' })
})

test('deleting an unsent hive also drops its unsent inspections', async () => {
  const place = await create(db, tenant, 'apiary', { name: 'Garden' })
  const id = await create(db, tenant, 'hive', hiveIn(place))
  await create(db, tenant, 'inspection', { hiveId: id, inspectedAt: '2026-05-01T10:00:00Z' })
  await remove(db, tenant, 'hive', id, {})
  await sync()
  expect(server.log).toEqual(['POST apiary'])
  expect(await db.changes.count()).toBe(0)
})

test('a record created and deleted offline is never sent', async () => {
  const id = await create(db, tenant, 'apiary', { name: 'one' })
  await remove(db, tenant, 'apiary', id, (await apiary()).basis)
  await sync()
  expect(server.log).toEqual([])
})

test('after a server restore, everything is loaded again and local changes are kept', async () => {
  server.put('apiary', newId(), { name: 'lost' }, 1)
  server.put('apiary', newId(), { name: 'lost too' }, 1)
  await sync()
  server.records.clear()
  server.seq = 0
  server.put('apiary', newId(), { name: 'restored' }, 1)
  await create(db, tenant, 'apiary', { name: 'mine' })
  await sync()
  expect((await apiaries()).map((a) => a.name)).toEqual(['mine', 'restored'])
})

test('data of tenants without membership is removed', async () => {
  await create(db, 'other', 'apiary', { name: 'x' })
  server.put('apiary', newId(), { name: 'y' }, 1)
  await sync()
  await forgetTenants(db, ['other'])
  expect(await db.records.count()).toBe(0)
  expect(await db.changes.count()).toBe(1)
})

const picture = () => ({ image: new Blob(['full']), thumbnail: new Blob(['small']), takenAt: '2026-05-01T10:00:00.000Z' })
const loaded: string[] = []
const syncAll = async () => {
  await sync()
  await syncPhotos(db, server.request, async (path) => {
    loaded.push(path)
    return new Blob(['thumbnail'])
  }, tenant, () => false)
}

test('photos of an unfinished inspection are sent after it', async () => {
  const place = await create(db, tenant, 'apiary', { name: 'Garden' })
  const hiveId = await create(db, tenant, 'hive', hiveIn(place))
  await db.drafts.put({ tenantId: tenant, hiveId, form: {} })
  await addDraftPhoto(db, tenant, hiveId, picture())
  await syncAll()
  expect(server.log).toEqual(['POST apiary', 'POST hive'])
  const id = await finishDraft(db, tenant, 'inspection', { hiveId, inspectedAt: '2026-05-01T10:00:00Z' })
  expect(await db.drafts.count() + (await db.draftPhotos.count())).toBe(0)
  expect((await unsent(db)).count).toBe(2) // the image is not counted separately
  await syncAll()
  expect(server.log.slice(2)).toEqual(['POST inspection', 'POST photo', 'PUT image'])
  const photo = (await list(db, tenant, 'photo'))[0]!
  expect(photo).toMatchObject({ ownerType: 'inspection', ownerId: id, pending: false })
  expect(server.images.has(photo.id)).toBe(true)
  expect((await unsent(db)).count).toBe(0)
  await syncAll()
  expect(server.log).toHaveLength(5)
  expect(loaded).toEqual([]) // the own thumbnail is still there
})

test('thumbnails from other devices are loaded and removed with the photo', async () => {
  const [pending, ready] = [newId(), newId()]
  server.put('photo', pending, { ownerType: 'hive', ownerId: 'h', state: 'pending' }, 1)
  server.put('photo', ready, { ownerType: 'hive', ownerId: 'h', state: 'uploaded' }, 1)
  await syncAll()
  expect((await db.thumbnails.toArray()).map((x) => x.id)).toEqual([ready])
  server.records.set(ready, { type: 'photo', seq: ++server.seq })
  await syncAll()
  expect(await db.thumbnails.count()).toBe(0)
})

test('a refused image waits for a decision', async () => {
  server.put('apiary', 'a', { name: 'Garden' }, 1)
  await addPhoto(db, tenant, { ownerType: 'apiary', ownerId: 'a' }, picture())
  server.refuseImage = new ApiError(413, 'too_large')
  await syncAll()
  await syncAll()
  expect(server.log).toEqual(['POST photo', 'PUT image'])
  expect(await unsent(db)).toMatchObject({ count: 1, problems: 1 })
  await retryUpload(db, (await db.uploads.toArray())[0]!)
  await syncAll()
  await discardUpload(db, (await db.uploads.toArray())[0]!)
  await syncAll()
  expect(server.log.slice(2)).toEqual(['PUT image', 'DELETE photo'])
  expect((await db.uploads.count()) + (await db.thumbnails.count())).toBe(0)
})

test('deleting an unsent hive drops the photos of its inspections', async () => {
  const hive = await create(db, tenant, 'hive', hiveIn('a'))
  const inspection = await create(db, tenant, 'inspection', { hiveId: hive, inspectedAt: '2026-05-01T10:00:00Z' })
  await addPhoto(db, tenant, { ownerType: 'inspection', ownerId: inspection }, picture())
  await remove(db, tenant, 'hive', hive, {})
  await syncAll()
  expect(server.log).toEqual([])
  expect((await db.uploads.count()) + (await db.thumbnails.count())).toBe(0)
})

test('new IDs are valid and sortable', () => {
  const first = newId(1_700_000_000_000)
  expect(first).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/)
  expect(newId(1_700_000_000_001) > first).toBe(true)
  expect(parseInt(first.replaceAll('-', '').slice(0, 12), 16)).toBe(1_700_000_000_000)
})
