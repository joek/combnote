import type { TFunction } from 'i18next'
import type { FormEvent } from 'react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useLocation, useNavigate, useParams, useSearchParams } from 'react-router'
import { colorOfYear, currentQueens, latestFirst, markColors, type MarkColor, type QueenView } from '../data/queens'
import { sync } from '../data/session'
import { create, remove, update, type View } from '../data/store'
import type { Input } from '../data/types'
import { useRecords, useTenant } from '../ui/context'
import { focusFirstInvalid, FormButtons, NotesField, SelectField, TextField } from '../ui/forms'
import { byName, formatDate, fromDateField, optional, parseWhole, toDateField } from '../ui/format'
import { PlusIcon } from '../ui/icons'
import { Loading, NotFound, Page, Pending, Values } from '../ui/Page'
import { HiveRecords } from './HiveRecords'

/** Year and mark, which is how beekeepers tell queens apart. */
export function QueenName({ queen: q }: { queen: Input<'queen'> }) {
  const { t } = useTranslation()
  return (
    <span className="queen-name">
      {q.markColor && <span className={`mark mark-${q.markColor}`} />}
      {queenText(t, q)}
    </span>
  )
}

const queenText = (t: TFunction, q: Input<'queen'>) =>
  [q.year === undefined ? t('queen.yearUnknown') : String(q.year), [q.markColor && t(`queen.colors.${q.markColor}`), q.markNumber].filter(Boolean).join(' ')].filter(Boolean).join(', ')

function QueenRows({ queens, hives }: { queens: QueenView[]; /** Given if the hive is to be named. */ hives?: View<'hive'>[] }) {
  const { t } = useTranslation()
  const { pathname } = useLocation()
  const { id: tenantId } = useTenant()
  const period = (q: QueenView) => {
    const [from, to] = [q.introducedAt && formatDate(q.introducedAt), q.endedAt && formatDate(q.endedAt)]
    if (from && to) return t('hive.fromTo', { from, to })
    return to ? t('treatment.until', { date: to }) : from && t('hive.sinceDate', { date: from })
  }
  return (
    <ul className="rows">
      {queens.map((q) => {
        const place = hives && (q.hiveId ? (hives.find((h) => h.id === q.hiveId)?.name ?? t('common.unknown')) : t('queen.noHive'))
        const detail = [place, period(q)].filter(Boolean).join(', ')
        return (
          <li key={q.id}>
            <Link className="row" to={`/t/${tenantId}/queens/${q.id}`} state={{ back: pathname }}>
              <span className="row-main">
                <strong>
                  <QueenName queen={q} />
                </strong>
                {detail && <span className="muted">{detail}</span>}
              </span>
              {q.endedAt && <span className="muted">{t('queen.former')}</span>}
            </Link>
            <Pending view={q} />
          </li>
        )
      })}
    </ul>
  )
}

const currentFirst = (a: QueenView, b: QueenView) => Number(a.endedAt !== undefined) - Number(b.endedAt !== undefined) || latestFirst(a, b)

/** The present and former queens of a hive, as part of its page. */
export function QueenList({ hive }: { hive: View<'hive'> }) {
  const { t } = useTranslation()
  const queens = useRecords('queen')?.filter((q) => q.hiveId === hive.id).sort(currentFirst)
  return (
    <HiveRecords hive={hive} title={t('queen.list')} none={t('queen.none')} add={{ label: t('queen.new'), path: `queens/new?hive=${hive.id}` }} records={queens}>
      {(shown) => <QueenRows queens={shown} />}
    </HiveRecords>
  )
}

/** All queens, also those without a hive. */
export function Queens() {
  const { t } = useTranslation()
  const { id: tenantId, canEdit } = useTenant()
  const queens = useRecords('queen')
  const hives = useRecords('hive')
  const [all, setAll] = useState(false)
  if (!queens || !hives) return <Loading />
  const shown = queens.filter((q) => all || !q.endedAt).sort(currentFirst)
  return (
    <Page
      title={t('queen.list')}
      back="/settings"
      actions={
        canEdit && (
          <Link className="button" to={`/t/${tenantId}/queens/new`}>
            <PlusIcon /> {t('queen.new')}
          </Link>
        )
      }
    >
      {queens.some((q) => q.endedAt) && (
        <div className="filters">
          <label className="check">
            <input type="checkbox" checked={all} onChange={(e) => setAll(e.target.checked)} /> {t('queen.showAll')}
          </label>
        </div>
      )}
      {shown.length === 0 ? <p className="muted">{t('queen.none')}</p> : <QueenRows queens={shown} hives={hives} />}
    </Page>
  )
}

