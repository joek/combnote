import type { FormEvent } from 'react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useParams } from 'react-router'
import { sync } from '../data/session'
import { create, remove, update, type View } from '../data/store'
import { useRecords, useTenant } from '../ui/context'
import { FormButtons, NotesField, TextField } from '../ui/forms'
import { byName, optional, parseNumber } from '../ui/format'
import { PlusIcon } from '../ui/icons'
import { Loading, NotFound, Page, Pending } from '../ui/Page'
import { HiveList } from './HiveList'
import { PhotoSection } from './Photos'
import { TaskSection } from './Tasks'

export function Apiaries() {
  const { t } = useTranslation()
  const { id: tenantId, canEdit } = useTenant()
  const apiaries = useRecords('apiary')
  const hives = useRecords('hive')
  if (!apiaries || !hives) return <Loading />
  const base = `/t/${tenantId}/apiaries`
  return (
    <Page
      title={t('nav.apiaries')}
      actions={
        canEdit && (
          <Link className="button" to={`${base}/new`}>
            <PlusIcon /> {t('apiary.new')}
          </Link>
        )
      }
    >
      {apiaries.length === 0 ? (
        <div className="empty">
          <h2>{t('apiary.empty')}</h2>
          <p>{t('apiary.emptyHelp')}</p>
        </div>
      ) : (
        <ul className="rows">
          {apiaries.sort(byName).map((a) => (
            <li key={a.id}>
              <Link className="row" to={`${base}/${a.id}`}>
                <span className="row-main">
                  <strong>{a.name}</strong>
                  {a.address && <span className="muted">{a.address}</span>}
                </span>
                <span className="muted">
                  {t('apiary.hives', { count: hives.filter((h) => h.apiaryId === a.id && h.status === 'active').length })}
                </span>
              </Link>
              <Pending view={a} />
            </li>
          ))}
        </ul>
      )}
    </Page>
  )
}

export function Apiary() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { id: tenantId, canEdit, db } = useTenant()
  const { apiaryId } = useParams()
  const apiaries = useRecords('apiary')
  const hives = useRecords('hive')
  if (!apiaries || !hives) return <Loading />
  const apiary = apiaries.find((a) => a.id === apiaryId)
  if (!apiary) return <NotFound />
  const base = `/t/${tenantId}/apiaries`
  const here = hives.filter((h) => h.apiaryId === apiary.id && h.status === 'active')
  const inUse = hives.some((h) => h.placements.some((p) => p.apiaryId === apiary.id))

  const onDelete = async () => {
    if (!confirm(t('apiary.confirmDelete', { name: apiary.name }))) return
    await remove(db, tenantId, 'apiary', apiary.id, apiary.basis)
    void sync()
    await navigate(base, { replace: true })
  }
  return (
    <Page
      title={apiary.name}
      back={base}
      actions={
        canEdit && (
          <Link className="button secondary" to={`${base}/${apiary.id}/edit`}>
            {t('common.edit')}
          </Link>
        )
      }
    >
      <Pending view={apiary} />
      {(apiary.address || apiary.latitude !== undefined) && (
        <p className="lead">
          {apiary.address}{' '}
          {apiary.latitude !== undefined && (
            <a
              href={`https://www.openstreetmap.org/?mlat=${apiary.latitude}&mlon=${apiary.longitude}#map=16/${apiary.latitude}/${apiary.longitude}`}
              target="_blank"
              rel="noreferrer"
            >
              {t('apiary.map')}
            </a>
          )}
        </p>
      )}
      {apiary.notes && <p className="notes">{apiary.notes}</p>}
      <section>
        <div className="section-head">
          <h2>{t('nav.hives')}</h2>
          {canEdit && (
            <Link className="button" to={`/t/${tenantId}/hives/new?apiary=${apiary.id}`}>
              <PlusIcon /> {t('hive.new')}
            </Link>
          )}
        </div>
        {here.length === 0 ? <p className="muted">{t('apiary.noHives')}</p> : <HiveList hives={here} />}
        {canEdit && here.length > 0 && (
          <div className="below-list">
            <Link className="button secondary" to={`/t/${tenantId}/treatments/new?apiary=${apiary.id}`}>
              {t('treatment.several')}
            </Link>
            <Link className="button secondary" to={`/t/${tenantId}/feedings/new?apiary=${apiary.id}`}>
              {t('feeding.several')}
            </Link>
            <Link className="button secondary" to={`/t/${tenantId}/harvests/new?apiary=${apiary.id}`}>
              {t('harvest.several')}
            </Link>
          </div>
        )}
      </section>
      <TaskSection apiaryId={apiary.id} />
      <PhotoSection ownerType="apiary" ownerId={apiary.id} />
      {canEdit && (
        <section className="danger">
          {inUse ? (
            <p className="muted">{t('apiary.inUse')}</p>
          ) : (
            <button className="button danger-button" onClick={() => void onDelete()}>
              {t('common.delete')}
            </button>
          )}
        </section>
      )}
    </Page>
  )
}

