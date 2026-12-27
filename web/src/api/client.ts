import type { components } from './schema'

export type Schemas = components['schemas']

/** The server refused a request. */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    readonly fields: Schemas['FieldError'][] = [],
  ) {
    super(`${status} ${code}`)
  }
}

/** The server could not be reached. */
export class NetworkError extends Error {}

export interface Response<T> {
  status: number
  body: T
}

export interface RequestOptions {
  /** Sent as JSON, except for a Blob. */
  body?: unknown
  /** The version of the record that the change is based on. */
  version?: number
}

export type Request = <T>(method: string, path: string, options?: RequestOptions) => Promise<Response<T>>

const timeout = 30_000
/** Images take long with poor reception. */
const imageTimeout = 5 * 60_000

export const request: Request = async <T>(method: string, path: string, options: RequestOptions = {}) => {
  const headers: Record<string, string> = { Accept: 'application/json' }
  const { body: content } = options
  if (content !== undefined) headers['Content-Type'] = content instanceof Blob ? content.type : 'application/json'
  if (options.version !== undefined) headers['If-Match'] = `"${options.version}"`
  let status: number
  let ok: boolean
  let text: string
  try {
    const response = await fetch(path, {
      method,
      headers,
      body: content === undefined || content instanceof Blob ? content : JSON.stringify(content),
      signal: AbortSignal.timeout(content instanceof Blob ? imageTimeout : timeout),
    })
    ;({ status, ok } = response)
    text = await response.text()
  } catch (error) {
    throw new NetworkError('the server could not be reached', { cause: error })
  }
  // Can also come from a reverse proxy with a lower limit, without details.
  if (status === 413) throw new ApiError(status, 'too_large')
  let body: unknown
  try {
    body = text === '' ? undefined : JSON.parse(text)
  } catch {
    // Not from Beekeeper, for example the login page of a public Wi-Fi or the
    // error page of a reverse proxy.
    throw new NetworkError('unexpected response')
  }
  if (!ok) {
    const problem = body as Partial<Schemas['Problem']> | undefined
    if (problem?.code === undefined || status >= 500) throw new NetworkError(`server error ${status}`)
    throw new ApiError(status, problem.code, problem.errors)
  }
  return { status, body: body as T }
}

/** Loads an image. Returns undefined if there is none. */
export async function getImage(path: string): Promise<Blob | undefined> {
  try {
    const response = await fetch(path, { signal: AbortSignal.timeout(timeout) })
    if (response.ok && response.headers.get('Content-Type')?.startsWith('image/')) return await response.blob()
    if (response.status === 404) return undefined
  } catch (error) {
    throw new NetworkError('the server could not be reached', { cause: error })
  }
  throw new NetworkError('unexpected response')
}

export const get = async <T>(path: string) => (await request<T>('GET', path)).body
