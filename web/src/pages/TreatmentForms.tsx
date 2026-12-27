import type { FormEvent } from 'react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate, useParams, useSearchParams } from 'react-router'
import type { Schemas } from '../api/client'
import { sync, useSession } from '../data/session'
import { create, update, type View } from '../data/store'
import type { Input } from '../data/types'
import { byApplication } from '../data/varroa'
import { useRecords, useTenant } from '../ui/context'
import { Choice, focusFirstInvalid, FormButtons, NotesField, SelectField, TextField } from '../ui/forms'
import { byName, fromTimeField, optional, parseNumber, parseWhole, toNumberField, toTimeField } from '../ui/format'
import { PlusIcon } from '../ui/icons'
import { Loading, NotFound, Page } from '../ui/Page'

type TreatmentView = View<'treatment'>
type Application = Schemas['Application']
type Type = Schemas['TreatmentType']
type Method = Schemas['TreatmentMethod']
type Named = { id: string; name: string }

const types: Type[] = ['single', 'repeated', 'continuous']
const methods: Method[] = ['vaporisation', 'trickling', 'spraying', 'evaporation', 'strips', 'other']
const units: Application['unit'][] = ['ml', 'g', 'strip', 'piece']

/** One dose as entered. */
interface Dose {
  key: number
  appliedAt: string
  amount: string
  unit: Application['unit']
  batchNumber: string
  supplierName: string
  supplierAddress: string
  receiptNumber: string
  treatedBy: string
  previous?: Application
}

const toDose = (a: Partial<Application> | undefined, key: number, previous?: Application): Dose => ({
  key,
  appliedAt: toTimeField(a?.appliedAt),
  amount: toNumberField(a?.amount),
  unit: a?.unit ?? 'ml',
  batchNumber: a?.batchNumber ?? '',
  supplierName: a?.supplierName ?? '',
  supplierAddress: a?.supplierAddress ?? '',
  receiptNumber: a?.receiptNumber ?? '',
  treatedBy: a?.treatedBy ?? '',
  previous,
})

const toApplication = (d: Dose): Application => ({
  appliedAt: fromTimeField(d.appliedAt, d.previous?.appliedAt),
  amount: parseNumber(d.amount)!,
  unit: d.unit,
  batchNumber: optional(d.batchNumber),
  supplierName: optional(d.supplierName),
  supplierAddress: optional(d.supplierAddress),
  receiptNumber: optional(d.receiptNumber),
  treatedBy: optional(d.treatedBy),
  durationDays: d.previous?.durationDays,
  notes: d.previous?.notes,
})

/** Without a name, the server uses the email address, which does not belong in the register. */
function useOwnName(): string | undefined {
  const name = useSession().me?.user.name
  return name?.includes('@') ? undefined : name
}

const amountValid = (text: string) => (parseNumber(text) ?? NaN) >= 0 && Number.isFinite(parseNumber(text))

/** The next dose usually comes from the same package. */
const copyOf = (a: Application | undefined, treatedBy: string | undefined): Partial<Application> => ({ ...a, appliedAt: undefined, treatedBy })

function DoseFields({ dose, showError, copied, onChange }: { dose: Dose; showError: boolean; copied: boolean; onChange: (dose: Dose) => void }) {
  const { t } = useTranslation()
  const set = (part: Partial<Dose>) => onChange({ ...dose, ...part })
  return (
    <>
      <TextField label={t('treatment.appliedAt')} type="datetime-local" required value={dose.appliedAt} onChange={(appliedAt) => set({ appliedAt })} />
      <div className="pair-fixed">
        <TextField
          label={t('treatment.amount')}
          inputMode="decimal"
          value={dose.amount}
          error={showError && !amountValid(dose.amount) ? t('inspection.weightInvalid') : undefined}
          onChange={(amount) => set({ amount })}
        />
        <SelectField label={t('treatment.unit')} value={dose.unit} onChange={(unit) => set({ unit: unit as Dose['unit'] })} options={units.map((value) => ({ value, label: t(`treatment.units.${value}`) }))} />
      </div>
      <p className="field-help">{t(copied ? 'treatment.copied' : 'treatment.registerHelp')}</p>
      <div className="pair">
        <TextField label={t('treatment.batchNumber')} optional maxLength={100} value={dose.batchNumber} onChange={(batchNumber) => set({ batchNumber })} />
        <TextField label={t('treatment.receiptNumber')} optional maxLength={100} value={dose.receiptNumber} onChange={(receiptNumber) => set({ receiptNumber })} />
        <TextField label={t('treatment.supplierName')} optional maxLength={200} value={dose.supplierName} onChange={(supplierName) => set({ supplierName })} />
        <TextField label={t('treatment.supplierAddress')} optional maxLength={500} value={dose.supplierAddress} onChange={(supplierAddress) => set({ supplierAddress })} />
      </div>
      <TextField label={t('treatment.treatedBy')} optional maxLength={200} value={dose.treatedBy} onChange={(treatedBy) => set({ treatedBy })} />
    </>
  )
}

