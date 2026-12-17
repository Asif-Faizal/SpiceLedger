import { getSession, refreshAccessToken } from './auth'
import { PULSE_BASE } from './api'

export interface PulseEvent {
  id: number
  type: string
  level: 'info' | 'warn' | 'error'
  payload: Record<string, unknown>
  created_at: string
}

export interface Frame {
  id?: string
  event?: string
  data: string
  retry?: number
}

/**
 * Incremental text/event-stream parser (WHATWG rules: id/event/data/retry fields, comments ignored,
 * frames end on a blank line, CR/LF/CRLF line endings).
 */
export class SSEParser {
  private buf = ''
  private cur: Frame = { data: '' }
  private hasData = false

  push(chunk: string): Frame[] {
    this.buf += chunk
    const out: Frame[] = []
    let idx: number
    while ((idx = this.buf.search(/\r\n|\r|\n/)) >= 0) {
      const line = this.buf.slice(0, idx)
      const nl = this.buf[idx] === '\r' && this.buf[idx + 1] === '\n' ? 2 : 1
      if (this.buf[idx] === '\r' && idx + 1 === this.buf.length) break // wait for a possible \n
      this.buf = this.buf.slice(idx + nl)
      if (line === '') {
        if (this.hasData || this.cur.retry !== undefined) out.push(this.cur)
        this.cur = { data: '' }
        this.hasData = false
        continue
      }
      if (line.startsWith(':')) continue
      const colon = line.indexOf(':')
      const field = colon < 0 ? line : line.slice(0, colon)
      let value = colon < 0 ? '' : line.slice(colon + 1)
      if (value.startsWith(' ')) value = value.slice(1)
      switch (field) {
        case 'data':
          this.cur.data = this.hasData ? `${this.cur.data}\n${value}` : value
          this.hasData = true
          break
        case 'event':
          this.cur.event = value
          break
        case 'id':
          if (!value.includes('\0')) this.cur.id = value
          break
        case 'retry':
          if (/^\d+$/.test(value)) this.cur.retry = Number(value)
          break
      }
    }
    return out
  }
}

export type ConnectionState = 'connecting' | 'open' | 'reconnecting' | 'offline' | 'unauthorized'

export interface StreamOptions {
  onEvent: (e: PulseEvent) => void
  onState?: (s: ConnectionState) => void
  fetchImpl?: typeof fetch
}

/**
 * Fetch-based EventSource replacement: sends the bearer token in a header (never the URL), resumes
 * with Last-Event-ID, honours the server retry interval, reconnects with capped exponential backoff,
 * refreshes an expired token, and stops cleanly on close().
 */
export class PulseEventStream {
  private ctrl: AbortController | null = null
  private lastId = ''
  private retryMs = 5000
  private attempt = 0
  private closed = false
  private timer: ReturnType<typeof setTimeout> | null = null
  private opts: StreamOptions
  private onOnline = () => {
    if (!this.closed && !this.ctrl) this.connectNow()
  }

  constructor(opts: StreamOptions) {
    this.opts = opts
  }

  start() {
    this.closed = false
    window.addEventListener('online', this.onOnline)
    this.connectNow()
  }

  close() {
    this.closed = true
    window.removeEventListener('online', this.onOnline)
    if (this.timer) clearTimeout(this.timer)
    this.ctrl?.abort()
    this.ctrl = null
  }

  get lastEventId() {
    return this.lastId
  }

  private connectNow() {
    if (this.timer) clearTimeout(this.timer)
    this.timer = null
    void this.connect()
  }

  private schedule() {
    if (this.closed) return
    this.attempt++
    const backoff = Math.min(this.retryMs * 2 ** Math.min(this.attempt - 1, 4), 60_000)
    const delay = backoff / 2 + Math.random() * (backoff / 2)
    this.opts.onState?.(navigator.onLine === false ? 'offline' : 'reconnecting')
    this.timer = setTimeout(() => this.connectNow(), delay)
  }

  private async connect(refreshed = false): Promise<void> {
    if (this.closed) return
    const doFetch = this.opts.fetchImpl ?? fetch
    this.ctrl = new AbortController()
    this.opts.onState?.(this.attempt === 0 ? 'connecting' : 'reconnecting')
    const headers: Record<string, string> = { Accept: 'text/event-stream' }
    const token = getSession()?.accessToken
    if (token) headers.Authorization = `Bearer ${token}`
    if (this.lastId) headers['Last-Event-ID'] = this.lastId
    try {
      const res = await doFetch(`${PULSE_BASE}/events`, { headers, signal: this.ctrl.signal, cache: 'no-store' })
      if (res.status === 401 && !refreshed) {
        this.ctrl = null
        if (await refreshAccessToken()) return this.connect(true)
        this.opts.onState?.('unauthorized')
        return
      }
      if (res.status === 401 || res.status === 403) {
        this.opts.onState?.('unauthorized')
        return
      }
      if (!res.ok || !res.body || !res.headers.get('Content-Type')?.includes('text/event-stream')) {
        throw new Error(`stream failed (${res.status})`)
      }
      this.opts.onState?.('open')
      this.attempt = 0
      const reader = res.body.pipeThrough(new TextDecoderStream()).getReader()
      const parser = new SSEParser()
      for (;;) {
        const { value, done } = await reader.read()
        if (done) break
        for (const f of parser.push(value)) this.dispatch(f)
      }
    } catch (err) {
      if (this.closed || (err as Error).name === 'AbortError') return
    }
    this.ctrl = null
    this.schedule() // server closed (e.g. token expiry) or network error: resume from lastId
  }

  private dispatch(f: Frame) {
    if (f.retry !== undefined) this.retryMs = Math.max(1000, f.retry)
    if (f.id) this.lastId = f.id
    if (!f.data) return
    try {
      const e = JSON.parse(f.data) as PulseEvent
      this.opts.onEvent({ ...e, type: f.event || e.type })
    } catch {
      /* ignore malformed frames */
    }
  }
}
