import type { Schemas } from '../api/client'

type Setup = Schemas['SectionSetup']
type State = Schemas['SectionState']
type Placement = Schemas['Placement']

export const defaultFramesPerLayer = 10

export function byTime(placements: Placement[]): Placement[] {
  return [...placements].sort((a, b) => Date.parse(a.since) - Date.parse(b.since))
}

/** Calculates the current location and sections of a hive in the same way as the server. */
export function calculate(input: Schemas['HiveInput'], inspections: Schemas['InspectionInput'][]) {
  const ordered = [...inspections].sort((a, b) => Date.parse(a.inspectedAt) - Date.parse(b.inspectedAt))
  const brood = ordered.flatMap(({ broodSection: s }) =>
    s ? [{ layers: s.layersAdded, frames: [s.foundationFramesAdded, s.drawnFramesAdded, s.broodFramesAdded, s.foodFramesAdded], reason: s.deviationReason }] : [],
  )
  const honey = ordered.flatMap(({ honeySection: s }) =>
    s ? [{ layers: s.layersAdded, frames: [s.foundationFramesAdded, s.drawnFramesAdded, s.honeyFramesAdded], reason: s.deviationReason }] : [],
  )
  return {
    apiaryId: byTime(input.placements).at(-1)!.apiaryId,
    broodState: input.broodSetup && sectionState(input.broodSetup, brood),
    honeyState: input.broodSetup && sectionState(input.honeySetup ?? { initialLayers: 0, initialFrames: 0 }, honey),
  }
}

interface Entry {
  layers?: number
  frames: (number | undefined)[]
  reason?: string
}

function sectionState(setup: Setup | Partial<Setup>, entries: Entry[]): State {
  let layers = setup.initialLayers ?? 0
  let frames = setup.initialFrames ?? 0
  for (const entry of entries) {
    layers += entry.layers ?? 0
    for (const n of entry.frames) frames += n ?? 0
  }
  const expected = layers * (setup.framesPerLayer ?? defaultFramesPerLayer)
  let status: State['status'] = 'unexplained'
  if (layers >= 0 && frames >= 0) {
    if (frames === expected) status = 'ok'
    else if (entries.at(-1)?.reason) status = 'explained'
  }
  return { layers, frames, status }
}
