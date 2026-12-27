import { useLiveQuery } from 'dexie-react-hooks'
import type { TFunction } from 'i18next'
import type { FormEvent } from 'react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router'
import { sync } from '../data/session'
import { create, remove, update, type View } from '../data/store'
import type { Input } from '../data/types'
import { useRecords, useTenant } from '../ui/context'
import { focusFirstInvalid, FormButtons, NotesField, TextField } from '../ui/forms'
import { byName, formatDate, formatNumber, formatTime, fromTimeField, optional, parseAmount, toNumberField, toTimeField } from '../ui/format'
import { Loading, NotFound, Page, Pending, Values } from '../ui/Page'
import { DraftNotice } from './drafts'
import { HiveRecords } from './HiveRecords'

type HarvestView = View<'harvest'>

const newestFirst = (a: HarvestView, b: HarvestView) => Date.parse(b.harvestedAt) - Date.parse(a.harvestedAt)
const formatKg = (n: number) => `${formatNumber(n)} kg`
const sum = (weights: number[]) => weights.reduce((a, b) => a + b, 0)

/** The harvests of a hive with the total of each year, as part of its page. */
export function HarvestList({ hive }: { hive: View<'hive'> }) {
  const { t } = useTranslation()
  const { id: tenantId } = useTenant()
  const harvests = useRecords('harvest')?.filter((h) => h.hiveId === hive.id).sort(newestFirst)
  const years = [...Map.groupBy(harvests ?? [], (h) => new Date(h.harvestedAt).getFullYear())]
  const totals = years.map(([year, list]) => `${year}: ${formatKg(sum(list.map((h) => h.weightKg)))}`)
  return (
    <HiveRecords
      hive={hive}
      title={t('harvest.list')}
      none={t('harvest.none')}
      add={{ label: t('harvest.new'), path: `harvests/new?hive=${hive.id}` }}
      summary={<p className="summary">{t('harvest.totals', { totals: totals.join(', ') })}</p>}
      records={harvests}
    >
      {(shown) => (
        <ul className="rows">
          {shown.map((h) => (
            <li key={h.id}>
              <Link className="row" to={`/t/${tenantId}/harvests/${h.id}`}>
                <span className="row-main">
                  <strong>{formatDate(h.harvestedAt)}</strong>
                  {h.honeyType && <span className="muted">{h.honeyType}</span>}
                </span>
                <span className="result">{formatKg(h.weightKg)}</span>
              </Link>
              <Pending view={h} />
            </li>
          ))}
        </ul>
      )}
    </HiveRecords>
  )
}

export function describeHarvest(t: TFunction, h: Input<'harvest'>): [label: string, value: string | undefined][] {
  return [
    [t('harvest.weight'), formatNumber(h.weightKg)],
    [t('harvest.honeyType'), h.honeyType],
    [t('harvest.waterContent'), h.waterContentPercent === undefined ? undefined : formatNumber(h.waterContentPercent)],
    [t('harvest.harvestedAt'), formatTime(Date.parse(h.harvestedAt))],
    [t('common.notes'), h.notes],
  ]
}

/** The fields as entered. It is also stored as a draft, because weighing the honey of many hives takes a while. */
interface Form {
  harvestedAt: string
  weights: Record<string, string>
  honeyType: string
  waterContent: string
  notes: string
}

const toForm = (h?: HarvestView): Form => ({
  harvestedAt: toTimeField(h?.harvestedAt),
  weights: h ? { [h.hiveId]: toNumberField(h.weightKg) } : {},
  honeyType: h?.honeyType ?? '',
  waterContent: toNumberField(h?.waterContentPercent),
  notes: h?.notes ?? '',
})

export function HarvestNew() {
  const [query] = useSearchParams()
  const { id: tenantId, db } = useTenant()
  const [hiveId, apiaryId] = [query.get('hive'), query.get('apiary')]
  const back = hiveId ? `hives/${hiveId}` : `apiaries/${apiaryId}`
  const all = useRecords('hive')
  const harvests = useRecords('harvest')
  const draft = useLiveQuery(async () => ({ form: (await db.drafts.get([tenantId, draftId(back)]))?.form as Form | undefined }), [db, tenantId, back])
  if (!all || !harvests || !draft) return <Loading />
  // A hive that was moved away since the draft was started keeps its weight.
  const hives = all.filter((h) => h.id === hiveId || (!hiveId && ((h.apiaryId === apiaryId && h.status === 'active') || draft.form?.weights[h.id]))).sort(byName)
  if (hives.length === 0) return <NotFound />
  return <HarvestForm key={back} hives={hives} harvests={harvests} draft={draft.form} back={back} />
}

const draftId = (back: string) => `harvest:${back}`

export function Harvest() {
  const { t } = useTranslation()
  const { id: tenantId, canEdit } = useTenant()
  const { harvestId } = useParams()
  const hives = useRecords('hive')
  const harvests = useRecords('harvest')
  if (!hives || !harvests) return <Loading />
  const harvest = harvests.find((h) => h.id === harvestId)
  const hive = hives.find((h) => h.id === harvest?.hiveId)
  if (!harvest || !hive) return <NotFound />
  const back = `hives/${hive.id}`
  if (canEdit) return <HarvestForm key={harvest.id} hives={[hive]} harvests={harvests} harvest={harvest} back={back} />
  return (
    <Page title={`${hive.name}: ${t('types.harvest')}`} back={`/t/${tenantId}/${back}`}>
      <Values items={describeHarvest(t, harvest)} />
    </Page>
  )
}

