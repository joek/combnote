import type { FormEvent } from 'react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'
import type { Schemas } from '../api/client'
import { request } from '../api/client'
import { refreshMe, useSession } from '../data/session'
import { useTenant } from '../ui/context'
import { Field, FormButtons, TextField } from '../ui/forms'
import { optional } from '../ui/format'
import { NotFound, Page, Values } from '../ui/Page'
import { errorText } from '../ui/problem'

type Tenant = Schemas['Tenant']

/** Name, address and contact details of a tenant. Changing them needs a connection. */
export function Operation() {
  const { t } = useTranslation()
  const { id, role } = useTenant()
  const tenant = useSession().me?.memberships.find((m) => m.tenant.id === id)?.tenant
  if (!tenant) return <NotFound />
  if (role === 'owner') return <OperationForm key={id} tenant={tenant} />
  return (
    <Page title={t('operation.title')} back="/settings">
      <Values
        items={[
          [t('admin.name'), tenant.name],
          [t('operation.address'), tenant.address],
          [t('operation.email'), tenant.email],
          [t('operation.phone'), tenant.phone],
          [t('operation.registrationNumber'), tenant.registrationNumber],
        ]}
      />
    </Page>
  )
}

function OperationForm({ tenant }: { tenant: Tenant }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [name, setName] = useState(tenant.name)
  const [address, setAddress] = useState(tenant.address ?? '')
  const [email, setEmail] = useState(tenant.email ?? '')
  const [phone, setPhone] = useState(tenant.phone ?? '')
  const [registrationNumber, setRegistrationNumber] = useState(tenant.registrationNumber ?? '')
  const [state, setState] = useState<{ busy?: boolean; error?: unknown }>({})

  const onSubmit = async (event: FormEvent) => {
    event.preventDefault()
    setState({ busy: true })
    const body: Schemas['TenantInput'] = {
      name: name.trim(),
      address: optional(address),
      email: optional(email),
      phone: optional(phone),
      registrationNumber: optional(registrationNumber),
    }
    try {
      await request('PUT', `/api/v1/tenants/${tenant.id}`, { body })
      await refreshMe()
    } catch (error) {
      setState({ error })
      return
    }
    await navigate('/settings', { replace: true })
  }
  return (
    <Page title={t('operation.title')} back="/settings">
      <form onSubmit={(e) => void onSubmit(e)}>
        <TextField label={t('admin.name')} required pattern=".*\S.*" maxLength={200} value={name} onChange={setName} />
        <Field label={t('operation.address')} optional help={t('operation.addressHelp')}>
          {(props) => <textarea {...props} rows={3} maxLength={500} value={address} onChange={(e) => setAddress(e.target.value)} />}
        </Field>
        <TextField label={t('operation.registrationNumber')} optional maxLength={50} help={t('operation.registrationHelp')} value={registrationNumber} onChange={setRegistrationNumber} />
        <TextField label={t('operation.email')} optional type="email" value={email} onChange={setEmail} />
        <TextField label={t('operation.phone')} optional type="tel" maxLength={50} value={phone} onChange={setPhone} />
        {state.error !== undefined && (
          <p className="field-error" role="alert">
            {errorText(t, state.error)}
          </p>
        )}
        <FormButtons back="/settings" busy={state.busy} />
      </form>
    </Page>
  )
}
