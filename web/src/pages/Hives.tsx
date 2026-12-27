import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useParams } from 'react-router'
import type { Schemas } from '../api/client'
import { byTime } from '../data/hive'
import { currentQueens } from '../data/queens'
import { sync } from '../data/session'
import { remove, update, type View } from '../data/store'
import type { Input } from '../data/types'
import { useRecords, useTenant } from '../ui/context'
import { byName, formatDate } from '../ui/format'
import { HiveStack } from '../ui/HiveStack'
import { PlusIcon, WarnIcon } from '../ui/icons'
import { Loading, NotFound, Page, Pending } from '../ui/Page'
import { FeedingList } from './Feedings'
import { HarvestList } from './Harvests'
import { HiveList } from './HiveList'
import { InspectionList } from './Inspections'
import { PhotoSection } from './Photos'
import { QueenList, QueenName } from './Queens'
import { TagSection } from './Tags'
import { TaskSection } from './Tasks'
import { TreatmentList } from './Treatments'
import { CountList } from './VarroaCounts'

export function Hives() {
  const { t } = useTranslation()
  const { id: tenantId, canEdit } = useTenant()
  const apiaries = useRecords('apiary')
  const hives = useRecords('hive')
  const [search, setSearch] = useState('')
  const [all, setAll] = useState(false)
  if (!apiaries || !hives) return <Loading />
  const base = `/t/${tenantId}`

  if (hives.length === 0) {
    const first = apiaries.length === 0
    return (
      <Page title={t('nav.hives')}>
        <div className="empty">
          <HiveStack brood={{ layers: 2, frames: 20, status: 'ok' }} honey={{ layers: 1, frames: 10, status: 'ok' }} />
          <h2>{t(first ? 'apiary.empty' : 'hive.empty')}</h2>
          <p>{t(first ? 'apiary.emptyHelp' : 'hive.emptyHelp')}</p>
          {canEdit && (
            <Link className="button" to={first ? `${base}/apiaries/new` : `${base}/hives/new`}>
              <PlusIcon /> {t(first ? 'apiary.new' : 'hive.new')}
            </Link>
          )}
        </div>
      </Page>
    )
  }

  const wanted = search.trim().toLocaleLowerCase()
  const visible = hives.filter((h) => (all || h.status === 'active') && h.name.toLocaleLowerCase().includes(wanted))
  const places = [...apiaries].sort(byName).filter((a) => visible.some((h) => h.apiaryId === a.id))
  const elsewhere = visible.filter((h) => !apiaries.some((a) => a.id === h.apiaryId))
  return (
    <Page
      title={t('nav.hives')}
      actions={
        canEdit && (
          <Link className="button" to={`${base}/hives/new`}>
            <PlusIcon /> {t('hive.new')}
          </Link>
        )
      }
    >
      <div className="filters">
        <input type="search" value={search} onChange={(e) => setSearch(e.target.value)} placeholder={t('hive.search')} aria-label={t('hive.search')} />
        {hives.some((h) => h.status !== 'active') && (
          <label className="check">
            <input type="checkbox" checked={all} onChange={(e) => setAll(e.target.checked)} /> {t('hive.showAll')}
          </label>
        )}
      </div>
      {visible.length === 0 && <p className="muted">{t('hive.noneFound')}</p>}
      {places.map((a) => (
        <section key={a.id}>
          <h2>
            <Link to={`${base}/apiaries/${a.id}`}>{a.name}</Link>
          </h2>
          <HiveList hives={visible.filter((h) => h.apiaryId === a.id)} />
        </section>
      ))}
      {elsewhere.length > 0 && (
        <section>
          <h2>{t('common.unknown')}</h2>
          <HiveList hives={elsewhere} />
        </section>
      )}
    </Page>
  )
}

