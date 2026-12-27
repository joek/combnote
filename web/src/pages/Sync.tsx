import { useLiveQuery } from 'dexie-react-hooks'
import type { TFunction } from 'i18next'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import type { Change, Database, Key, RecordRow, Upload } from '../data/db'
import { byTime, defaultFramesPerLayer } from '../data/hive'
import { discardUpload, retryUpload, unsent } from '../data/photos'
import { logIn, sync, useSession } from '../data/session'
import { discard, keyOf, list, retry } from '../data/store'
import type { Input, RecordType } from '../data/types'
import { toInput } from '../data/types'
import { formatDate, formatTime } from '../ui/format'
import { Page } from '../ui/Page'
import { problemText } from '../ui/problem'
import { describeFeeding } from './Feedings'
import { describeHarvest } from './Harvests'
import { describeInspection } from './Inspections'
import { describePhoto } from './Photos'
import { describeProduct } from './Products'
import { describeQueen } from './Queens'
import { describeTag } from './Tags'
import { describeTask } from './Tasks'
import { describeTreatment } from './Treatments'
import { describeCount } from './VarroaCounts'

export function SyncPage() {
  const { t } = useTranslation()
  const { db, me, sync: state, error } = useSession()
  const data = useLiveQuery(async () => {
    if (!db) return undefined
    const { changes, uploads, count } = await unsent(db)
    const rows = await db.records.bulkGet(changes.map(keyOf))
    const synced = (await db.tenants.toArray()).map((s) => s.syncedAt)
    return {
      changes: await Promise.all(changes.map(async (change, i) => ({ change, row: rows[i], name: await nameOf(db, keyOf(change)) }))),
      uploads: await Promise.all(uploads.map(async (upload) => ({ upload, name: await nameOf(db, [upload.tenantId, 'photo', upload.id]) }))),
      count,
      synced,
    }
  }, [db])
  // The oldest time, because the operations are synchronised one after the other.
  const last = data?.synced.length && data.synced.every((s) => s !== undefined) ? Math.min(...(data.synced as number[])) : undefined
  const problems = data?.changes.filter(({ change }) => change.problem) ?? []
  const waiting = data?.changes.filter(({ change }) => !change.problem) ?? []
  const refused = data?.uploads.filter(({ upload }) => upload.problem) ?? []
  const uploading = data?.uploads.filter(({ upload }) => !upload.problem) ?? []
  const several = (me?.memberships.length ?? 0) > 1
  const tenantName = (id: string) => (several ? me?.memberships.find((m) => m.tenant.id === id)?.tenant.name : undefined)

  return (
    <Page title={t('sync.title')} back="/">
      <p className="lead" role="status">
        {state === 'idle' && data?.count ? t('sync.unsent', { count: data.count }) : t(`sync.${state}`, { reason: error && problemText(t, error) })}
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
      {problems.length + refused.length > 0 && db && (
        <section>
          <h2>{t('sync.decide', { count: problems.length + refused.length })}</h2>
          <ul className="cards">
            {problems.map(({ change, row, name }) => (
              <ProblemCard key={keyOf(change).join()} db={db} change={change} row={row} name={name ?? t(`types.${change.type}`)} tenant={tenantName(change.tenantId)} />
            ))}
            {refused.map(({ upload, name }) => (
              <UploadCard key={upload.id} db={db} upload={upload} name={name ?? t('types.photo')} tenant={tenantName(upload.tenantId)} />
            ))}
          </ul>
        </section>
      )}
      {waiting.length + uploading.length > 0 && (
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
            {uploading.map(({ upload, name }) => (
              <li key={upload.id} className="row">
                <span className="row-main">
                  <strong>{name ?? t('types.photo')}</strong>
                  <span className="muted">{[t('types.photo'), tenantName(upload.tenantId)].filter(Boolean).join(', ')}</span>
                </span>
                <span className="muted">{t('sync.op.create')}</span>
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
  const paths: Partial<Record<RecordType, string>> = {
    hive: 'hives',
    apiary: 'apiaries',
    inspection: `hives/${hiveId}/inspections`,
    varroa_count: 'varroa-counts',
    treatment: 'treatments',
    treatment_product: 'products',
    feeding: 'feedings',
    harvest: 'harvests',
    task: 'tasks',
    queen: 'queens',
    photo: 'photos',
  }
  const path = paths[type]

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

/** A photo whose image the server did not accept. */
function UploadCard({ db, upload, name, tenant }: { db: Database; upload: Upload; name: string; tenant?: string }) {
  const { t } = useTranslation()
  const onDiscard = async () => {
    if (!confirm(t('photo.confirmDiscard'))) return
    await discardUpload(db, upload)
    void sync()
  }
  const onRetry = async () => {
    await retryUpload(db, upload)
    void sync()
  }
  return (
    <li className="card">
      <h3>{name}</h3>
      <p className="muted">{[t('types.photo'), tenant].filter(Boolean).join(', ')}</p>
      <p>{problemText(t, upload.problem!.code)}</p>
      <div className="form-buttons">
        <button className="button" onClick={() => void onRetry()}>
          {t('common.retry')}
        </button>
        <button className="button secondary" onClick={() => void onDiscard()}>
          {t('photo.discard')}
        </button>
        <Link className="button secondary" to={`/t/${upload.tenantId}/photos/${upload.id}`}>
          {t('sync.open')}
        </Link>
      </div>
    </li>
  )
}

/** The fields in which my version differs from the one on the server. */
function Differences({ db, change, row }: { db: Database; change: Change; row: RecordRow }) {
  const { t } = useTranslation()
  const names = useLiveQuery(async () => {
    const places = [...(await list(db, change.tenantId, 'apiary')), ...(await list(db, change.tenantId, 'hive')), ...(await list(db, change.tenantId, 'treatment_product'))]
    return new Map(places.map((p) => [p.id, p.name]))
  }, [db, change.tenantId])
  if (!names) return null
  const describe = { hive: describeHive, apiary: describeApiary, inspection: describeInspection, photo: describePhoto, varroa_count: describeCount, treatment: describeTreatment, treatment_product: describeProduct, feeding: describeFeeding, harvest: describeHarvest, task: describeTask, queen: describeQueen, tag: describeTag }[change.type as string]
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

/** Names a record. Inspections, queens, photos and the like are named after what they belong to. */
async function nameOf(db: Database, key: Key): Promise<string | undefined> {
  const [tenantId] = key
  const content = { ...(await db.records.get(key))?.data, ...(await db.changes.get(key))?.input } as Partial<
    Pick<Input<'hive'>, 'name'> & Pick<Input<'task'>, 'title'> & Input<'photo'> & Pick<Input<'inspection'>, 'hiveId' | 'inspectedAt'> & Pick<Input<'varroa_count'>, 'countedAt'> & Pick<Input<'treatment'>, 'applications'> & Pick<Input<'feeding'>, 'fedAt'> & Pick<Input<'harvest'>, 'harvestedAt'> & Pick<Input<'tag'>, 'value'>
  >
  if (content.ownerType && content.ownerId) return nameOf(db, [tenantId, content.ownerType, content.ownerId])
  const date = content.inspectedAt ?? content.countedAt ?? content.applications?.[0]?.appliedAt ?? content.fedAt ?? content.harvestedAt
  const own = content.name ?? content.title ?? content.value
  if (own || !content.hiveId) return own
  return [await nameOf(db, [tenantId, 'hive', content.hiveId]), date && formatDate(date)].filter(Boolean).join(', ') || undefined
}
