import { getSession, refreshAccessToken } from './auth'

export const PULSE_BASE = '/api/v1/pulse'

export class ApiError extends Error {
  status: number
  constructor(message: string, status: number) {
    super(message)
    this.status = status
  }
}

export interface Page<T> {
  items: T[]
  page: number
  page_size: number
  total: number
}

export type Params = Record<string, string | number | undefined | null>

export function buildQuery(params: Params = {}): string {
  const q = new URLSearchParams()
  Object.entries(params).forEach(([k, v]) => {
    if (v !== undefined && v !== null && v !== '') q.set(k, String(v))
  })
  const s = q.toString()
  return s ? `?${s}` : ''
}

/** GET a Pulse endpoint through the Gateway. Read-only: there is intentionally no mutating helper. */
export async function pulseGet<T>(path: string, params?: Params, signal?: AbortSignal): Promise<T> {
  const url = `${PULSE_BASE}${path}${buildQuery(params)}`
  const send = (token: string | undefined) =>
    fetch(url, { headers: token ? { Authorization: `Bearer ${token}` } : {}, signal, cache: 'no-store' })
  let res = await send(getSession()?.accessToken)
  if (res.status === 401) {
    const token = await refreshAccessToken()
    if (token) res = await send(token)
  }
  const body = (await res.json().catch(() => null)) as { success: boolean; message?: string; data: T } | null
  if (!res.ok || !body?.success) throw new ApiError(body?.message || `Request failed (${res.status})`, res.status)
  return body.data
}
