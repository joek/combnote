import type { TFunction } from 'i18next'
import type { FormEvent } from 'react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router'
import type { Schemas } from '../api/client'
import { sync } from '../data/session'
import { create, remove, update, type View } from '../data/store'
import type { Input } from '../data/types'
import { useRecords, useTenant } from '../ui/context'
import { Choice, focusFirstInvalid, FormButtons, NotesField, SelectField, TextField } from '../ui/forms'
import { byName, formatDate, formatNumber, formatTime, fromTimeField, optional, parseAmount, toNumberField, toTimeField } from '../ui/format'
import { Loading, NotFound, Page, Pending, Values } from '../ui/Page'
import { HiveChoice } from './HiveChoice'
import { HiveRecords } from './HiveRecords'

type FeedingView = View<'feeding'>
type Type = Schemas['FeedingType']
type Unit = Schemas['FeedingUnit']

const types: Type[] = ['syrup', 'fondant', 'honey', 'pollen', 'other']
const units: Unit[] = ['kg', 'l']

const newestFirst = (a: FeedingView, b: FeedingView) => Date.parse(b.fedAt) - Date.parse(a.fedAt)
const formatFood = (t: TFunction, f: Input<'feeding'>) => `${formatNumber(f.amount)} ${t(`feeding.units.${f.unit}`)}`

/** The feedings of a hive, as part of its page. */
export function FeedingList({ hive }: { hive: View<'hive'> }) {
  const { t } = useTranslation()
  const { id: tenantId } = useTenant()
  const feedings = useRecords('feeding')?.filter((f) => f.hiveId === hive.id).sort(newestFirst)
  return (
    <HiveRecords hive={hive} title={t('feeding.list')} none={t('feeding.none')} add={{ label: t('feeding.new'), path: `feedings/new?hive=${hive.id}` }} records={feedings}>
      {(shown) => (
        <ul className="rows">
          {shown.map((f) => (
            <li key={f.id}>
              <Link className="row" to={`/t/${tenantId}/feedings/${f.id}`}>
                <span className="row-main">
                  <strong>{formatDate(f.fedAt)}</strong>
                  <span className="muted">{t(`feeding.types.${f.type}`)}</span>
                </span>
                <span className="result">{formatFood(t, f)}</span>
              </Link>
              <Pending view={f} />
            </li>
          ))}
        </ul>
      )}
    </HiveRecords>
  )
}

export function describeFeeding(t: TFunction, f: Input<'feeding'>): [label: string, value: string | undefined][] {
  return [
    [t('feeding.type'), t(`feeding.types.${f.type}`)],
    [t('treatment.amount'), formatFood(t, f)],
    [t('feeding.fedAt'), formatTime(Date.parse(f.fedAt))],
    [t('common.notes'), f.notes],
  ]
}

export function FeedingNew() {
  const [query] = useSearchParams()
  const all = useRecords('hive')
  const feedings = useRecords('feeding')
  if (!all || !feedings) return <Loading />
  const hive = all.find((h) => h.id === query.get('hive'))
  const apiaryId = hive?.apiaryId ?? query.get('apiary')
  const hives = all.filter((h) => h.id === hive?.id || (h.apiaryId === apiaryId && h.status === 'active')).sort(byName)
  if (hives.length === 0) return <NotFound />
  return <FeedingForm hives={hives} selected={hive ? [hive.id] : hives.map((h) => h.id)} feedings={feedings} back={hive ? `hives/${hive.id}` : `apiaries/${apiaryId}`} />
}

export function Feeding() {
  const { t } = useTranslation()
  const { id: tenantId, canEdit } = useTenant()
  const { feedingId } = useParams()
  const hives = useRecords('hive')
  const feedings = useRecords('feeding')
  if (!hives || !feedings) return <Loading />
  const feeding = feedings.find((f) => f.id === feedingId)
  const hive = hives.find((h) => h.id === feeding?.hiveId)
  if (!feeding || !hive) return <NotFound />
  const back = `hives/${hive.id}`
  if (canEdit) return <FeedingForm key={feeding.id} hives={[hive]} selected={[hive.id]} feedings={feedings} feeding={feeding} back={back} />
  return (
    <Page title={`${hive.name}: ${t('types.feeding')}`} back={`/t/${tenantId}/${back}`}>
      <Values items={describeFeeding(t, feeding)} />
    </Page>
  )
}

