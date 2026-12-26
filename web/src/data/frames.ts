import type { Schemas } from '../api/client'
import type { Input } from './types'
import { calculate, defaultFramesPerLayer } from './hive'

type State = Schemas['SectionState']

/** What to ask before saving, because the frames do not fill the layers. */
export type Question =
  /** There are more frames removed than recorded. */
  | { kind: 'negative' }
  /** The frames fill another number of layers: probably layers were added or removed too. */
  | { kind: 'layers'; missing: number }
  /** A frame is probably missing from the entry, or the difference is intended. */
  | { kind: 'frames'; expected: number }

export function questionAbout(state: State, framesPerLayer = defaultFramesPerLayer): Question | undefined {
  const { layers, frames } = state
  if (layers < 0 || frames < 0) return { kind: 'negative' }
  if (frames === layers * framesPerLayer) return undefined
  if (frames % framesPerLayer === 0) return { kind: 'layers', missing: frames / framesPerLayer - layers }
  return { kind: 'frames', expected: layers * framesPerLayer }
}

/** The sections of a hive with the given inspections, and the last reason given for a mismatch. */
export function sectionsWith(hive: Input<'hive'>, inspections: Input<'inspection'>[]) {
  const { broodState, honeyState } = calculate(hive, inspections)
  const latest = [...inspections].sort((a, b) => Date.parse(b.inspectedAt) - Date.parse(a.inspectedAt))
  const reason = (section: 'broodSection' | 'honeySection') => latest.find((i) => i[section])?.[section]?.deviationReason
  return {
    brood: broodState && { state: broodState, framesPerLayer: hive.broodSetup?.framesPerLayer ?? defaultFramesPerLayer, reason: reason('broodSection') },
    honey: honeyState && { state: honeyState, framesPerLayer: hive.honeySetup?.framesPerLayer ?? defaultFramesPerLayer, reason: reason('honeySection') },
  }
}
