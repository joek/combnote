import { useLiveQuery } from 'dexie-react-hooks'
import type { TFunction } from 'i18next'
import type { FormEvent } from 'react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useLocation, useNavigate, useParams, useSearchParams } from 'react-router'
import { sync } from '../data/session'
import { create, remove, update, type View } from '../data/store'
import { byDueDate, dueGroup, dueGroups, lastDoneFirst, listTasks, type TaskView } from '../data/tasks'
import type { Input } from '../data/types'
import { useRecords, useTenant } from '../ui/context'
import { Field, FormButtons, NotesField, TextField } from '../ui/forms'
import { byName, formatDate, formatDay, optional, toDateField } from '../ui/format'
import { PlusIcon } from '../ui/icons'
import { Loading, NotFound, Page, Pending, Values } from '../ui/Page'

function useTasks(): TaskView[] | undefined {
  const { db, id } = useTenant()
  return useLiveQuery(() => listTasks(db, id), [db, id])
}

/** Remembers which tasks were ticked off here, so that they stay in place and a mistake can be undone. */
function useTicked(tasks: TaskView[] | undefined) {
  const [ticked, setTicked] = useState<ReadonlySet<string>>(new Set())
  return {
    open: tasks?.filter((x) => !x.completedAt || ticked.has(x.id)).sort(byDueDate) ?? [],
    done: tasks?.filter((x) => x.completedAt && !ticked.has(x.id)).sort(lastDoneFirst) ?? [],
    onTick: (id: string) => setTicked(new Set([...ticked, id])),
  }
}

export function Tasks() {
  const { t } = useTranslation()
  const { id: tenantId, canEdit } = useTenant()
  const tasks = useTasks()
  const { open, done, onTick } = useTicked(tasks)
  if (!tasks) return <Loading />
  const today = toDateField()
  const groups = Map.groupBy(open, (x) => dueGroup(x, today))
  return (
    <Page
      title={t('nav.tasks')}
      actions={
        canEdit && (
          <Link className="button" to={`/t/${tenantId}/tasks/new`}>
            <PlusIcon /> {t('task.new')}
          </Link>
        )
      }
    >
      {open.length === 0 && <p className="muted">{t('task.none')}</p>}
      {dueGroups.map((group) => {
        const list = groups.get(group)
        return (
          list && (
            <section key={group}>
              <h2>{t(`task.groups.${group}`)}</h2>
              <TaskRows tasks={list} showPlace onTick={onTick} />
            </section>
          )
        )
      })}
      <DoneTasks tasks={done} showPlace onTick={onTick} />
    </Page>
  )
}

/** The tasks of a hive or an apiary, as part of its page. */
export function TaskSection({ hiveId, apiaryId, canAdd = true }: { hiveId?: string; apiaryId?: string; canAdd?: boolean }) {
  const { t } = useTranslation()
  const { id: tenantId, canEdit } = useTenant()
  const tasks = useTasks()?.filter((x) => (hiveId ? x.hiveId === hiveId : x.apiaryId === apiaryId))
  const { open, done, onTick } = useTicked(tasks)
  return (
    <section>
      <div className="section-head">
        <h2>{t('nav.tasks')}</h2>
        {canEdit && canAdd && (
          <Link className="button secondary" to={`/t/${tenantId}/tasks/new?${hiveId ? `hive=${hiveId}` : `apiary=${apiaryId}`}`}>
            <PlusIcon /> {t('task.new')}
          </Link>
        )}
      </div>
      {tasks && open.length === 0 && <p className="muted">{t('task.none')}</p>}
      {open.length > 0 && <TaskRows tasks={open} onTick={onTick} />}
      <DoneTasks tasks={done} onTick={onTick} />
    </section>
  )
}

interface RowsProps {
  tasks: TaskView[]
  /** Whether to name the hive or apiary. */
  showPlace?: boolean
  onTick: (id: string) => void
}

function DoneTasks(props: RowsProps) {
  const { t } = useTranslation()
  const [shown, setShown] = useState(false)
  if (props.tasks.length === 0) return null
  return (
    <div className="done-tasks">
      <button className="link-button" aria-expanded={shown} onClick={() => setShown(!shown)}>
        {t(shown ? 'task.hideDone' : 'task.showDone', { count: props.tasks.length })}
      </button>
      {shown && <TaskRows {...props} />}
    </div>
  )
}