interface FormProps {
  /** The hives that can be chosen. */
  hives: View<'hive'>[]
  selected: string[]
  feedings: FeedingView[]
  feeding?: FeedingView
  back: string
}

function FeedingForm({ hives, selected: preselected, feedings, feeding: current, back: backPath }: FormProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { id: tenantId, db } = useTenant()
  const [feeding] = useState(current) // as it was when the form was opened
  // The same food as last time is likely.
  const usualUnit = (type: Type): Unit => feedings.filter((f) => f.type === type).sort(newestFirst)[0]?.unit ?? (type === 'syrup' ? 'l' : 'kg')
  const [initialType] = useState<Type>(() => feeding?.type ?? feedings.toSorted(newestFirst)[0]?.type ?? 'syrup')
  const [selected, setSelected] = useState(new Set(preselected))
  const [type, setType] = useState(initialType)
  const [amount, setAmount] = useState(toNumberField(feeding?.amount))
  const [unit, setUnit] = useState<Unit>(() => feeding?.unit ?? usualUnit(initialType))
  const [fedAt, setFedAt] = useState(toTimeField(feeding?.fedAt))
  const [notes, setNotes] = useState(feeding?.notes ?? '')
  const [submitted, setSubmitted] = useState(false)
  const back = `/t/${tenantId}/${backPath}`
  const parsed = parseAmount(amount)

  const onSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setSubmitted(true)
    if (selected.size === 0 || parsed === undefined) {
      focusFirstInvalid(event.currentTarget)
      return
    }
    const content = { fedAt: fromTimeField(fedAt, feeding?.fedAt), type, amount: parsed, unit, notes: optional(notes) }
    if (feeding) await update(db, tenantId, 'feeding', feeding.id, { ...content, hiveId: feeding.hiveId }, feeding.basis)
    else {
      await db.transaction('rw', db.changes, async () => {
        for (const hiveId of selected) await create(db, tenantId, 'feeding', { ...content, hiveId })
      })
    }
    void sync()
    await navigate(back, { replace: true })
  }
  const onDelete = async () => {
    if (!current || !confirm(t('feeding.confirmDelete', { date: formatDate(current.fedAt) }))) return
    await remove(db, tenantId, 'feeding', current.id, current.basis)
    void sync()
    await navigate(back, { replace: true })
  }
  return (
    <Page title={feeding || hives.length === 1 ? `${hives[0]!.name}: ${t(feeding ? 'types.feeding' : 'feeding.new')}` : t('feeding.new')} back={back}>
      {current && <Pending view={current} />}
      <form onSubmit={(e) => void onSubmit(e)}>
        {hives.length > 1 && <HiveChoice hives={hives} value={selected} showError={submitted} onChange={setSelected} />}
        <Choice
          label={t('feeding.type')}
          value={type}
          onChange={(value) => {
            setType(value)
            if (!feeding) setUnit(usualUnit(value))
          }}
          options={types.map((value) => ({ value, label: t(`feeding.types.${value}`) }))}
        />
        <div className="pair-fixed">
          <TextField
            label={t(selected.size > 1 ? 'feeding.amountPerHive' : 'treatment.amount')}
            inputMode="decimal"
            value={amount}
            error={submitted && parsed === undefined ? t('inspection.weightInvalid') : undefined}
            onChange={setAmount}
          />
          <SelectField label={t('treatment.unit')} value={unit} onChange={(value) => setUnit(value as Unit)} options={units.map((value) => ({ value, label: t(`feeding.units.${value}`) }))} />
        </div>
        <TextField label={t('feeding.fedAt')} type="datetime-local" required value={fedAt} onChange={setFedAt} />
        <NotesField value={notes} onChange={setNotes} />
        <FormButtons back={back} />
      </form>
      {feeding && (
        <section className="danger">
          <button className="button danger-button" onClick={() => void onDelete()}>
            {t('common.delete')}
          </button>
        </section>
      )}
    </Page>
  )
}
