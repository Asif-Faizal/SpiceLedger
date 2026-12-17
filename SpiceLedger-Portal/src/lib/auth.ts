// Authentication reuses SpiceLedger's Gateway REST login. Tokens live in sessionStorage (tab-scoped)
// and are only ever sent in the Authorization header — never in URLs.

export interface Account {
  id: string
  name: string
  user_type: string
  email: string
}

interface Session {
  accessToken: string
  refreshToken: string
  account: Account
}

const KEY = 'pulse-desk.session'
const DEVICE_KEY = 'pulse-desk.device'

export function deviceId(): string {
  let id = localStorage.getItem(DEVICE_KEY)
  if (!id) {
    id = crypto.randomUUID().replace(/-/g, '').slice(0, 27)
    localStorage.setItem(DEVICE_KEY, id)
  }
  return id
}

export function getSession(): Session | null {
  const raw = sessionStorage.getItem(KEY)
  if (!raw) return null
  try {
    return JSON.parse(raw) as Session
  } catch {
    return null
  }
}

function setSession(s: Session | null) {
  if (s) sessionStorage.setItem(KEY, JSON.stringify(s))
  else sessionStorage.removeItem(KEY)
  listeners.forEach((l) => l(s))
}

type Listener = (s: Session | null) => void
const listeners = new Set<Listener>()
export function onSessionChange(l: Listener): () => void {
  listeners.add(l)
  return () => listeners.delete(l)
}

export function isAdmin(a: Account | undefined): boolean {
  return a?.user_type === 'admin' || a?.user_type === 'super_admin'
}

interface Envelope<T> {
  success: boolean
  message?: string
  data: T
}

interface AuthData {
  account: Account
  access_token: string
  refresh_token: string
}

export async function login(email: string, password: string): Promise<Account> {
  const res = await fetch('/rest/accounts/login', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ email, password, device_id: deviceId() }),
  })
  const body = (await res.json().catch(() => null)) as Envelope<AuthData> | null
  if (!res.ok || !body?.success) throw new Error(body?.message || 'Login failed')
  if (!isAdmin(body.data.account)) throw new Error('Pulse Desk is available to administrators only')
  setSession({ accessToken: body.data.access_token, refreshToken: body.data.refresh_token, account: body.data.account })
  return body.data.account
}

let refreshing: Promise<string | null> | null = null

/** Exchanges the refresh token once (concurrent callers share the request). */
export function refreshAccessToken(): Promise<string | null> {
  if (refreshing) return refreshing
  refreshing = (async () => {
    const s = getSession()
    if (!s) return null
    try {
      const res = await fetch('/rest/accounts/refresh', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ refresh_token: s.refreshToken, device_id: deviceId() }),
      })
      const body = (await res.json().catch(() => null)) as Envelope<AuthData> | null
      if (!res.ok || !body?.success || !isAdmin(body.data.account)) {
        setSession(null)
        return null
      }
      setSession({ accessToken: body.data.access_token, refreshToken: body.data.refresh_token, account: body.data.account })
      return body.data.access_token
    } catch {
      return null // network error: keep the session, caller retries later
    } finally {
      refreshing = null
    }
  })()
  return refreshing
}

export async function logout(): Promise<void> {
  const s = getSession()
  setSession(null)
  if (!s) return
  await fetch('/rest/accounts/logout', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${s.accessToken}` },
    body: JSON.stringify({ access_token: s.accessToken, device_id: deviceId() }),
  }).catch(() => undefined)
}
