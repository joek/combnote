import { useEffect } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, Navigate, Outlet, useParams } from 'react-router'
import { logIn, loginError, sync, useSession } from '../data/session'
import { languages, setLanguage, type Language } from '../i18n'
import { Tenant, useTitle } from '../ui/context'
import { currentTenant, rememberTenant } from '../ui/current'
import { NotFound, Page } from '../ui/Page'
import { problemText } from '../ui/problem'

/** The page before login. */
export function Login() {
  const { t, i18n } = useTranslation()
  const { phase } = useSession()
  useTitle(undefined)
  return (
    <main className="center login">
      <img src="/icon.svg" alt="" width="88" height="88" />
      <h1>Beekeeper</h1>
      <p>{t(phase === 'unreachable' ? 'login.unreachable' : 'login.intro')}</p>
      {loginError && (
        <p className="field-error" role="alert">
          {problemText(t, loginError)}
        </p>
      )}
      {phase === 'unreachable' ? (
        <button className="button" onClick={() => void sync()}>
          {t('common.retry')}
        </button>
      ) : (
        <button className="button" onClick={() => logIn()}>
          {t('login.button')}
        </button>
      )}
      <p className="languages">
        {(Object.keys(languages) as Language[]).map((l) => (
          <button key={l} className="link-button" lang={l} aria-pressed={i18n.language === l} onClick={() => setLanguage(l)}>
            {languages[l]}
          </button>
        ))}
      </p>
    </main>
  )
}

/** Opens the tenant used last, or explains what to do without one. */
export function Home() {
  const { t } = useTranslation()
  const { me } = useSession()
  if (!me) return null
  const membership = currentTenant(me)
  if (membership) return <Navigate to={`/t/${membership.tenant.id}/hives`} replace />
  return (
    <Page title="Beekeeper">
      <div className="empty">
        <h2>{t('tenant.none')}</h2>
        <p>{me.superAdmin ? t('tenant.noneAdmin') : t('tenant.noneHelp', { email: me.user.email ?? me.user.name })}</p>
        {me.superAdmin ? (
          <Link className="button" to="/admin">
            {t('admin.create')}
          </Link>
        ) : (
          <button className="button" onClick={() => logIn()}>
            {t('tenant.loginAgain')}
          </button>
        )}
      </div>
    </Page>
  )
}

/** Provides the tenant named in the address to the pages below. */
export function TenantPages() {
  const { tenantId } = useParams()
  const { me, db } = useSession()
  const membership = me?.memberships.find((m) => m.tenant.id === tenantId)
  const id = membership?.tenant.id
  useEffect(() => {
    if (id) rememberTenant(id)
  }, [id])
  if (!membership || !db) return <NotFound />
  const { tenant, role } = membership
  return (
    <Tenant value={{ id: tenant.id, name: tenant.name, role, canEdit: role !== 'viewer', db }}>
      <Outlet />
    </Tenant>
  )
}

/** Keeps viewers out of the forms, also if they enter the address by hand. */
export function EditorPages() {
  const { tenantId } = useParams()
  const { me } = useSession()
  const role = me?.memberships.find((m) => m.tenant.id === tenantId)?.role
  return role === 'viewer' ? <Navigate to={`/t/${tenantId}/hives`} replace /> : <Outlet />
}
