import { expect, test } from 'vitest'
import { calculate } from './hive'

const input = {
  name: 'H',
  status: 'active' as const,
  placements: [
    { apiaryId: 'new', since: '2026-05-01T00:00:00Z' },
    { apiaryId: 'old', since: '2026-04-01T00:00:00Z' },
  ],
  broodSetup: { framesPerLayer: 10, initialLayers: 1, initialFrames: 10 },
}
const at = (day: number) => ({ hiveId: 'h', inspectedAt: `2026-05-0${day}T10:00:00Z` })

test('the latest placement is the location', () => {
  expect(calculate(input, []).apiaryId).toBe('new')
})

test('the honey section starts empty', () => {
  expect(calculate(input, []).honeyState).toEqual({ layers: 0, frames: 0, status: 'ok' })
})

test('without setup, sections are not tracked', () => {
  expect(calculate({ ...input, broodSetup: undefined }, []).broodState).toBeUndefined()
})

test('only the latest entry explains a mismatch', () => {
  const extra = { ...at(2), broodSection: { drawnFramesAdded: 1, deviationReason: 'on purpose' } }
  expect(calculate(input, [extra]).broodState).toEqual({ layers: 1, frames: 11, status: 'explained' })
  const later = { ...at(3), broodSection: { layersAdded: 1, broodFramesAdded: 2, foodFramesAdded: -1 } }
  expect(calculate(input, [later, extra]).broodState).toEqual({ layers: 2, frames: 12, status: 'unexplained' })
  const removed = { ...at(4), broodSection: { layersAdded: -3, foundationFramesAdded: -30, deviationReason: 'x' } }
  expect(calculate(input, [removed]).broodState).toEqual({ layers: -2, frames: -20, status: 'unexplained' })
})