export function ApiaryEdit() {
  const { apiaryId } = useParams()
  const apiaries = useRecords('apiary')
  if (!apiaries) return <Loading />
  const apiary = apiaries.find((a) => a.id === apiaryId)
  if (apiaryId && !apiary) return <NotFound />
  return <ApiaryForm key={apiaryId} apiary={apiary} />
}

function ApiaryForm({ apiary: current }: { apiary?: View<'apiary'> }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { id: tenantId, db } = useTenant()
  const [apiary] = useState(current) // as it was when the form was opened
  const [name, setName] = useState(apiary?.name ?? '')
  const [address, setAddress] = useState(apiary?.address ?? '')
  const [latitude, setLatitude] = useState(String(apiary?.latitude ?? ''))
  const [longitude, setLongitude] = useState(String(apiary?.longitude ?? ''))
  const [notes, setNotes] = useState(apiary?.notes ?? '')
  const [locating, setLocating] = useState<'no' | 'yes' | 'failed'>('no')
  const [errors, setErrors] = useState<{ name?: string; position?: string }>({})
  const back = `/t/${tenantId}/apiaries${apiary ? `/${apiary.id}` : ''}`

  const locate = () => {
    setLocating('yes')
    navigator.geolocation.getCurrentPosition(
      ({ coords }) => {
        setLatitude(coords.latitude.toFixed(6))
        setLongitude(coords.longitude.toFixed(6))
        setLocating('no')
      },
      () => setLocating('failed'),
      { enableHighAccuracy: true, timeout: 20_000 },
    )
  }

  const onSubmit = async (event: FormEvent) => {
    event.preventDefault()
    const [lat, lon] = [parseNumber(latitude), parseNumber(longitude)]
    const none = lat === undefined && lon === undefined
    const valid = lat !== undefined && lon !== undefined && Math.abs(lat) <= 90 && Math.abs(lon) <= 180
    const found = {
      name: name.trim() ? undefined : t('common.required'),
      position: none || valid ? undefined : t('apiary.coordinatesInvalid'),
    }
    setErrors(found)
    if (found.name || found.position) return
    const input = { name: name.trim(), address: optional(address), latitude: lat, longitude: lon, notes: optional(notes) }
    let id = apiary?.id
    if (apiary) await update(db, tenantId, 'apiary', apiary.id, input, apiary.basis)
    else id = await create(db, tenantId, 'apiary', input)
    void sync()
    await navigate(`/t/${tenantId}/apiaries/${id}`, { replace: true })
  }
  return (
    <Page title={t(apiary ? 'apiary.edit' : 'apiary.new')} back={back}>
      <form onSubmit={(e) => void onSubmit(e)} noValidate>
        <TextField label={t('common.name')} value={name} onChange={setName} error={errors.name} maxLength={200} autoFocus={!apiary} />
        <TextField label={t('apiary.address')} optional value={address} onChange={setAddress} maxLength={500} />
        <div className="pair">
          <TextField label={t('apiary.latitude')} optional inputMode="decimal" value={latitude} onChange={setLatitude} />
          <TextField label={t('apiary.longitude')} optional inputMode="decimal" value={longitude} onChange={setLongitude} />
        </div>
        {errors.position && <p className="field-error" role="alert">{errors.position}</p>}
        {'geolocation' in navigator && (
          <button type="button" className="button secondary" onClick={locate} disabled={locating === 'yes'}>
            {t(locating === 'yes' ? 'apiary.locating' : 'apiary.locate')}
          </button>
        )}
        {locating === 'failed' && <p className="field-error" role="alert">{t('apiary.locateFailed')}</p>}
        <NotesField value={notes} onChange={setNotes} />
        <FormButtons back={back} />
      </form>
    </Page>
  )
}
