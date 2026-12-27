import { useLiveQuery } from 'dexie-react-hooks'
import type { TFunction } from 'i18next'
import type { FormEvent } from 'react'
import { useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useParams } from 'react-router'
import type { Schemas } from '../api/client'
import type { DraftPhoto } from '../data/db'
import { addPhoto, contentPath, type Picture } from '../data/photos'
import { sync } from '../data/session'
import { remove, update, type View } from '../data/store'
import type { Input } from '../data/types'
import { useRecords, useTenant } from '../ui/context'
import { TextField } from '../ui/forms'
import { formatDate, formatTime, optional } from '../ui/format'
import { CameraIcon, ClockIcon, ImageIcon, WarnIcon } from '../ui/icons'
import { toPicture } from '../ui/image'
import { Loading, NotFound, Page, Pending } from '../ui/Page'
import { useObjectUrl } from '../ui/useObjectUrl'

type PhotoView = View<'photo'>

const inOrder = (a: PhotoView, b: PhotoView) => Date.parse(a.takenAt ?? '') - Date.parse(b.takenAt ?? '') || (a.id < b.id ? -1 : 1)

/** The photos of a record, as part of its page. */
export function PhotoSection({ ownerType, ownerId }: { ownerType: Schemas['PhotoOwnerType']; ownerId: string }) {
  const { t } = useTranslation()
  const { id: tenantId, canEdit, db } = useTenant()
  const all = useRecords('photo')
  const adder = usePhotoAdder((picture) => addPhoto(db, tenantId, { ownerType, ownerId }, picture), () => void sync())
  const photos = all?.filter((p) => p.ownerId === ownerId).sort(inOrder)
  if (!photos || (photos.length === 0 && !canEdit)) return null
  return (
    <section>
      <h2>{t('photo.list')}</h2>
      {photos.length > 0 && (
        <ul className="photos">
          {photos.map((p) => (
            <li key={p.id}>
              <PhotoTile photo={p} />
            </li>
          ))}
        </ul>
      )}
      {canEdit && <PhotoButtons adder={adder} />}
    </section>
  )
}

function PhotoTile({ photo }: { photo: PhotoView }) {
  const { t } = useTranslation()
  const { id: tenantId, db } = useTenant()
  const thumbnail = useLiveQuery(async () => (await db.thumbnails.get([tenantId, photo.id])) ?? null, [db, tenantId, photo.id])
  const upload = useLiveQuery(() => db.uploads.get([tenantId, photo.id]), [db, tenantId, photo.id])
  const url = useObjectUrl(thumbnail?.image)
  const problem = photo.problem ?? upload?.problem
  const name = nameOf(t, photo)
  return (
    <Link className="photo" to={`/t/${tenantId}/photos/${photo.id}`} aria-label={name}>
      {url ? <img src={url} alt="" /> : thumbnail === null && <span className="muted">{t('photo.notLoaded')}</span>}
      {(problem || photo.pending || upload) && (
        <span className={`photo-state${problem ? ' badge-warn' : ''}`} title={t(problem ? 'photo.problem' : 'sync.pending')}>
          {problem ? <WarnIcon /> : <ClockIcon />}
          <span className="hidden">{t(problem ? 'photo.problem' : 'sync.pending')}</span>
        </span>
      )}
    </Link>
  )
}

const nameOf = (t: TFunction, p: PhotoView) => p.caption ?? (p.takenAt ? t('photo.of', { date: formatDate(p.takenAt) }) : t('types.photo'))

/** Photos of a record that is still being entered. */
export function DraftPhotos({ photos, adder }: { photos: DraftPhoto[]; adder: PhotoAdder }) {
  const { t } = useTranslation()
  const { db } = useTenant()
  return (
    <div className="form-section">
      <h2>{t('photo.list')}</h2>
      {photos.length > 0 && (
        <ul className="photos">
          {photos.map((p, i) => (
            <li key={p.id}>
              <DraftTile photo={p} />
              <button
                type="button"
                className="link-button"
                aria-label={t('photo.removeNumber', { number: i + 1 })}
                onClick={() => void db.draftPhotos.delete([p.tenantId, p.hiveId, p.id])}
              >
                {t('photo.remove')}
              </button>
            </li>
          ))}
        </ul>
      )}
      <PhotoButtons adder={adder} />
    </div>
  )
}

