import { useLiveQuery } from 'dexie-react-hooks'
import { createContext, use, useEffect } from 'react'
import type { Schemas } from '../api/client'
import type { Database } from '../data/db'
import type { RecordType } from '../data/types'
import { list, type View } from '../data/store'

export interface TenantContext {
  id: string
  name: string
  role: Schemas['Role']
  canEdit: boolean
  db: Database
}

export const Tenant = createContext<TenantContext | undefined>(undefined)

export function useTenant(): TenantContext {
  const tenant = use(Tenant)
  if (!tenant) throw new Error('used outside of a tenant')
  return tenant
}

/** All records of a type with unsent changes applied; undefined while loading. */
export function useRecords<T extends RecordType>(type: T): View<T>[] | undefined {
  const { db, id } = useTenant()
  return useLiveQuery(() => list(db, id, type), [db, id, type])
}

export function useTitle(title: string | undefined) {
  useEffect(() => {
    document.title = title ? `${title} – Beekeeper` : 'Beekeeper'
  }, [title])
}
