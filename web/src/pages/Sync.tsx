import { useLiveQuery } from 'dexie-react-hooks'
import type { TFunction } from 'i18next'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import type { Change, Database, RecordRow } from '../data/db'
import { byTime, defaultFramesPerLayer } from '../data/hive'
import { logIn, sync, useSession } from '../data/session'
import { discard, keyOf, list, retry } from '../data/store'
import type { Input, Stored } from '../data/types'
import { toInput } from '../data/types'
import { formatDate, formatTime } from '../ui/format'
import { Page } from '../ui/Page'
import { problemText } from '../ui/problem'
import { describeInspection } from './Inspections'

export function SyncPage() {
  const { t } = useTranslation()
  const { db, me, sync: state, error } = useSession()
  const data = useLiveQuery(async () => {
    if (!db) return undefined
    const changes = await db.changes.orderBy(':id').toArray()
    const rows = await db.records.bulkGet(changes.map(keyOf))
    // An inspection is named after its hive.
    const hives = new Map<string, string>()
    for (const { tenantId, input } of changes) {
      const hiveId = (input as Partial<Input<'inspection'>> | undefined)?.hiveId
      if (hiveId && !hives.has(hiveId)) {
        const change = await db.changes.get([tenantId, 'hive', hiveId])
        const row = await db.records.get([tenantId, 'hive', hiveId])
        hives.set(hiveId, (change && nameOf(change)) ?? (row?.data as Stored<'hive'> | undefined)?.name ?? '')
      }
    }
    const synced = (await db.tenants.toArray()).map((s) => s.syncedAt)
    return { changes: changes.map((change, i) => ({ change, row: rows[i], name: nameOf(change, rows[i], hives) })), synced }
  }, [db])
  // The oldest time, because the operations are synchronised one after the other.
  const last = data?.synced.length && data.synced.every((s) => s !== undefined) ? Math.min(...(data.synced as number[])) : undefined
  const problems = data?.changes.filter(({ change }) => change.problem) ?? []
  const waiting = data?.changes.filter(({ change }) => !change.problem) ?? []
  const several = (me?.memberships.length ?? 0) > 1
  const tenantName = (id: string) => (several ? me?.memberships.find((m) => m.tenant.id === id)?.tenant.name : undefined)

  return (
    <Page title={t('sync.title')} back="/">
      <p className="lead" role="status">
        {state === 'idle' && data?.changes.length ? t('sync.unsent', { count: data.changes.length }) : t(`sync.${state}`, { reason: error && problemText(t, error) })}
      </p>
      <p className="muted">{last ? t('sync.last', { when: formatTime(last) }) : t('sync.never')}</p>
      {state === 'expired' ? (
        <button className="button" onClick={() => logIn()}>
          {t('login.button')}
        </button>
      ) : (
        <button className="button" onClick={() => void sync()} disabled={state === 'running'}>
          {t('sync.now')}
        </button>
      )}
      {problems.length > 0 && db && (
        <section>
          <h2>{t('sync.decide', { count: problems.length })}</h2>
          <ul className="cards">
            {problems.map(({ change, row, name }) => (
              <ProblemCard key={keyOf(change).join()} db={db} change={change} row={row} name={name ?? t(`types.${change.type}`)} tenant={tenantName(change.tenantId)} />
            ))}
          </ul>
        </section>
      )}
      {waiting.length > 0 && (
        <section>
          <h2>{t('sync.waiting')}</h2>
          <ul className="rows">
            {waiting.map(({ change, name }) => (
              <li key={keyOf(change).join()} className="row">
                <span className="row-main">
                  <strong>{name ?? t(`types.${change.type}`)}</strong>
                  <span className="muted">{[t(`types.${change.type}`), tenantName(change.tenantId)].filter(Boolean).join(', ')}</span>
                </span>
                <span className="muted">{t(`sync.op.${change.op}`)}</span>
              </li>
            ))}
          </ul>
        </section>
      )}
    </Page>
  )
}