function DraftTile({ photo }: { photo: DraftPhoto }) {
  const { db } = useTenant()
  const { tenantId, hiveId, id } = photo
  // Read separately, because a changed list contains new objects for the same images.
  const stored = useLiveQuery(() => db.draftPhotos.get([tenantId, hiveId, id]), [db, tenantId, hiveId, id])
  const url = useObjectUrl(stored?.thumbnail)
  return <span className="photo">{url && <img src={url} alt="" />}</span>
}

export interface PhotoAdder {
  add: (files: File[]) => void
  busy: boolean
  error?: 'unreadable' | 'storageFull'
  /** Resolves when all chosen pictures are stored. */
  settled: () => Promise<void>
}

/** Prepares chosen pictures one after the other, because large ones need much memory. */
export function usePhotoAdder(store: (picture: Picture) => Promise<unknown>, onAdded?: () => void): PhotoAdder {
  const [waiting, setWaiting] = useState(0)
  const [error, setError] = useState<PhotoAdder['error']>()
  const queue = useRef(Promise.resolve())
  const addOne = async (file: File) => {
    let picture: Picture | undefined
    try {
      picture = await toPicture(file)
      await store(picture)
    } catch (e) {
      console.error(e)
      setError(picture ? 'storageFull' : 'unreadable')
    }
    setWaiting((n) => n - 1)
  }
  const add = (files: File[]) => {
    if (files.length === 0) return
    setError(undefined)
    setWaiting((n) => n + files.length)
    for (const file of files) queue.current = queue.current.then(() => addOne(file))
    void queue.current.then(onAdded)
  }
  return { add, busy: waiting > 0, error, settled: () => queue.current }
}

function PhotoButtons({ adder }: { adder: PhotoAdder }) {
  const { t } = useTranslation()
  const camera = useRef<HTMLInputElement>(null)
  const files = useRef<HTMLInputElement>(null)
  const onChange = (event: { currentTarget: HTMLInputElement }) => {
    adder.add([...(event.currentTarget.files ?? [])])
    event.currentTarget.value = '' // the same picture can be chosen again
  }
  return (
    <div className="photo-buttons">
      {/* Two buttons, because the picture selection of Android does not always offer the camera. */}
      <input ref={camera} type="file" accept="image/*" capture="environment" hidden onChange={onChange} />
      <input ref={files} type="file" accept="image/*" multiple hidden onChange={onChange} />
      <button type="button" className="button secondary photo-camera" onClick={() => camera.current?.click()}>
        <CameraIcon /> {t('photo.take')}
      </button>
      <button type="button" className="button secondary" onClick={() => files.current?.click()}>
        <ImageIcon /> {t('photo.choose')}
      </button>
      {adder.busy && (
        <p className="muted" role="status">
          {t('photo.preparing')}
        </p>
      )}
      {adder.error && (
        <p className="field-error" role="alert">
          {t(`photo.${adder.error}`)}
        </p>
      )}
    </div>
  )
}

/** The page of the record that a photo belongs to. */
function useOwner(photo: PhotoView | undefined): { name: string; path: string } | undefined {
  const apiaries = useRecords('apiary')
  const hives = useRecords('hive')
  const inspections = useRecords('inspection')
  const counts = useRecords('varroa_count')
  const treatments = useRecords('treatment')
  const { id: tenantId } = useTenant()
  if (!photo || !apiaries || !hives || !inspections || !counts || !treatments) return undefined
  const base = `/t/${tenantId}`
  const apiary = apiaries.find((a) => a.id === photo.ownerId)
  if (apiary) return { name: apiary.name, path: `${base}/apiaries/${apiary.id}` }
  const hiveName = (id: string) => hives.find((h) => h.id === id)?.name ?? ''
  const inspection = inspections.find((i) => i.id === photo.ownerId)
  if (inspection) return { name: `${hiveName(inspection.hiveId)}, ${formatDate(inspection.inspectedAt)}`, path: `${base}/hives/${inspection.hiveId}/inspections/${inspection.id}` }
  const count = counts.find((c) => c.id === photo.ownerId)
  if (count) return { name: `${hiveName(count.hiveId)}, ${formatDate(count.countedAt)}`, path: `${base}/varroa-counts/${count.id}` }
  const treatment = treatments.find((x) => x.id === photo.ownerId)
  if (treatment) return { name: `${hiveName(treatment.hiveId)}, ${formatDate(treatment.startedAt)}`, path: `${base}/treatments/${treatment.id}` }
  const hive = hives.find((h) => h.id === photo.ownerId)
  return hive ? { name: hive.name, path: `${base}/hives/${hive.id}` } : { name: '', path: `${base}/hives` }
}

