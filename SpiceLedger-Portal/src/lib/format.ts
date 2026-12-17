// Display helpers. Prices arrive as exact decimal strings and are formatted without float arithmetic.

export const TZ = 'Asia/Kolkata'

const dtFmt = new Intl.DateTimeFormat('en-IN', {
  timeZone: TZ, day: '2-digit', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false,
})
const timeFmt = new Intl.DateTimeFormat('en-IN', { timeZone: TZ, hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false })

export function fmtDateTime(v?: string | null): string {
  if (!v) return '—'
  const d = new Date(v)
  return Number.isNaN(d.getTime()) ? v : `${dtFmt.format(d)} IST`
}

export function fmtTime(v?: string | null): string {
  if (!v) return '—'
  const d = new Date(v)
  return Number.isNaN(d.getTime()) ? v : timeFmt.format(d)
}

/** "2026-12-16" → "16 Dec 2026" (calendar date, no timezone shift). */
export function fmtDate(v?: string | null): string {
  if (!v) return '—'
  const [y, m, d] = v.split('-').map(Number)
  if (!y || !m || !d) return v
  const months = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']
  return `${String(d).padStart(2, '0')} ${months[m - 1]} ${y}`
}

/** Groups a decimal string Indian-style ("105385.5" → "1,05,385.5") without converting to a float. */
export function groupIndian(v: string): string {
  const neg = v.startsWith('-')
  const [int, frac] = (neg ? v.slice(1) : v).split('.')
  let out = int
  if (int.length > 3) {
    const last3 = int.slice(-3)
    const rest = int.slice(0, -3).replace(/\B(?=(\d{2})+(?!\d))/g, ',')
    out = `${rest},${last3}`
  }
  return `${neg ? '-' : ''}${out}${frac ? `.${frac}` : ''}`
}

/** Pads/keeps a decimal string to n places for display, without rounding through float. */
export function fixed(v: string, n = 2): string {
  const [int, frac = ''] = v.split('.')
  if (frac.length <= n) return n === 0 ? int : `${int}.${frac.padEnd(n, '0')}`
  return v // more precision than n (e.g. weighted 4dp prices): show it exactly, never round through float
}

export function money(v?: string | null): string {
  return v == null || v === '' ? '—' : `₹${groupIndian(fixed(v, 2))}`
}

export function qty(v?: string | null): string {
  return v == null || v === '' ? '—' : `${groupIndian(v)} kg`
}

export function minutesToClock(m?: number | null): string {
  if (m == null) return '—'
  const days = Math.floor(m / 1440)
  const r = ((m % 1440) + 1440) % 1440
  const hh = String(Math.floor(r / 60)).padStart(2, '0')
  const mm = String(r % 60).padStart(2, '0')
  return days > 0 ? `${hh}:${mm} (+${days}d)` : `${hh}:${mm}`
}

/** Today's date in IST as YYYY-MM-DD. */
export function todayIST(offsetDays = 0): string {
  const d = new Date(Date.now() + offsetDays * 86_400_000)
  return new Intl.DateTimeFormat('en-CA', { timeZone: TZ, year: 'numeric', month: '2-digit', day: '2-digit' }).format(d)
}
