import type { TFunction } from 'i18next'
import type { FormEvent } from 'react'
import { useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useParams } from 'react-router'
import type { Schemas } from '../api/client'
import type { DraftPhoto } from '../data/db'
import { sync } from '../data/session'
import { remove, update, type View } from '../data/store'
import type { Input } from '../data/types'
import { resultOf } from '../data/varroa'
import { useRecords, useTenant } from '../ui/context'
import { Choice, focusFirstInvalid, FormButtons, NotesField, TextField } from '../ui/forms'
import { formatDate, formatNumber, formatTime, fromTimeField, optional, parseWhole, toTimeField } from '../ui/format'
import { PlusIcon } from '../ui/icons'
import { Loading, NotFound, Page, Pending } from '../ui/Page'
import { DraftNotice, useDraft, useDraftKeeper } from './drafts'
import { DraftPhotos, PhotoSection } from './Photos'

type Hive = View<'hive'>
type CountView = View<'varroa_count'>
type Method = Schemas['VarroaMethod']

const methods: Method[] = ['mite_drop', 'sugar_roll', 'alcohol_wash', 'co2']
const initiallyShown = 5

export const newestCountFirst = (a: Input<'varroa_count'>, b: Input<'varroa_count'>) => Date.parse(b.countedAt) - Date.parse(a.countedAt)

export const formatResult = (t: TFunction, r: Schemas['VarroaResult']) => t(`varroa.unit.${r.unit}`, { value: formatNumber(r.value) })

/** The varroa counts of a hive, as part of its page. */
export function CountList({ hive }: { hive: Hive }) {
  const { t } = useTranslation()
  const { id: tenantId, canEdit } = useTenant()
  const all = useRecords('varroa_count')
  const [expanded, setExpanded] = useState(false)
  const counts = all?.filter((c) => c.hiveId === hive.id).sort(newestCountFirst)
  return (
    <section>
      <div className="section-head">
        <h2>{t('varroa.list')}</h2>
        {canEdit && hive.status === 'active' && (
          <Link className="button secondary" to={`/t/${tenantId}/hives/${hive.id}/varroa-counts/new`}>
            <PlusIcon /> {t('varroa.new')}
          </Link>
        )}
      </div>
      {counts?.length === 0 && <p className="muted">{t('varroa.none')}</p>}
      {counts && counts.length > 0 && <CountRows counts={counts.slice(0, expanded ? undefined : initiallyShown)} />}
      {counts && !expanded && counts.length > initiallyShown && (
        <button className="link-button" onClick={() => setExpanded(true)}>
          {t('inspection.showAll', { count: counts.length })}
        </button>
      )}
    </section>
  )
}

export function CountRows({ counts }: { counts: CountView[] }) {
  const { t } = useTranslation()
  const { id: tenantId } = useTenant()
  return (
    <ul className="rows">
      {counts.map((c) => (
        <li key={c.id}>
          <Link className="row" to={`/t/${tenantId}/varroa-counts/${c.id}`}>
            <span className="row-main">
              <strong>{formatDate(c.countedAt)}</strong>
              <span className="muted">{t(`varroa.methods.${c.method}`)}</span>
            </span>
            <span className="result">{formatResult(t, c.result)}</span>
          </Link>
          <Pending view={c} />
        </li>
      ))}
    </ul>
  )
}

/** What a count says, for its page and for comparing two versions. */
export function describeCount(t: TFunction, c: Input<'varroa_count'>): [label: string, value: string | undefined][] {
  return [
    [t('varroa.result'), formatResult(t, resultOf(c))],
    [t('varroa.method'), t(`varroa.methods.${c.method}`)],
    [t('varroa.mites'), formatNumber(c.mites)],
    [t('varroa.bees'), c.bees === undefined ? undefined : formatNumber(c.bees)],
    [t('varroa.periodStart'), c.periodStart && formatTime(Date.parse(c.periodStart))],
    [t('varroa.countedAt'), formatTime(Date.parse(c.countedAt))],
    [t('common.notes'), c.notes],
  ]
}

function useCount() {
  const { countId, hiveId } = useParams()
  const hives = useRecords('hive')
  const all = useRecords('varroa_count')
  if (!hives || !all) return undefined
  const count = all.find((c) => c.id === countId)
  return { all, count, hive: hives.find((h) => h.id === (count?.hiveId ?? hiveId)) }
}

export function VarroaCount() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { id: tenantId, canEdit, db } = useTenant()
  const data = useCount()
  if (!data) return <Loading />
  const { hive, count } = data
  if (!hive || !count) return <NotFound />
  const back = `/t/${tenantId}/hives/${hive.id}`

  const onDelete = async () => {
    if (!confirm(t('varroa.confirmDelete', { date: formatDate(count.countedAt) }))) return
    await remove(db, tenantId, 'varroa_count', count.id, count.basis)
    void sync()
    await navigate(back, { replace: true })
  }
  return (
    <Page
      title={`${hive.name}: ${t('types.varroa_count')}`}
      back={back}
      actions={
        canEdit && (
          <Link className="button secondary" to={`/t/${tenantId}/varroa-counts/${count.id}/edit`}>
            {t('common.edit')}
          </Link>
        )
      }
    >
      <Pending view={count} />
      <dl className="values">
        {describeCount(t, { ...count, notes: undefined })
          .filter(([, value]) => value)
          .map(([label, value]) => (
            <div key={label}>
              <dt>{label}</dt>
              <dd>{value}</dd>
            </div>
          ))}
      </dl>
      {count.notes && <p className="notes">{count.notes}</p>}
      <PhotoSection ownerType="varroa_count" ownerId={count.id} />
      {canEdit && (
        <section className="danger">
          <button className="button danger-button" onClick={() => void onDelete()}>
            {t('common.delete')}
          </button>
        </section>
      )}
    </Page>
  )
}

