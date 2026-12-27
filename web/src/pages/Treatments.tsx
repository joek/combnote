import type { TFunction } from 'i18next'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useParams } from 'react-router'
import type { Schemas } from '../api/client'
import { sync } from '../data/session'
import { remove, type View } from '../data/store'
import type { Input } from '../data/types'
import { byApplication, compare, phaseOf, withdrawalUntil } from '../data/varroa'
import { useRecords, useTenant } from '../ui/context'
import { formatDate, formatNumber, formatTime, signed } from '../ui/format'
import { PlusIcon, WarnIcon } from '../ui/icons'
import { Loading, NotFound, Page, Pending } from '../ui/Page'
import { PhotoSection } from './Photos'
import { CountRows, formatResult, newestCountFirst } from './VarroaCounts'

type TreatmentView = View<'treatment'>
type Application = Schemas['Application']

const initiallyShown = 5
const newestFirst = (a: TreatmentView, b: TreatmentView) => Date.parse(b.startedAt) - Date.parse(a.startedAt)

export const formatAmount = (t: TFunction, a: Pick<Application, 'amount' | 'unit'>) => `${formatNumber(a.amount)} ${t(`treatment.units.${a.unit}`)}`

/** The treatments of a hive, as part of its page. */
export function TreatmentList({ hive }: { hive: View<'hive'> }) {
  const { t } = useTranslation()
  const { id: tenantId, canEdit } = useTenant()
  const all = useRecords('treatment')
  const products = useRecords('treatment_product')
  const [expanded, setExpanded] = useState(false)
  const treatments = all?.filter((x) => x.hiveId === hive.id).sort(newestFirst)
  return (
    <section>
      <div className="section-head">
        <h2>{t('treatment.list')}</h2>
        {canEdit && hive.status === 'active' && (
          <Link className="button secondary" to={`/t/${tenantId}/treatments/new?hive=${hive.id}`}>
            <PlusIcon /> {t('treatment.new')}
          </Link>
        )}
      </div>
      {treatments?.length === 0 && <p className="muted">{t('treatment.none')}</p>}
      {treatments && products && treatments.length > 0 && (
        <ul className="rows">
          {treatments.slice(0, expanded ? undefined : initiallyShown).map((x) => (
            <li key={x.id}>
              <Link className="row" to={`/t/${tenantId}/treatments/${x.id}`}>
                <span className="row-main">
                  <strong>{products.find((p) => p.id === x.productId)?.name ?? t('common.unknown')}</strong>
                  <span className="muted">{periodOf(t, x)}</span>
                </span>
                <span className="muted">{stateOf(t, x)}</span>
              </Link>
              <Pending view={x} />
            </li>
          ))}
        </ul>
      )}
      {treatments && !expanded && treatments.length > initiallyShown && (
        <button className="link-button" onClick={() => setExpanded(true)}>
          {t('inspection.showAll', { count: treatments.length })}
        </button>
      )}
    </section>
  )
}

function periodOf(t: TFunction, x: TreatmentView): string {
  if (!x.endedAt) return t('hive.sinceDate', { date: formatDate(x.startedAt) })
  const [from, to] = [formatDate(x.startedAt), formatDate(x.endedAt)]
  return from === to ? from : t('hive.fromTo', { from, to })
}

function stateOf(t: TFunction, x: TreatmentView): string {
  if (!x.effectUntil) return t('treatment.inHive')
  return Date.parse(x.effectUntil) > Date.now() ? t('treatment.worksUntil', { date: formatDate(x.effectUntil) }) : ''
}

/** What the treatment register needs, but was not entered. */
const registerFields = ['batchNumber', 'supplierName', 'supplierAddress', 'receiptNumber'] as const

const describeApplication = (t: TFunction, a: Application) =>
  [
    a.batchNumber && `${t('treatment.batchNumber')}: ${a.batchNumber}`,
    [a.supplierName, a.supplierAddress].filter(Boolean).join(', '),
    a.receiptNumber && `${t('treatment.receiptNumber')}: ${a.receiptNumber}`,
    a.durationDays !== undefined && `${t('treatment.duration')}: ${t('treatment.days', { count: a.durationDays })}`,
    a.treatedBy && `${t('treatment.treatedBy')}: ${a.treatedBy}`,
    a.notes,
  ]
    .filter(Boolean)
    .join('\n')

/** What a treatment says, for comparing two versions. */
export function describeTreatment(t: TFunction, x: Input<'treatment'>, names: Map<string, string>): [label: string, value: string | undefined][] {
  return [
    [t('types.treatment_product'), names.get(x.productId) ?? t('common.unknown')],
    [t('treatment.type'), t(`treatment.types.${x.type}`)],
    [t('treatment.method'), t(`treatment.methods.${x.method}`)],
    [t('treatment.applications'), [...x.applications].sort(byApplication).map((a) => [`${formatTime(Date.parse(a.appliedAt))}: ${formatAmount(t, a)}`, describeApplication(t, a)].filter(Boolean).join('\n')).join('\n\n')],
    [t('treatment.removedAt'), x.removedAt && formatTime(Date.parse(x.removedAt))],
    [t('treatment.effectDays'), String(x.effectDays)],
    [t('treatment.withdrawalDays'), String(x.withdrawalDays)],
    [t('treatment.veterinarian'), x.veterinarian],
    [t('common.notes'), x.notes],
  ]
}

