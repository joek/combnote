import { useLiveQuery } from 'dexie-react-hooks'
import type { TFunction } from 'i18next'
import type { FormEvent } from 'react'
import { useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useParams } from 'react-router'
import type { Schemas } from '../api/client'
import { questionAbout, sectionsWith } from '../data/frames'
import type { DraftPhoto } from '../data/db'
import { addDraftPhoto, dropDraft, finishDraft } from '../data/photos'
import { sync } from '../data/session'
import { remove, update, type View } from '../data/store'
import type { Input } from '../data/types'
import { useRecords, useTenant } from '../ui/context'
import { Choice, FormButtons, NotesField, RatingField, Stepper, TextField } from '../ui/forms'
import { formatDate, formatNumber, formatTime, fromTimeField, optional, parseNumber, signed, toNumberField, toTimeField } from '../ui/format'
import { PlusIcon } from '../ui/icons'
import { Loading, NotFound, Page, Pending } from '../ui/Page'
import { DraftPhotos, PhotoSection, usePhotoAdder } from './Photos'

type Hive = View<'hive'>
type InspectionView = View<'inspection'>

const newestFirst = (a: { inspectedAt: string }, b: { inspectedAt: string }) => Date.parse(b.inspectedAt) - Date.parse(a.inspectedAt)

const initiallyShown = 5

/** The inspections of a hive, as part of its page. */
export function InspectionList({ hive }: { hive: Hive }) {
  const { t } = useTranslation()
  const { id: tenantId, canEdit } = useTenant()
  const all = useRecords('inspection')
  const photos = useRecords('photo')
  const [expanded, setExpanded] = useState(false)
  const inspections = all?.filter((i) => i.hiveId === hive.id).sort(newestFirst)
  const base = `/t/${tenantId}/hives/${hive.id}/inspections`
  const describe = (i: InspectionView) => {
    const count = photos?.filter((p) => p.ownerId === i.id).length ?? 0
    return [count > 0 && t('photo.count', { count }), summary(t, i)].filter(Boolean).join(', ')
  }
  return (
    <section>
      <div className="section-head">
        <h2>{t('inspection.list')}</h2>
        {canEdit && hive.status === 'active' && (
          <Link className="button" to={`${base}/new`}>
            <PlusIcon /> {t('inspection.new')}
          </Link>
        )}
      </div>
      {inspections?.length === 0 && <p className="muted">{t('inspection.none')}</p>}
      {inspections && inspections.length > 0 && (
        <ul className="rows">
          {inspections.slice(0, expanded ? undefined : initiallyShown).map((i) => (
            <li key={i.id}>
              <Link className="row" to={`${base}/${i.id}`}>
                <span className="row-main">
                  <strong>{formatDate(i.inspectedAt)}</strong>
                  <span className="muted">{describe(i)}</span>
                </span>
              </Link>
              <Pending view={i} />
            </li>
          ))}
        </ul>
      )}
      {inspections && !expanded && inspections.length > initiallyShown && (
        <button className="link-button" onClick={() => setExpanded(true)}>
          {t('inspection.showAll', { count: inspections.length })}
        </button>
      )}
    </section>
  )
}

function summary(t: TFunction, i: Input<'inspection'>): string {
  const cells = i.swarmCells && i.swarmCells !== 'none' ? i.swarmCells : undefined
  return [
    i.queenSeen && t('inspection.queenSeen'),
    cells && `${t('inspection.swarmCells')}: ${t(`inspection.cells.${cells}`)}`,
    i.strength !== undefined && `${t('inspection.strength')} ${formatNumber(i.strength)}`,
    i.hiveWeightKg !== undefined && `${formatNumber(i.hiveWeightKg)} kg`,
    i.notes,
  ]
    .filter(Boolean)
    .join(', ')
    .slice(0, 140)
}

