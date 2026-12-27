import type { TFunction } from 'i18next'
import type { FormEvent } from 'react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useParams } from 'react-router'
import { sync } from '../data/session'
import { remove, update, type View } from '../data/store'
import type { Input } from '../data/types'
import { useRecords, useTenant } from '../ui/context'
import { focusFirstInvalid, FormButtons, NotesField, TextField } from '../ui/forms'
import { byName, optional, parseWhole } from '../ui/format'
import { Loading, NotFound, Page, Pending } from '../ui/Page'

export function Products() {
  const { t } = useTranslation()
  const { id: tenantId } = useTenant()
  const products = useRecords('treatment_product')
  if (!products) return <Loading />
  return (
    <Page title={t('product.list')} back="/settings">
      {products.length === 0 ? (
        <p className="muted">{t('product.none')}</p>
      ) : (
        <ul className="rows">
          {products.sort(byName).map((p) => (
            <li key={p.id}>
              <Link className="row" to={`/t/${tenantId}/products/${p.id}`}>
                <span className="row-main">
                  <strong>{p.name}</strong>
                  {p.activeSubstance && <span className="muted">{p.activeSubstance}</span>}
                </span>
              </Link>
              <Pending view={p} />
            </li>
          ))}
        </ul>
      )}
    </Page>
  )
}

export function describeProduct(t: TFunction, p: Input<'treatment_product'>): [label: string, value: string | undefined][] {
  return [
    [t('product.name'), p.name],
    [t('product.activeSubstance'), p.activeSubstance],
    [t('treatment.withdrawalDays'), String(p.defaultWithdrawalDays)],
    [t('treatment.effectDays'), String(p.defaultEffectDays)],
    [t('common.notes'), p.notes],
  ]
}

export function Product() {
  const { t } = useTranslation()
  const { id: tenantId, canEdit } = useTenant()
  const { productId } = useParams()
  const products = useRecords('treatment_product')
  const treatments = useRecords('treatment')
  if (!products || !treatments) return <Loading />
  const product = products.find((p) => p.id === productId)
  if (!product) return <NotFound />
  if (canEdit) return <ProductForm key={product.id} product={product} inUse={treatments.some((x) => x.productId === product.id)} />
  return (
    <Page title={product.name} back={`/t/${tenantId}/products`}>
      <dl className="values">
        {describeProduct(t, product)
          .filter(([, value]) => value)
          .map(([label, value]) => (
            <div key={label}>
              <dt>{label}</dt>
              <dd>{value}</dd>
            </div>
          ))}
      </dl>
    </Page>
  )
}

function ProductForm({ product: current, inUse }: { product: View<'treatment_product'>; inUse: boolean }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { id: tenantId, db } = useTenant()
  const [product] = useState(current) // as it was when the form was opened
  const [name, setName] = useState(product.name)
  const [substance, setSubstance] = useState(product.activeSubstance ?? '')
  const [withdrawalDays, setWithdrawalDays] = useState(String(product.defaultWithdrawalDays))
  const [effectDays, setEffectDays] = useState(String(product.defaultEffectDays))
  const [notes, setNotes] = useState(product.notes ?? '')
  const [submitted, setSubmitted] = useState(false)
  const back = `/t/${tenantId}/products`
  const withdrawal = parseWhole(withdrawalDays, 0, 3650)
  const effect = parseWhole(effectDays, 0, 365)

  const onSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setSubmitted(true)
    if (!name.trim() || withdrawal === undefined || effect === undefined) {
      focusFirstInvalid(event.currentTarget)
      return
    }
    const input = { name: name.trim(), activeSubstance: optional(substance), defaultWithdrawalDays: withdrawal, defaultEffectDays: effect, notes: optional(notes) }
    await update(db, tenantId, 'treatment_product', product.id, input, product.basis)
    void sync()
    await navigate(back, { replace: true })
  }
  const onDelete = async () => {
    if (!confirm(t('product.confirmDelete', { name: product.name }))) return
    await remove(db, tenantId, 'treatment_product', product.id, product.basis)
    void sync()
    await navigate(back, { replace: true })
  }
  return (
    <Page title={product.name} back={back}>
      <Pending view={current} />
      <form onSubmit={(e) => void onSubmit(e)}>
        {inUse && <p className="field-help">{t('product.changeHelp')}</p>}
        <TextField label={t('product.name')} maxLength={200} value={name} onChange={setName} error={submitted && !name.trim() ? t('common.required') : undefined} />
        <TextField label={t('product.activeSubstance')} optional maxLength={200} value={substance} onChange={setSubstance} />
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
        <NotesField value={notes} onChange={setNotes} />
        <FormButtons back={back} />
      </form>
      <section className="danger">
        {inUse ? (
          <p className="muted">{t('problem.product_in_use')}</p>
        ) : (
          <button className="button danger-button" onClick={() => void onDelete()}>
            {t('common.delete')}
          </button>
        )}
      </section>
    </Page>
  )
}
