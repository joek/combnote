import type { Input } from '../data/types'

/** What a scanner has read. */
export type TagRead = Pick<Input<'tag'>, 'type' | 'value'>

/** `denied`: not allowed by the user. `off`: NFC is turned off, or the camera is in use. */
export type ScanProblem = 'denied' | 'off' | 'failed' | 'unreadable'

/** One way of reading tags. It reports tags until `signal` is aborted. Further ways, such as a
 * Bluetooth scanner, can be added here. */
export interface TagScanner {
  /** Whether this device can use it. */
  available: () => Promise<boolean>
  /** Whether it can start without asking the user. */
  allowed: () => Promise<boolean>
  scan: (options: { signal: AbortSignal; video?: HTMLVideoElement; onRead: (tag: TagRead) => void; onProblem: (problem: ScanProblem) => void }) => Promise<void>
}

// Chrome on Android has these; TypeScript does not know them yet.
interface NfcReader extends EventTarget {
  scan: (options: { signal: AbortSignal }) => Promise<void>
}
interface QrDetector {
  detect: (source: HTMLVideoElement) => Promise<{ rawValue: string }[]>
}
declare global {
  interface Window {
    NDEFReader?: new () => NfcReader
    BarcodeDetector?: { new (options: { formats: string[] }): QrDetector; getSupportedFormats: () => Promise<string[]> }
  }
}

async function granted(name: string): Promise<boolean> {
  try {
    return (await navigator.permissions.query({ name: name as PermissionName })).state === 'granted'
  } catch {
    return false
  }
}

function problemOf(error: unknown): ScanProblem {
  const name = error instanceof DOMException ? error.name : ''
  if (name === 'NotAllowedError') return 'denied'
  return name === 'NotReadableError' ? 'off' : 'failed'
}

/** The form in which the server stores identifiers of NFC tags. */
export const nfcValue = (serialNumber: string) => serialNumber.replace(/[^0-9a-f]/gi, '').toUpperCase()

export const nfcScanner: TagScanner = {
  available: () => Promise.resolve(window.NDEFReader !== undefined),
  allowed: () => granted('nfc'),
  async scan({ signal, onRead, onProblem }) {
    try {
      const reader = new window.NDEFReader!()
      reader.addEventListener(
        'reading',
        (event) => {
          const value = nfcValue((event as Event & { serialNumber: string }).serialNumber)
          if (value) onRead({ type: 'nfc', value })
          else onProblem('unreadable')
        },
        { signal },
      )
      reader.addEventListener('readingerror', () => onProblem('unreadable'), { signal })
      await reader.scan({ signal })
    } catch (error) {
      if (!signal.aborted) onProblem(problemOf(error))
    }
  },
}

const longestValue = 200

export const qrScanner: TagScanner = {
  async available() {
    if (!window.BarcodeDetector || !('mediaDevices' in navigator)) return false
    try {
      return (await window.BarcodeDetector.getSupportedFormats()).includes('qr_code')
    } catch {
      return false
    }
  },
  allowed: () => granted('camera'),
  async scan({ signal, video, onRead, onProblem }) {
    let stream: MediaStream | undefined
    try {
      stream = await navigator.mediaDevices.getUserMedia({ video: { facingMode: 'environment' } })
      if (signal.aborted) return
      video!.srcObject = stream
      await video!.play()
      const detector = new window.BarcodeDetector!({ formats: ['qr_code'] })
      while (!signal.aborted) {
        const value = (await detector.detect(video!))[0]?.rawValue.trim()
        if (signal.aborted) return
        if (value && value.length <= longestValue) onRead({ type: 'qr', value })
        else if (value) onProblem('unreadable')
        await new Promise((resolve) => setTimeout(resolve, 200))
      }
    } catch (error) {
      if (!signal.aborted) onProblem(problemOf(error))
    } finally {
      stream?.getTracks().forEach((track) => track.stop())
    }
  },
}