export function Photo() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { id: tenantId, canEdit, db } = useTenant()
  const { photoId } = useParams()
  const all = useRecords('photo')
  const photo = all?.find((p) => p.id === photoId)
  const owner = useOwner(photo)
  if (!all) return <Loading />
  if (!photo) return <NotFound />
  if (!owner) return <Loading />

  const onDelete = async () => {
    if (!confirm(t('photo.confirmDelete'))) return
    await remove(db, tenantId, 'photo', photo.id, photo.basis)
    void sync()
    await navigate(owner.path, { replace: true })
  }
  return (
    <Page title={owner.name || t('types.photo')} back={owner.path}>
      <PhotoImage key={photo.id} photo={photo} />
      {photo.takenAt && <p className="muted">{formatTime(Date.parse(photo.takenAt))}</p>}
      <Pending view={photo} />
      {canEdit ? <CaptionForm key={`${photo.id}-form`} photo={photo} /> : photo.caption && <p className="notes">{photo.caption}</p>}
      {canEdit && (
        <section className="danger">
          <button className="button danger-button" onClick={() => void onDelete()}>
            {t('common.delete')}
          </button>
        </section>
      )}
    </Page>
  )
}

/** Shows the thumbnail until the full image is there. Offline it may be all there is. */
function PhotoImage({ photo }: { photo: PhotoView }) {
  const { t } = useTranslation()
  const { id: tenantId, db } = useTenant()
  const [state, setState] = useState<'loading' | 'loaded' | 'failed'>('loading')
  const stored = useLiveQuery(async () => {
    const [thumbnail, upload] = [await db.thumbnails.get([tenantId, photo.id]), await db.uploads.get([tenantId, photo.id])]
    return { thumbnail: thumbnail?.image, upload: upload?.image, problem: upload?.problem, waiting: upload !== undefined }
  }, [db, tenantId, photo.id])
  // An image that was just sent stays on the screen and is not loaded again.
  const [own, setOwn] = useState<Blob>()
  if (stored?.upload && !own) setOwn(stored.upload)
  const thumbnail = useObjectUrl(stored?.thumbnail)
  const ownUrl = useObjectUrl(own)
  const alt = nameOf(t, photo)
  if (!stored) return <div className="photo-full" />
  const full = own ? ownUrl : contentPath(tenantId, photo.id)
  return (
    <>
      <div className="photo-full">
        {state !== 'loaded' && thumbnail && <img src={thumbnail} alt={alt} />}
        {full && state !== 'failed' && <img src={full} alt={alt} hidden={state !== 'loaded'} onLoad={() => setState('loaded')} onError={() => setState('failed')} />}
      </div>
      {state === 'failed' && <p className="muted">{t(stored.thumbnail ? 'photo.onlySmall' : 'photo.notLoaded')}</p>}
      {stored.waiting && !photo.pending && <Pending view={{ pending: true, problem: stored.problem }} />}
    </>
  )
}

function CaptionForm({ photo: current }: { photo: PhotoView }) {
  const { t } = useTranslation()
  const { id: tenantId, db } = useTenant()
  const [caption, setCaption] = useState<string>()
  const [photo, setPhoto] = useState(current) // as it was when typing began
  const value = caption ?? current.caption ?? ''
  const changed = caption !== undefined && caption.trim() !== (photo.caption ?? '')
  const onSubmit = async (event: FormEvent) => {
    event.preventDefault()
    const { ownerType, ownerId, takenAt } = photo
    await update(db, tenantId, 'photo', photo.id, { ownerType, ownerId, takenAt, caption: optional(value) }, photo.basis)
    setCaption(undefined)
    void sync()
  }
  return (
    <form className="caption" onSubmit={(e) => void onSubmit(e)}>
      <TextField
        label={t('photo.caption')}
        optional
        maxLength={1000}
        value={value}
        onChange={(text) => {
          if (caption === undefined) setPhoto(current)
          setCaption(text)
        }}
      />
      {changed && <button className="button">{t('common.save')}</button>}
    </form>
  )
}

/** The writable fields of a photo, for comparing two versions. */
export function describePhoto(t: TFunction, p: Input<'photo'>): [label: string, value: string | undefined][] {
  return [
    [t('photo.caption'), p.caption],
    [t('common.date'), p.takenAt && formatTime(Date.parse(p.takenAt))],
  ]
}
