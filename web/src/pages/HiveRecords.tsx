import type { ReactNode } from 'react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import type { View } from '../data/store'
import { useTenant } from '../ui/context'
import { PlusIcon } from '../ui/icons'

const initiallyShown = 5

/** The records of one type on the page of a hive, the latest ones first. */
export function HiveRecords<T>({ hive, title, none, add, summary, records, children }: {
  hive: View<'hive'>
  title: string
  none: string
  /** The form for a new record, relative to the tenant. */
  add: { label: string; path: string }
  summary?: ReactNode
  /** Undefined while loading. */
  records: T[] | undefined
  children: (shown: T[]) => ReactNode
}) {
  const { t } = useTranslation()
  const { id: tenantId, canEdit } = useTenant()
  const [expanded, setExpanded] = useState(false)
  return (
    <section>
      <div className="section-head">
        <h2>{title}</h2>
        {canEdit && hive.status === 'active' && (
          <Link className="button secondary" to={`/t/${tenantId}/${add.path}`}>
            <PlusIcon /> {add.label}
          </Link>
        )}
      </div>
      {records?.length === 0 && <p className="muted">{none}</p>}
      {records && records.length > 0 && (
        <>
          {summary}
          {children(records.slice(0, expanded ? undefined : initiallyShown))}
        </>
      )}
      {records && !expanded && records.length > initiallyShown && (
        <button className="link-button" onClick={() => setExpanded(true)}>
          {t('inspection.showAll', { count: records.length })}
        </button>
      )}
    </section>
  )
}