/** The fields as entered. It is also stored as a draft. */
interface Form {
  method: Method
  mites: string
  bees: string
  periodStart: string
  countedAt: string
  notes: string
}

const toForm = (c?: Input<'varroa_count'>): Form => ({
  method: c?.method ?? 'mite_drop',
  mites: c ? String(c.mites) : '',
  bees: c?.bees === undefined ? '' : String(c.bees),
  periodStart: c?.periodStart ? toTimeField(c.periodStart) : '',
  countedAt: toTimeField(c?.countedAt),
  notes: c?.notes ?? '',
})

export function VarroaCountNew() {
  const data = useCount()
  const draft = useDraft<Form>('varroa_count', data?.hive?.id)
  if (!data) return <Loading />
  const { hive, all } = data
  if (!hive) return <NotFound />
  if (!draft) return <Loading />
  // People usually stay with their method.
  const last = all.toSorted(newestCountFirst)[0]
  const fresh = { ...toForm(), ...(last && { method: last.method, bees: last.bees === undefined ? '' : String(last.bees) }) }
  return <CountForm key={hive.id} hive={hive} fresh={fresh} draft={draft.form} photos={draft.photos} />
}

export function VarroaCountEdit() {
  const data = useCount()
  if (!data) return <Loading />
  const { hive, count } = data
  if (!hive || !count) return <NotFound />
  return <CountForm key={count.id} hive={hive} count={count} fresh={toForm(count)} />
}

function CountForm({ hive, count: current, fresh, draft, photos }: { hive: Hive; count?: CountView; fresh: Form; draft?: Form; photos?: DraftPhoto[] }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { id: tenantId, db } = useTenant()
  const [count] = useState(current) // as it was when the form was opened
  const [form, setForm] = useState(draft ?? fresh)
  const [restored, setRestored] = useState(draft !== undefined)
  const [submitted, setSubmitted] = useState(false)
  const saving = useRef(false)
  const keeper = useDraftKeeper('varroa_count', hive.id, form)
  const back = count ? `/t/${tenantId}/varroa-counts/${count.id}` : `/t/${tenantId}/hives/${hive.id}`

  const change = (part: Partial<Form>) => {
    const next = { ...form, ...part }
    setForm(next)
    if (!count) keeper.save(next)
  }
  const drop = form.method === 'mite_drop'
  const mites = parseWhole(form.mites, 0, 1_000_000)
  const bees = drop ? undefined : parseWhole(form.bees, 1, 1_000_000)
  const wrongOrder = drop && form.periodStart !== '' && form.countedAt !== '' && Date.parse(form.periodStart) >= Date.parse(form.countedAt)
  const complete = mites !== undefined && (drop ? form.periodStart !== '' && !wrongOrder : bees !== undefined) && form.countedAt !== ''
  const input: Input<'varroa_count'> | undefined = complete
    ? {
        hiveId: hive.id,
        method: form.method,
        mites,
        bees,
        periodStart: drop ? fromTimeField(form.periodStart, count?.periodStart) : undefined,
        countedAt: fromTimeField(form.countedAt, count?.countedAt),
        notes: optional(form.notes),
      }
    : undefined

  const onSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setSubmitted(true)
    if (!input) {
      focusFirstInvalid(event.currentTarget)
      return
    }
    if (saving.current) return // pressed twice while a picture was being prepared
    saving.current = true
    try {
      if (count) await update(db, tenantId, 'varroa_count', count.id, input, count.basis)
      else await keeper.finish(input)
    } finally {
      saving.current = false
    }
    void sync()
    await navigate(back, { replace: true })
  }
  const discard = () => {
    void keeper.abandon()
    setForm(fresh)
    setRestored(false)
  }
  return (
    <Page title={`${hive.name}: ${t(count ? 'varroa.edit' : 'varroa.new')}`} back={back}>
      <form onSubmit={(e) => void onSubmit(e)}>
        {restored && <DraftNotice onDiscard={discard} />}
        <Choice label={t('varroa.method')} value={form.method} onChange={(method) => change({ method })} options={methods.map((value) => ({ value, label: t(`varroa.methods.${value}`) }))} />
        {drop && (
          <TextField
            label={t('varroa.periodStart')}
            type="datetime-local"
            required
            value={form.periodStart}
            error={wrongOrder ? t('varroa.wrongOrder') : undefined}
            onChange={(periodStart) => change({ periodStart })}
          />
        )}
        <TextField label={t('varroa.countedAt')} type="datetime-local" required value={form.countedAt} onChange={(countedAt) => change({ countedAt })} />
        <TextField
          label={t('varroa.mites')}
          inputMode="numeric"
          value={form.mites}
          error={submitted && mites === undefined ? t('varroa.wholeNumber', { min: 0 }) : undefined}
          onChange={(value) => change({ mites: value })}
        />
        {!drop && (
          <TextField
            label={t('varroa.bees')}
            inputMode="numeric"
            value={form.bees}
            help={t('varroa.beesHelp')}
            error={submitted && bees === undefined ? t('varroa.wholeNumber', { min: 1 }) : undefined}
            onChange={(value) => change({ bees: value })}
          />
        )}
        {input && (
          <p className="result-line" role="status">
            {t('varroa.result')}: <strong>{formatResult(t, resultOf(input))}</strong>
          </p>
        )}
        <NotesField value={form.notes} onChange={(notes) => change({ notes })} />
        {photos && <DraftPhotos photos={photos} adder={keeper.photos} />}
        <FormButtons back={back} onCancel={() => void (count ? undefined : keeper.abandon())} />
      </form>
    </Page>
  )
}