export function Hive() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { id: tenantId, canEdit, db } = useTenant()
  const { hiveId } = useParams()
  const apiaries = useRecords('apiary')
  const hives = useRecords('hive')
  const treatments = useRecords('treatment')
  const queens = useRecords('queen')
  if (!apiaries || !hives || !treatments || !queens) return <Loading />
  const hive = hives.find((h) => h.id === hiveId)
  if (!hive) return <NotFound />

  const base = `/t/${tenantId}/hives`
  const apiaryName = (id: string) => apiaries.find((a) => a.id === id)?.name ?? t('common.unknown')
  const splits = hives.filter((h) => h.splitFromHiveId === hive.id)
  const merged = hives.filter((h) => h.mergedIntoHiveId === hive.id)
  const placements = byTime(hive.placements)
  const reason = splits.length + merged.length > 0 ? t('hive.inUse') : treatments.some((x) => x.hiveId === hive.id) ? t('hive.hasTreatments') : undefined

  const onDelete = async () => {
    if (!confirm(t('hive.confirmDelete', { name: hive.name }))) return
    await remove(db, tenantId, 'hive', hive.id, hive.basis)
    void sync()
    await navigate(base, { replace: true })
  }
  const onUndoMove = async () => {
    if (!confirm(t('hive.confirmUndoMove', { name: apiaryName(hive.apiaryId) }))) return
    await update(db, tenantId, 'hive', hive.id, { ...hiveInput(hive), placements: placements.slice(0, -1) }, hive.basis)
    void sync()
  }
  const related = (label: string, ids: string[]) =>
    ids.length > 0 && (
      <div>
        <dt>{label}</dt>
        <dd className="links">
          {ids.map((id) => {
            const other = hives.find((h) => h.id === id)
            return other ? (
              <Link key={id} to={`${base}/${id}`}>
                {other.name}
              </Link>
            ) : (
              <span key={id}>{t('common.unknown')}</span>
            )
          })}
        </dd>
      </div>
    )

  return (
    <Page
      title={hive.name}
      back={base}
      actions={
        canEdit && (
          <Link className="button secondary" to={`${base}/${hive.id}/edit`}>
            {t('common.edit')}
          </Link>
        )
      }
    >
      <Pending view={hive} />
      <div className="hive-detail">
        <HiveStack brood={hive.broodState} honey={hive.honeyState} />
        <dl>
          <div>
            <dt>{t('hive.apiary')}</dt>
            <dd>
              <Link to={`/t/${tenantId}/apiaries/${hive.apiaryId}`}>{apiaryName(hive.apiaryId)}</Link>
            </dd>
          </div>
          {hive.kind && (
            <div>
              <dt>{t('hive.kind')}</dt>
              <dd>{t(`hive.kinds.${hive.kind}`)}</dd>
            </div>
          )}
          {currentQueens(queens, hive.id).map((q) => (
            <div key={q.id}>
              <dt>{t('types.queen')}</dt>
              <dd>
                <Link to={`/t/${tenantId}/queens/${q.id}`}>
                  <QueenName queen={q} />
                </Link>
              </dd>
            </div>
          ))}
          {hive.status !== 'active' && hive.statusChangedAt && (
            <div>
              <dt>{t(`hive.statusDate.${hive.status}`)}</dt>
              <dd>{formatDate(hive.statusChangedAt)}</dd>
            </div>
          )}
          {related(t('hive.mergedInto'), hive.mergedIntoHiveId ? [hive.mergedIntoHiveId] : [])}
          {related(t('hive.splitFrom'), hive.splitFromHiveId ? [hive.splitFromHiveId] : [])}
          {related(t('hive.splits'), splits.map((h) => h.id))}
          {related(t('hive.mergedHere'), merged.map((h) => h.id))}
          {hive.honeyState && <Section label={t('hive.honey')} state={hive.honeyState} />}
          {hive.broodState && <Section label={t('hive.brood')} state={hive.broodState} />}
        </dl>
      </div>
      {hive.notes && <p className="notes">{hive.notes}</p>}
      <TaskSection hiveId={hive.id} canAdd={hive.status === 'active'} />
      <InspectionList hive={hive} />
      <CountList hive={hive} />
      <TreatmentList hive={hive} />
      <FeedingList hive={hive} />
      <HarvestList hive={hive} />
      <QueenList hive={hive} />
      <TagSection hive={hive} />
      <PhotoSection ownerType="hive" ownerId={hive.id} />
      <section>
        <div className="section-head">
          <h2>{t('hive.history')}</h2>
          {canEdit && hive.status === 'active' && (
            <Link className="button secondary" to={`${base}/${hive.id}/move`}>
              {t('hive.move')}
            </Link>
          )}
        </div>
        <ol className="history">
          {placements
            .map((p, i) => {
              const next = placements[i + 1]
              return (
                <li key={p.since}>
                  <strong>{apiaryName(p.apiaryId)}</strong>
                  <span className="muted">
                    {next
                      ? t('hive.fromTo', { from: formatDate(p.since), to: formatDate(next.since) })
                      : t('hive.sinceDate', { date: formatDate(p.since) })}
                  </span>
                </li>
              )
            })
            .reverse()}
        </ol>
        {canEdit && placements.length > 1 && (
          <button className="link-button" onClick={() => void onUndoMove()}>
            {t('hive.undoMove')}
          </button>
        )}
      </section>
      {canEdit && (
        <section className="danger">
          {reason ? (
            <p className="muted">{reason}</p>
          ) : (
            <button className="button danger-button" onClick={() => void onDelete()}>
              {t('common.delete')}
            </button>
          )}
        </section>
      )}
    </Page>
  )
}

function Section({ label, state }: { label: string; state: Schemas['SectionState'] }) {
  const { t } = useTranslation()
  return (
    <div>
      <dt>{label}</dt>
      <dd>
        {t('hive.layersValue', { count: state.layers })}, {t('hive.framesValue', { count: state.frames })}
        {state.status !== 'ok' && (
          <span className={`section-note${state.status === 'unexplained' ? ' warn' : ''}`}>
            {state.status === 'unexplained' && <WarnIcon />} {t(`hive.${state.status}`)}
          </span>
        )}
      </dd>
    </div>
  )
}

/** The writable fields of a hive as shown. */
export function hiveInput(hive: View<'hive'>): Input<'hive'> {
  return {
    name: hive.name,
    kind: hive.kind,
    status: hive.status,
    statusChangedAt: hive.statusChangedAt,
    placements: hive.placements,
    broodSetup: hive.broodSetup,
    honeySetup: hive.honeySetup,
    splitFromHiveId: hive.splitFromHiveId,
    mergedIntoHiveId: hive.mergedIntoHiveId,
    notes: hive.notes,
  }
}
