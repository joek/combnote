import type { FormEvent } from 'react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate, useParams, useSearchParams } from 'react-router'
import type { Schemas } from '../api/client'
import { byTime, defaultFramesPerLayer } from '../data/hive'
import { sync } from '../data/session'
import { create, update, type View } from '../data/store'
import { useRecords, useTenant } from '../ui/context'
import { Choice, FormButtons, NotesField, SelectField, TextField } from '../ui/forms'
import { byName, fromDateField, optional, toDateField } from '../ui/format'
import { Loading, NotFound, Page } from '../ui/Page'
import { hiveInput } from './Hives'

type Kind = Schemas['HiveKind']
type Status = Schemas['HiveStatus']

export function HiveEdit() {
  const { hiveId } = useParams()
  const apiaries = useRecords('apiary')
  const hives = useRecords('hive')
  if (!apiaries || !hives) return <Loading />
  const hive = hives.find((h) => h.id === hiveId)
  if (hiveId && !hive) return <NotFound />
  return <HiveForm key={hiveId} hive={hive} hives={hives} apiaries={apiaries} />
}

interface Lists {
  hives: View<'hive'>[]
  apiaries: View<'apiary'>[]
}

const toOption = (r: { id: string; name: string }) => ({ value: r.id, label: r.name })

function HiveForm({ hive: current, hives, apiaries }: Lists & { hive?: View<'hive'> }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { id: tenantId, db } = useTenant()
  const [query] = useSearchParams()
  const [hive] = useState(current) // as it was when the form was opened
  const [name, setName] = useState(hive?.name ?? '')
  const [nameError, setNameError] = useState(false)
  const [kind, setKind] = useState<Kind | ''>(hive ? (hive.kind ?? '') : 'production')
  const [apiaryId, setApiaryId] = useState(query.get('apiary') ?? (apiaries.length === 1 ? apiaries[0]!.id : ''))
  const [since, setSince] = useState(toDateField())
  const [status, setStatus] = useState<Status>(hive?.status ?? 'active')
  const [statusDate, setStatusDate] = useState(toDateField(hive?.statusChangedAt))
  const [mergedInto, setMergedInto] = useState(hive?.mergedIntoHiveId ?? '')
  const [splitFrom, setSplitFrom] = useState(hive?.splitFromHiveId ?? '')
  const [track, setTrack] = useState(hive ? hive.broodSetup !== undefined : true)
  const [brood, setBrood] = useState(hive?.broodSetup ?? { framesPerLayer: defaultFramesPerLayer, initialLayers: 1, initialFrames: 10 })
  const [honey, setHoney] = useState(hive?.honeySetup ?? { framesPerLayer: defaultFramesPerLayer, initialLayers: 0, initialFrames: 0 })
  const [notes, setNotes] = useState(hive?.notes ?? '')
  const back = `/t/${tenantId}/hives${hive ? `/${hive.id}` : ''}`

  const others = hives.filter((h) => h.id !== hive?.id).sort(byName)
  const ancestors = others.filter((h) => !descendsFrom(hives, h.id, hive?.id))

  const onSubmit = async (event: FormEvent) => {
    event.preventDefault()
    if (!name.trim()) {
      setNameError(true)
      return
    }
    const input = {
      name: name.trim(),
      kind: kind || undefined,
      status,
      statusChangedAt: status === 'active' ? undefined : fromDateField(statusDate, hive?.statusChangedAt),
      mergedIntoHiveId: status === 'merged' ? mergedInto : undefined,
      placements: hive?.placements ?? [{ apiaryId, since: fromDateField(since) }],
      splitFromHiveId: splitFrom || undefined,
      broodSetup: track ? brood : undefined,
      honeySetup: track ? honey : undefined,
      notes: optional(notes),
    }
    let id = hive?.id
    if (hive) await update(db, tenantId, 'hive', hive.id, input, hive.basis)
    else id = await create(db, tenantId, 'hive', input)
    void sync()
    await navigate(`/t/${tenantId}/hives/${id}`, { replace: true })
  }

  return (
    <Page title={t(hive ? 'hive.edit' : 'hive.new')} back={back}>
      <form onSubmit={(e) => void onSubmit(e)}>
        <TextField
          label={t('common.name')}
          value={name}
          onChange={setName}
          error={nameError && !name.trim() ? t('common.required') : undefined}
          maxLength={200}
          autoFocus={!hive}
        />
        <Choice
          label={t('hive.kind')}
          value={kind}
          onChange={setKind}
          options={[
            { value: 'production', label: t('hive.kinds.production') },
            { value: 'nucleus', label: t('hive.kinds.nucleus') },
            ...(hive && !hive.kind ? [{ value: '' as const, label: t('hive.kinds.none') }] : []),
          ]}
        />
        {!hive && (
          <div className="pair">
            <SelectField label={t('hive.apiary')} value={apiaryId} onChange={setApiaryId} options={apiaries.sort(byName).map(toOption)} placeholder={t('hive.choose')} />
            <TextField label={t('hive.since')} type="date" required value={since} onChange={setSince} />
          </div>
        )}
        {others.length > 0 && (
          <SelectField label={t('hive.splitFrom')} optional value={splitFrom} onChange={setSplitFrom} options={ancestors.map(toOption)} placeholder="–" />
        )}
        {hive && (
          <>
            <Choice
              label={t('hive.status')}
              value={status}
              onChange={setStatus}
              options={(['active', 'merged', 'sold', 'dead'] as const)
                .filter((s) => s !== 'merged' || others.length > 0)
                .map((s) => ({ value: s, label: t(`hive.statuses.${s}`) }))}
            />
            {status === 'merged' && (
              <SelectField label={t('hive.mergedInto')} value={mergedInto} onChange={setMergedInto} options={others.map(toOption)} placeholder={t('hive.choose')} />
            )}
            {status !== 'active' && <TextField label={t(`hive.statusDate.${status}`)} type="date" required value={statusDate} onChange={setStatusDate} />}
          </>
        )}
        <fieldset className="group">
          <legend>{t('hive.frames')}</legend>
          <label className="check">
            <input type="checkbox" checked={track} onChange={(e) => setTrack(e.target.checked)} /> {t('hive.track')}
          </label>
          {track && (
            <>
              <p className="field-help">{t('hive.setupHelp')}</p>
              <SetupFields label={t('hive.honey')} value={honey} onChange={setHoney} />
              <SetupFields label={t('hive.brood')} value={brood} onChange={setBrood} />
            </>
          )}
        </fieldset>
        <NotesField value={notes} onChange={setNotes} />
        <FormButtons back={back} />
      </form>
    </Page>
  )
}

