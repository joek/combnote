import { useLiveQuery } from 'dexie-react-hooks'
import { useEffect, useState } from 'react'
import { useSession } from '../data/session'

/** The image of the user, or their initials. */
export function Avatar({ large }: { large?: boolean }) {
  const { me, db } = useSession()
  const image = useLiveQuery(async () => (await db?.images.get('avatar'))?.blob, [db])
  const [url, setUrl] = useState<string>()
  useEffect(() => {
    if (!image) return
    const created = URL.createObjectURL(image)
    // eslint-disable-next-line react-hooks/set-state-in-effect -- the address must be released again
    setUrl(created)
    return () => {
      setUrl(undefined)
      URL.revokeObjectURL(created)
    }
  }, [image])
  const className = `avatar${large ? ' avatar-large' : ''}`
  if (me?.avatar && url) return <img className={className} src={url} alt="" />
  return (
    <span className={className} aria-hidden="true">
      {initials(me?.user.name ?? '')}
    </span>
  )
}

function initials(name: string): string {
  const words = name.split('@')[0]!.split(/[\s._-]+/).filter(Boolean)
  const picked = words.length > 1 ? [words[0]!, words.at(-1)!] : words
  return picked.map((w) => [...w][0]!.toLocaleUpperCase()).join('') || '?'
}
