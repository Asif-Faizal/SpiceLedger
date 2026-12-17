import { useState } from 'react'
import { Badge, Card, ErrorBox, Pager, Table } from '../components/ui'
import { pulseGet, type Page } from '../lib/api'
import { fmtDateTime, fmtTime } from '../lib/format'
import type { PulseEvent } from '../lib/sse'
import type { LogEvent, RawMeta } from '../lib/types'
import { useApi } from '../lib/useApi'

const CATEGORIES: Record<string, string> = {
  '': 'All events',
  'source.collect.error': 'Collection errors',
  'source.parse.error': 'Normalization / parsing errors',
  'validation.': 'Validation mismatches',
  'grade.': 'Unmapped grades & mapping changes',
  'prices.': 'Control publishing results',
  'sync.': 'Synchronization',
}

function summary(p: Record<string, unknown>): string {
  return Object.entries(p)
    .filter(([, v]) => v !== '' && v !== null && v !== undefined)
    .map(([k, v]) => `${k}=${typeof v === 'object' ? JSON.stringify(v) : String(v)}`)
    .join(' · ')
}

export function EventLine({ e }: { e: PulseEvent | LogEvent }) {
  return (
    <li className={`ev ${e.level}`}>
      <time>{fmtTime(e.created_at)}</time> <b>{e.type}</b> <span>{summary(e.payload ?? {})}</span>
    </li>
  )
}

export default function Logs() {
  const [type, setType] = useState('')
  const [level, setLevel] = useState('')
  const [page, setPage] = useState(1)
  const [rawPage, setRawPage] = useState(1)
  const [rawErrors, setRawErrors] = useState(false)
  const [open, setOpen] = useState<RawMeta | null>(null)
  const [openErr, setOpenErr] = useState<string | null>(null)
  const logs = useApi<Page<LogEvent>>('/logs', { type, level, page, page_size: 50 }, [''])
  const raws = useApi<Page<RawMeta>>('/raw-responses', { page: rawPage, page_size: 20, status: rawErrors ? 'error' : '' }, ['source.checked'])

  const view = (id: number) => {
    setOpenErr(null)
    pulseGet<RawMeta>(`/raw-responses/${id}`).then(setOpen).catch((e: Error) => setOpenErr(e.message))
  }
  return (
    <>
      <Card title="Event log" actions={
        <div className="filters">
          <label>Category
            <select value={type} onChange={(e) => { setType(e.target.value); setPage(1) }}>
              {Object.entries(CATEGORIES).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
            </select>
          </label>
          <label>Level
            <select value={level} onChange={(e) => { setLevel(e.target.value); setPage(1) }}>
              <option value="">Any</option><option value="info">info</option><option value="warn">warn</option><option value="error">error</option>
            </select>
          </label>
        </div>}>
        <ErrorBox error={logs.error} />
        {logs.data && (
          <>
            <Table rowKey={(e) => e.id} rows={logs.data.items} columns={[
              { key: 't', label: 'Time (IST)', render: (e) => fmtDateTime(e.created_at) },
              { key: 'l', label: 'Level', render: (e) => <Badge value={e.level} /> },
              { key: 'y', label: 'Event', render: (e) => <code>{e.type}</code> },
              { key: 'p', label: 'Details', render: (e) => <span className="details">{summary(e.payload ?? {})}</span> },
            ]} />
            <Pager page={logs.data.page} pageSize={logs.data.page_size} total={logs.data.total} onPage={setPage} />
          </>
        )}
      </Card>
      <Card title="Raw source responses" actions={
        <label className="filters"><input type="checkbox" checked={rawErrors} onChange={(e) => { setRawErrors(e.target.checked); setRawPage(1) }} /> Errors only</label>}>
        <ErrorBox error={raws.error || openErr} />
        {raws.data && (
          <>
            <Table rowKey={(r) => r.id} rows={raws.data.items} columns={[
              { key: 'i', label: '#', render: (r) => r.id },
              { key: 't', label: 'Fetched', render: (r) => fmtDateTime(r.fetched_at) },
              { key: 's', label: 'Source', render: (r) => r.source },
              { key: 'e', label: 'Endpoint', render: (r) => <code className="endpoint">{r.endpoint}</code> },
              { key: 'h', label: 'HTTP', render: (r) => <Badge value={r.error || r.http_status >= 400 || !r.http_status ? 'error' : String(r.http_status)} />, align: 'right' },
              { key: 'b', label: 'Bytes', render: (r) => r.body_bytes, align: 'right' },
              { key: 'v', label: '', render: (r) => <button className="link" onClick={() => view(r.id)}>View</button> },
            ]} />
            <Pager page={raws.data.page} pageSize={raws.data.page_size} total={raws.data.total} onPage={setRawPage} />
          </>
        )}
      </Card>
      {open && (
        <div className="modal" role="dialog" aria-modal="true" onClick={() => setOpen(null)}>
          <div className="modal-body" onClick={(e) => e.stopPropagation()}>
            <header className="card-head">
              <h2>Raw response #{open.id} · {open.source}</h2>
              <button onClick={() => setOpen(null)} aria-label="Close">✕</button>
            </header>
            <p className="note">{open.endpoint} · HTTP {open.http_status} · sha256 {open.body_sha256.slice(0, 16)}… · {fmtDateTime(open.fetched_at)}</p>
            {open.error && <div className="error-box">{open.error}</div>}
            <pre className="raw">{(open.body ?? '').slice(0, 200_000)}</pre>
          </div>
        </div>
      )}
    </>
  )
}
