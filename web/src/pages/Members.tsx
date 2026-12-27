import type { FormEvent } from 'react'
import { useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'
import type { Schemas } from '../api/client'
import { get, request } from '../api/client'
import { unsent } from '../data/photos'
import { refreshMe, sync, useSession } from '../data/session'
import { useTenant } from '../ui/context'
import { SelectField, TextField } from '../ui/forms'
import { byName, formatDate } from '../ui/format'
import { Page } from '../ui/Page'
import { errorText } from '../ui/problem'

type Member = Schemas['Member']
type Invitation = Schemas['Invitation']
type Role = Schemas['Role']

const roles: Role[] = ['viewer', 'editor', 'owner']

/** The people of a tenant. This is not stored on the device, so it needs a connection. */
export function Members() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { id: tenantId, name: tenantName, role: ownRole, db } = useTenant()
  const { me } = useSession()
  const [data, setData] = useState<{ members: Member[]; invitations: Invitation[] }>()
  const [error, setError] = useState<unknown>()
  const [busy, setBusy] = useState(false)
  const path = `/api/v1/tenants/${tenantId}`
  const isOwner = ownRole === 'owner'

  const load = useCallback(async () => {
    try {
      const [members, invitations] = await Promise.all([get<Member[]>(`${path}/members`), isOwner ? get<Invitation[]>(`${path}/invitations`) : []])
      setData({ members, invitations })
    } catch (e) {
      setError(e)
    }
  }, [path, isOwner])
  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- the state is set after the response
    void load()
  }, [load])

  /** Loads the list again also after a refusal, because somebody else may have changed it. */
  const run = async (action: () => Promise<unknown>, losesOwner = false) => {
    setBusy(true)
    setError(undefined)
    let failed: unknown
    try {
      await action()
    } catch (e) {
      failed = e
    }
    // After giving up the owner role, the list is loaded by the effect above, without the invitations.
    if (failed !== undefined || !losesOwner) await load()
    if (failed !== undefined) {
      setError(failed)
      void sync() // the own role may have changed
    }
    setBusy(false)
  }

  const onRole = async ({ user, role }: Member, next: Role) => {
    const own = user.id === me?.user.id
    // Only an owner can undo this, and the person may be the one losing that right.
    if (own && !confirm(t('member.confirmOwnRole', { role: t(`role.${next}`) }))) return
    if (role === next) return
    await run(async () => {
      await request('PUT', `${path}/members/${user.id}`, { body: { role: next } })
      if (own) await refreshMe()
    }, own)
  }
  const onRemove = async ({ user }: Member) => {
    if (!confirm(t('member.confirmRemove', { name: user.name }))) return
    await run(() => request('DELETE', `${path}/members/${user.id}`))
  }
  const onLeave = async () => {
    const { changes, uploads } = await unsent(db)
    const waiting = [...changes, ...uploads].some((x) => x.tenantId === tenantId)
    if (!confirm(t(waiting ? 'member.confirmLeaveUnsent' : 'member.confirmLeave', { name: tenantName }))) return
    setBusy(true)
    try {
      await request('DELETE', `${path}/members/${me!.user.id}`)
    } catch (e) {
      setError(e)
      setBusy(false)
      return
    }
    // If this fails, the next synchronisation notices that the membership has ended.
    await refreshMe().catch(() => {})
    await navigate('/', { replace: true })
    void sync()
  }

  const members = data?.members.toSorted((a, b) => byName(a.user, b.user)) ?? []
  const onlyOwner = isOwner && members.filter((m) => m.role === 'owner').length === 1
  return (
    <Page title={t('member.list')} back="/settings">
      {error !== undefined && (
        <div className="question" role="alert">
          <p>{errorText(t, error)}</p>
          {!data && (
            <button
              className="button secondary"
              onClick={() => {
                setError(undefined)
                void load()
              }}
            >
              {t('common.retry')}
            </button>
          )}
        </div>
      )}
      {!data && error === undefined && <p className="muted loading">{t('common.loading')}</p>}
      {data && (
        <>
          <ul className="rows members">
            {members.map((m) => {
              const own = m.user.id === me?.user.id
              return (
                <li key={m.user.id} className="row">
                  <span className="row-main">
                    <strong>
                      {m.user.name}
                      {own && ` (${t('member.you')})`}
                    </strong>
                    {m.user.email && m.user.email !== m.user.name && <span className="muted">{m.user.email}</span>}
                    <span className="muted">{t('member.joined', { date: formatDate(m.joinedAt) })}</span>
                  </span>
                  {isOwner && !(own && onlyOwner) ? (
                    <span className="member-actions">
                      <select aria-label={t('member.roleOf', { name: m.user.name })} value={m.role} disabled={busy} onChange={(e) => void onRole(m, e.target.value as Role)}>
                        {roles.map((role) => (
                          <option key={role} value={role}>
                            {t(`role.${role}`)}
                          </option>
                        ))}
                      </select>
                      {!own && (
                        <button className="link-button" disabled={busy} aria-label={t('member.removeName', { name: m.user.name })} onClick={() => void onRemove(m)}>
                          {t('member.remove')}
                        </button>
                      )}
                    </span>
                  ) : (
                    <span className="muted">{t(`role.${m.role}`)}</span>
                  )}
                </li>
              )
            })}
          </ul>
          {isOwner && (
            <>
              {data.invitations.length > 0 && (
                <section>
                  <h2>{t('member.invited')}</h2>
                  <ul className="rows members">
                    {data.invitations.map((i) => (
                      <li key={i.id} className="row">
                        <span className="row-main">
                          <strong>{i.email}</strong>
                          <span className="muted">{[t(`role.${i.role}`), t('member.invitedOn', { date: formatDate(i.createdAt) })].join(', ')}</span>
                        </span>
                        <button className="link-button" disabled={busy} aria-label={t('member.revokeEmail', { email: i.email })} onClick={() => void run(() => request('DELETE', `${path}/invitations/${i.id}`))}>
                          {t('member.revoke')}
                        </button>
                      </li>
                    ))}
                  </ul>
                </section>
              )}
              <InviteForm path={`${path}/invitations`} onInvited={load} />
            </>
          )}
          <section className="danger">
            {onlyOwner ? (
              <p className="muted">{t('member.onlyOwner')}</p>
            ) : (
              <button className="button danger-button" disabled={busy} onClick={() => void onLeave()}>
                {t('member.leave')}
              </button>
            )}
          </section>
        </>
      )}
    </Page>
  )
}