/** Several hives are usually treated at once. */
function HiveChoice({ hives, value, showError, onChange }: { hives: Named[]; value: Set<string>; showError: boolean; onChange: (value: Set<string>) => void }) {
  const { t } = useTranslation()
  const all = hives.every((h) => value.has(h.id))
  return (
    <fieldset className="field">
      <legend>{t('nav.hives')}</legend>
      <ul className="hive-choice">
        {hives.map((h) => (
          <li key={h.id}>
            <label className="check">
              <input
                type="checkbox"
                checked={value.has(h.id)}
                aria-invalid={showError && value.size === 0 ? true : undefined}
                onChange={(e) => {
                  const next = new Set(value)
                  if (e.target.checked) next.add(h.id)
                  else next.delete(h.id)
                  onChange(next)
                }}
              />
              {h.name}
            </label>
          </li>
        ))}
      </ul>
      {hives.length > 2 && (
        <button type="button" className="link-button" onClick={() => onChange(new Set(all ? [] : hives.map((h) => h.id)))}>
          {t(all ? 'treatment.selectNone' : 'treatment.selectAll')}
        </button>
      )}
      {showError && value.size === 0 && <p className="field-error">{t('treatment.hiveRequired')}</p>}
    </fieldset>
  )
}

function useData() {
  const hives = useRecords('hive')
  const products = useRecords('treatment_product')
  const treatments = useRecords('treatment')
  return hives && products && treatments && { hives, products, treatments }
}

export function TreatmentNew() {
  const [query] = useSearchParams()
  const data = useData()
  if (!data) return <Loading />
  const hive = data.hives.find((h) => h.id === query.get('hive'))
  const apiaryId = hive?.apiaryId ?? query.get('apiary')
  const hives = data.hives.filter((h) => h.id === hive?.id || (h.apiaryId === apiaryId && h.status === 'active')).sort(byName)
  if (hives.length === 0) return <NotFound />
  return <TreatmentForm {...data} hives={hives} selected={hive ? [hive.id] : hives.map((h) => h.id)} back={hive ? `hives/${hive.id}` : `apiaries/${apiaryId}`} />
}

export function TreatmentEdit() {
  const { treatmentId } = useParams()
  const data = useData()
  if (!data) return <Loading />
  const treatment = data.treatments.find((x) => x.id === treatmentId)
  const hive = data.hives.find((h) => h.id === treatment?.hiveId)
  if (!treatment || !hive) return <NotFound />
  return <TreatmentForm key={treatment.id} {...data} hives={[hive]} selected={[hive.id]} treatment={treatment} back={`treatments/${treatment.id}`} />
}

const newProduct = 'new'

interface FormProps {
  /** The hives that can be chosen. */
  hives: View<'hive'>[]
  selected: string[]
  products: View<'treatment_product'>[]
  treatments: TreatmentView[]
  treatment?: TreatmentView
  back: string
}