function HarvestForm({ hives: currentHives, harvests, harvest: current, draft, back: backPath }: { hives: View<'hive'>[]; harvests: HarvestView[]; harvest?: HarvestView; draft?: Form; back: string }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { id: tenantId, db } = useTenant()
  const suggestions = useId()
  const [harvest] = useState(current) // as it was when the form was opened
  const [hives] = useState(currentHives)
  const [form, setForm] = useState(draft ?? toForm(harvest))
  const [restored, setRestored] = useState(draft !== undefined)
  const [submitted, setSubmitted] = useState(false)
  const back = `/t/${tenantId}/${backPath}`
  const draftKey: [string, string] = [tenantId, draftId(backPath)]

  const change = (part: Partial<Form>) => {
    const next = { ...form, ...part }
    setForm(next)
    if (!harvest) void db.drafts.put({ tenantId, hiveId: draftKey[1], form: next })
  }
  const dropDraft = () => {
    if (!harvest) void db.drafts.delete(draftKey)
  }
  const several = hives.length > 1
  const weights = hives.map(({ id, name }) => {
    const text = form.weights[id] ?? ''
    const weightKg = parseAmount(text)
    return { id, name, text, weightKg, invalid: weightKg === undefined && (text.trim() !== '' || !several) }
  })
  const entered = weights.flatMap(({ id, weightKg }) => (weightKg === undefined ? [] : [{ hiveId: id, weightKg }]))
  const noneEntered = several && entered.length === 0 && !weights.some((w) => w.invalid)
  const waterContent = parseAmount(form.waterContent)
  const waterInvalid = form.waterContent.trim() !== '' && !(waterContent !== undefined && waterContent <= 100)
  const honeyTypes = [...new Set(harvests.toSorted(newestFirst).flatMap((h) => h.honeyType ?? []))]

  const onSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setSubmitted(true)
    if (weights.some((w) => w.invalid) || noneEntered || waterInvalid) {
      focusFirstInvalid(event.currentTarget)
      return
    }
    const content = { harvestedAt: fromTimeField(form.harvestedAt, harvest?.harvestedAt), honeyType: optional(form.honeyType), waterContentPercent: waterContent, notes: optional(form.notes) }
    if (harvest) await update(db, tenantId, 'harvest', harvest.id, { ...content, ...entered[0]! }, harvest.basis)
    else {
      await db.transaction('rw', db.changes, db.drafts, async () => {
        for (const weight of entered) await create(db, tenantId, 'harvest', { ...content, ...weight })
        await db.drafts.delete(draftKey)
      })
    }
    void sync()
    await navigate(back, { replace: true })
  }
  const onDelete = async () => {
    if (!current || !confirm(t('harvest.confirmDelete', { date: formatDate(current.harvestedAt) }))) return
    await remove(db, tenantId, 'harvest', current.id, current.basis)
    void sync()
    await navigate(back, { replace: true })
  }
  const setWeight = (id: string, text: string) => change({ weights: { ...form.weights, [id]: text } })
  return (
    <Page title={several ? t('harvest.new') : `${hives[0]!.name}: ${t(harvest ? 'types.harvest' : 'harvest.new')}`} back={back}>
      {current && <Pending view={current} />}
      <form onSubmit={(e) => void onSubmit(e)}>
        {restored && (
          <DraftNotice
            onDiscard={() => {
              dropDraft()
              setForm(toForm())
              setRestored(false)
            }}
          />
        )}
        {several ? (
          <fieldset className="field">
            <legend>{t('harvest.weightPerHive')}</legend>
            <p className="field-help">{t('harvest.weightHelp')}</p>
            <div className="pair-fixed">
              {weights.map((w, i) => (
                <TextField
                  key={w.id}
                  label={w.name}
                  inputMode="decimal"
                  value={w.text}
                  error={submitted && w.invalid ? t('inspection.weightInvalid') : submitted && noneEntered && i === 0 ? t('harvest.weightRequired') : undefined}
                  onChange={(text) => setWeight(w.id, text)}
                />
              ))}
            </div>
            <p className="result-line" role="status">
              {t('harvest.total')}: <strong>{formatKg(sum(entered.map((w) => w.weightKg)))}</strong>
            </p>
          </fieldset>
        ) : (
          <TextField
            label={t('harvest.weight')}
            inputMode="decimal"
            value={weights[0]!.text}
            error={submitted && weights[0]!.invalid ? t('inspection.weightInvalid') : undefined}
            onChange={(text) => setWeight(weights[0]!.id, text)}
          />
        )}
        <TextField label={t('harvest.honeyType')} optional maxLength={100} list={suggestions} help={t('harvest.honeyTypeHelp')} value={form.honeyType} onChange={(honeyType) => change({ honeyType })} />
        <datalist id={suggestions}>
          {honeyTypes.map((type) => (
            <option key={type} value={type} />
          ))}
        </datalist>
        <TextField
          label={t('harvest.waterContent')}
          optional
          inputMode="decimal"
          value={form.waterContent}
          error={submitted && waterInvalid ? t('harvest.waterInvalid') : undefined}
          onChange={(value) => change({ waterContent: value })}
        />
        <TextField label={t('harvest.harvestedAt')} type="datetime-local" required value={form.harvestedAt} onChange={(harvestedAt) => change({ harvestedAt })} />
        <NotesField value={form.notes} onChange={(notes) => change({ notes })} />
        <FormButtons back={back} onCancel={dropDraft} />
      </form>
      {harvest && (
        <section className="danger">
          <button className="button danger-button" onClick={() => void onDelete()}>
            {t('common.delete')}
          </button>
        </section>
      )}
    </Page>
  )
}
