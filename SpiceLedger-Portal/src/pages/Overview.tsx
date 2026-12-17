import { Badge, Card, ErrorBox, Loading, Stat, Table } from '../components/ui'
import { fmtDate, fmtDateTime, money, qty } from '../lib/format'
import { useLive } from '../lib/live'
import type { Overview as O, Session } from '../lib/types'
import { useApi } from '../lib/useApi'
import { EventLine } from './Logs'

export default function Overview() {
  const { data, error, loading } = useApi<O>('/overview', {}, ['sync.', 'auction.', 'records.', 'prices.', 'source.', 'validation.'])
  const { events } = useLive()
  const d = data?.latest_auction
  return (
    <>
      <ErrorBox error={error} />
      <Loading show={loading && !data} />
      {data && (
        <>
          <div className="stats">
            <Stat label="Latest auction" value={fmtDate(d?.auction_date)} hint={d ? <Badge value={d.validation_status} /> : 'No data yet'} />
            <Stat label="Average price" value={money(d?.avg_price)} hint="per kg, overall benchmark" />
            <Stat label="Min / Max" value={`${money(d?.min_price)} / ${money(d?.max_price)}`} hint={d?.min_price ? 'min from Spices Board' : 'min pending validation'} />
            <Stat label="Arrived / Sold" value={qty(d?.qty_sold)} hint={`of ${qty(d?.qty_arrived)} arrived`} />
            <Stat label="Sessions · Lots" value={`${d?.session_count ?? 0} · ${d?.lots ?? 0}`} />
            <Stat label={`Today (${fmtDate(data.today)})`} value={<Badge value={data.today_status} />}
              hint={data.today_observation?.first_available_at ? `published ${fmtDateTime(data.today_observation.first_available_at)}` : 'awaiting publication'} />
          </div>
          <div className="grid-2">
            <Card title="Pipeline">
              <dl className="kv">
                <dt>Last successful sync</dt>
                <dd>{fmtDateTime(data.last_success_run?.finished_at)}</dd>
                <dt>Last run</dt>
                <dd>{data.last_run ? <><Badge value={data.last_run.status} /> {data.last_run.trigger} · {fmtDateTime(data.last_run.started_at)}</> : '—'}</dd>
                <dt>Currently running</dt>
                <dd>{data.running ? <Badge value="running" /> : 'idle'} {data.running}</dd>
                <dt>Last publish to Control</dt>
                <dd>{data.last_publish ? <><Badge value={data.last_publish.status} /> {fmtDateTime(data.last_publish.published_at)}</> : 'No grade-level prices published yet'}</dd>
              </dl>
              <p className="note">{data.benchmark_note}</p>
            </Card>
            <Card title="Source availability">
              <Table rowKey={(s) => s.source} rows={data.sources} columns={[
                { key: 's', label: 'Source', render: (s) => <><b>{s.source}</b> <small>{s.role}</small></> },
                { key: 'a', label: 'API', render: (s) => <Badge value={s.last_check ? (s.available ? 'available' : 'unavailable') : 'not_checked'} /> },
                { key: 'h', label: 'HTTP', render: (s) => s.last_check?.http_status || '—' },
                { key: 'l', label: 'Latest date', render: (s) => fmtDate(s.latest_auction_date) },
                { key: 'c', label: 'Last success', render: (s) => fmtDateTime(s.last_success_at) },
              ]} />
            </Card>
          </div>
          <div className="grid-2">
            <Card title={`Sessions · ${fmtDate(d?.auction_date)}`}>
              <Table<Session> rowKey={(s) => s.id} rows={data.latest_sessions ?? []} columns={[
                { key: 'a', label: 'Auctioneer', render: (s) => s.auctioneer },
                { key: 'l', label: 'Lots', render: (s) => s.lots, align: 'right' },
                { key: 'q', label: 'Sold', render: (s) => qty(s.qty_sold), align: 'right' },
                { key: 'v', label: 'Avg', render: (s) => money(s.avg_price), align: 'right' },
                { key: 'm', label: 'Max', render: (s) => money(s.max_price), align: 'right' },
              ]} />
            </Card>
            <Card title="Live activity">
              {events.length === 0 ? <p className="empty">Waiting for events…</p> : (
                <ul className="feed">{events.slice(0, 12).map((e) => <EventLine key={`${e.id}-${e.type}`} e={e} />)}</ul>
              )}
            </Card>
          </div>
        </>
      )}
    </>
  )
}