function TreatmentForm({ hives, selected: preselected, products, treatments, treatment: current, back: backPath }: FormProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { id: tenantId, db } = useTenant()
  const treatedBy = useOwnName()
  const [treatment] = useState(current) // as it was when the form was opened
  const [selected, setSelected] = useState(new Set(preselected))
  const [productId, setProductId] = useState(treatment?.productId ?? (products.length === 0 ? newProduct : ''))
  const [productName, setProductName] = useState('')
  const [substance, setSubstance] = useState('')
  const [type, setType] = useState<Type>(treatment?.type ?? 'single')
  const [method, setMethod] = useState<Method | ''>(treatment?.method ?? '')
  const [doses, setDoses] = useState(() => (treatment ? [...treatment.applications].sort(byApplication).map((a, i) => toDose(a, i, a)) : [toDose({ treatedBy }, 0)]))
  const [copied, setCopied] = useState(false)
  const [removedAt, setRemovedAt] = useState(treatment?.removedAt ? toTimeField(treatment.removedAt) : '')
  const [effectDays, setEffectDays] = useState(treatment ? String(treatment.effectDays) : '')
  const [withdrawalDays, setWithdrawalDays] = useState(treatment ? String(treatment.withdrawalDays) : '')
  const [veterinarian, setVeterinarian] = useState(treatment?.veterinarian ?? '')
  const [notes, setNotes] = useState(treatment?.notes ?? '')
  const [submitted, setSubmitted] = useState(false)
  const back = `/t/${tenantId}/${backPath}`

  const onProduct = (id: string) => {
    setProductId(id)
    const product = products.find((p) => p.id === id)
    if (!product) return
    setEffectDays(String(product.defaultEffectDays))
    setWithdrawalDays(String(product.defaultWithdrawalDays))
    if (treatment) return
    // A product is usually applied in the same way as last time.
    const last = treatments.filter((x) => x.productId === id).sort((a, b) => Date.parse(b.startedAt) - Date.parse(a.startedAt))[0]
    if (!last) return
    setType(last.type)
    setMethod(last.method)
    const dose = last.applications.toSorted(byApplication).at(-1)
    setDoses([{ ...toDose(copyOf(dose, treatedBy), 0), appliedAt: doses[0]!.appliedAt }])
    setCopied(true)
  }

  const effect = parseWhole(effectDays, 0, 365)
  const withdrawal = parseWhole(withdrawalDays, 0, 3650)
  const tooMany = type !== 'repeated' && doses.length > 1
  const removalEarly = type === 'continuous' && removedAt !== '' && doses.some((d) => d.appliedAt !== '' && Date.parse(removedAt) <= Date.parse(d.appliedAt))
  const nameMissing = productId === newProduct && !productName.trim()

  const onSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setSubmitted(true)
    if (selected.size === 0 || nameMissing || effect === undefined || withdrawal === undefined || tooMany || removalEarly || !method || !doses.every((d) => amountValid(d.amount))) {
      focusFirstInvalid(event.currentTarget)
      return
    }
    const content = {
      type,
      method,
      applications: doses.map(toApplication).sort(byApplication),
      removedAt: type === 'continuous' && removedAt ? fromTimeField(removedAt, treatment?.removedAt) : undefined,
      effectDays: effect,
      withdrawalDays: withdrawal,
      veterinarian: optional(veterinarian),
      notes: optional(notes),
    }
    const ids = await db.transaction('rw', db.records, db.changes, async () => {
      const product =
        productId === newProduct
          ? await create(db, tenantId, 'treatment_product', { name: productName.trim(), activeSubstance: optional(substance), defaultEffectDays: effect, defaultWithdrawalDays: withdrawal })
          : productId
      if (treatment) {
        await update(db, tenantId, 'treatment', treatment.id, { ...content, hiveId: treatment.hiveId, productId: product }, treatment.basis)
        return [treatment.id]
      }
      const created: string[] = []
      for (const hiveId of selected) created.push(await create(db, tenantId, 'treatment', { ...content, hiveId, productId: product }))
      return created
    })
    void sync()
    await navigate(ids.length === 1 ? `/t/${tenantId}/treatments/${ids[0]}` : back, { replace: true })
  }

  const setDose = (dose: Dose) => setDoses(doses.map((d) => (d.key === dose.key ? dose : d)))
  return (
    <Page title={treatment || hives.length === 1 ? `${hives[0]!.name}: ${t(treatment ? 'treatment.edit' : 'treatment.new')}` : t('treatment.new')} back={back}>
      <form onSubmit={(e) => void onSubmit(e)}>
        {hives.length > 1 && <HiveChoice hives={hives} value={selected} showError={submitted} onChange={setSelected} />}
        <SelectField
          label={t('types.treatment_product')}
          value={productId}
          onChange={onProduct}
          placeholder={t('hive.choose')}
          options={[...products.toSorted(byName).map((p) => ({ value: p.id, label: p.name })), { value: newProduct, label: t('product.newOption') }]}
        />
        {productId === newProduct && (
          <div className="group">
            <TextField label={t('product.name')} maxLength={200} value={productName} onChange={setProductName} error={submitted && nameMissing ? t('common.required') : undefined} />
            <TextField label={t('product.activeSubstance')} optional maxLength={200} value={substance} onChange={setSubstance} />
          </div>
        )}
        <Choice label={t('treatment.type')} value={type} onChange={setType} options={types.map((value) => ({ value, label: t(`treatment.types.${value}`) }))} />
        {tooMany && (
          <p className="field-error" role="alert">
            {t('treatment.tooMany')}
          </p>
        )}
        <SelectField
          label={t('treatment.method')}
          value={method}
          onChange={(value) => setMethod(value as Method)}
          placeholder={t('hive.choose')}
          options={methods.map((value) => ({ value, label: t(`treatment.methods.${value}`) }))}
        />
        {doses.map((dose, i) => (
          <div key={dose.key} className="form-section">
            <h2>{doses.length > 1 ? t('treatment.doseNumber', { number: i + 1 }) : t(selected.size > 1 ? 'treatment.dosePerHive' : 'treatment.dose')}</h2>
            <DoseFields dose={dose} showError={submitted} copied={copied} onChange={setDose} />
            {doses.length > 1 && (
              <button type="button" className="link-button" onClick={() => setDoses(doses.filter((d) => d !== dose))}>
                {t('treatment.removeDose', { number: i + 1 })}
              </button>
            )}
          </div>
        ))}
        {type === 'repeated' && (
          <div>
            <button
              type="button"
              className="button secondary"
              onClick={() => {
                const last = doses.at(-1)!
                setDoses([...doses, { ...last, key: Math.max(...doses.map((d) => d.key)) + 1, appliedAt: '', previous: undefined }])
              }}
            >
              <PlusIcon /> {t('treatment.addDose')}
            </button>
          </div>
        )}
        {type === 'continuous' && (
          <TextField
            label={t('treatment.removedAt')}
            optional
            type="datetime-local"
            help={t('treatment.removedAtHelp')}
            value={removedAt}
            error={removalEarly ? t('treatment.removalEarly') : undefined}
            onChange={setRemovedAt}
          />
        )}
        <div className="form-section">
          <h2>{t('treatment.durations')}</h2>
          {productId === newProduct && <p className="field-help">{t('product.defaults')}</p>}
          <TextField
            label={t('treatment.withdrawalDays')}
            inputMode="numeric"
            help={t('treatment.withdrawalHelp')}
            value={withdrawalDays}
            error={submitted && withdrawal === undefined ? t('treatment.wholeNumber', { max: 3650 }) : undefined}
            onChange={setWithdrawalDays}
          />
          <TextField
            label={t('treatment.effectDays')}
            inputMode="numeric"
            help={t('treatment.effectHelp')}
            value={effectDays}
            error={submitted && effect === undefined ? t('treatment.wholeNumber', { max: 365 }) : undefined}
            onChange={setEffectDays}
          />
        </div>
        <TextField label={t('treatment.veterinarian')} optional maxLength={500} help={t('treatment.veterinarianHelp')} value={veterinarian} onChange={setVeterinarian} />
        <NotesField value={notes} onChange={setNotes} />
        <FormButtons back={back} />
      </form>
    </Page>
  )
}

