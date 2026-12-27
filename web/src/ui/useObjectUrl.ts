import { useEffect, useState } from 'react'

/** An address for showing an image that is stored on the device. */
export function useObjectUrl(image: Blob | undefined): string | undefined {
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
  return url
}
