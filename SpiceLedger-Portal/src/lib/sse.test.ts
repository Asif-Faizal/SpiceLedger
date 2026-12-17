import { afterEach, describe, expect, it, vi } from 'vitest'
import { PulseEventStream, SSEParser, type PulseEvent } from './sse'

describe('SSEParser', () => {
  it('parses frames split across chunks, comments, retry and CRLF', () => {
    const p = new SSEParser()
    expect(p.push('retry: 5000\n\n: heartbeat\n\nid: 7\nevent: auction.da')).toEqual([{ data: '', retry: 5000 }])
    const frames = p.push('ta.available\r\ndata: {"a":1}\r\n\r\nid: 8\nevent: x\ndata: l1\ndata: l2\n\n')
    expect(frames).toEqual([
      { id: '7', event: 'auction.data.available', data: '{"a":1}' },
      { id: '8', event: 'x', data: 'l1\nl2' },
    ])
  })
})

function streamResponse(chunks: string[], hold = false): Response {
  const enc = new TextEncoder()
  const body = new ReadableStream<Uint8Array>({
    start(c) {
      chunks.forEach((ch) => c.enqueue(enc.encode(ch)))
      if (!hold) c.close()
    },
  })
  return new Response(body, { status: 200, headers: { 'Content-Type': 'text/event-stream' } })
}

const frame = (id: number, type: string) => `id: ${id}\nevent: ${type}\ndata: ${JSON.stringify({ id, type, level: 'info', payload: {}, created_at: '' })}\n\n`

describe('PulseEventStream', () => {
  afterEach(() => {
    vi.useRealTimers()
    sessionStorage.clear()
  })

  it('sends the token in a header, never the URL, and resumes with Last-Event-ID', async () => {
    vi.useFakeTimers()
    sessionStorage.setItem('pulse-desk.session', JSON.stringify({ accessToken: 'tok', refreshToken: 'r', account: { user_type: 'admin' } }))
    const calls: { url: string; headers: Record<string, string> }[] = []
    let n = 0
    const fetchImpl = vi.fn(async (url: RequestInfo | URL, init?: RequestInit) => {
      calls.push({ url: String(url), headers: init?.headers as Record<string, string> })
      n++
      return n === 1 ? streamResponse(['retry: 1000\n\n', frame(41, 'sync.started'), frame(42, 'sync.completed')]) : streamResponse([frame(43, 'prices.published')], true)
    }) as unknown as typeof fetch
    const got: PulseEvent[] = []
    const states: string[] = []
    const s = new PulseEventStream({ onEvent: (e) => got.push(e), onState: (x) => states.push(x), fetchImpl })
    s.start()
    await vi.waitFor(() => expect(got.length).toBe(2))
    // first stream ended → reconnect after backoff using Last-Event-ID
    await vi.advanceTimersByTimeAsync(1500)
    await vi.waitFor(() => expect(got.map((e) => e.id)).toEqual([41, 42, 43]))
    expect(calls[0].url).toBe('/api/v1/pulse/events')
    expect(calls[0].url).not.toContain('tok')
    expect(calls[0].headers.Authorization).toBe('Bearer tok')
    expect(calls[0].headers['Last-Event-ID']).toBeUndefined()
    expect(calls[1].headers['Last-Event-ID']).toBe('42')
    expect(states).toContain('reconnecting')
    s.close()
  })

  it('stops on 403 and does not retry', async () => {
    const fetchImpl = vi.fn(async () => new Response('{}', { status: 403 })) as unknown as typeof fetch
    const states: string[] = []
    const s = new PulseEventStream({ onEvent: () => undefined, onState: (x) => states.push(x), fetchImpl })
    s.start()
    await vi.waitFor(() => expect(states).toContain('unauthorized'))
    expect(fetchImpl).toHaveBeenCalledTimes(1)
    s.close()
  })
})
