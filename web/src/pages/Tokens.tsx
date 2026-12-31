import type { FormEvent } from 'react'
import { useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { Schemas } from '../api/client'
import { get, request } from '../api/client'
import { useTenant } from '../ui/context'
import { SelectField, TextField } from '../ui/forms'
import { byName, formatDate, toDateField } from '../ui/format'
import { NotFound, Page } from '../ui/Page'
import { errorText } from '../ui/problem'

type Token = Schemas['ApiToken']
type Role = Schemas['Role']
type Access = Schemas['ApiTokenAccess']

const accesses: Access[] = ['api', 'mcp']
/** For AI tools, an owner's token could do no more than an editor's. */
const roles: Record<Access, Role[]> = { api: ['viewer', 'editor', 'owner'], mcp: ['viewer', 'editor'] }

/** API tokens for scripts and devices. Only owners see them, and only with a connection. */
export function Tokens() {
  return useTenant().role === 'owner' ? <TokenList /> : <NotFound />
}

function TokenList() {
  const { t } = useTranslation()
  const { id: tenantId } = useTenant()
  const [data, setData] = useState<{ tokens: Token[]; names: Map<string, string>; loadedAt: number }>()
  const [error, setError] = useState<unknown>()
  const [created, setCreated] = useState<Schemas['ApiTokenCreated']>()
  const [busy, setBusy] = useState(false)
  const path = `/api/v1/tenants/${tenantId}/api-tokens`

  const load = useCallback(async () => {
    try {
      const [tokens, members] = await Promise.all([get<Token[]>(path), get<Schemas['Member'][]>(`/api/v1/tenants/${tenantId}/members`)])
      setData({ tokens, names: new Map(members.map((m) => [m.user.id, m.user.name])), loadedAt: Date.now() })
    } catch (e) {
      setError(e)
    }
  }, [path, tenantId])
  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- the state is set after the response
    void load()
  }, [load])

  const onRevoke = async (token: Token) => {
    if (!confirm(t('token.confirmRevoke', { name: token.name }))) return
    setBusy(true)
    setError(undefined)
    try {
      await request('DELETE', `${path}/${token.id}`)
      if (created?.id === token.id) setCreated(undefined)
    } catch (e) {
      setError(e)
    }
    await load()
    setBusy(false)
  }
  const details = (x: Token) => [
    [t(`role.${x.role}`), t('token.createdBy', { name: data?.names.get(x.createdBy) ?? t('common.unknown'), date: formatDate(x.createdAt) })].join(', '),
    t(`token.accessName.${x.access}`),
    x.lastUsedAt ? t('token.lastUsed', { date: formatDate(x.lastUsedAt) }) : t('token.neverUsed'),
  ]
  const expired = (x: Token) => x.expiresAt !== undefined && Date.parse(x.expiresAt) <= data!.loadedAt
  return (
    <Page title={t('token.list')} back="/settings">
      <p className="lead">{t('token.intro')}</p>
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
          {data.tokens.length > 0 && (
            <section>
              <ul className="rows members">
                {data.tokens.toSorted(byName).map((x) => (
                  <li key={x.id} className="row">
                    <span className="row-main">
                      <strong>{x.name}</strong>
                      {details(x).map((line) => (
                        <span key={line} className="muted">
                          {line}
                        </span>
                      ))}
                      {x.expiresAt && <span className={expired(x) ? 'warn' : 'muted'}>{t(expired(x) ? 'token.expired' : 'token.expires', { date: formatDate(x.expiresAt) })}</span>}
                    </span>
                    <button className="link-button" disabled={busy} aria-label={t('token.revokeName', { name: x.name })} onClick={() => void onRevoke(x)}>
                      {t('token.revoke')}
                    </button>
                  </li>
                ))}
              </ul>
            </section>
          )}
          {created && <Secret key={created.id} token={created} />}
          <TokenForm
            path={path}
            onCreated={async (token) => {
              setCreated(token)
              await load()
            }}
          />
        </>
      )}
    </Page>
  )
}

/** The token itself. The server cannot show it again. */
function Secret({ token }: { token: Schemas['ApiTokenCreated'] }) {
  const { t } = useTranslation()
  const address = `${location.origin}/mcp`
  return (
    <section>
      <div className="card" role="status">
        <h3>{t('token.created', { name: token.name })}</h3>
        <p>{t('token.once')}</p>
        <code className="secret">{token.secret}</code>
        <CopyButton label={t('token.copy')} value={token.secret} />
        <p className="muted">
          {t('token.usage')} <code>Authorization: Bearer …</code>
        </p>
        <p className="muted">{t('token.aiTools')}</p>
        <code className="secret">{address}</code>
        <CopyButton label={t('token.copyAddress')} value={address} />
      </div>
    </section>
  )
}

function CopyButton({ label, value }: { label: string; value: string }) {
  const { t } = useTranslation()
  const [copied, setCopied] = useState(false)
  if (!('clipboard' in navigator)) return null // only available over HTTPS
  return (
    <button className="button secondary" onClick={() => void navigator.clipboard.writeText(value).then(() => setCopied(true))}>
      {copied ? t('token.copied') : label}
    </button>
  )
}

function TokenForm({ path, onCreated }: { path: string; onCreated: (token: Schemas['ApiTokenCreated']) => Promise<void> }) {
  const { t } = useTranslation()
  const [name, setName] = useState('')
  const [access, setAccess] = useState<Access>('api')
  const [role, setRole] = useState<Role>('viewer')
  const [until, setUntil] = useState('')
  const [state, setState] = useState<{ busy?: boolean; error?: unknown }>({})
  const onSubmit = async (event: FormEvent) => {
    event.preventDefault()
    setState({ busy: true })
    const body: Schemas['ApiTokenCreate'] = { name: name.trim(), access, role, expiresAt: until ? new Date(`${until}T23:59:59`).toISOString() : undefined }
    try {
      const { body: token } = await request<Schemas['ApiTokenCreated']>('POST', path, { body })
      setName('')
      setUntil('')
      setState({})
      await onCreated(token)
    } catch (error) {
      setState({ error })
    }
  }
  return (
    <section>
      <h2>{t('token.new')}</h2>
      <form onSubmit={(e) => void onSubmit(e)}>
        <TextField label={t('common.name')} required pattern=".*\S.*" maxLength={200} help={t('token.nameHelp')} value={name} onChange={setName} />
        <SelectField
          label={t('token.access')}
          help={t(`token.accessHelp.${access}`)}
          value={access}
          onChange={(value) => {
            setAccess(value as Access)
            if (value === 'mcp' && role === 'owner') setRole('editor')
          }}
          options={accesses.map((value) => ({ value, label: t(`token.accessName.${value}`) }))}
        />
        <SelectField label={t('member.role')} help={t(access === 'mcp' && role !== 'owner' ? `token.mcpRoleHelp.${role}` : `token.roleHelp.${role}`)} value={role} onChange={(value) => setRole(value as Role)} options={roles[access].map((value) => ({ value, label: t(`role.${value}`) }))} />
        <TextField label={t('token.until')} optional type="date" min={toDateField()} help={t('token.untilHelp')} value={until} onChange={setUntil} />
        {state.error !== undefined && (
          <p className="field-error" role="alert">
            {errorText(t, state.error)}
          </p>
        )}
        <div>
          <button className="button" disabled={state.busy}>
            {t('token.create')}
          </button>
        </div>
      </form>
    </section>
  )
}
