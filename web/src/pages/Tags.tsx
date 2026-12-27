import type { TFunction } from 'i18next'
import type { FormEvent } from 'react'
import { useEffect, useEffectEvent, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useSearchParams } from 'react-router'
import { sync, useSession } from '../data/session'
import { create, list, update, type View } from '../data/store'
import { findTag } from '../data/tags'
import type { Input } from '../data/types'
import { nfcScanner, qrScanner, type ScanProblem, type TagRead, type TagScanner } from '../scan/scanners'
import { useRecords, useTenant } from '../ui/context'
import { SelectField, TextField } from '../ui/forms'
import { byName } from '../ui/format'
import { PlusIcon } from '../ui/icons'
import { Loading, NotFound, Page, Pending } from '../ui/Page'

type Hive = View<'hive'>
type TagView = View<'tag'>

/** The tags of a hive, as part of its page. */
export function TagSection({ hive }: { hive: Hive }) {
  const { t } = useTranslation()
  const { id: tenantId, canEdit, db } = useTenant()
  const tags = useRecords('tag')?.filter((x) => x.hiveId === hive.id)
  const onRelease = async (tag: TagView) => {
    if (!confirm(t('tag.confirmRelease', { name: hive.name }))) return
    await update(db, tenantId, 'tag', tag.id, { type: tag.type, value: tag.value }, tag.basis)
    void sync()
  }
  return (
    <section>
      <div className="section-head">
        <h2>{t('tag.list')}</h2>
        {canEdit && hive.status === 'active' && (
          <Link className="button secondary" to={`/t/${tenantId}/scan?hive=${hive.id}`}>
            <PlusIcon /> {t('tag.add')}
          </Link>
        )}
      </div>
      {tags?.length === 0 && <p className="muted">{t('tag.none')}</p>}
      {tags && tags.length > 0 && (
        <ul className="rows">
          {tags.map((x) => (
            <li key={x.id}>
              <div className="row">
                <span className="row-main">
                  <strong>{x.value}</strong>
                  <span className="muted">{t(`tag.types.${x.type}`)}</span>
                </span>
                {canEdit && (
                  <button className="link-button" onClick={() => void onRelease(x)}>
                    {t('tag.release')}
                  </button>
                )}
              </div>
              <Pending view={x} />
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}

export function describeTag(t: TFunction, x: Input<'tag'>, names: Map<string, string>): [label: string, value: string | undefined][] {
  return [
    [t('tag.type'), t(`tag.types.${x.type}`)],
    [t('tag.value'), x.value],
    [t('types.hive'), x.hiveId && (names.get(x.hiveId) ?? t('common.unknown'))],
  ]
}

/** Reads a tag. Without a hive in the address, it opens the hive of the tag; otherwise the tag is assigned to that hive. */
export function Scan() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { id: tenantId, canEdit, db } = useTenant()
  const { me } = useSession()
  const [query] = useSearchParams()
  const hives = useRecords('hive')
  const tags = useRecords('tag')
  const [read, setRead] = useState<TagRead>()
  const busy = useRef(false)
  if (!hives || !tags) return <Loading />
  const wanted = query.get('hive')
  const target = hives.find((h) => h.id === wanted)
  if (wanted && (!target || !canEdit)) return <NotFound />
  const base = `/t/${tenantId}/hives`
  const back = target ? `${base}/${target.id}` : base

  /** The tag as stored, and the hive it is on. */
  const lookUp = (tag: TagRead) => {
    const known = findTag(tags, tag)
    return { known, hive: hives.find((h) => h.id === known?.hiveId) }
  }
  const assign = async (tag: TagRead, hive: Hive) => {
    const { known } = lookUp(tag)
    if (known) await update(db, tenantId, 'tag', known.id, { type: known.type, value: known.value, hiveId: hive.id }, known.basis)
    else await create(db, tenantId, 'tag', { ...tag, hiveId: hive.id })
    void sync()
    await navigate(`${base}/${hive.id}`, { replace: true })
  }
  const findElsewhere = async (tag: TagRead) => {
    for (const { tenant } of me?.memberships ?? []) {
      if (tenant.id === tenantId) continue
      const hiveId = findTag(await list(db, tenant.id, 'tag'), tag)?.hiveId
      if (hiveId && (await list(db, tenant.id, 'hive')).some((h) => h.id === hiveId)) return `/t/${tenant.id}/hives/${hiveId}`
    }
    return undefined
  }
  const onRead = async (tag: TagRead) => {
    if (busy.current) return // the scanner can report a tag several times
    busy.current = true
    try {
      navigator.vibrate?.(80)
      const { hive } = lookUp(tag)
      if (target) {
        if (hive && hive.id !== target.id) setRead(tag)
        else await assign(tag, target)
        return
      }
      const path = hive ? `${base}/${hive.id}` : await findElsewhere(tag)
      if (path) await navigate(path, { replace: true })
      else setRead(tag)
    } finally {
      busy.current = false
    }
  }

  const title = target ? t('tag.addTo', { name: target.name }) : t('tag.scan')
  if (read) {
    const owner = lookUp(read).hive
    return (
      <Page title={title} back={back}>
        <div className="form">
          <p>
            {t(`tag.types.${read.type}`)}: <strong className="tag-value">{read.value}</strong>
          </p>
          {target ? (
            <>
              <p>{t('tag.onOther', { name: owner?.name ?? t('common.unknown') })}</p>
              <div className="form-buttons">
                <button className="button" onClick={() => void assign(read, target)}>
                  {t('tag.move', { name: target.name })}
                </button>
                <button className="button secondary" onClick={() => setRead(undefined)}>
                  {t('tag.scanOther')}
                </button>
              </div>
            </>
          ) : (
            <Unassigned hives={hives} canEdit={canEdit} onAssign={(hive) => void assign(read, hive)} onAgain={() => setRead(undefined)} />
          )}
        </div>
      </Page>
    )
  }
  return (
    <Page title={title} back={back}>
      <Scanner scanner={nfcScanner} kind="nfc" onRead={(tag) => void onRead(tag)} />
      <Scanner scanner={qrScanner} kind="qr" onRead={(tag) => void onRead(tag)} />
      <ManualEntry assigning={target !== undefined} onRead={(tag) => void onRead(tag)} />
    </Page>
  )
}

function Unassigned({ hives, canEdit, onAssign, onAgain }: { hives: Hive[]; canEdit: boolean; onAssign: (hive: Hive) => void; onAgain: () => void }) {
  const { t } = useTranslation()
  const [hiveId, setHiveId] = useState('')
  const active = hives.filter((h) => h.status === 'active').sort(byName)
  const onSubmit = (event: FormEvent) => {
    event.preventDefault()
    const hive = active.find((h) => h.id === hiveId)
    if (hive) onAssign(hive)
  }
  return (
    <>
      <p>{t('tag.unassigned')}</p>
      {canEdit && active.length > 0 && (
        <form onSubmit={onSubmit}>
          <SelectField label={t('types.hive')} value={hiveId} onChange={setHiveId} placeholder={t('hive.choose')} options={active.map((h) => ({ value: h.id, label: h.name }))} />
          <div>
            <button className="button">{t('tag.assign')}</button>
          </div>
        </form>
      )}
      <div>
        <button className="button secondary" onClick={onAgain}>
          {t('tag.scanOther')}
        </button>
      </div>
    </>
  )
}

/** One way of scanning. It starts by itself once the user has allowed it. */
function Scanner({ scanner, kind, onRead }: { scanner: TagScanner; kind: 'nfc' | 'qr'; onRead: (tag: TagRead) => void }) {
  const { t } = useTranslation()
  const [available, setAvailable] = useState<boolean>()
  const [active, setActive] = useState(false)
  const [problem, setProblem] = useState<ScanProblem>()
  const video = useRef<HTMLVideoElement>(null)
  useEffect(() => {
    let left = false
    void (async () => {
      const [usable, allowed] = [await scanner.available(), await scanner.allowed()]
      if (left) return
      setAvailable(usable)
      if (usable && allowed) setActive(true)
    })()
    return () => {
      left = true
    }
  }, [scanner])

  const reported = useEffectEvent((tag: TagRead) => {
    setProblem(undefined)
    onRead(tag)
  })
  useEffect(() => {
    if (!active) return
    const controller = new AbortController()
    void scanner.scan({
      signal: controller.signal,
      video: video.current ?? undefined,
      onRead: (tag) => reported(tag),
      onProblem: (p) => {
        setProblem(p)
        if (p !== 'unreadable') setActive(false) // it has stopped and can be started again
      },
    })
    return () => controller.abort()
  }, [active, scanner])

  if (available === undefined) return null
  return (
    <section className="scanner">
      <h2>{t(`tag.types.${kind}`)}</h2>
      {!available && <p className="muted">{t(`tag.${kind}.unavailable`)}</p>}
      {available && !active && (
        <button
          className="button"
          onClick={() => {
            setProblem(undefined)
            setActive(true)
          }}
        >
          {t(`tag.${kind}.start`)}
        </button>
      )}
      {active && <p role="status">{t(`tag.${kind}.hold`)}</p>}
      {active && kind === 'qr' && <video ref={video} className="camera" muted playsInline />}
      {problem && (
        <p className="field-error" role="alert">
          {t(problem === 'failed' ? 'tag.failed' : `tag.${kind}.${problem}`)}
        </p>
      )}
    </section>
  )
}

function ManualEntry({ assigning, onRead }: { assigning: boolean; onRead: (tag: TagRead) => void }) {
  const { t } = useTranslation()
  const [value, setValue] = useState('')
  const [submitted, setSubmitted] = useState(false)
  const onSubmit = (event: FormEvent) => {
    event.preventDefault()
    setSubmitted(true)
    if (value.trim()) onRead({ type: 'manual', value: value.trim() })
  }
  return (
    <section>
      <h2>{t('tag.byHand')}</h2>
      <form onSubmit={onSubmit}>
        <TextField label={t('tag.value')} help={t('tag.valueHelp')} maxLength={200} autoComplete="off" value={value} onChange={setValue} error={submitted && !value.trim() ? t('common.required') : undefined} />
        <div>
          <button className="button secondary">{t(assigning ? 'tag.assign' : 'tag.find')}</button>
        </div>
      </form>
    </section>
  )
}