function ProblemCard({ db, change, row, name, tenant }: { db: Database; change: Change; row?: RecordRow; name: string; tenant?: string }) {
  const { t } = useTranslation()
  const { type } = change
  const conflict = change.problem!.code === 'version_mismatch'
  const gone = ['not_found', 'id_deleted'].includes(change.problem!.code)
  const hiveId = (change.input as Partial<Input<'inspection'>> | undefined)?.hiveId
  const path = type === 'hive' ? 'hives' : type === 'apiary' ? 'apiaries' : type === 'inspection' ? `hives/${hiveId}/inspections` : undefined

  const onDiscard = async () => {
    if (!confirm(t('sync.confirmDiscard', { name }))) return
    await discard(db, keyOf(change))
    void sync()
  }
  const onRetry = async () => {
    await retry(db, keyOf(change))
    void sync()
  }
  return (
    <li className="card">
      <h3>{name}</h3>
      <p className="muted">{[t(`types.${type}`), tenant, t(`sync.op.${change.op}`)].filter(Boolean).join(', ')}</p>
      <p>{conflict ? t('sync.conflict') : problemText(t, change.problem!.code)}</p>
      {conflict && change.op === 'update' && row && <Differences db={db} change={change} row={row} />}
      <div className="form-buttons">
        {!gone && (
          <button className="button" onClick={() => void onRetry()}>
            {t(conflict ? 'sync.keepMine' : 'common.retry')}
          </button>
        )}
        <button className="button secondary" onClick={() => void onDiscard()}>
          {t(conflict ? 'sync.keepTheirs' : 'sync.discard')}
        </button>
        {path && !gone && change.op !== 'delete' && (
          <Link className="button secondary" to={`/t/${change.tenantId}/${path}/${change.id}`}>
            {t('sync.open')}
          </Link>
        )}
      </div>
    </li>
  )
}

/** The fields in which my version differs from the one on the server. */
function Differences({ db, change, row }: { db: Database; change: Change; row: RecordRow }) {
  const { t } = useTranslation()
  const names = useLiveQuery(async () => {
    const places = [...(await list(db, change.tenantId, 'apiary')), ...(await list(db, change.tenantId, 'hive'))]
    return new Map(places.map((p) => [p.id, p.name]))
  }, [db, change.tenantId])
  if (!names) return null
  const describe = { hive: describeHive, apiary: describeApiary, inspection: describeInspection }[change.type as string]
  if (!describe) return null
  const mine = describe(t, change.input as never, names)
  const theirs = describe(t, toInput(change.type, row.data) as never, names)
  const different = mine.map((m, i) => ({ label: m[0], mine: m[1], theirs: theirs[i]![1] })).filter((d) => d.mine !== d.theirs)
  return (
    <table className="differences">
      <thead>
        <tr>
          <td />
          <th scope="col">{t('sync.mine')}</th>
          <th scope="col">{t('sync.theirs')}</th>
        </tr>
      </thead>
      <tbody>
        {different.map((d) => (
          <tr key={d.label}>
            <th scope="row">{d.label}</th>
            <td>{d.mine || '–'}</td>
            <td>{d.theirs || '–'}</td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}

type Described = [label: string, value: string | undefined][]
type Names = Map<string, string>

function describeApiary(t: TFunction, a: Input<'apiary'>): Described {
  return [
    [t('common.name'), a.name],
    [t('apiary.address'), a.address],
    [t('apiary.latitude'), a.latitude?.toString()],
    [t('apiary.longitude'), a.longitude?.toString()],
    [t('common.notes'), a.notes],
  ]
}

function describeHive(t: TFunction, h: Input<'hive'>, names: Names): Described {
  const nameOfId = (id: string | undefined) => id && (names.get(id) ?? t('common.unknown'))
  const setup = (s: Input<'hive'>['broodSetup']) =>
    s && `${t('hive.layersValue', { count: s.initialLayers })}, ${t('hive.framesValue', { count: s.initialFrames })} (${t('hive.framesPerLayer')}: ${s.framesPerLayer ?? defaultFramesPerLayer})`
  return [
    [t('common.name'), h.name],
    [t('hive.kind'), h.kind && t(`hive.kinds.${h.kind}`)],
    [t('hive.status'), [t(`hive.statuses.${h.status}`), h.statusChangedAt && formatDate(h.statusChangedAt)].filter(Boolean).join(', ')],
    [t('hive.mergedInto'), nameOfId(h.mergedIntoHiveId)],
    [t('hive.splitFrom'), nameOfId(h.splitFromHiveId)],
    [t('hive.history'), byTime(h.placements).map((p) => `${nameOfId(p.apiaryId)} (${formatDate(p.since)})`).join(' → ')],
    [t('hive.honey'), setup(h.honeySetup)],
    [t('hive.brood'), setup(h.broodSetup)],
    [t('common.notes'), h.notes],
  ]
}

function nameOf(change: Change, row?: RecordRow, hives?: Map<string, string>): string | undefined {
  const content = { ...row?.data, ...change.input } as { name?: string; title?: string; hiveId?: string; inspectedAt?: string }
  if (content.inspectedAt && content.hiveId) return [hives?.get(content.hiveId), formatDate(content.inspectedAt)].filter(Boolean).join(', ')
  return content.name ?? content.title
}
