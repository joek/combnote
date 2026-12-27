import { useLiveQuery } from 'dexie-react-hooks'
import { useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { unsent } from '../data/photos'
import { logOut, useSession } from '../data/session'
import { Avatar } from './Avatar'
import { LogoutIcon, SettingsIcon } from './icons'

export function ProfileMenu() {
  const { t } = useTranslation()
  const { me, db } = useSession()
  const menu = useRef<HTMLDivElement>(null)
  const [state, setState] = useState<'ready' | 'busy' | 'failed'>('ready')
  const waiting = useLiveQuery(async () => db && (await unsent(db)).count, [db]) ?? 0
  if (!me) return null

  const onLogout = async () => {
    if (waiting > 0 && !confirm(t('profile.logoutUnsent'))) return
    setState('busy')
    try {
      await logOut()
    } catch {
      setState('failed')
    }
  }
  return (
    <>
      <button className="profile-button" popoverTarget="profile-menu" aria-label={t('profile.menu')} title={me.user.name}>
        <Avatar />
      </button>
      <div id="profile-menu" className="menu" popover="auto" ref={menu} onToggle={() => setState((s) => (s === 'failed' ? 'ready' : s))}>
        <div className="menu-head">
          <Avatar large />
          <strong>{me.user.name}</strong>
          {me.user.email && me.user.email !== me.user.name && <span className="muted">{me.user.email}</span>}
        </div>
        <Link className="menu-item" to="/settings" onClick={() => menu.current?.hidePopover()}>
          <SettingsIcon /> {t('nav.settings')}
        </Link>
        <button className="menu-item" onClick={() => void onLogout()} disabled={state === 'busy'}>
          <LogoutIcon /> {t('profile.logout')}
        </button>
        {state === 'failed' && (
          <p className="field-error" role="alert">
            {t('profile.logoutFailed')}
          </p>
        )}
      </div>
    </>
  )
}
