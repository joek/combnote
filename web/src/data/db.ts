import { Dexie, type EntityTable, type Table } from 'dexie'
import type { Input, RecordType, Stored } from './types'

/** A record as last received from the server. */
export interface RecordRow {
  tenantId: string
  type: RecordType
  id: string
  data: Stored
  /** The local change that led to this version, if it came from this device. */
  revision?: string
}

export interface Problem {
  code: string
  fields: string[]
}

/** A local change that the server has not confirmed. There is at most one per record. */
export interface Change {
  tenantId: string
  type: RecordType
  id: string
  op: 'create' | 'update' | 'delete'
  input?: Input
  /** The version the change is based on; missing for `create`. */
  version?: number
  /** Changes with every edit, to notice edits during a transfer. */
  revision: string
  /** Contents that were sent without a confirmed result. The server may have stored one of them. */
  sent: Input[]
  /** The server refused the change, and the user has to decide. */
  problem?: Problem
  changedAt: number
}

export interface SyncState {
  tenantId: string
  cursor: string
  /** When the local copy was last complete. */
  syncedAt?: number
}

/** An image kept for offline use. */
export interface StoredImage {
  id: 'avatar'
  /** Checksum from the server. */
  checksum: string
  blob: Blob
}

/** An image that still has to be sent. */
export interface Upload {
  tenantId: string
  id: string
  image: Blob
  /** The server refused the image, and the user has to decide. */
  problem?: Problem
}

/** The small version of a photo, kept for offline use. */
export interface Thumbnail {
  tenantId: string
  id: string
  image: Blob
}

/** A photo for a record that is being entered. */
export interface DraftPhoto {
  tenantId: string
  hiveId: string
  id: string
  image: Blob
  thumbnail: Blob
  takenAt: string
}

/** A record that is being entered, see `draftId`. It survives if the phone closes the app meanwhile. */
export interface Draft {
  tenantId: string
  hiveId: string
  form: unknown
}

export type Key = [tenantId: string, type: RecordType, id: string]

/** The local data of one user. Every user has their own database, so that unsent
 * changes survive an expired login without being visible to others. */
export class Database extends Dexie {
  records!: Table<RecordRow, Key>
  changes!: Table<Change, Key>
  tenants!: EntityTable<SyncState, 'tenantId'>
  images!: EntityTable<StoredImage, 'id'>
  drafts!: Table<Draft, [tenantId: string, hiveId: string]>
  draftPhotos!: Table<DraftPhoto, [tenantId: string, hiveId: string, id: string]>
  uploads!: Table<Upload, [tenantId: string, id: string]>
  thumbnails!: Table<Thumbnail, [tenantId: string, id: string]>

  constructor(readonly userId: string) {
    super(databaseName(userId))
    this.version(1).stores({
      records: '[tenantId+type+id], [tenantId+type], tenantId',
      changes: '[tenantId+type+id], [tenantId+type], tenantId',
      tenants: 'tenantId',
    })
    this.version(2).stores({ images: 'id' })
    this.version(3).stores({ drafts: '[tenantId+hiveId], tenantId' })
    this.version(4).stores({
      draftPhotos: '[tenantId+hiveId+id], [tenantId+hiveId], tenantId',
      uploads: '[tenantId+id], tenantId',
      thumbnails: '[tenantId+id], tenantId',
    })
  }
}

export const databaseName = (userId: string) => `beekeeper-${userId}`
