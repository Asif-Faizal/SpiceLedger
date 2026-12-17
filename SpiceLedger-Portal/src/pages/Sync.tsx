import { useState } from 'react'
import { Badge, Card, ErrorBox, Loading, Pager, Table } from '../components/ui'
import type { Page } from '../lib/api'
import { fmtDate, fmtDateTime } from '../lib/format'
import type { SyncRun, SyncStatus } from '../lib/types'
import { useApi } from '../lib/useApi'

export default function Sync() {
  const [page, setPage] = useState(1)
  const status = useApi<SyncStatus>('/sync/status', {}, ['sync.'])
  const history = useApi<Page<SyncRun>>('/sync/history', { page, page_size: 25 }, ['sync.'])
  const s = status.data
  return (
    <>
      <ErrorBox error={status.error} />
      <Loading show={status.loading && !s} />
      {s && (
        <div className="grid-2">
          <Card title="Schedules (Asia/Kolkata)">
            <Table rowKey={(x) => x.name} rows={s.schedules} columns={[
              { key: 'n', label: 'Job', render: (x) => <><b>{x.name.replace(/_/g, ' ')}</b><br /><small>{x.description}</small></> },
              { key: 's', label: 'Cron', render: (x) => <code>{x.spec}</code> },
              { key: 'l', label: 'Last', render: (x) => fmtDateTime(x.prev) },
              { key: 'x', label: 'Next', render: (x) => fmtDateTime(x.next) },
            ]} />
            <p className="note">Schedules are configured through environment variables ({s.configured_via}); they cannot be changed here.</p>
          </Card>
          <Card title="Status">
            <dl className="kv">
              <dt>Now running</dt><dd>{s.running ? <><Badge value="running" /> {s.running}</> : 'idle'}</dd>
              <dt>Last run</dt><dd>{s.last_run ? <><Badge value={s.last_run.status} /> {fmtDateTime(s.last_run.started_at)}</> : '—'}</dd>
              <dt>Last success</dt><dd>{fmtDateTime(s.last_success_run?.finished_at)}</dd>
              <dt>Pending dates</dt><dd>{s.pending_dates.length ? s.pending_dates.map(fmtDate).join(', ') : 'none'}</dd>
              <dt>Startup backfill</dt><dd>previous {s.backfill_days} completed days</dd>
              <dt>Automatic publishing</dt><dd>{s.auto_publish ? 'enabled' : 'disabled'}</dd>
              <dt>Service started</dt><dd>{fmtDateTime(s.started_at)}</dd>
            </dl>
          </Card>
        </div>
      )}
      <Card title="Execution history">
        <ErrorBox error={history.error} />
        {history.data && (
          <>
            <Table rowKey={(r) => r.id} rows={history.data.items} columns={[
              { key: 'i', label: '#', render: (r) => r.id },
              { key: 't', label: 'Trigger', render: (r) => r.trigger.replace(/_/g, ' ') },
              { key: 's', label: 'Status', render: (r) => <Badge value={r.status} /> },
              { key: 'w', label: 'Window', render: (r) => r.from_date === r.to_date ? fmtDate(r.from_date) : `${fmtDate(r.from_date)} → ${fmtDate(r.to_date)}` },
              { key: 'st', label: 'Started', render: (r) => fmtDateTime(r.started_at) },
              { key: 'f', label: 'Fetched', render: (r) => r.records_fetched, align: 'right' },
              { key: 'in', label: 'Inserted', render: (r) => r.records_inserted, align: 'right' },
              { key: 'u', label: 'Updated', render: (r) => r.records_updated, align: 'right' },
              { key: 'p', label: 'Published', render: (r) => r.prices_published, align: 'right' },
              { key: 'pd', label: 'Pending', render: (r) => r.pending_dates.join(', ') || '—' },
              { key: 'e', label: 'Errors', render: (r) => r.error_count ? <details><summary>{r.error_count}</summary><pre>{r.error}</pre></details> : 0 },
            ]} />
            <Pager page={history.data.page} pageSize={history.data.page_size} total={history.data.total} onPage={setPage} />
          </>
        )}
      </Card>
    </>
  )
}
