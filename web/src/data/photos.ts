import type { Request } from '../api/client'
import { ApiError } from '../api/client'
import type { Database, Key, Upload } from './db'
import { create, remove } from './store'
import type { Input } from './types'
import { newId } from './uuid'

/** A picture scaled down for sending, and its small version for lists. */
export interface Picture {
  image: Blob
  thumbnail: Blob
  takenAt: string
}

type Owner = Pick<Input<'photo'>, 'ownerType' | 'ownerId'>
type PhotoKey = [tenantId: string, id: string]

/** Stores a new photo on the device. The image is sent after the record. */
export async function addPhoto(db: Database, tenantId: string, owner: Owner, { image, thumbnail, takenAt }: Picture): Promise<string> {
  return db.transaction('rw', db.changes, db.uploads, db.thumbnails, async () => {
    const id = await create(db, tenantId, 'photo', { ...owner, takenAt })
    await db.uploads.put({ tenantId, id, image })
    await db.thumbnails.put({ tenantId, id, image: thumbnail })
    return id
  })
}

/** New records that are kept on the device while they are being entered. */
export type DraftType = 'inspection' | 'varroa_count'

/** The value of `hiveId` in the draft tables. A hive has one draft of each type. */
export const draftId = (type: DraftType, hiveId: string) => (type === 'inspection' ? hiveId : `${type}:${hiveId}`)

/** Keeps a photo for a record that is still being entered. */
export async function addDraftPhoto(db: Database, tenantId: string, hiveId: string, picture: Picture): Promise<void> {
  await db.draftPhotos.put({ tenantId, hiveId, id: newId(), ...picture })
}

/** Stores a new record with its photos, and removes the draft. */
export async function finishDraft<T extends DraftType>(db: Database, tenantId: string, type: T, input: Input<T>): Promise<string> {
  return db.transaction('rw', db.changes, db.uploads, db.thumbnails, db.drafts, db.draftPhotos, async () => {
    const id = await create(db, tenantId, type, input)
    const draft = draftId(type, input.hiveId)
    const photos = await db.draftPhotos.where({ tenantId, hiveId: draft }).sortBy('id')
    for (const photo of photos) await addPhoto(db, tenantId, { ownerType: type, ownerId: id }, photo)
    await dropDraft(db, tenantId, draft)
    return id
  })
}

export async function dropDraft(db: Database, tenantId: string, hiveId: string): Promise<void> {
  await db.transaction('rw', db.drafts, db.draftPhotos, async () => {
    await db.drafts.delete([tenantId, hiveId])
    await db.draftPhotos.where({ tenantId, hiveId }).delete()
  })
}

/** Uploads waiting images and loads missing thumbnails. This comes after the records,
 * so that a slow image does not hold up other entries. `stop` is asked between two images. */
export async function syncPhotos(
  db: Database,
  request: Request,
  loadImage: (path: string) => Promise<Blob | undefined>,
  tenantId: string,
  stop: () => boolean,
): Promise<void> {
  await cleanUp(db, tenantId)
  const uploads = (await db.uploads.where({ tenantId }).primaryKeys()) as unknown as PhotoKey[]
  for (const key of uploads) {
    if (stop()) return
    await upload(db, request, key)
  }
  const known = new Set(((await db.thumbnails.where({ tenantId }).primaryKeys()) as unknown as PhotoKey[]).map(([, id]) => id))
  const missing = (await db.records.where({ tenantId, type: 'photo' }).toArray())
    .filter((r) => (r.data as { state?: string }).state === 'uploaded' && !known.has(r.id))
    .sort((a, b) => (a.id < b.id ? 1 : -1)) // the latest first
  const parallel = 4
  for (let i = 0; i < missing.length; i += parallel) {
    if (stop()) return
    await Promise.all(
      missing.slice(i, i + parallel).map(async ({ id }) => {
        const image = await loadImage(`${contentPath(tenantId, id)}?variant=thumbnail`)
        if (image) await db.thumbnails.put({ tenantId, id, image })
      }),
    )
  }
}

export const contentPath = (tenantId: string, id: string) => `/api/v1/tenants/${tenantId}/photos/${id}/content`

/** Removes the images of photos that no longer exist. */
async function cleanUp(db: Database, tenantId: string): Promise<void> {
  await db.transaction('rw', db.records, db.changes, db.uploads, db.thumbnails, async () => {
    const photos = { tenantId, type: 'photo' }
    const keys = [...(await db.records.where(photos).primaryKeys()), ...(await db.changes.where(photos).primaryKeys())] as Key[]
    const existing = new Set(keys.map(([, , id]) => id))
    for (const table of [db.uploads, db.thumbnails]) {
      const gone = ((await table.where({ tenantId }).primaryKeys()) as unknown as PhotoKey[]).filter(([, id]) => !existing.has(id))
      await table.bulkDelete(gone)
    }
  })
}

async function upload(db: Database, request: Request, key: PhotoKey): Promise<void> {
  const [tenantId, id] = key
  const waiting = await db.uploads.get(key)
  // The record can still be missing on the server if it was refused.
  if (!waiting || waiting.problem || !(await db.records.get([tenantId, 'photo', id]))) return
  try {
    await request('PUT', contentPath(tenantId, id), { body: waiting.image })
  } catch (error) {
    if (!(error instanceof ApiError) || error.status === 401 || error.code === 'wrong_origin') throw error
    // If the photo was deleted meanwhile, its image is not needed any more.
    if (error.code !== 'not_found') {
      await db.uploads.update(key, { problem: { code: error.code, fields: [] } })
      return
    }
  }
  await db.uploads.delete(key)
}

export async function retryUpload(db: Database, { tenantId, id }: Upload): Promise<void> {
  await db.uploads.update([tenantId, id], { problem: undefined })
}

/** Gives up a photo whose image was refused. */
export async function discardUpload(db: Database, { tenantId, id }: Upload): Promise<void> {
  const row = await db.records.get([tenantId, 'photo', id])
  if (row) await remove(db, tenantId, 'photo', id, { version: row.data.version, revision: row.revision })
  await db.uploads.delete([tenantId, id])
}

/** What has not been sent. A new photo counts once, not as a record and an image. */
export async function unsent(db: Database) {
  return db.transaction('r', db.changes, db.uploads, async () => {
    const changes = await db.changes.orderBy(':id').toArray()
    const photos = new Set(changes.filter((c) => c.type === 'photo').map((c) => c.id))
    const uploads = (await db.uploads.toArray()).filter((u) => !photos.has(u.id))
    return { changes, uploads, count: changes.length + uploads.length, problems: [...changes, ...uploads].filter((x) => x.problem).length }
  })
}
