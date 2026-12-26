import { expect, test } from 'vitest'
import { questionAbout, sectionsWith } from './frames'

const state = (layers: number, frames: number) => ({ layers, frames, status: 'ok' as const })

test('questions about frames that do not fill the layers', () => {
  expect(questionAbout(state(2, 20))).toBeUndefined()
  expect(questionAbout(state(0, 0))).toBeUndefined()
  expect(questionAbout(state(1, 20))).toEqual({ kind: 'layers', missing: 1 })
  expect(questionAbout(state(2, 0))).toEqual({ kind: 'layers', missing: -2 })
  expect(questionAbout(state(1, 11))).toEqual({ kind: 'frames', expected: 10 })
  expect(questionAbout(state(1, 12), 12)).toBeUndefined()
  expect(questionAbout(state(1, -1))).toEqual({ kind: 'negative' })
})

test('the last entry of a section decides about its reason', () => {
  const setup = { framesPerLayer: 10, initialLayers: 1, initialFrames: 10 }
  const hive = { name: 'H', status: 'active' as const, placements: [{ apiaryId: 'a', since: '2026-01-01T00:00:00Z' }], broodSetup: setup, honeySetup: { ...setup, framesPerLayer: 9, initialFrames: 9 } }
  const at = (day: number) => ({ hiveId: 'h', inspectedAt: `2026-05-0${day}T10:00:00Z` })
  const first = { ...at(1), broodSection: { drawnFramesAdded: 1, deviationReason: 'extra' } }
  const other = { ...at(2), honeySection: { layersAdded: 1, foundationFramesAdded: 9 } }
  const sections = sectionsWith(hive, [other, first])
  expect(sections.brood).toEqual({ state: { layers: 1, frames: 11, status: 'explained' }, framesPerLayer: 10, reason: 'extra' })
  expect(sections.honey).toEqual({ state: { layers: 2, frames: 18, status: 'ok' }, framesPerLayer: 9, reason: undefined })
})
