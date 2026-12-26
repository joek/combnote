import i18next from 'i18next'

export const formatDate = (iso: string) => new Intl.DateTimeFormat(i18next.language, { dateStyle: 'medium' }).format(new Date(iso))

export const formatTime = (time: number) =>
  new Intl.DateTimeFormat(i18next.language, { dateStyle: 'medium', timeStyle: 'short' }).format(time)

/** Sorts names as people expect: "Hive 2" before "Hive 10". */
export const byName = (a: { name: string }, b: { name: string }) =>
  a.name.localeCompare(b.name, i18next.language, { numeric: true, sensitivity: 'base' })

/** The local date of a time, for date fields. */
export function toDateField(time: string | number = Date.now()): string {
  const d = new Date(time)
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}

/** Turns a date field into a time. Keeps the previous time if the day is the same;
 * otherwise it is the current time for today and noon for other days. */
export function fromDateField(date: string, previous?: string): string {
  if (previous && toDateField(previous) === date) return previous
  if (date === toDateField()) return new Date().toISOString()
  return new Date(`${date}T12:00`).toISOString()
}

/** Reads a number with decimal point or comma. Returns undefined for an empty field and NaN for other text. */
export function parseNumber(text: string): number | undefined {
  const trimmed = text.trim().replace(',', '.').replace('−', '-')
  return trimmed === '' ? undefined : Number(trimmed)
}

export const optional = (text: string) => text.trim() || undefined
