import type { Database } from './db'
import { list, type View } from './store'

export type TaskView = View<'task'>
export const dueGroups = ['overdue', 'today', 'later', 'undated'] as const
export type DueGroup = (typeof dueGroups)[number]

/** `today` is a local date such as 2027-05-01, like the due date. */
export function dueGroup(task: Pick<TaskView, 'dueOn'>, today: string): DueGroup {
  if (!task.dueOn) return 'undated'
  if (task.dueOn === today) return 'today'
  return task.dueOn < today ? 'overdue' : 'later'
}

/** The earliest due date first, tasks without one last. */
export const byDueDate = (a: TaskView, b: TaskView) => (a.dueOn ?? '9999').localeCompare(b.dueOn ?? '9999') || a.title.localeCompare(b.title) || (a.id < b.id ? -1 : 1)

export const lastDoneFirst = (a: TaskView, b: TaskView) => Date.parse(b.completedAt!) - Date.parse(a.completedAt!)

/** All tasks, except those of a hive or apiary whose deletion has not been sent yet. */
export async function listTasks(db: Database, tenantId: string): Promise<TaskView[]> {
  const [tasks, hives, apiaries] = await Promise.all([list(db, tenantId, 'task'), list(db, tenantId, 'hive'), list(db, tenantId, 'apiary')])
  const places = new Set([...hives, ...apiaries].map((p) => p.id))
  return tasks.filter((x) => [x.hiveId, x.apiaryId].every((id) => !id || places.has(id)))
}

/** The number of open tasks that are due today or earlier. */
export async function countDue(db: Database, tenantId: string, today: string): Promise<number> {
  return (await listTasks(db, tenantId)).filter((x) => !x.completedAt && ['overdue', 'today'].includes(dueGroup(x, today))).length
}
