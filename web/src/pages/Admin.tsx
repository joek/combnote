import type { FormEvent } from 'react'
import { useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { Schemas } from '../api/client'
import { get, request } from '../api/client'
import { logIn, useSession } from '../data/session'
import { TextField } from '../ui/forms'
import { byName } from '../ui/format'
import { Page } from '../ui/Page'
import { errorText } from '../ui/problem'

const path = '/api/v1/admin/tenants'

/** Creation of tenants by the super admin. It needs a connection. */
export function Admin() {
  const { t } = useTranslation()
  const { me } = useSession()
  const [tenants, setTenants] = useState<Schemas['Tenant'][]>([])
  const [cursor, setCursor] = useState<string>()
  const [name, setName] = useState('')
  const [email, setEmail] = useState(me?.user.email ?? '')
  const [created, setCreated] = useState<{ name: string; email: string }>()
  const [error, setError] = useState<unknown>()
  const [busy, setBusy] = useState(false)

  const load = useCallback(async (after?: string) => {
    try {
      const page = await get<Schemas['TenantPage']>(after ? `${path}?${new URLSearchParams({ cursor: after })}` : path)
      setTenants((old) => (after ? [...old, ...page.items] : page.items))
      setCursor(page.nextCursor)
    } catch (e) {
      setError(e)
    }
  }, [])
  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- the state is set after the response
    void load()
  }, [load])

  const onSubmit = async (event: FormEvent) => {
    event.preventDefault()
    setBusy(true)
    setError(undefined)
    setCreated(undefined)
    try {
      await request('POST', path, { body: { name: name.trim(), ownerEmail: email.trim() } })
      setCreated({ name: name.trim(), email: email.trim() })
      setName('')
      await load()
    } catch (e) {
      setError(e)
    }
    setBusy(false)
  }
  const own = created && created.email.toLowerCase() === me?.user.email?.toLowerCase()
  return (
    <Page title={t('nav.admin')}>
      <form onSubmit={(e) => void onSubmit(e)}>
        <h2>{t('admin.create')}</h2>
        <TextField label={t('admin.name')} required pattern=".*\S.*" maxLength={200} value={name} onChange={setName} />
        <TextField label={t('admin.ownerEmail')} type="email" required value={email} onChange={setEmail} help={t('admin.ownerHelp')} />
        {error !== undefined && (
          <p className="field-error" role="alert">
            {errorText(t, error)}
          </p>
        )}
        <div className="form-buttons">
          <button className="button" disabled={busy}>
            {t('admin.button')}
          </button>
        </div>
      </form>
      {created && (
        <div className="card" role="status">
          <p>{t(own ? 'admin.createdOwn' : 'admin.created', created)}</p>
          {own && (
            <button className="button" onClick={() => logIn('/')}>
              {t('tenant.loginAgain')}
            </button>
          )}
        </div>
      )}
      {tenants.length > 0 && (
        <section>
          <h2>{t('admin.list')}</h2>
          <ul className="rows">
            {[...tenants].sort(byName).map((tenant) => (
              <li key={tenant.id}>
                <details>
                  <summary>{tenant.name}</summary>
                  <InviteOwner tenantId={tenant.id} />
                </details>
              </li>
            ))}
          </ul>
          {cursor && (
            <button className="button secondary" onClick={() => void load(cursor)}>
              {t('admin.more')}
            </button>
          )}
        </section>
      )}
    </Page>
  )
}

function InviteOwner({ tenantId }: { tenantId: string }) {
  const { t } = useTranslation()
  const [email, setEmail] = useState('')
  const [result, setResult] = useState<{ invited?: string; error?: unknown }>({})
  const onSubmit = async (event: FormEvent) => {
    event.preventDefault()
    try {
      await request('POST', `${path}/${tenantId}/owner-invitations`, { body: { email: email.trim() } })
      setResult({ invited: email.trim() })
      setEmail('')
    } catch (error) {
      setResult({ error })
    }
  }
  return (
    <form onSubmit={(e) => void onSubmit(e)}>
      <TextField label={t('admin.invite')} type="email" required value={email} onChange={setEmail} />
      {result.invited && <p role="status">{t('admin.invited', { email: result.invited })}</p>}
      {result.error !== undefined && (
        <p className="field-error" role="alert">
          {errorText(t, result.error)}
        </p>
      )}
      <div className="form-buttons">
        <button className="button secondary">{t('admin.send')}</button>
      </div>
    </form>
  )
}
