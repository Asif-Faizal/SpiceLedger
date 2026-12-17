import { useMemo, useState } from 'react'
import { CartesianGrid, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { Badge, Card, ErrorBox, Filters, Pager, Stat, Table, type FilterState } from '../components/ui'
import { fmtDate, fmtDateTime, minutesToClock, todayIST } from '../lib/format'
import type { PublicationTimes, SourceStatus } from '../lib/types'
import { useApi } from '../lib/useApi'

export default function Sources() {
  const [f, setF] = useState<FilterState>({ from: todayIST(-30), to: todayIST(), status: '' })
  const [source, setSource] = useState('spicesinfo')
  const [page, setPage] = useState(1)
  const st = useApi<SourceStatus[]>('/sources/status', {}, ['source.', 'sync.'])
  const pt = useApi<PublicationTimes>('/sources/publication-times', { ...f, source, page, page_size: 31 }, ['auction.', 'source.', 'records.'])
  const trend = useMemo(() => [...(pt.data?.items ?? [])]
    .filter((o) => o.publication_delay_minutes != null)
    .sort((a, b) => a.auction_date.localeCompare(b.auction_date))
    .map((o) => ({ label: fmtDate(o.auction_date).slice(0, 6), hours: Math.round((o.publication_delay_minutes ?? 0) / 6) / 10 })), [pt.data])
  const sum = pt.data?.summary
  return (
    <>
      <ErrorBox error={st.error} />
      <div className="stats">
        {(st.data ?? []).map((s) => (
          <Stat key={s.source} label={`${s.source} · ${s.role}`} value={<Badge value={s.last_check ? (s.available ? 'available' : 'unavailable') : 'not_checked'} />}
            hint={<>HTTP {s.last_check?.http_status || '—'} · latest {fmtDate(s.latest_auction_date)} · {s.recent_errors_24h} errors/24h</>} />
        ))}
      </div>
      <div className="grid-2">
        <Card title="Observed publication time">
          <div className="stats compact">
            <Stat label="Median" value={sum?.median_time_of_day ?? '—'} hint="IST on auction day" />
            <Stat label="Earliest" value={minutesToClock(sum?.earliest_minutes)} />
            <Stat label="Latest" value={minutesToClock(sum?.latest_minutes)} />
            <Stat label="Suggested first poll" value={sum?.suggested_first_poll ?? '—'} hint={`${sum?.samples ?? 0} samples`} />
          </div>
          <p className="note">Delays come from the source’s own record timestamps where available. Suggestions inform future cron tuning via environment variables.</p>
        </Card>
        <Card title="Publication delay trend (hours after midnight IST)">
          <ResponsiveContainer width="100%" height={220}>
            <LineChart data={trend}>
              <CartesianGrid strokeDasharray="3 3" stroke="#e5e1d8" />
              <XAxis dataKey="label" />
              <YAxis width={40} />
              <Tooltip />
              <Line dataKey="hours" stroke="#c2783a" strokeWidth={2} />
            </LineChart>
          </ResponsiveContainer>
        </Card>
      </div>
      <Card title="Per-date observations" actions={
        <div className="row">
          <Filters value={f} onChange={(v) => { setF(v); setPage(1) }} fields={['from', 'to', 'status']}
            statuses={['available', 'partial', 'pending', 'no_auction', 'empty', 'unavailable', 'missing']} />
          <label className="filters">Source
            <select value={source} onChange={(e) => { setSource(e.target.value); setPage(1) }}>
              <option value="spicesinfo">Spicesinfo</option>
              <option value="spicesboard">Spices Board India</option>
            </select>
          </label>
        </div>}>
        <ErrorBox error={pt.error} />
        {pt.data && (
          <>
            <Table rowKey={(o) => o.source + o.auction_date} rows={pt.data.items} columns={[
              { key: 'd', label: 'Auction date', render: (o) => fmtDate(o.auction_date) },
              { key: 'a', label: 'Availability', render: (o) => <Badge value={o.availability} /> },
              { key: 'p', label: 'Source published', render: (o) => fmtDateTime(o.source_published_at) },
              { key: 'f', label: 'First seen', render: (o) => fmtDateTime(o.first_available_at) },
              { key: 'm', label: 'Last modified', render: (o) => fmtDateTime(o.last_modified_at) },
              { key: 'dl', label: 'Delay', render: (o) => minutesToClock(o.publication_delay_minutes), align: 'right' },
              { key: 'h', label: 'HTTP', render: (o) => o.last_http_status || '—', align: 'right' },
              { key: 'c', label: 'Checks', render: (o) => o.check_count, align: 'right' },
              { key: 'ch', label: 'Changes', render: (o) => o.change_count, align: 'right' },
              { key: 'e', label: 'Last error', render: (o) => o.last_error ? <span className="err">{o.last_error}</span> : '—' },
            ]} />
            <Pager page={pt.data.page} pageSize={pt.data.page_size} total={pt.data.total} onPage={setPage} />
          </>
        )}
      </Card>
    </>
  )
}
