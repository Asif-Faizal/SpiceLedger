import { useCallback, useEffect, useRef, useState } from 'react'
import { pulseGet, type Params } from './api'
import { useLive } from './live'

/**
 * Loads a REST snapshot, then re-fetches (debounced) only when an SSE event whose type matches one of
 * `refreshOn` prefixes arrives. There is no timer-based polling.
 */
export function useApi<T>(path: string, params: Params = {}, refreshOn: string[] = []) {
  const [data, setData] = useState<T | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [loading, setLoading] = useState(true)
  const key = path + JSON.stringify(params)
  const paramsRef = useRef(params)
  paramsRef.current = params
  const { subscribe, state } = useLive()

  const load = useCallback(
    (signal?: AbortSignal) => {
      setLoading(true)
      pulseGet<T>(path, paramsRef.current, signal)
        .then((d) => {
          setData(d)
          setError(null)
        })
        .catch((e: Error) => {
          if (e.name !== 'AbortError') setError(e.message)
        })
        .finally(() => setLoading(false))
    },
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [key],
  )

  useEffect(() => {
    const ctrl = new AbortController()
    load(ctrl.signal)
    return () => ctrl.abort()
  }, [load])

  // Re-sync the snapshot after a reconnect (events may have been missed beyond the replay window).
  const prevState = useRef(state)
  useEffect(() => {
    if (state === 'open' && prevState.current === 'reconnecting') load()
    prevState.current = state
  }, [state, load])

  const refreshKey = refreshOn.join(',')
  useEffect(() => {
    if (!refreshKey) return
    const prefixes = refreshKey.split(',')
    let t: ReturnType<typeof setTimeout> | null = null
    const unsub = subscribe((e) => {
      if (!prefixes.some((p) => e.type.startsWith(p))) return
      if (t) clearTimeout(t)
      t = setTimeout(() => load(), 750)
    })
    return () => {
      unsub()
      if (t) clearTimeout(t)
    }
  }, [subscribe, load, refreshKey])

  return { data, error, loading, reload: load }
}