export function describeQueen(t: TFunction, q: Input<'queen'>, names: Map<string, string>): [label: string, value: string | undefined][] {
  return [
    [t('queen.hive'), q.hiveId ? (names.get(q.hiveId) ?? t('common.unknown')) : t('queen.noHive')],
    [t('queen.year'), q.year?.toString()],
    [t('queen.color'), q.markColor && t(`queen.colors.${q.markColor}`)],
    [t('queen.number'), q.markNumber],
    [t('queen.studbook'), q.studbookNumber],
    [t('queen.origin'), q.origin],
    [t('queen.introduced'), q.introducedAt && formatDate(q.introducedAt)],
    [t('queen.ended'), q.endedAt && formatDate(q.endedAt)],
    [t('common.notes'), q.notes],
  ]
}

export function QueenNew() {
  const [query] = useSearchParams()
  const hives = useRecords('hive')
  const queens = useRecords('queen')
  if (!hives || !queens) return <Loading />
  const hiveId = hives.find((h) => h.id === query.get('hive'))?.id
  return <QueenForm hives={hives} queens={queens} hiveId={hiveId} back={hiveId ? `hives/${hiveId}` : 'queens'} />
}

export function Queen() {
  const { t } = useTranslation()
  const { id: tenantId, canEdit } = useTenant()
  const { queenId } = useParams()
  const { state } = useLocation()
  const hives = useRecords('hive')
  const queens = useRecords('queen')
  if (!hives || !queens) return <Loading />
  const queen = queens.find((q) => q.id === queenId)
  if (!queen) return <NotFound />
  const base = `/t/${tenantId}/`
  const from = (state as { back?: string } | null)?.back
  const back = from?.startsWith(base) ? from.slice(base.length) : queen.hiveId ? `hives/${queen.hiveId}` : 'queens'
  if (canEdit) return <QueenForm key={queen.id} hives={hives} queens={queens} queen={queen} hiveId={queen.hiveId} back={back} />
  return (
    <Page title={t('types.queen')} back={base + back}>
      <Values items={describeQueen(t, queen, new Map(hives.map((h) => [h.id, h.name])))} />
    </Page>
  )
}

/** Whether the end lies before the start. Only days are entered, so times on the same day do not count. */
const endsEarly = (start: string, end: string) => start !== '' && end !== '' && end < start

