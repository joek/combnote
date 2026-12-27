import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import type { Problem } from '../data/db'
import { useTitle } from './context'
import { BackIcon, ClockIcon, WarnIcon } from './icons'
import { problemText } from './problem'

export function Page({ title, back, actions, children }: { title: string; back?: string; actions?: ReactNode; children: ReactNode }) {
  useTitle(title)
  const { t } = useTranslation()
  return (
    <main>
      <div className="page-head">
        {back && (
          <Link className="icon-button" to={back} aria-label={t('common.back')}>
            <BackIcon />
          </Link>
        )}
        <h1>{title}</h1>
        {actions && <div className="page-actions">{actions}</div>}
      </div>
      {children}
    </main>
  )
}

export function Loading() {
  const { t } = useTranslation()
  return (
    <main>
      <p className="muted loading">{t('common.loading')}</p>
    </main>
  )
}

export function NotFound() {
  const { t } = useTranslation()
  return (
    <main className="center">
      <p>{t('common.notFound')}</p>
      <Link className="button" to="/">
        {t('common.toHives')}
      </Link>
    </main>
  )
}

/** Labels with their values. Empty values are left out. */
export function Values({ items }: { items: [label: string, value: string | undefined][] }) {
  return (
    <dl className="values">
      {items
        .filter(([, value]) => value)
        .map(([label, value]) => (
          <div key={label}>
            <dt>{label}</dt>
            <dd>{value}</dd>
          </div>
        ))}
    </dl>
  )
}

/** Shows whether a record has an unsent or refused change. */
export function Pending({ view }: { view: { pending: boolean; problem?: Problem } }) {
  const { t } = useTranslation()
  if (view.problem) {
    return (
      <Link className="badge badge-warn" to="/sync">
        <WarnIcon /> {view.problem.code === 'version_mismatch' ? t('sync.conflict') : problemText(t, view.problem.code)}
      </Link>
    )
  }
  if (!view.pending) return null
  return (
    <span className="badge">
      <ClockIcon /> {t('sync.pending')}
    </span>
  )
}