/** What an inspection says, for its page and for comparing two versions. */
export function describeInspection(t: TFunction, i: Input<'inspection'>): [label: string, value: string | undefined][] {
  const rating = (n: number | undefined) => (n === undefined ? undefined : t('inspection.rating', { value: formatNumber(n) }))
  const yesNo = (b: boolean | undefined) => (b === undefined ? undefined : t(b ? 'inspection.yes' : 'inspection.no'))
  const section = (s: SectionInput | undefined) =>
    s &&
    [
      ...[...broodKeys, ...honeyKeys]
        .filter((key, index, keys) => keys.indexOf(key) === index && s[key])
        .map((key) => `${t(`inspection.change.${key}`)} ${signed(s[key]!)}`),
      s.deviationReason && `${t('inspection.reason')}: ${s.deviationReason}`,
    ]
      .filter(Boolean)
      .join(', ')
  return [
    [t('inspection.at'), formatTime(Date.parse(i.inspectedAt))],
    [t('inspection.queenSeen'), yesNo(i.queenSeen)],
    [t('inspection.eggs'), rating(i.eggs)],
    [t('inspection.openBrood'), rating(i.openBrood)],
    [t('inspection.cappedBrood'), rating(i.cappedBrood)],
    [t('inspection.swarmCells'), i.swarmCells && t(`inspection.cells.${i.swarmCells}`)],
    [t('inspection.cellsRemoved'), yesNo(i.swarmCellsRemoved)],
    [t('inspection.droneBroodCut'), yesNo(i.droneBroodCut)],
    [t('hive.honey'), section(i.honeySection)],
    [t('hive.brood'), section(i.broodSection)],
    [t('inspection.strength'), rating(i.strength)],
    [t('inspection.combCalmness'), rating(i.combCalmness)],
    [t('inspection.gentleness'), rating(i.gentleness)],
    [t('inspection.weightShort'), i.hiveWeightKg === undefined ? undefined : `${formatNumber(i.hiveWeightKg)} kg`],
    [t('inspection.weather'), i.weather],
    [t('inspection.temperatureShort'), i.temperatureC === undefined ? undefined : `${formatNumber(i.temperatureC)} °C`],
    [t('common.notes'), i.notes],
  ]
}

/** The hive and inspections of the page; undefined while loading. */
function useInspections() {
  const { hiveId, inspectionId } = useParams()
  const hives = useRecords('hive')
  const all = useRecords('inspection')
  if (!hives || !all) return undefined
  const hive = hives.find((h) => h.id === hiveId)
  return { hives, all, hive, inspection: all.find((i) => i.id === inspectionId && i.hiveId === hiveId) }
}