function QueenForm({ hives, queens, queen: current, hiveId: presetHive, back: backPath }: { hives: View<'hive'>[]; queens: QueenView[]; queen?: QueenView; hiveId?: string; back: string }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { id: tenantId, db } = useTenant()
  const [queen] = useState(current) // as it was when the form was opened
  const [hiveId, setHiveId] = useState(presetHive ?? '')
  const [year, setYear] = useState(queen ? (queen.year?.toString() ?? '') : String(new Date().getFullYear()))
  const [color, setColor] = useState<MarkColor | ''>(queen?.markColor ?? '')
  const [number, setNumber] = useState(queen?.markNumber ?? '')
  const [studbook, setStudbook] = useState(queen?.studbookNumber ?? '')
  const [origin, setOrigin] = useState(queen?.origin ?? '')
  const [introduced, setIntroduced] = useState(queen?.introducedAt ? toDateField(queen.introducedAt) : queen ? '' : toDateField())
  const [ended, setEnded] = useState(queen?.endedAt ? toDateField(queen.endedAt) : '')
  const [replaces, setReplaces] = useState(true)
  const [notes, setNotes] = useState(queen?.notes ?? '')
  const [submitted, setSubmitted] = useState(false)
  const back = `/t/${tenantId}/${backPath}`

  const parsedYear = parseWhole(year, 2000, 2100)
  const yearInvalid = year.trim() !== '' && parsedYear === undefined
  const wrongOrder = endsEarly(introduced, ended)
  // Usually a new queen replaces the one before, but mother and daughter can also live side by side.
  const moved = hiveId !== '' && hiveId !== (queen?.hiveId ?? '')
  const previous = moved && !ended ? currentQueens(queens, hiveId).filter((q) => q.id !== queen?.id) : []
  const replaced = replaces ? previous : []
  const day = introduced || toDateField()
  const replacedEarly = replaced.some((q) => q.introducedAt && endsEarly(toDateField(q.introducedAt), day))

  const onSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setSubmitted(true)
    if (yearInvalid || wrongOrder || replacedEarly) {
      focusFirstInvalid(event.currentTarget)
      return
    }
    const introducedAt = introduced ? fromDateField(introduced, queen?.introducedAt) : undefined
    const input: Input<'queen'> = {
      hiveId: optional(hiveId),
      year: parsedYear,
      markColor: color || undefined,
      markNumber: optional(number),
      studbookNumber: optional(studbook),
      origin: optional(origin),
      introducedAt,
      endedAt: ended ? notBefore(fromDateField(ended, queen?.endedAt), introducedAt) : undefined,
      notes: optional(notes),
    }
    await db.transaction('rw', db.records, db.changes, async () => {
      for (const q of replaced) {
        await update(db, tenantId, 'queen', q.id, { ...queenInput(q), endedAt: notBefore(introducedAt ?? fromDateField(day), q.introducedAt) }, q.basis)
      }
      if (queen) await update(db, tenantId, 'queen', queen.id, input, queen.basis)
      else await create(db, tenantId, 'queen', input)
    })
    void sync()
    await navigate(back, { replace: true })
  }
  const onDelete = async () => {
    if (!current || !confirm(t('queen.confirmDelete'))) return
    await remove(db, tenantId, 'queen', current.id, current.basis)
    void sync()
    await navigate(back, { replace: true })
  }
  return (
    <Page title={t(queen ? 'types.queen' : 'queen.new')} back={back}>
      {current && <Pending view={current} />}
      <form onSubmit={(e) => void onSubmit(e)}>
        <SelectField
          label={t('queen.hive')}
          optional
          value={hiveId}
          onChange={setHiveId}
          placeholder={t('queen.noHive')}
          options={hives
            .filter((h) => h.status === 'active' || h.id === presetHive)
            .sort(byName)
            .map((h) => ({ value: h.id, label: h.name }))}
        />
        {previous.length > 0 && (
          <label className="check">
            <input type="checkbox" checked={replaces} onChange={(e) => setReplaces(e.target.checked)} />
            <span>{t('queen.replaces', { queens: previous.map((q) => queenText(t, q)).join('; ') })}</span>
          </label>
        )}
        <TextField
          label={t('queen.year')}
          optional
          inputMode="numeric"
          value={year}
          error={submitted && yearInvalid ? t('queen.yearInvalid') : undefined}
          help={parsedYear === undefined ? undefined : t('queen.yearColor', { year: parsedYear, color: t(`queen.colors.${colorOfYear(parsedYear)}`) })}
          onChange={setYear}
        />
        <ColorChoice value={color} onChange={setColor} />
        <div className="pair">
          <TextField label={t('queen.number')} optional maxLength={20} value={number} onChange={setNumber} />
          <TextField label={t('queen.studbook')} optional maxLength={50} value={studbook} onChange={setStudbook} />
        </div>
        <TextField label={t('queen.origin')} optional maxLength={500} help={t('queen.originHelp')} value={origin} onChange={setOrigin} />
        <TextField
          label={t('queen.introduced')}
          optional
          type="date"
          value={introduced}
          error={replacedEarly ? t('queen.replacedEarly') : undefined}
          onChange={setIntroduced}
        />
        {queen && <TextField label={t('queen.ended')} optional type="date" help={t('queen.endedHelp')} value={ended} error={wrongOrder ? t('queen.wrongOrder') : undefined} onChange={setEnded} />}
        <NotesField value={notes} onChange={setNotes} />
        <FormButtons back={back} />
      </form>
      {queen && (
        <section className="danger">
          <button className="button danger-button" onClick={() => void onDelete()}>
            {t('common.delete')}
          </button>
        </section>
      )}
    </Page>
  )
}

const notBefore = (time: string, start: string | undefined) => (start && Date.parse(start) > Date.parse(time) ? start : time)

function ColorChoice({ value, onChange }: { value: MarkColor | ''; onChange: (value: MarkColor | '') => void }) {
  const { t } = useTranslation()
  return (
    <fieldset className="field choice">
      <legend>{t('queen.color')}</legend>
      <div className="choice-options">
        {(['', ...markColors] as const).map((c) => (
          <label key={c}>
            <input type="radio" name="mark-color" checked={value === c} onChange={() => onChange(c)} />
            <span>
              {c && <span className={`mark mark-${c}`} />}
              {t(c ? `queen.colors.${c}` : 'queen.unmarked')}
            </span>
          </label>
        ))}
      </div>
    </fieldset>
  )
}

/** The writable fields of a queen as shown. */
const queenInput = (q: QueenView): Input<'queen'> => ({
  hiveId: q.hiveId,
  year: q.year,
  markColor: q.markColor,
  markNumber: q.markNumber,
  studbookNumber: q.studbookNumber,
  origin: q.origin,
  introducedAt: q.introducedAt,
  endedAt: q.endedAt,
  notes: q.notes,
})