const sameTime = (a: string | undefined, b: string | undefined) => (a && Date.parse(a)) === (b && Date.parse(b))

/** Records the next dose, or that the product was removed. Hives that have been treated
 * together so far can be chosen as well. */
export function TreatmentStep({ step }: { step: 'dose' | 'removal' }) {
  const { treatmentId } = useParams()
  const data = useData()
  if (!data) return <Loading />
  const treatment = data.treatments.find((x) => x.id === treatmentId)
  if (treatment?.type !== (step === 'dose' ? 'repeated' : 'continuous')) return <NotFound />
  const together = data.treatments.filter(
    (x) =>
      x.id === treatment.id ||
      (x.productId === treatment.productId &&
        x.type === treatment.type &&
        sameTime(x.startedAt, treatment.startedAt) &&
        x.applications.length === treatment.applications.length &&
        sameTime(x.endedAt, treatment.endedAt)),
  )
  const hiveOf = (x: TreatmentView) => data.hives.find((h) => h.id === x.hiveId)
  const candidates = together.flatMap((x) => {
    const hive = hiveOf(x)
    return hive && (x.id === treatment.id || hive.status === 'active') ? [{ id: x.id, name: hive.name, treatment: x }] : []
  })
  return <StepForm key={treatment.id} step={step} treatment={treatment} candidates={candidates.sort(byName)} />
}

