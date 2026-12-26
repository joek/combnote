import { useLiveQuery } from 'dexie-react-hooks'
import { useTranslation } from 'react-i18next'
import { Link, NavLink, Outlet } from 'react-router'
import { useRegisterSW } from 'virtual:pwa-register/react'
import type { Session } from '../data/session'
import { logIn, loginError, useSession } from '../data/session'
import { currentTenant } from './current'
import { AdminIcon, CheckIcon, HiveIcon, OfflineIcon, PlaceIcon, SyncIcon, WarnIcon } from './icons'
import { problemText } from './problem'
import { ProfileMenu } from './ProfileMenu'

export function Layout() {
  const { t } = useTranslation()
  const { me, sync } = useSession()
  const membership = me && currentTenant(me)
  const base = membership && `/t/${membership.tenant.id}`
  return (
    <div className="app">
      <header>
        <div className="header-inner">
          <Link className="brand" to="/">
            <img src="/icon.svg" alt="" width="32" height="32" />
            <span>{membership?.tenant.name ?? 'Beekeeper'}</span>
          </Link>
          <nav>
            {base && (
              <>
                <NavLink to={`${base}/hives`}>
                  <HiveIcon /> <span>{t('nav.hives')}</span>
                </NavLink>
                <NavLink to={`${base}/apiaries`}>
                  <PlaceIcon /> <span>{t('nav.apiaries')}</span>
                </NavLink>
              </>
            )}
            {me?.superAdmin && (
              <NavLink to="/admin">
                <AdminIcon /> <span>{t('nav.admin')}</span>
              </NavLink>
            )}
          </nav>
          <SyncButton />
          <ProfileMenu />
        </div>
      </header>
      {sync === 'expired' && (
        <div className="banner" role="status">
          <span>
            {loginError && <strong>{problemText(t, loginError)} </strong>}
            {t('sync.expired')}
          </span>
          <button className="button" onClick={() => logIn()}>
            {t('login.button')}
          </button>
        </div>
      )}
      <UpdateBanner />
      <Outlet />
    </div>
  )
}

const icons: Record<Session['sync'], () => React.JSX.Element> = {
  idle: CheckIcon,
  running: SyncIcon,
  offline: OfflineIcon,
  expired: WarnIcon,
  failed: WarnIcon,
}

function SyncButton() {
  const { t } = useTranslation()
  const { db, sync, error } = useSession()
  const counts = useLiveQuery(async () => {
    const changes = (await db?.changes.toArray()) ?? []
    return { all: changes.length, problems: changes.filter((c) => c.problem).length }
  }, [db]) ?? { all: 0, problems: 0 }
  const Icon = counts.problems > 0 ? WarnIcon : icons[sync]
  const state = t(`sync.${sync}`, { reason: error && problemText(t, error) })
  const label = counts.problems > 0 ? t('sync.decide', { count: counts.problems }) : counts.all > 0 ? t('sync.unsent', { count: counts.all }) : state
  const warn = counts.problems > 0 || sync === 'failed' || sync === 'expired'
  return (
    <Link className={`sync-button${warn ? ' warn' : ''}${sync === 'running' ? ' running' : ''}`} to="/sync" aria-label={label} title={label}>
      <Icon />
      {counts.all > 0 && <span className="count">{counts.all}</span>}
    </Link>
  )
}

function UpdateBanner() {
  const { t } = useTranslation()
  const {
    needRefresh: [needRefresh],
    updateServiceWorker,
  } = useRegisterSW({
    onRegisteredSW(_, registration) {
      // An installed app can stay open for days.
      if (registration) setInterval(() => void registration.update().catch(() => {}), 60 * 60_000)
    },
  })
  if (!needRefresh) return null
  return (
    <div className="banner" role="status">
      <span>{t('update.available')}</span>
      <button className="button" onClick={() => void updateServiceWorker()}>
        {t('update.apply')}
      </button>
    </div>
  )
}
