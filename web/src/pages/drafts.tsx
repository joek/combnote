import { useLiveQuery } from 'dexie-react-hooks'
import { useTranslation } from 'react-i18next'
import type { DraftPhoto } from '../data/db'
import { addDraftPhoto, draftId, dropDraft, finishDraft, type DraftType } from '../data/photos'
import type { Input } from '../data/types'
import { useTenant } from '../ui/context'
import { usePhotoAdder } from './Photos'

/** What was entered so far for a new record of a hive; undefined while loading. */
export function useDraft<Form>(type: DraftType, hiveId: string | undefined): { form?: Form; photos: DraftPhoto[] } | undefined {
  const { db, id: tenantId } = useTenant()
  return useLiveQuery(async () => {
    if (!hiveId) return undefined
    const key = { tenantId, hiveId: draftId(type, hiveId) }
    const draft = await db.drafts.get([key.tenantId, key.hiveId])
    return { form: draft?.form as Form | undefined, photos: await db.draftPhotos.where(key).sortBy('id') }
  }, [db, tenantId, type, hiveId])
}

/** Keeps a new record on the device while it is being entered, with its photos. */
export function useDraftKeeper<Form, T extends DraftType>(type: T, hiveId: string, form: Form) {
  const { db, id: tenantId } = useTenant()
  const id = draftId(type, hiveId)
  const save = (next: Form) => void db.drafts.put({ tenantId, hiveId: id, form: next })
  const photos = usePhotoAdder((picture) => addDraftPhoto(db, tenantId, id, picture))
  return {
    save,
    photos: {
      ...photos,
      add: (files: File[]) => {
        save(form) // a photo alone also makes a draft
        photos.add(files)
      },
    },
    abandon: async () => {
      await photos.settled()
      await dropDraft(db, tenantId, id)
    },
    finish: async (input: Input<T>) => {
      await photos.settled()
      return finishDraft(db, tenantId, type, input)
    },
  }
}

export function DraftNotice({ onDiscard }: { onDiscard: () => void }) {
  const { t } = useTranslation()
  return (
    <div className="question" role="status">
      <p>{t('inspection.draft')}</p>
      <button type="button" className="button secondary" onClick={onDiscard}>
        {t('inspection.draftDiscard')}
      </button>
    </div>
  )
}
