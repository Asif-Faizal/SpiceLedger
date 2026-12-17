import { describe, expect, it } from 'vitest'
import { fmtDate, fmtDateTime, groupIndian, minutesToClock, money } from './format'

describe('format', () => {
  it('formats decimal strings exactly', () => {
    expect(money('2547.28')).toBe('₹2,547.28')
    expect(money('3067.085')).toBe('₹3,067.085') // never rounded through float
    expect(money('2056')).toBe('₹2,056.00')
    expect(groupIndian('105385.5')).toBe('1,05,385.5')
    expect(money(null)).toBe('—')
  })
  it('renders times in Asia/Kolkata', () => {
    expect(fmtDateTime('2026-12-17T08:10:00Z')).toContain('13:40:00')
    expect(fmtDateTime('2026-12-17T08:10:00Z')).toContain('IST')
    expect(fmtDate('2026-12-16')).toBe('16 Dec 2026')
    expect(minutesToClock(19 * 60 + 20)).toBe('19:20')
  })
})