export function Inspection() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { id: tenantId, canEdit, db } = useTenant()
  const data = useInspections()
  if (!data) return <Loading />
  const { hive, inspection } = data
  if (!hive || !inspection) return <NotFound />
  const back = `/t/${tenantId}/hives/${hive.id}`
  const date = formatDate(inspection.inspectedAt)

  const onDelete = async () => {
    if (!confirm(t('inspection.confirmDelete', { date }))) return
    await remove(db, tenantId, 'inspection', inspection.id, inspection.basis)
    void sync()
    await navigate(back, { replace: true })
  }
  return (
    <Page
      title={`${hive.name}, ${date}`}
      back={back}
      actions={
        canEdit && (
          <Link className="button secondary" to={`${back}/inspections/${inspection.id}/edit`}>
            {t('common.edit')}
          </Link>
        )
      }
    >
      <Pending view={inspection} />
      <dl className="values">
        {describeInspection(t, { ...inspection, notes: undefined })
          .filter(([, value]) => value)
          .map(([label, value]) => (
            <div key={label}>
              <dt>{label}</dt>
              <dd>{value}</dd>
            </div>
          ))}
      </dl>
      {inspection.notes && <p className="notes">{inspection.notes}</p>}
      <PhotoSection ownerType="inspection" ownerId={inspection.id} />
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

const broodKeys = ['layersAdded', 'foundationFramesAdded', 'drawnFramesAdded', 'broodFramesAdded', 'foodFramesAdded'] as const
const honeyKeys = ['layersAdded', 'foundationFramesAdded', 'drawnFramesAdded', 'honeyFramesAdded'] as const
type ChangeKey = (typeof broodKeys)[number] | (typeof honeyKeys)[number]
type SectionInput = Partial<Record<ChangeKey, number>> & { deviationReason?: string }
/** `reason` is undefined until the user enters or clears it. */
type SectionForm = { changes: Partial<Record<ChangeKey, number>>; reason?: string }

/** The fields as entered. It is also stored as a draft. */
interface Form {
  inspectedAt: string
  queenSeen: '' | 'yes' | 'no'
  eggs?: number
  openBrood?: number
  cappedBrood?: number
  swarmCells: Schemas['SwarmCells'] | ''
  swarmCellsRemoved: boolean
  droneBroodCut: boolean
  brood: SectionForm
  honey: SectionForm
  strength?: number
  combCalmness?: number
  gentleness?: number
  weight: string
  weather: string
  temperature: string
  notes: string
}

function toForm(i?: Input<'inspection'>): Form {
  const section = (s: SectionInput | undefined): SectionForm => {
    const { deviationReason: reason, ...changes } = s ?? {}
    return { changes, reason }
  }
  return {
    inspectedAt: toTimeField(i?.inspectedAt),
    queenSeen: i?.queenSeen === undefined ? '' : i.queenSeen ? 'yes' : 'no',
    eggs: i?.eggs,
    openBrood: i?.openBrood,
    cappedBrood: i?.cappedBrood,
    swarmCells: i?.swarmCells ?? '',
    swarmCellsRemoved: i?.swarmCellsRemoved ?? false,
    droneBroodCut: i?.droneBroodCut ?? false,
    brood: section(i?.broodSection),
    honey: section(i?.honeySection),
    strength: i?.strength,
    combCalmness: i?.combCalmness,
    gentleness: i?.gentleness,
    weight: toNumberField(i?.hiveWeightKg),
    weather: i?.weather ?? '',
    temperature: toNumberField(i?.temperatureC),
    notes: i?.notes ?? '',
  }
}

/** A section without any entry is left out. */
function toSection(form: SectionForm, reason: string | undefined): SectionInput | undefined {
  const entries: [string, unknown][] = Object.entries(form.changes).filter(([, n]) => n !== 0)
  if (reason) entries.push(['deviationReason', reason])
  return entries.length > 0 ? (Object.fromEntries(entries) as SectionInput) : undefined
}

function toInspection(form: Form, hiveId: string, previous?: Input<'inspection'>): Input<'inspection'> {
  const found = form.swarmCells !== '' && form.swarmCells !== 'none'
  return {
    hiveId,
    inspectedAt: form.inspectedAt ? fromTimeField(form.inspectedAt, previous?.inspectedAt) : new Date().toISOString(),
    queenSeen: form.queenSeen === '' ? undefined : form.queenSeen === 'yes',
    eggs: form.eggs,
    openBrood: form.openBrood,
    cappedBrood: form.cappedBrood,
    swarmCells: form.swarmCells || undefined,
    swarmCellsRemoved: found ? form.swarmCellsRemoved : undefined,
    droneBroodCut: form.droneBroodCut || (previous?.droneBroodCut === false ? false : undefined),
    broodSection: toSection(form.brood, undefined),
    honeySection: toSection(form.honey, undefined),
    strength: form.strength,
    combCalmness: form.combCalmness,
    gentleness: form.gentleness,
    weather: optional(form.weather),
    temperatureC: parseNumber(form.temperature),
    hiveWeightKg: parseNumber(form.weight),
    notes: optional(form.notes),
  }
}

export function InspectionNew() {
  const { db, id: tenantId } = useTenant()
  const data = useInspections()
  const hiveId = data?.hive?.id
  const draft = useLiveQuery(async () => (hiveId ? ((await db.drafts.get([tenantId, hiveId])) ?? null) : undefined), [db, tenantId, hiveId])
  const photos = useLiveQuery(async () => (hiveId ? db.draftPhotos.where({ tenantId, hiveId }).sortBy('id') : undefined), [db, tenantId, hiveId])
  if (!data) return <Loading />
  if (!data.hive) return <NotFound />
  if (draft === undefined || !photos) return <Loading />
  const others = data.all.filter((i) => i.hiveId === hiveId)
  return <InspectionForm key={hiveId} hive={data.hive} others={others} fresh={{ ...toForm(), ...sameWeather(data.hives, data.all, data.hive) }} draft={draft?.form as Form | undefined} photos={photos} />
}

/** Several hives are usually inspected one after the other, in the same weather. */
function sameWeather(hives: Hive[], all: InspectionView[], hive: Hive): Partial<Form> {
  const here = new Set(hives.filter((h) => h.apiaryId === hive.apiaryId).map((h) => h.id))
  const recent = all.filter((i) => here.has(i.hiveId) && Math.abs(Date.now() - Date.parse(i.inspectedAt)) < 3 * 3_600_000).sort(newestFirst)[0]
  return recent ? { weather: recent.weather ?? '', temperature: toNumberField(recent.temperatureC) } : {}
}

export function InspectionEdit() {
  const data = useInspections()
  if (!data) return <Loading />
  const { hive, inspection, all } = data
  if (!hive || !inspection) return <NotFound />
  const others = all.filter((i) => i.hiveId === hive.id && i.id !== inspection.id)
  return <InspectionForm key={inspection.id} hive={hive} others={others} inspection={inspection} fresh={toForm(inspection)} />
}

interface FormProps {
  hive: Hive
  /** The other inspections of the hive. */
  others: InspectionView[]
  inspection?: InspectionView
  fresh: Form
  draft?: Form
  /** Photos of a new inspection. Those of an existing one are on its page. */
  photos?: DraftPhoto[]
}

function InspectionForm({ hive, others, inspection: current, fresh, draft, photos }: FormProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { id: tenantId, db } = useTenant()
  const [inspection] = useState(current) // as it was when the form was opened
  const [form, setForm] = useState(draft ?? fresh)
  const [restored, setRestored] = useState(draft !== undefined)
  const [submitted, setSubmitted] = useState(false)
  const back = `/t/${tenantId}/hives/${hive.id}${inspection ? `/inspections/${inspection.id}` : ''}`

  const change = (part: Partial<Form>) => {
    const next = { ...form, ...part }
    setForm(next)
    if (!inspection) void db.drafts.put({ tenantId, hiveId: hive.id, form: next })
  }
  const adder = usePhotoAdder((picture) => addDraftPhoto(db, tenantId, hive.id, picture))
  const saving = useRef(false)
  const abandon = async () => {
    if (inspection) return
    await adder.settled()
    await dropDraft(db, tenantId, hive.id)
  }

  const input = toInspection(form, hive.id, inspection)
  const before = sectionsWith(hive, others)
  const after = sectionsWith(hive, [...others, input])
  const check = (name: 'brood' | 'honey') => {
    const section = after[name]
    const old = before[name]
    if (!section || !old) return undefined
    const entry = form[name]
    const question = questionAbout(section.state, section.framesPerLayer)
    // An earlier reason usually still applies, for example an extra frame hung in on purpose.
    const reason = entry.reason ?? old.reason ?? ''
    const touched = Object.values(entry.changes).some((n) => n !== 0) || Boolean(entry.reason?.trim())
    // An open question from earlier must not prevent an entry about something else.
    const blocked = touched && question !== undefined && question.kind !== 'negative' && !reason.trim()
    return { before: old.state, after: section.state, framesPerLayer: section.framesPerLayer, question, reason, touched, blocked }
  }
  const checks = { brood: check('brood'), honey: check('honey') }
  const weightInvalid = Number.isNaN(input.hiveWeightKg) || (input.hiveWeightKg ?? 0) < 0
  const temperatureInvalid = Number.isNaN(input.temperatureC)

  const onSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setSubmitted(true)
    if (weightInvalid || temperatureInvalid || checks.brood?.blocked || checks.honey?.blocked) {
      // Show the first problem, which can be far up in the form.
      const element = event.currentTarget
      requestAnimationFrame(() => element.querySelector<HTMLElement>('[aria-invalid]')?.focus())
      return
    }
    const sectionOf = (name: 'brood' | 'honey') => {
      const c = checks[name]
      if (!c) return inspection?.[`${name}Section`] // not tracked any more
      return c.touched ? toSection(form[name], c.question && optional(c.reason)) : undefined
    }
    const complete = { ...input, broodSection: sectionOf('brood'), honeySection: sectionOf('honey') }
    if (saving.current) return // pressed twice while a picture was being prepared
    saving.current = true
    try {
      await adder.settled()
      if (inspection) await update(db, tenantId, 'inspection', inspection.id, complete, inspection.basis)
      else await finishDraft(db, tenantId, complete)
    } finally {
      saving.current = false
    }
    void sync()
    await navigate(back, { replace: true })
  }

  const section = (name: 'brood' | 'honey') => {
    const c = checks[name]
    return c && <SectionFields name={name} form={form[name]} check={c} showError={submitted} onChange={(value) => change({ [name]: value })} />
  }
  const rating = (name: 'eggs' | 'openBrood' | 'cappedBrood' | 'strength' | 'combCalmness' | 'gentleness') => (
    <RatingField label={t(`inspection.${name}`)} value={form[name]} onChange={(value) => change({ [name]: value })} />
  )
  return (
    <Page title={`${hive.name}: ${t(inspection ? 'inspection.edit' : 'inspection.new')}`} back={back}>
      <form onSubmit={(e) => void onSubmit(e)}>
        {restored && (
          <div className="question" role="status">
            <p>{t('inspection.draft')}</p>
            <button
              type="button"
              className="button secondary"
              onClick={() => {
                void abandon()
                setForm(fresh)
                setRestored(false)
              }}
            >
              {t('inspection.draftDiscard')}
            </button>
          </div>
        )}
        <TextField label={t('inspection.at')} type="datetime-local" required value={form.inspectedAt} onChange={(inspectedAt) => change({ inspectedAt })} />
        <Choice
          label={t('inspection.queenSeen')}
          value={form.queenSeen}
          onChange={(queenSeen) => change({ queenSeen })}
          options={[
            { value: '', label: t('inspection.notChecked') },
            { value: 'yes', label: t('inspection.yes') },
            { value: 'no', label: t('inspection.no') },
          ]}
        />
        <div className="form-section">
          <h2>{t('inspection.brood')}</h2>
          <p className="field-help">{t('inspection.ratingHelp')}</p>
          {rating('eggs')}
          {rating('openBrood')}
          {rating('cappedBrood')}
          <Choice
            label={t('inspection.swarmCells')}
            value={form.swarmCells}
            onChange={(swarmCells) => change({ swarmCells })}
            options={[
              { value: '', label: t('inspection.notChecked') },
              ...(['none', 'cups', 'open', 'capped'] as const).map((value) => ({ value, label: t(`inspection.cells.${value}`) })),
            ]}
          />
          {form.swarmCells !== '' && form.swarmCells !== 'none' && (
            <label className="check">
              <input type="checkbox" checked={form.swarmCellsRemoved} onChange={(e) => change({ swarmCellsRemoved: e.target.checked })} /> {t('inspection.cellsRemoved')}
            </label>
          )}
          <label className="check">
            <input type="checkbox" checked={form.droneBroodCut} onChange={(e) => change({ droneBroodCut: e.target.checked })} /> {t('inspection.droneBroodCut')}
          </label>
        </div>
        <div className="form-section">
          <h2>{t('inspection.frames')}</h2>
          {checks.brood ? (
            <>
              {section('honey')}
              {section('brood')}
            </>
          ) : (
            <p className="field-help">{t('inspection.framesUntracked')}</p>
          )}
        </div>
        <div className="form-section">
          <h2>{t('inspection.colony')}</h2>
          <p className="field-help">{t('inspection.colonyHelp')}</p>
          {rating('strength')}
          {rating('combCalmness')}
          {rating('gentleness')}
        </div>
        <div className="form-section">
          <h2>{t('inspection.conditions')}</h2>
          <TextField
            label={t('inspection.weight')}
            optional
            inputMode="decimal"
            value={form.weight}
            error={submitted && weightInvalid ? t('inspection.weightInvalid') : undefined}
            onChange={(weight) => change({ weight })}
          />
          <div className="pair">
            <TextField label={t('inspection.weather')} optional maxLength={100} value={form.weather} onChange={(weather) => change({ weather })} />
            <TextField
              label={t('inspection.temperature')}
              optional
              inputMode="text" // number keyboards on phones often have no minus sign
              value={form.temperature}
              error={submitted && temperatureInvalid ? t('inspection.numberInvalid') : undefined}
              onChange={(temperature) => change({ temperature })}
            />
          </div>
          <NotesField value={form.notes} onChange={(notes) => change({ notes })} />
        </div>
        {photos && (
          <DraftPhotos
            photos={photos}
            adder={{
              ...adder,
              add: (files) => {
                change({}) // a photo alone also makes a draft
                adder.add(files)
              },
            }}
          />
        )}
        <FormButtons back={back} onCancel={() => void abandon()} />
      </form>
    </Page>
  )
}

