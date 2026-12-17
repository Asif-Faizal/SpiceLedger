import { describe, expect, it, vi } from 'vitest'
import * as api from './api'

describe('api', () => {
  it('only exposes GET access to Pulse and builds clean queries', async () => {
    expect(Object.keys(api).filter((k) => /post|put|patch|delete|mutate/i.test(k))).toEqual([])
    expect(api.buildQuery({ from: '2026-12-10', to: '', page: 2, x: undefined })).toBe('?from=2026-12-10&page=2')
    const f = vi.spyOn(globalThis, 'fetch').mockResolvedValue(new Response(JSON.stringify({ success: true, data: { ok: 1 } }), { status: 200 }))
    await expect(api.pulseGet('/overview')).resolves.toEqual({ ok: 1 })
    const init = f.mock.calls[0][1] as RequestInit
    expect(init.method ?? 'GET').toBe('GET')
    expect(f.mock.calls[0][0]).toBe('/api/v1/pulse/overview')
    f.mockRestore()
  })
})
