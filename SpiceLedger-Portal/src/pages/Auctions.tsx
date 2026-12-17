import { useState } from 'react'
import { Badge, Card, ErrorBox, Filters, Loading, Pager, Table, type FilterState } from '../components/ui'
import type { Page } from '../lib/api'
import { fmtDate, fmtDateTime, money, qty, todayIST } from '../lib/format'
import type { Session } from '../lib/types'
import { useApi } from '../lib/useApi'

export default function Auctions() {
  const [f, setF] = useState<FilterState>({ from: todayIST(-30), to: todayIST(), auctioneer: '' })
  const [source, setSource] = useState('spicesinfo')
  const [page, setPage] = useState(1)
  const { data, error, loading } = useApi<Page<Session>>('/auctions', { ...f, source, page, page_size: 50 }, ['records.', 'validation.'])
  const change = (v: FilterState) => { setF(v); setPage(1) }
  return (
    <Card title="Auctioneer-wise sessions" actions={
      <div className="row">
        <Filters value={f} onChange={change} fields={['from', 'to', 'auctioneer']} />
        <label className="filters">Source
          <select value={source} onChange={(e) => { setSource(e.target.value); setPage(1) }}>
            <option value="spicesinfo">Spicesinfo</option>
            <option value="spicesboard">Spices Board India</option>
          </select>
        </label>
      </div>}>
      <ErrorBox error={error} />
      <Loading show={loading && !data} />
      {data && (
        <>
          <Table rowKey={(s) => s.id} rows={data.items} columns={[
            { key: 'd', label: 'Date', render: (s) => fmtDate(s.auction_date) },
            { key: 'a', label: 'Auctioneer', render: (s) => s.auctioneer },
            { key: 'l', label: 'Lots', render: (s) => s.lots, align: 'right' },
            { key: 'qa', label: 'Arrived', render: (s) => qty(s.qty_arrived), align: 'right' },
            { key: 'qs', label: 'Sold', render: (s) => qty(s.qty_sold), align: 'right' },
            { key: 'mn', label: 'Min', render: (s) => money(s.min_price), align: 'right' },
            { key: 'mx', label: 'Max', render: (s) => money(s.max_price), align: 'right' },
            { key: 'av', label: 'Avg', render: (s) => money(s.avg_price), align: 'right' },
            { key: 'v', label: 'Validation', render: (s) => <span title={s.validation_notes ?? ''}><Badge value={s.validation_status} /></span> },
            { key: 'r', label: 'Rev', render: (s) => s.revision, align: 'right' },
            { key: 'p', label: 'Source published', render: (s) => fmtDateTime(s.source_created_at) },
          ]} />
          <Pager page={data.page} pageSize={data.page_size} total={data.total} onPage={setPage} />
        </>
      )}
    </Card>
  )
}