interface SectionCheck {
  before: Schemas['SectionState']
  after: Schemas['SectionState']
  framesPerLayer: number
  question: ReturnType<typeof questionAbout>
  reason: string
  touched: boolean
  blocked: boolean
}

function SectionFields({ name, form, check, showError, onChange }: {
  name: 'brood' | 'honey'
  form: SectionForm
  check: SectionCheck
  showError: boolean
  onChange: (form: SectionForm) => void
}) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(check.touched)
  const { question, touched } = check
  const size = (s: Schemas['SectionState']) => ({ layers: t('hive.layersValue', { count: s.layers }), frames: t('hive.framesValue', { count: s.frames }) })
  const keys = name === 'brood' ? broodKeys : honeyKeys
  // Somebody who enters a layer means its frames too, and not that the layer is wrong.
  const layersAdded = form.changes.layersAdded ?? 0
  const frames = question?.kind === 'layers' && layersAdded * question.missing < 0 ? -question.missing * check.framesPerLayer : 0
  const set = (key: ChangeKey, n: number) => onChange({ ...form, changes: { ...form.changes, [key]: n } })
  return (
    <details className="section-change" open={open || (showError && check.blocked)} onToggle={(e) => setOpen(e.currentTarget.open)}>
      <summary>
        {t(`hive.${name}`)}
        <span className="muted">{t(touched ? 'inspection.after' : 'inspection.before', size(touched ? check.after : check.before))}</span>
      </summary>
      <div>
        {keys.map((key) => (
          <Stepper key={key} label={t(`inspection.change.${key}`)} value={form.changes[key] ?? 0} onChange={(n) => set(key, n)} />
        ))}
        {question && (
          <div className="question" role="status">
            {question.kind === 'negative' && <p>{t('inspection.negative')}</p>}
            {frames !== 0 && (
              <>
                <p>{t(frames > 0 ? 'inspection.filledWith' : 'inspection.contained')}</p>
                <div className="form-buttons">
                  {keys
                    .filter((key) => key !== 'layersAdded')
                    .map((key) => (
                      <button key={key} type="button" className="button secondary" onClick={() => set(key, (form.changes[key] ?? 0) + frames)}>
                        {signed(frames)} {t(`inspection.change.${key}`)}
                      </button>
                    ))}
                </div>
              </>
            )}
            {question.kind === 'layers' && frames === 0 && (
              <>
                <p>{t(question.missing > 0 ? 'inspection.layersMissing' : 'inspection.layersExtra', { count: Math.abs(question.missing) })}</p>
                <button type="button" className="button" onClick={() => set('layersAdded', (form.changes.layersAdded ?? 0) + question.missing)}>
                  {t(question.missing > 0 ? 'inspection.addLayers' : 'inspection.removeLayers', { count: Math.abs(question.missing) })}
                </button>
              </>
            )}
            {question.kind === 'frames' && <p>{t('inspection.framesMismatch', { expected: question.expected, frames: check.after.frames })}</p>}
            {question.kind !== 'negative' && (
              <TextField
                label={t('inspection.reason')}
                maxLength={500}
                value={check.reason}
                error={showError && check.blocked ? t('inspection.reasonRequired') : undefined}
                onChange={(reason) => onChange({ ...form, reason })}
              />
            )}
          </div>
        )}
      </div>
    </details>
  )
}
