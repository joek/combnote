import type { Schemas } from '../api/client'

type Count = Pick<Schemas['VarroaCountInput'], 'countedAt' | 'periodStart'>
type Times = Pick<Schemas['Treatment'], 'startedAt' | 'effectUntil'>
export type Phase = 'before' | 'during' | 'after'

const day = 24 * 3_600_000

/** Calculates the result of a count in the same way as the server. */
export function resultOf(c: Schemas['VarroaCountInput']): Schemas['VarroaResult'] {
  if (c.periodStart) return { value: c.mites / ((Date.parse(c.countedAt) - Date.parse(c.periodStart)) / day), unit: 'mites_per_day' }
  return { value: (c.mites / (c.bees ?? NaN)) * 100, unit: 'mites_per_100_bees' }
}

export const byApplication = (a: Schemas['Application'], b: Schemas['Application']) => Date.parse(a.appliedAt) - Date.parse(b.appliedAt)

/** Calculates start and end of a treatment in the same way as the server. */
export function timesOf(t: Schemas['TreatmentInput']): Pick<Schemas['Treatment'], 'startedAt' | 'endedAt' | 'effectUntil'> {
  const applications = [...t.applications].sort(byApplication)
  const endedAt = t.type === 'continuous' ? t.removedAt : applications.at(-1)!.appliedAt
  return {
    startedAt: applications[0]!.appliedAt,
    endedAt,
    effectUntil: endedAt && new Date(Date.parse(endedAt) + t.effectDays * day).toISOString(),
  }
}

/** When honey may be harvested again. Unknown while the product is in the hive. */
export const withdrawalUntil = (t: Pick<Schemas['Treatment'], 'endedAt' | 'withdrawalDays'>) =>
  t.endedAt && new Date(Date.parse(t.endedAt) + t.withdrawalDays * day).toISOString()

/** Returns when a count was made in relation to a treatment, or undefined if it belongs
 * to a neighbouring one. `all` are the treatments of the hive. The rule is described in
 * the API spec, and api/testcases/treatment-phases.json holds test cases for it. */
export function phaseOf(count: Count, treatment: Times, all: Times[]): Phase | undefined {
  const orNever = (time: string | undefined) => (time ? Date.parse(time) : Infinity)
  const start = Date.parse(treatment.startedAt)
  const effectUntil = orNever(treatment.effectUntil)
  const end = Date.parse(count.countedAt)
  const begin = count.periodStart ? Date.parse(count.periodStart) : end
  if (end <= start) {
    const earlier = all.filter((o) => Date.parse(o.startedAt) < start).map((o) => orNever(o.effectUntil))
    return begin >= Math.max(-Infinity, ...earlier) ? 'before' : undefined
  }
  if (begin >= effectUntil) {
    const later = all.map((o) => Date.parse(o.startedAt)).filter((time) => time > start)
    return end <= Math.min(Infinity, ...later) ? 'after' : undefined
  }
  return 'during'
}

export interface Comparison {
  unit: Schemas['VarroaResult']['unit']
  before: number
  after: number
  /** Change in percent. Unknown if there were no mites before. */
  change?: number
}

/** Compares the last count before a treatment with the first one after it. Only
 * results with the same unit are comparable. */
export function compare(before: Schemas['VarroaCountInput'][], after: Schemas['VarroaCountInput'][]): Comparison[] {
  const inOrder = (counts: Schemas['VarroaCountInput'][]) => [...counts].sort((a, b) => Date.parse(a.countedAt) - Date.parse(b.countedAt)).map(resultOf)
  return (['mites_per_day', 'mites_per_100_bees'] as const).flatMap((unit) => {
    const last = inOrder(before).findLast((r) => r.unit === unit)
    const first = inOrder(after).find((r) => r.unit === unit)
    if (!last || !first) return []
    const change = last.value > 0 ? (first.value / last.value - 1) * 100 : undefined
    return [{ unit, before: last.value, after: first.value, change }]
  })
}
