import type { ChangeEvent, FormEvent } from 'react'
import { useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate } from 'react-router'
import type { Me } from '../data/session'
import { changeProfile, useSession } from '../data/session'
import { languages, setLanguage, type Language } from '../i18n'
import { Avatar } from '../ui/Avatar'
import { currentTenant, rememberTenant } from '../ui/current'
import { Choice, SelectField, TextField } from '../ui/forms'
import { toSquare } from '../ui/image'
import { Page } from '../ui/Page'
import { errorText } from '../ui/problem'
import { themes, useTheme } from '../ui/theme'

export function Settings() {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const { me } = useSession()
  const [theme, setTheme] = useTheme()
  if (!me) return null
  const membership = currentTenant(me)
  const tenant = membership?.tenant
  return (
    <Page title={t('nav.settings')}>
      <section>
        <h2>{t('profile.title')}</h2>
        <ProfileImage me={me} />
        <ProfileName me={me} />
      </section>
      <section>
        <h2>{t('settings.device')}</h2>
        <div className="form">
          <Choice label={t('settings.theme')} value={theme} onChange={setTheme} options={themes.map((value) => ({ value, label: t(`settings.themes.${value}`) }))} />
          <Choice<Language>
            label={t('settings.language')}
            value={i18n.language as Language}
            onChange={setLanguage}
            options={Object.entries(languages).map(([value, label]) => ({ value: value as Language, label }))}
          />
          {me.memberships.length > 1 && (
            <SelectField
              label={t('tenant.switch')}
              value={currentTenant(me)?.tenant.id ?? ''}
              onChange={(id) => {
                rememberTenant(id)
                void navigate(`/t/${id}/hives`)
              }}
              options={me.memberships.map((m) => ({ value: m.tenant.id, label: `${m.tenant.name} (${t(`role.${m.role}`)})` }))}
            />
          )}
          <p className="field-help">{t('settings.install')}</p>
        </div>
      </section>
      {tenant && (
        <section>
          <h2>{tenant.name}</h2>
          <p className="links">
            <Link to={`/t/${tenant.id}/operation`}>{t('operation.title')}</Link>
            <Link to={`/t/${tenant.id}/members`}>{t('member.list')}</Link>
            {membership.role === 'owner' && <Link to={`/t/${tenant.id}/tokens`}>{t('token.list')}</Link>}
            <Link to={`/t/${tenant.id}/queens`}>{t('queen.list')}</Link>
            <Link to={`/t/${tenant.id}/products`}>{t('product.list')}</Link>
          </p>
        </section>
      )}
      <section>
        <a href="/api/docs/">{t('settings.api')}</a>
      </section>
    </Page>
  )
}

function ProfileImage({ me }: { me: Me }) {
  const { t } = useTranslation()
  const input = useRef<HTMLInputElement>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string>()

  const run = async (change: () => Promise<void>) => {
    setBusy(true)
    setError(undefined)
    try {
      await change()
    } catch (e) {
      setError(errorText(t, e))
    }
    setBusy(false)
  }
  const onFile = async (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0]
    event.target.value = '' // so that the same file can be chosen again
    if (!file) return
    let image: Blob
    try {
      image = await toSquare(file)
    } catch {
      setError(t('problem.unsupported_image'))
      return
    }
    await run(() => changeProfile('PUT', '/avatar', image))
  }
  return (
    <div className="profile-image">
      <Avatar large />
      <div>
        <div className="form-buttons">
          <button className="button secondary" disabled={busy} onClick={() => input.current?.click()}>
            {t(me.avatar ? 'profile.imageReplace' : 'profile.imageAdd')}
          </button>
          {me.avatar && (
            <button className="button danger-button" disabled={busy} onClick={() => void run(() => changeProfile('DELETE', '/avatar'))}>
              {t('profile.imageRemove')}
            </button>
          )}
        </div>
        <input ref={input} type="file" accept="image/*" hidden aria-label={t('profile.imageAdd')} onChange={(e) => void onFile(e)} />
        {error && (
          <p className="field-error" role="alert">
            {error}
          </p>
        )}
      </div>
    </div>
  )
}

function ProfileName({ me }: { me: Me }) {
  const { t } = useTranslation()
  const [name, setName] = useState(me.displayName ?? '')
  const [state, setState] = useState<{ busy?: boolean; saved?: boolean; error?: string }>({})
  const wanted = name.trim() || undefined
  const onSubmit = async (event: FormEvent) => {
    event.preventDefault()
    setState({ busy: true })
    try {
      await changeProfile('PUT', '', { displayName: wanted })
      setState({ saved: true })
    } catch (e) {
      setState({ error: errorText(t, e) })
    }
  }
  return (
    <form onSubmit={(e) => void onSubmit(e)}>
      <TextField
        label={t('profile.name')}
        help={t('profile.nameHelp')}
        error={state.error}
        value={name}
        placeholder={me.loginName}
        maxLength={200}
        autoComplete="name"
        onChange={(value) => {
          setName(value)
          setState({})
        }}
      />
      <div className="form-buttons">
        <button className="button" disabled={state.busy || wanted === me.displayName}>
          {t('common.save')}
        </button>
        {state.saved && (
          <span className="saved" role="status">
            {t('profile.saved')}
          </span>
        )}
      </div>
    </form>
  )
}
