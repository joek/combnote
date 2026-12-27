import { expect, test } from 'vitest'
import { colorOfYear, currentQueens, type QueenView } from './queens'

test('the colour follows from the last digit of the year', () => {
  expect([2026, 2027, 2028, 2029, 2030, 2031].map(colorOfYear)).toEqual(['white', 'yellow', 'red', 'green', 'blue', 'white'])
})

test('the queens of a hive are those that have not ended, the latest first', () => {
  const queen = (id: string, part: Partial<QueenView>) => ({ id, hiveId: 'h', ...part }) as QueenView
  const queens = [
    queen('old', { introducedAt: '2024-06-01T10:00:00Z', endedAt: '2026-06-01T10:00:00Z' }),
    queen('mother', { year: 2025 }),
    queen('daughter', { year: 2026, introducedAt: '2026-06-01T10:00:00Z' }),
    queen('elsewhere', { hiveId: 'other' }),
  ]
  expect(currentQueens(queens, 'h').map((q) => q.id)).toEqual(['daughter', 'mother'])
})
