import 'fake-indexeddb/auto'
import { expect, test } from 'vitest'
import { Database } from './db'
import { create, list, remove } from './store'
import { byDueDate, countDue, dueGroup, type TaskView } from './tasks'

const today = '2027-05-01'

test('tasks are grouped by their due date', () => {
  const groups = ['2027-04-30', today, '2027-05-02', undefined].map((dueOn) => dueGroup({ dueOn }, today))
  expect(groups).toEqual(['overdue', 'today', 'later', 'undated'])
})

test('the earliest due date comes first, no date last', () => {
  const task = (title: string, dueOn?: string) => ({ id: title, title, dueOn }) as TaskView
  const sorted = [task('d'), task('c', '2027-06-01'), task('b', '2026-12-31'), task('a', '2027-06-01')].sort(byDueDate)
  expect(sorted.map((x) => x.title)).toEqual(['b', 'a', 'c', 'd'])
})

test('only open tasks that are due are counted, and none of a deleted hive', async () => {
  const db = new Database(crypto.randomUUID())
  const apiaryId = await create(db, 't', 'apiary', { name: 'Garden' })
  const hiveId = await create(db, 't', 'hive', { name: 'Hive', status: 'active', placements: [{ apiaryId, since: '2027-04-01T10:00:00Z' }] })
  await create(db, 't', 'task', { title: 'overdue', dueOn: '2027-04-01', hiveId })
  await create(db, 't', 'task', { title: 'today', dueOn: today, apiaryId })
  await create(db, 't', 'task', { title: 'later', dueOn: '2027-05-02' })
  await create(db, 't', 'task', { title: 'undated' })
  await create(db, 't', 'task', { title: 'done', dueOn: '2027-04-01', completedAt: '2027-04-01T10:00:00Z' })
  expect(await countDue(db, 't', today)).toBe(2)
  await remove(db, 't', 'hive', hiveId, {})
  expect(await countDue(db, 't', today)).toBe(1)
  await remove(db, 't', 'apiary', apiaryId, {})
  // The tasks were never sent, so they are gone together with what they were about.
  expect((await list(db, 't', 'task')).map((x) => x.title).sort()).toEqual(['done', 'later', 'undated'])
})
