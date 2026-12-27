import i18next from 'i18next'

export const formatDate = (iso: string) => new Intl.DateTimeFormat(i18next.language, { dateStyle: 'medium' }).format(new Date(iso))

/** A day without a time, such as 2027-05-01. It is the same day in every time zone. */
export const formatDay = (day: string) => formatDate(`${day}T12:00`)

export const formatTime = (time: number) =>
  new Intl.DateTimeFormat(i18next.language, { dateStyle: 'medium', timeStyle: 'short' }).format(time)

/** The day in relation to today, such as "yesterday" or "3 days ago". */
export function formatDaysAgo(iso: string): string {
  const day = (time: number) => Date.parse(`${toDateField(time)}T00:00Z`) / 86_400_000
  return new Intl.RelativeTimeFormat(i18next.language, { numeric: 'auto' }).format(day(Date.parse(iso)) - day(Date.now()), 'day')
}

export const formatNumber = (n: number) => new Intl.NumberFormat(i18next.language, { maximumFractionDigits: 2 }).format(n)

/** A change with its sign, such as +3 or −1. */
export const signed = (n: number) => (n > 0 ? `+${n}` : String(n).replace('-', '−'))

/** A number for a text field, with the decimal separator of the language. */
export const toNumberField = (n: number | undefined) => (n === undefined ? '' : new Intl.NumberFormat(i18next.language, { useGrouping: false, maximumFractionDigits: 6 }).format(n))

/** Sorts names as people expect: "Hive 2" before "Hive 10". */
export const byName = (a: { name: string }, b: { name: string }) =>
  a.name.localeCompare(b.name, i18next.language, { numeric: true, sensitivity: 'base' })

/** The local date of a time, for date fields. */
export function toDateField(time: string | number = Date.now()): string {
  const d = new Date(time)
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}

/** The local time, for fields with date and time. */
export function toTimeField(time: string | number = Date.now()): string {
  const d = new Date(time)
  return `${toDateField(time)}T${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
}

/** Keeps the seconds of the previous time if the field was not changed. */
export const fromTimeField = (value: string, previous?: string) =>
  previous && toTimeField(previous) === value ? previous : new Date(value).toISOString()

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

/** Reads a number from 0. Returns undefined for anything else, also for an empty field. */
export function parseAmount(text: string): number | undefined {
  const n = parseNumber(text)
  return n !== undefined && Number.isFinite(n) && n >= 0 ? n : undefined
}

/** Reads a whole number. Returns undefined for anything else, also outside of the limits. */
export function parseWhole(text: string, min: number, max: number): number | undefined {
  const n = /^\d+$/.test(text.trim()) ? Number(text) : NaN
  return n >= min && n <= max ? n : undefined
}

export const optional = (text: string) => text.trim() || undefined
