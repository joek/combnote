import type { Schemas } from '../api/client'
import type { View } from './store'

export type QueenView = View<'queen'>
export type MarkColor = Schemas['QueenMarkColor']

export const markColors: MarkColor[] = ['white', 'yellow', 'red', 'green', 'blue']

/** The international colour of a year: white for years ending in 1 or 6, then yellow, red, green and blue. */
export const colorOfYear = (year: number): MarkColor => markColors[(year + 4) % 5]!

/** The queens that head a hive now, the latest first. */
export const currentQueens = (queens: QueenView[], hiveId: string) => queens.filter((q) => q.hiveId === hiveId && !q.endedAt).sort(latestFirst)

/** By the time in the hive if known, otherwise by age. */
export const latestFirst = (a: QueenView, b: QueenView) => time(b) - time(a) || (a.id < b.id ? 1 : -1)

const time = (q: QueenView) => (q.introducedAt ? Date.parse(q.introducedAt) : q.year ? Date.UTC(q.year, 0) : 0)