function TaskRows({ tasks, showPlace, onTick }: RowsProps) {
  const { t } = useTranslation()
  const { pathname } = useLocation()
  const { id: tenantId, canEdit, db } = useTenant()
  const hives = useRecords('hive')
  const apiaries = useRecords('apiary')
  const today = toDateField()
  const placeOf = (x: TaskView) => (x.hiveId ? hives?.find((h) => h.id === x.hiveId) : apiaries?.find((a) => a.id === x.apiaryId))?.name

  const onToggle = async (task: TaskView) => {
    onTick(task.id)
    await update(db, tenantId, 'task', task.id, { ...taskInput(task), completedAt: task.completedAt ? undefined : new Date().toISOString() }, task.basis)
    void sync()
  }
  return (
    <ul className="rows">
      {tasks.map((x) => {
        const overdue = !x.completedAt && dueGroup(x, today) === 'overdue'
        return (
          <li key={x.id}>
            <div className="task">
              {canEdit && (
                <label className="task-check">
                  <input type="checkbox" checked={x.completedAt !== undefined} onChange={() => void onToggle(x)} aria-label={t('task.markDone', { title: x.title })} />
                </label>
              )}
              <Link className="row" to={`/t/${tenantId}/tasks/${x.id}`} state={{ back: pathname }}>
                <span className="row-main">
                  <strong className={x.completedAt ? 'task-done' : undefined}>{x.title}</strong>
                  {showPlace && placeOf(x) && <span className="muted">{placeOf(x)}</span>}
                  {(x.completedAt || x.dueOn) && <span className={overdue ? 'warn' : 'muted'}>{stateOf(t, x, today)}</span>}
                </span>
              </Link>
            </div>
            <Pending view={x} />
          </li>
        )
      })}
    </ul>
  )
}

function stateOf(t: TFunction, x: TaskView, today: string): string {
  if (x.completedAt) return t('task.doneOn', { date: formatDate(x.completedAt) })
  const group = dueGroup(x, today)
  if (group === 'today') return t('task.dueToday')
  return t(group === 'overdue' ? 'task.overdueSince' : 'task.due', { date: formatDay(x.dueOn!) })
}

export function describeTask(t: TFunction, x: Input<'task'>, names: Map<string, string>): [label: string, value: string | undefined][] {
  const place = x.hiveId ?? x.apiaryId
  return [
    [t('task.title'), x.title],
    [t('task.place'), place && (names.get(place) ?? t('common.unknown'))],
    [t('task.dueOn'), x.dueOn && formatDay(x.dueOn)],
    [t('task.done'), x.completedAt && formatDate(x.completedAt)],
    [t('common.notes'), x.notes],
  ]
}

/** The writable fields of a task as shown. */
const taskInput = (x: TaskView): Input<'task'> => ({ title: x.title, hiveId: x.hiveId, apiaryId: x.apiaryId, dueOn: x.dueOn, completedAt: x.completedAt, notes: x.notes })

function usePlaces() {
  const hives = useRecords('hive')
  const apiaries = useRecords('apiary')
  return hives && apiaries && { hives: hives.sort(byName), apiaries: apiaries.sort(byName) }
}

export function TaskNew() {
  const [query] = useSearchParams()
  const places = usePlaces()
  if (!places) return <Loading />
  const { hives, apiaries } = places
  const hiveId = hives.find((h) => h.id === query.get('hive'))?.id
  const apiaryId = apiaries.find((a) => a.id === query.get('apiary'))?.id
  return <TaskForm {...places} hiveId={hiveId} apiaryId={apiaryId} back={hiveId ? `hives/${hiveId}` : apiaryId ? `apiaries/${apiaryId}` : 'tasks'} />
}

