import { useTranslation } from 'react-i18next'

/** Several hives are often treated or fed at once. */
export function HiveChoice({ hives, value, showError, onChange }: { hives: { id: string; name: string }[]; value: Set<string>; showError: boolean; onChange: (value: Set<string>) => void }) {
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
