import { expect, test, vi } from 'vitest'
import { fromDateField, parseNumber, toDateField } from './format'

test('a date field keeps the time unless the day changes', () => {
  vi.useFakeTimers({ now: new Date('2026-05-10T09:30:00') })
  const previous = new Date('2026-05-01T08:15:00').toISOString()
  expect(fromDateField('2026-05-01', previous)).toBe(previous)
  expect(fromDateField('2026-05-02', previous)).toBe(new Date('2026-05-02T12:00:00').toISOString())
  expect(fromDateField('2026-05-10')).toBe(new Date('2026-05-10T09:30:00').toISOString())
  expect(toDateField(previous)).toBe('2026-05-01')
  vi.useRealTimers()
})

test('numbers can have a decimal comma', () => {
  expect(parseNumber(' 48,25 ')).toBe(48.25)
  expect(parseNumber('−12.5')).toBe(-12.5)
  expect(parseNumber(' ')).toBeUndefined()
  expect(parseNumber('north')).toBeNaN()
})
