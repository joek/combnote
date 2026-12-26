import type { Schemas } from '../api/client'

type State = Schemas['SectionState']

const width = 72
const layerHeight = 15
const shown = 7

/** A drawing of the hive as it stands: one box per layer, one stroke per frame. */
export function HiveStack({ brood, honey }: { brood?: State; honey?: State }) {
  const honeyBoxes = boxes(honey)
  const broodBoxes = boxes(brood)
  const plain = honeyBoxes.length + broodBoxes.length === 0
  const all = plain
    ? [{ kind: 'plain', frames: 0 }]
    : [...honeyBoxes.map((frames) => ({ kind: 'honey', frames })), ...broodBoxes.map((frames) => ({ kind: 'brood', frames }))]
  const height = 6 + all.length * (layerHeight + 1.5) + 4
  return (
    <svg className="stack" width={width} height={height} viewBox={`0 0 ${width} ${height}`} aria-hidden="true">
      <path className="stack-roof" d={`M6 5 L9 1 H${width - 9} L${width - 6} 5 Z`} />
      {all.map((box, i) => {
        const y = 6 + i * (layerHeight + 1.5)
        const gap = 56 / (box.frames + 1)
        return (
          <g key={i} className={`stack-${box.kind}`}>
            <rect x="8" y={y} width="56" height={layerHeight} rx="1.5" />
            {Array.from({ length: box.frames }, (_, n) => (
              <line key={n} x1={8 + gap * (n + 1)} x2={8 + gap * (n + 1)} y1={y + 3.5} y2={y + layerHeight - 3} />
            ))}
          </g>
        )
      })}
      <rect className="stack-roof" x="4" y={height - 3} width={width - 8} height="2.5" rx="1" />
    </svg>
  )
}

/** Spreads the frames over the layers, top layer first. */
function boxes(state: State | undefined): number[] {
  if (!state || state.layers <= 0) return []
  const layers = Math.min(state.layers, shown)
  const frames = Math.max(0, Math.min(state.frames, 20 * layers))
  return Array.from({ length: layers }, (_, i) => Math.floor((frames + i) / layers))
}
