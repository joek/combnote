import type { InputHTMLAttributes, ReactNode } from 'react'
import { useId } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { formatNumber, signed } from './format'

export function Field({ label, optional, help, error, children }: {
  label: string
  optional?: boolean
  help?: string
  error?: string
  children: (props: { id: string; 'aria-describedby'?: string; 'aria-invalid'?: true }) => ReactNode
}) {
  const { t } = useTranslation()
  const id = useId()
  const described = error || help ? `${id}-help` : undefined
  return (
    <div className="field">
      <label htmlFor={id}>
        {label} {optional && <span className="muted">({t('common.optional')})</span>}
      </label>
      {children({ id, 'aria-describedby': described, 'aria-invalid': error ? true : undefined })}
      {described && (
        <p id={described} className={error ? 'field-error' : 'field-help'}>
          {error ?? help}
        </p>
      )}
    </div>
  )
}

type TextProps = Omit<InputHTMLAttributes<HTMLInputElement>, 'onChange' | 'value'> & {
  label: string
  optional?: boolean
  help?: string
  error?: string
  value: string
  onChange: (value: string) => void
}

export function TextField({ label, optional, help, error, onChange, ...input }: TextProps) {
  return (
    <Field label={label} optional={optional} help={help} error={error}>
      {(props) => <input {...input} {...props} onChange={(e) => onChange(e.target.value)} />}
    </Field>
  )
}

export function NotesField({ value, onChange }: { value: string; onChange: (value: string) => void }) {
  const { t } = useTranslation()
  return (
    <Field label={t('common.notes')} optional>
      {(props) => <textarea {...props} rows={4} maxLength={10000} value={value} onChange={(e) => onChange(e.target.value)} />}
    </Field>
  )
}

export function SelectField({ label, optional, help, value, onChange, options, placeholder }: {
  label: string
  optional?: boolean
  help?: string
  value: string
  onChange: (value: string) => void
  options: { value: string; label: string }[]
  /** Text for no choice. Without `optional`, a choice is then required. */
  placeholder?: string
}) {
  return (
    <Field label={label} optional={optional} help={help}>
      {(props) => (
        <select {...props} required={!optional} value={value} onChange={(e) => onChange(e.target.value)}>
          {placeholder !== undefined && <option value="">{placeholder}</option>}
          {options.map((o) => (
            <option key={o.value} value={o.value}>
              {o.label}
            </option>
          ))}
        </select>
      )}
    </Field>
  )
}

/** A few choices side by side, large enough for gloves. */
export function Choice<T extends string>({ label, value, onChange, options }: {
  label: string
  value: T
  onChange: (value: T) => void
  options: { value: T; label: string }[]
}) {
  const name = useId()
  return (
    <fieldset className="field choice">
      <legend>{label}</legend>
      <div className="choice-options">
        {options.map((o) => (
          <label key={o.value}>
            <input type="radio" name={name} checked={o.value === value} onChange={() => onChange(o.value)} />
            <span>{o.label}</span>
          </label>
        ))}
      </div>
    </fieldset>
  )
}

/** A rating from 0 to 4 in steps of 0.5. Pressing the chosen number again removes the rating. */
export function RatingField({ label, value, onChange }: { label: string; value: number | undefined; onChange: (value: number | undefined) => void }) {
  const { t } = useTranslation()
  const id = useId()
  const whole = value === undefined ? undefined : Math.floor(value)
  const half = value !== undefined && value % 1 !== 0
  return (
    <div className="field" role="group" aria-labelledby={id}>
      <div className="rating-label">
        <span id={id}>{label}</span>
        <output className="muted">{value === undefined ? t('inspection.notAssessed') : t('inspection.rating', { value: formatNumber(value) })}</output>
      </div>
      <div className="rating">
        {[0, 1, 2, 3, 4].map((n) => (
          <button key={n} type="button" aria-pressed={whole === n} onClick={() => onChange(whole === n ? undefined : n)}>
            {n}
          </button>
        ))}
        <button type="button" aria-pressed={half} aria-label={t('inspection.half')} disabled={value === undefined || whole === 4} onClick={() => onChange(half ? whole : whole! + 0.5)}>
          +½
        </button>
      </div>
    </div>
  )
}

/** A number of things added or removed. */
export function Stepper({ label, value, onChange }: { label: string; value: number; onChange: (value: number) => void }) {
  const { t } = useTranslation()
  const id = useId()
  return (
    <div className="stepper" role="group" aria-labelledby={id}>
      <span id={id}>{label}</span>
      <button type="button" aria-label={t('inspection.less')} onClick={() => onChange(value - 1)} disabled={value <= -1000}>
        −
      </button>
      <output>{signed(value)}</output>
      <button type="button" aria-label={t('inspection.more')} onClick={() => onChange(value + 1)} disabled={value >= 1000}>
        +
      </button>
    </div>
  )
}

/** Shows the first problem after a failed submit, which can be far up in the form. */
export function focusFirstInvalid(form: HTMLFormElement) {
  requestAnimationFrame(() => form.querySelector<HTMLElement>('[aria-invalid]')?.focus())
}

export function FormButtons({ back, busy, onCancel }: { back: string; busy?: boolean; onCancel?: () => void }) {
  const { t } = useTranslation()
  return (
    <div className="form-buttons">
      <button className="button" disabled={busy}>
        {t('common.save')}
      </button>
      <Link className="button secondary" to={back} onClick={onCancel}>
        {t('common.cancel')}
      </Link>
    </div>
  )
}
