import type { ReactNode } from 'react'

export function Card({ title, children, actions, className }: { title?: ReactNode; children: ReactNode; actions?: ReactNode; className?: string }) {
  return (
    <section className={`card ${className ?? ''}`}>
      {(title || actions) && (
        <header className="card-head">
          {title && <h2>{title}</h2>}
          {actions}
        </header>
      )}
      {children}
    </section>
  )
}

export function Stat({ label, value, hint, tone }: { label: string; value: ReactNode; hint?: ReactNode; tone?: string }) {
  return (
    <div className={`stat ${tone ?? ''}`}>
      <span className="stat-label">{label}</span>
      <span className="stat-value">{value}</span>
      {hint && <span className="stat-hint">{hint}</span>}
    </div>
  )
}

const TONES: Record<string, string> = {
  available: 'good', success: 'good', validated: 'good', mapped: 'good', inserted: 'good', updated: 'good', open: 'good', info: 'neutral',
  unchanged: 'neutral', running: 'info', pending: 'warn', partial: 'warn', unvalidated: 'neutral', no_auction: 'neutral', empty: 'warn',
  unmapped: 'warn', warn: 'warn', reconnecting: 'warn', connecting: 'info', withdrawn: 'neutral', unresolved: 'warn',
  unavailable: 'bad', failed: 'bad', rejected: 'bad', mismatch: 'bad', invalid: 'bad', error: 'bad', missing: 'bad', offline: 'bad',
  not_checked: 'neutral', unauthorized: 'bad',
}

export function Badge({ value }: { value?: string | null }) {
  const v = value || 'unknown'
  return <span className={`badge ${TONES[v] ?? 'neutral'}`}>{v.replace(/_/g, ' ')}</span>
}

export interface Column<T> {
  key: string
  label: string
  render: (row: T) => ReactNode
  align?: 'right' | 'left'
}

export function Table<T>({ rows, columns, empty, rowKey }: { rows: T[]; columns: Column<T>[]; empty?: string; rowKey: (r: T) => string | number }) {
  if (!rows.length) return <p className="empty">{empty ?? 'No data yet.'}</p>
  return (
    <div className="table-wrap">
      <table>
        <thead>
          <tr>
            {columns.map((c) => (
              <th key={c.key} className={c.align === 'right' ? 'num' : undefined}>
                {c.label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={rowKey(r)}>
              {columns.map((c) => (
                <td key={c.key} className={c.align === 'right' ? 'num' : undefined} data-label={c.label}>
                  {c.render(r)}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

export function Pager({ page, pageSize, total, onPage }: { page: number; pageSize: number; total: number; onPage: (p: number) => void }) {
  const pages = Math.max(1, Math.ceil(total / pageSize))
  return (
    <div className="pager">
      <button disabled={page <= 1} onClick={() => onPage(page - 1)} aria-label="Previous page">‹</button>
      <span>
        Page {page} of {pages} · {total} records
      </span>
      <button disabled={page >= pages} onClick={() => onPage(page + 1)} aria-label="Next page">›</button>
    </div>
  )
}

export interface FilterState {
  from: string
  to: string
  auctioneer?: string
  grade?: string
  status?: string
}

export function Filters({ value, onChange, fields = ['from', 'to'], statuses }: {
  value: FilterState
  onChange: (v: FilterState) => void
  fields?: (keyof FilterState)[]
  statuses?: string[]
}) {
  const set = (k: keyof FilterState) => (e: { target: { value: string } }) => onChange({ ...value, [k]: e.target.value })
  return (
    <div className="filters" role="search">
      {fields.includes('from') && (
        <label>
          From <input type="date" value={value.from} onChange={set('from')} max={value.to || undefined} />
        </label>
      )}
      {fields.includes('to') && (
        <label>
          To <input type="date" value={value.to} onChange={set('to')} min={value.from || undefined} />
        </label>
      )}
      {fields.includes('auctioneer') && (
        <label>
          Auctioneer <input type="search" placeholder="Any" value={value.auctioneer ?? ''} onChange={set('auctioneer')} />
        </label>
      )}
      {fields.includes('grade') && (
        <label>
          Grade <input type="search" placeholder="Any" value={value.grade ?? ''} onChange={set('grade')} />
        </label>
      )}
      {fields.includes('status') && statuses && (
        <label>
          Status
          <select value={value.status ?? ''} onChange={set('status')}>
            <option value="">Any</option>
            {statuses.map((s) => (
              <option key={s} value={s}>
                {s.replace(/_/g, ' ')}
              </option>
            ))}
          </select>
        </label>
      )}
    </div>
  )
}

export function ErrorBox({ error }: { error: string | null }) {
  return error ? <div className="error-box" role="alert">{error}</div> : null
}

export function Loading({ show }: { show: boolean }) {
  return show ? <div className="loading" aria-live="polite">Loading…</div> : null
}
