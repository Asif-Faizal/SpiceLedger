import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from 'react'
import { PulseEventStream, type ConnectionState, type PulseEvent } from './sse'
import { logout } from './auth'

interface Live {
  state: ConnectionState
  events: PulseEvent[]
  subscribe: (fn: (e: PulseEvent) => void) => () => void
}

const LiveCtx = createContext<Live>({ state: 'connecting', events: [], subscribe: () => () => undefined })

/** One authenticated SSE connection per tab, shared by every page. */
export function LiveProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<ConnectionState>('connecting')
  const [events, setEvents] = useState<PulseEvent[]>([])
  const subs = useRef(new Set<(e: PulseEvent) => void>())

  useEffect(() => {
    const stream = new PulseEventStream({
      onEvent: (e) => {
        if (e.type === 'stream.ready') return
        setEvents((prev) => [e, ...prev].slice(0, 200)) // bounded client buffer
        subs.current.forEach((fn) => fn(e))
      },
      onState: (s) => {
        setState(s)
        if (s === 'unauthorized') void logout()
      },
    })
    stream.start()
    return () => stream.close()
  }, [])

  const subscribe = useCallback((fn: (e: PulseEvent) => void) => {
    subs.current.add(fn)
    return () => {
      subs.current.delete(fn)
    }
  }, [])

  return <LiveCtx.Provider value={{ state, events, subscribe }}>{children}</LiveCtx.Provider>
}

export const useLive = () => useContext(LiveCtx)
