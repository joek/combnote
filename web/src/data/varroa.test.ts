import { readFileSync } from 'node:fs'
import { describe, expect, test } from 'vitest'
import { compare, phaseOf, resultOf, timesOf, withdrawalUntil } from './varroa'

interface Case {
  name: string
  treatments: { startedAt: string; effectUntil?: string }[]
  evaluate: number
  counts: { periodStart?: string; countedAt: string; phase: string }[]
}
const file = new URL('../../../api/testcases/treatment-phases.json', import.meta.url)
const { cases } = JSON.parse(readFileSync(file, 'utf8')) as { cases: Case[] }

describe('phases, with the same cases as the server', () => {
  test.each(cases)('$name', ({ treatments, evaluate, counts }) => {
    expect(counts.map((c) => phaseOf(c, treatments[evaluate]!, treatments) ?? 'none')).toEqual(counts.map((c) => c.phase))
  })
})

const drop = (from: string, to: string, mites: number) => ({ hiveId: 'h', method: 'mite_drop' as const, mites, periodStart: `${from}T10:00:00Z`, countedAt: `${to}T10:00:00Z` })
const sample = (at: string, mites: number) => ({ hiveId: 'h', method: 'sugar_roll' as const, mites, bees: 300, countedAt: `${at}T10:00:00Z` })

test('results', () => {
  expect(resultOf(drop('2026-07-01', '2026-07-04', 12))).toEqual({ value: 4, unit: 'mites_per_day' })
  expect(resultOf(sample('2026-07-04', 6))).toEqual({ value: 2, unit: 'mites_per_100_bees' })
})

test('only the nearest counts of the same kind are compared', () => {
  const before = [drop('2026-07-20', '2026-07-22', 20), drop('2026-07-01', '2026-07-03', 2), sample('2026-07-25', 3)]
  const after = [drop('2026-09-10', '2026-09-12', 40), drop('2026-09-01', '2026-09-03', 1)]
  expect(compare(before, after)).toEqual([{ unit: 'mites_per_day', before: 10, after: 0.5, change: -95 }])
  expect(compare([sample('2026-07-01', 0)], [sample('2026-09-01', 3)])).toEqual([{ unit: 'mites_per_100_bees', before: 0, after: 1, change: undefined }])
})

test('start and end of a treatment', () => {
  const dose = (date: string) => ({ appliedAt: `${date}T10:00:00.000Z`, amount: 1, unit: 'g' as const })
  const base = { hiveId: 'h', productId: 'p', method: 'vaporisation' as const, effectDays: 7, withdrawalDays: 2 }
  const repeated = timesOf({ ...base, type: 'repeated', applications: [dose('2026-08-10'), dose('2026-08-01')] })
  expect(repeated).toEqual({ startedAt: '2026-08-01T10:00:00.000Z', endedAt: '2026-08-10T10:00:00.000Z', effectUntil: '2026-08-17T10:00:00.000Z' })
  expect(withdrawalUntil({ ...repeated, withdrawalDays: 2 })).toBe('2026-08-12T10:00:00.000Z')
  const running = timesOf({ ...base, type: 'continuous', applications: [dose('2026-08-01')] })
  expect(running).toMatchObject({ endedAt: undefined, effectUntil: undefined })
})
