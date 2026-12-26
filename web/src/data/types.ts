import type { Schemas } from '../api/client'

/** The types of records, with their stored form and the fields a user can write. */
export interface RecordTypes {
  apiary: { record: Schemas['Apiary']; input: Schemas['ApiaryInput'] }
  treatment_product: { record: Schemas['TreatmentProduct']; input: Schemas['TreatmentProductInput'] }
  hive: { record: Schemas['Hive']; input: Schemas['HiveInput'] }
  tag: { record: Schemas['Tag']; input: Schemas['TagInput'] }
  queen: { record: Schemas['Queen']; input: Schemas['QueenInput'] }
  inspection: { record: Schemas['Inspection']; input: Schemas['InspectionInput'] }
  varroa_count: { record: Schemas['VarroaCount']; input: Schemas['VarroaCountInput'] }
  treatment: { record: Schemas['Treatment']; input: Schemas['TreatmentInput'] }
  feeding: { record: Schemas['Feeding']; input: Schemas['FeedingInput'] }
  harvest: { record: Schemas['Harvest']; input: Schemas['HarvestInput'] }
  task: { record: Schemas['Task']; input: Schemas['TaskInput'] }
  photo: { record: Schemas['Photo']; input: Schemas['PhotoInput'] }
}

export type RecordType = keyof RecordTypes
export type Input<T extends RecordType = RecordType> = RecordTypes[T]['input']
export type Stored<T extends RecordType = RecordType> = RecordTypes[T]['record']

type List = Exclude<keyof Schemas['Changes'], 'deleted' | 'nextCursor' | 'hasMore'>

interface TypeInfo {
  /** Last part of the address in the API. */
  path: string
  /** Name of the list in a page of changes. */
  list: List
  /** Fields calculated by the server. */
  calculated: string[]
}

/** In an order in which records can be created: a record only refers to earlier types. */
export const recordTypes: Record<RecordType, TypeInfo> = {
  apiary: { path: 'apiaries', list: 'apiaries', calculated: [] },
  treatment_product: { path: 'treatment-products', list: 'treatmentProducts', calculated: [] },
  hive: { path: 'hives', list: 'hives', calculated: ['apiaryId', 'broodState', 'honeyState'] },
  tag: { path: 'tags', list: 'tags', calculated: [] },
  queen: { path: 'queens', list: 'queens', calculated: [] },
  inspection: { path: 'inspections', list: 'inspections', calculated: [] },
  varroa_count: { path: 'varroa-counts', list: 'varroaCounts', calculated: ['result'] },
  treatment: { path: 'treatments', list: 'treatments', calculated: ['startedAt', 'endedAt', 'effectUntil'] },
  feeding: { path: 'feedings', list: 'feedings', calculated: [] },
  harvest: { path: 'harvests', list: 'harvests', calculated: [] },
  task: { path: 'tasks', list: 'tasks', calculated: [] },
  photo: { path: 'photos', list: 'photos', calculated: ['state', 'contentType', 'size', 'sha256'] },
}

export const typeOrder = Object.keys(recordTypes) as RecordType[]

const common = ['id', 'version', 'createdAt', 'updatedAt', 'createdBy', 'updatedBy']

/** Returns the writable fields of a record. */
export function toInput<T extends RecordType>(type: T, record: Stored<T>): Input<T> {
  const hidden = [...common, ...recordTypes[type].calculated]
  return Object.fromEntries(Object.entries(record).filter(([key]) => !hidden.includes(key))) as Input<T>
}

const timestamp = /^\d{4}-\d\d-\d\dT\d\d:\d\d/

/** Whether two contents mean the same, regardless of how the server writes them. */
export function sameContent(a: unknown, b: unknown): boolean {
  return JSON.stringify(normalize(a)) === JSON.stringify(normalize(b))
}

function normalize(value: unknown): unknown {
  if (typeof value === 'string') return timestamp.test(value) ? Date.parse(value) : value.trim()
  if (Array.isArray(value)) return value.map(normalize)
  if (value === null || typeof value !== 'object') return value
  return Object.fromEntries(
    Object.entries(value)
      .map(([key, v]) => [key, normalize(v)] as const)
      .filter(([, v]) => v !== undefined && v !== '')
      .sort(([x], [y]) => (x < y ? -1 : 1)),
  )
}