export function Treatment() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { id: tenantId, canEdit, db } = useTenant()
  const { treatmentId } = useParams()
  const hives = useRecords('hive')
  const products = useRecords('treatment_product')
  const treatments = useRecords('treatment')
  const counts = useRecords('varroa_count')
  if (!hives || !products || !treatments || !counts) return <Loading />
  const treatment = treatments.find((x) => x.id === treatmentId)
  const hive = hives.find((h) => h.id === treatment?.hiveId)
  if (!treatment || !hive) return <NotFound />
  const product = products.find((p) => p.id === treatment.productId)
  const base = `/t/${tenantId}`
  const back = `${base}/hives/${hive.id}`
  const withdrawal = withdrawalUntil(treatment)
  const values: [string, string | undefined][] = [
    [t('treatment.type'), t(`treatment.types.${treatment.type}`)],
    [t('treatment.method'), t(`treatment.methods.${treatment.method}`)],
    [t('treatment.period'), periodOf(t, treatment)],
    [t('treatment.effect'), treatment.effectUntil ? t('treatment.until', { date: formatDate(treatment.effectUntil) }) : t('treatment.inHive')],
    [
      t('treatment.withdrawal'),
      [t('treatment.days', { count: treatment.withdrawalDays }), treatment.withdrawalDays > 0 && withdrawal && t('treatment.until', { date: formatDate(withdrawal) })].filter(Boolean).join(', '),
    ],
    [t('treatment.veterinarian'), treatment.veterinarian],
  ]

  const onDelete = async () => {
    if (!confirm(t('treatment.confirmDelete'))) return
    await remove(db, tenantId, 'treatment', treatment.id, treatment.basis)
    void sync()
    await navigate(back, { replace: true })
  }
  return (
    <Page
      title={`${hive.name}: ${product?.name ?? t('types.treatment')}`}
      back={back}
      actions={
        canEdit && (
          <Link className="button secondary" to={`${base}/treatments/${treatment.id}/edit`}>
            {t('common.edit')}
          </Link>
        )
      }
    >
      <Pending view={treatment} />
      <dl className="values">
        <div>
          <dt>{t('types.treatment_product')}</dt>
          <dd>{product ? <Link to={`${base}/products/${product.id}`}>{product.name}</Link> : t('common.unknown')}</dd>
        </div>
        {values
          .filter(([, value]) => value)
          .map(([label, value]) => (
            <div key={label}>
              <dt>{label}</dt>
              <dd>{value}</dd>
            </div>
          ))}
      </dl>
      {treatment.notes && <p className="notes">{treatment.notes}</p>}
      <section>
        <div className="section-head">
          <h2>{t('treatment.applications')}</h2>
          {canEdit && treatment.type === 'repeated' && (
            <Link className="button" to={`${base}/treatments/${treatment.id}/dose`}>
              <PlusIcon /> {t('treatment.addDose')}
            </Link>
          )}
          {canEdit && treatment.type === 'continuous' && !treatment.removedAt && (
            <Link className="button" to={`${base}/treatments/${treatment.id}/removal`}>
              {t('treatment.remove')}
            </Link>
          )}
        </div>
        <ul className="rows">
          {[...treatment.applications].sort(byApplication).map((a, i) => {
            const missing = registerFields.filter((key) => !a[key])
            return (
              <li key={i} className="row">
                <span className="row-main">
                  <strong>{formatTime(Date.parse(a.appliedAt))}</strong>
                  <span className="muted lines">{describeApplication(t, a)}</span>
                  {missing.length > 0 && (
                    <span className="section-note">
                      <WarnIcon /> {t('treatment.missing', { fields: missing.map((key) => t(`treatment.${key}`)).join(', ') })}
                    </span>
                  )}
                </span>
                <span className="result">{formatAmount(t, a)}</span>
              </li>
            )
          })}
        </ul>
      </section>
      <Evaluation treatment={treatment} treatments={treatments} counts={counts} hiveActive={hive.status === 'active'} />
      <PhotoSection ownerType="treatment" ownerId={treatment.id} />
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

/** Shows from the varroa counts whether the treatment worked. */
function Evaluation({ treatment, treatments, counts, hiveActive }: { treatment: TreatmentView; treatments: TreatmentView[]; counts: View<'varroa_count'>[]; hiveActive: boolean }) {
  const { t } = useTranslation()
  const { id: tenantId, canEdit } = useTenant()
  const all = treatments.filter((x) => x.hiveId === treatment.hiveId)
  const phases = Map.groupBy(counts.filter((c) => c.hiveId === treatment.hiveId).sort(newestCountFirst).reverse(), (c) => phaseOf(c, treatment, all))
  const comparisons = compare(phases.get('before') ?? [], phases.get('after') ?? [])
  return (
    <section>
      <div className="section-head">
        <h2>{t('treatment.evaluation')}</h2>
        {canEdit && hiveActive && (
          <Link className="button secondary" to={`/t/${tenantId}/hives/${treatment.hiveId}/varroa-counts/new`}>
            <PlusIcon /> {t('varroa.new')}
          </Link>
        )}
      </div>
      {comparisons.map((c) => (
        <p key={c.unit} className="comparison">
          <span>
            {t('treatment.compared', { before: formatResult(t, { value: c.before, unit: c.unit }), after: formatResult(t, { value: c.after, unit: c.unit }) })}
          </span>
          {c.change !== undefined && <strong>{t('treatment.change', { value: signed(Math.round(c.change)) })}</strong>}
        </p>
      ))}
      {comparisons.length === 0 && <p className="muted">{t('treatment.notComparable')}</p>}
      {(['before', 'during', 'after'] as const).map((phase) => {
        const list = phases.get(phase)
        return (
          list && (
            <div key={phase} className="phase">
              <h3>{t(`treatment.phases.${phase}`)}</h3>
              <CountRows counts={list} />
            </div>
          )
        )
      })}
    </section>
  )
}
