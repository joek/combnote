import type { View } from './store'
import type { Input } from './types'

/** Finds the tag that was read. A value entered by hand can be the one of any tag. */
export function findTag<T extends Pick<View<'tag'>, 'type' | 'value'>>(tags: T[], read: Pick<Input<'tag'>, 'type' | 'value'>): T | undefined {
  const exact = tags.find((x) => x.type === read.type && x.value === read.value)
  if (exact || read.type !== 'manual') return exact
  const value = read.value.toLocaleLowerCase()
  const same = tags.filter((x) => x.value.toLocaleLowerCase() === value)
  return same.find((x) => x.type === 'manual') ?? same[0]
}