type Setup = Schemas['SectionSetup']

function SetupFields({ label, value, onChange }: { label: string; value: Setup; onChange: (value: Setup) => void }) {
  const { t } = useTranslation()
  const perLayer = value.framesPerLayer ?? defaultFramesPerLayer
  const expected = value.initialLayers * perLayer
  // Usually the layers are full, so the frames follow until they are set differently.
  const follow = (next: Setup) =>
    onChange(value.initialFrames === expected ? { ...next, initialFrames: Math.min(1000, next.initialLayers * (next.framesPerLayer ?? defaultFramesPerLayer)) } : next)
  return (
    <fieldset className="setup">
      <legend>{label}</legend>
      <div className="triple">
        <Count label={t('hive.layers')} value={value.initialLayers} max={100} onChange={(n) => follow({ ...value, initialLayers: n })} />
        <Count label={t('hive.framesPerLayer')} value={perLayer} min={1} max={20} onChange={(n) => follow({ ...value, framesPerLayer: n })} />
        <Count label={t('hive.framesCount')} value={value.initialFrames} max={1000} onChange={(n) => onChange({ ...value, initialFrames: n })} />
      </div>
      {value.initialFrames !== expected && (
        <p className="field-help warn" role="status">
          {t('hive.setupMismatch', { count: value.initialLayers, expected, frames: value.initialFrames })}
        </p>
      )}
    </fieldset>
  )
}

function Count({ label, value, min = 0, max, onChange }: { label: string; value: number; min?: number; max: number; onChange: (n: number) => void }) {
  const [text, setText] = useState(String(value))
  const valid = (s: string) => /^\d+$/.test(s) && Number(s) >= min && Number(s) <= max
  // The value can change from outside, when it follows another field.
  const shown = valid(text) && Number(text) !== value ? String(value) : text
  return (
    <TextField
      label={label}
      type="number"
      inputMode="numeric"
      required
      min={min}
      max={max}
      step={1}
      value={shown}
      onFocus={(e) => e.target.select()}
      onChange={(s) => {
        setText(s)
        if (valid(s)) onChange(Number(s))
      }}
    />
  )
}

/** Whether `id` was split from `ancestor`, directly or indirectly. */
function descendsFrom(hives: View<'hive'>[], id: string, ancestor: string | undefined): boolean {
  const seen = new Set<string>()
  for (let next: string | undefined = id; next && !seen.has(next); next = hives.find((h) => h.id === next)?.splitFromHiveId) {
    if (next === ancestor) return true
    seen.add(next)
  }
  return false
}

export function HiveMove() {
  const { hiveId } = useParams()
  const apiaries = useRecords('apiary')
  const hives = useRecords('hive')
  if (!apiaries || !hives) return <Loading />
  const hive = hives.find((h) => h.id === hiveId)
  if (!hive) return <NotFound />
  return <MoveForm key={hiveId} hive={hive} apiaries={apiaries} />
}

function MoveForm({ hive: current, apiaries }: { hive: View<'hive'>; apiaries: View<'apiary'>[] }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { id: tenantId, db } = useTenant()
  const [hive] = useState(current)
  const others = apiaries.filter((a) => a.id !== hive.apiaryId).sort(byName)
  const [apiaryId, setApiaryId] = useState(others.length === 1 ? others[0]!.id : '')
  const [date, setDate] = useState(toDateField())
  const back = `/t/${tenantId}/hives/${hive.id}`
  const last = byTime(hive.placements).at(-1)!

  const onSubmit = async (event: FormEvent) => {
    event.preventDefault()
    let since = fromDateField(date)
    // On the day of the previous move, the time may be earlier than that move.
    if (Date.parse(since) <= Date.parse(last.since)) since = new Date(Date.parse(last.since) + 60_000).toISOString()
    await update(db, tenantId, 'hive', hive.id, { ...hiveInput(hive), placements: [...byTime(hive.placements), { apiaryId, since }] }, hive.basis)
    void sync()
    await navigate(back, { replace: true })
  }
  return (
    <Page title={t('hive.moveTitle', { name: hive.name })} back={back}>
      {others.length === 0 ? (
        <p>{t('hive.moveNone')}</p>
      ) : (
        <form onSubmit={(e) => void onSubmit(e)}>
          <SelectField label={t('hive.moveTo')} value={apiaryId} onChange={setApiaryId} options={others.map(toOption)} placeholder={t('hive.choose')} />
          <TextField label={t('hive.movedOn')} type="date" required min={toDateField(last.since)} value={date} onChange={setDate} />
          <FormButtons back={back} />
        </form>
      )}
    </Page>
  )
}