function InviteForm({ path, onInvited }: { path: string; onInvited: () => Promise<void> }) {
  const { t } = useTranslation()
  const [email, setEmail] = useState('')
  const [role, setRole] = useState<Role>('editor')
  const [state, setState] = useState<{ busy?: boolean; invited?: string; error?: unknown }>({})
  const onSubmit = async (event: FormEvent) => {
    event.preventDefault()
    setState({ busy: true })
    try {
      await request('POST', path, { body: { email: email.trim(), role } })
      setState({ invited: email.trim() })
      setEmail('')
      await onInvited()
    } catch (error) {
      setState({ error })
    }
  }
  return (
    <section>
      <h2>{t('member.invite')}</h2>
      <form onSubmit={(e) => void onSubmit(e)}>
        <TextField
          label={t('member.email')}
          type="email"
          required
          autoComplete="off"
          help={t('member.emailHelp')}
          error={state.error === undefined ? undefined : errorText(t, state.error)}
          value={email}
          onChange={(value) => {
            setEmail(value)
            setState({})
          }}
        />
        <SelectField label={t('member.role')} help={t(`member.roleHelp.${role}`)} value={role} onChange={(value) => setRole(value as Role)} options={roles.map((value) => ({ value, label: t(`role.${value}`) }))} />
        <div>
          <button className="button" disabled={state.busy}>
            {t('admin.send')}
          </button>
        </div>
      </form>
      {state.invited && (
        <p className="card" role="status">
          {t('member.inviteDone', { email: state.invited, url: location.origin })}
        </p>
      )}
    </section>
  )
}