function StepForm({ step, treatment, candidates: current }: { step: 'dose' | 'removal'; treatment: TreatmentView; candidates: (Named & { treatment: TreatmentView })[] }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { id: tenantId, db } = useTenant()
  const treatedBy = useOwnName()
  const [candidates] = useState(current) // as they were when the form was opened
  const [selected, setSelected] = useState(new Set(candidates.map((c) => c.id)))
  const [dose, setDose] = useState(() => toDose(copyOf(treatment.applications.toSorted(byApplication).at(-1), treatedBy), 0))
  const [removedAt, setRemovedAt] = useState(toTimeField())
  const [submitted, setSubmitted] = useState(false)
  const back = `/t/${tenantId}/treatments/${treatment.id}`
  const early = step === 'removal' && removedAt !== '' && Date.parse(removedAt) <= Date.parse(treatment.startedAt)

  const onSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setSubmitted(true)
    if (selected.size === 0 || early || (step === 'dose' && !amountValid(dose.amount))) {
      focusFirstInvalid(event.currentTarget)
      return
    }
    await db.transaction('rw', db.records, db.changes, async () => {
      for (const { treatment: x } of candidates.filter((c) => selected.has(c.id))) {
        const input = treatmentInput(x)
        const next = step === 'dose' ? { ...input, applications: [...input.applications, toApplication(dose)].sort(byApplication) } : { ...input, removedAt: fromTimeField(removedAt) }
        await update(db, tenantId, 'treatment', x.id, next, x.basis)
      }
    })
    void sync()
    await navigate(back, { replace: true })
  }
  const name = candidates.find((c) => c.id === treatment.id)?.name ?? ''
  return (
    <Page title={`${candidates.length > 1 ? '' : `${name}: `}${t(step === 'dose' ? 'treatment.addDose' : 'treatment.remove')}`} back={back}>
      <form onSubmit={(e) => void onSubmit(e)}>
        {candidates.length > 1 && <HiveChoice hives={candidates} value={selected} showError={submitted} onChange={setSelected} />}
        {step === 'dose' ? (
          <DoseFields dose={dose} showError={submitted} copied onChange={setDose} />
        ) : (
          <TextField label={t('treatment.removedAt')} type="datetime-local" required value={removedAt} error={early ? t('treatment.removalEarly') : undefined} onChange={setRemovedAt} />
        )}
        <FormButtons back={back} />
      </form>
    </Page>
  )
}

/** The writable fields of a treatment as shown. */
function treatmentInput(x: TreatmentView): Input<'treatment'> {
  return {
    hiveId: x.hiveId,
    productId: x.productId,
    type: x.type,
    method: x.method,
    applications: x.applications,
    removedAt: x.removedAt,
    effectDays: x.effectDays,
    withdrawalDays: x.withdrawalDays,
    veterinarian: x.veterinarian,
    notes: x.notes,
  }
}