export function Task() {
  const { t } = useTranslation()
  const { id: tenantId, canEdit } = useTenant()
  const { taskId } = useParams()
  const { state } = useLocation()
  const tasks = useTasks()
  const places = usePlaces()
  if (!tasks || !places) return <Loading />
  const task = tasks.find((x) => x.id === taskId)
  if (!task) return <NotFound />
  const base = `/t/${tenantId}/`
  const from = (state as { back?: string } | null)?.back
  const back = from?.startsWith(base) ? from.slice(base.length) : 'tasks'
  if (canEdit) return <TaskForm key={task.id} {...places} task={task} hiveId={task.hiveId} apiaryId={task.apiaryId} back={back} />
  return (
    <Page title={t('types.task')} back={base + back}>
      <Values items={describeTask(t, task, new Map([...places.hives, ...places.apiaries].map((p) => [p.id, p.name])))} />
    </Page>
  )
}

interface FormProps {
  hives: View<'hive'>[]
  apiaries: View<'apiary'>[]
  task?: TaskView
  hiveId?: string
  apiaryId?: string
  back: string
}

function TaskForm({ hives, apiaries, task: current, hiveId, apiaryId, back: backPath }: FormProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { id: tenantId, db } = useTenant()
  const [task] = useState(current) // as it was when the form was opened
  const [title, setTitle] = useState(task?.title ?? '')
  const [place, setPlace] = useState(hiveId ?? apiaryId ?? '')
  const [dueOn, setDueOn] = useState(task?.dueOn ?? '')
  const [done, setDone] = useState(task?.completedAt !== undefined)
  const [notes, setNotes] = useState(task?.notes ?? '')
  const [submitted, setSubmitted] = useState(false)
  const back = `/t/${tenantId}/${backPath}`

  const onSubmit = async (event: FormEvent) => {
    event.preventDefault()
    setSubmitted(true)
    if (!title.trim()) return
    const isHive = hives.some((h) => h.id === place)
    const input: Input<'task'> = {
      title: title.trim(),
      hiveId: isHive ? place : undefined,
      apiaryId: isHive ? undefined : optional(place),
      dueOn: optional(dueOn),
      completedAt: done ? (task?.completedAt ?? new Date().toISOString()) : undefined,
      notes: optional(notes),
    }
    if (task) await update(db, tenantId, 'task', task.id, input, task.basis)
    else await create(db, tenantId, 'task', input)
    void sync()
    await navigate(back, { replace: true })
  }
  const onDelete = async () => {
    if (!current || !confirm(t('task.confirmDelete', { title: current.title }))) return
    await remove(db, tenantId, 'task', current.id, current.basis)
    void sync()
    await navigate(back, { replace: true })
  }
  return (
    <Page title={t(task ? 'types.task' : 'task.new')} back={back}>
      {current && <Pending view={current} />}
      <form onSubmit={(e) => void onSubmit(e)}>
        <TextField label={t('task.title')} maxLength={200} value={title} onChange={setTitle} error={submitted && !title.trim() ? t('common.required') : undefined} autoFocus={!task} />
        <Field label={t('task.place')} optional>
          {(props) => (
            <select {...props} value={place} onChange={(e) => setPlace(e.target.value)}>
              <option value="">{t('task.noPlace')}</option>
              <optgroup label={t('nav.hives')}>
                {hives
                  .filter((h) => h.status === 'active' || h.id === place)
                  .map((h) => (
                    <option key={h.id} value={h.id}>
                      {h.name}
                    </option>
                  ))}
              </optgroup>
              <optgroup label={t('nav.apiaries')}>
                {apiaries.map((a) => (
                  <option key={a.id} value={a.id}>
                    {a.name}
                  </option>
                ))}
              </optgroup>
            </select>
          )}
        </Field>
        <TextField label={t('task.dueOn')} optional type="date" value={dueOn} onChange={setDueOn} />
        {task && (
          <label className="check">
            <input type="checkbox" checked={done} onChange={(e) => setDone(e.target.checked)} /> {t('task.done')}
          </label>
        )}
        <NotesField value={notes} onChange={setNotes} />
        <FormButtons back={back} />
      </form>
      {task && (
        <section className="danger">
          <button className="button danger-button" onClick={() => void onDelete()}>
            {t('common.delete')}
          </button>
        </section>
      )}
    </Page>
  )
}
