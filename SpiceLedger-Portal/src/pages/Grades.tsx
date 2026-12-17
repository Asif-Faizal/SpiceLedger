import { useState } from 'react'
import { Badge, Card, ErrorBox, Filters, Loading, Pager, Table, type FilterState } from '../components/ui'
import type { Page } from '../lib/api'
import { fmtDate, money, qty, todayIST } from '../lib/format'
import type { Catalog, GradePrice, Mappings, PublishRecord } from '../lib/types'
import { useApi } from '../lib/useApi'

function gradeName(cat: Catalog | null | undefined, id: string | null) {
  if (!id) return '—'
  return cat?.grades?.[id]?.name ?? id
}

export default function Grades() {
  const [f, setF] = useState<FilterState>({ from: todayIST(-30), to: todayIST(), grade: '', status: '' })
  const [page, setPage] = useState(1)
  const prices = useApi<Page<GradePrice>>('/grades/prices', { ...f, page, page_size: 50 }, ['grade.', 'records.'])
  const maps = useApi<Mappings>('/grades/mappings', {}, ['grade.'])
  const pubs = useApi<Page<PublishRecord>>('/publishing/history', { page: 1, page_size: 20 }, ['prices.'])
  const cat = maps.data?.control_catalog
  const unmapped = maps.data?.unmapped ?? []
  return (
    <>
      {unmapped.length > 0 && (
        <div className="alert warn" role="alert">
          <b>{unmapped.length} unmapped or invalid grade row(s).</b> They are kept in Pulse and never published to Control.
          Mappings are maintained through backend migrations, not in Pulse Desk.
          <ul>{[...new Set(unmapped.map((u) => `${u.external_grade}${u.external_size ? ` (${u.external_size})` : ''} — ${u.mapping_note ?? u.mapping_status}`))].slice(0, 8).map((s) => <li key={s}>{s}</li>)}</ul>
        </div>
      )}
      <div className="grid-2">
        <Card title="Control master data (read-only)">
          <ErrorBox error={maps.error} />
          {cat ? (
            <dl className="kv">
              <dt>Product</dt>
              <dd>{cat.found ? `${cat.product_name} (${cat.product_id})` : <><Badge value="missing" /> No Control product named “{maps.data?.control_product}”</>}</dd>
              <dt>Grades</dt>
              <dd>{Object.values(cat.grades ?? {}).map((g) => g.name).join(', ') || '—'}</dd>
              {cat.error && <><dt>Status</dt><dd><Badge value="unavailable" /> {cat.error}</dd></>}
            </dl>
          ) : <p className="empty">Loaded on the next sync with grade-level data.</p>}
          <p className="note">Grade-level sources: {maps.data?.grade_data_sources.join(', ') || 'none configured'}. Spicesinfo and Spices Board publish auction-level data only, so they never update Control grades.</p>
        </Card>
        <Card title="Grade mappings (migration-controlled)">
          <Table rowKey={(m) => m.id} rows={maps.data?.mappings ?? []} empty="No mappings defined." columns={[
            { key: 'e', label: 'External grade', render: (m) => `${m.external_grade}${m.external_size ? ` · ${m.external_size}` : ''}` },
            { key: 's', label: 'Source', render: (m) => m.source },
            { key: 'g', label: 'Control grade', render: (m) => gradeName(cat, m.control_grade_id) },
            { key: 'a', label: 'Active', render: (m) => <Badge value={m.active ? 'mapped' : 'withdrawn'} /> },
          ]} />
        </Card>
      </div>
      <Card title="Grade prices" actions={<Filters value={f} onChange={(v) => { setF(v); setPage(1) }} fields={['from', 'to', 'grade', 'status']}
        statuses={['mapped', 'unmapped', 'invalid', 'unresolved', 'withdrawn']} />}>
        <ErrorBox error={prices.error} />
        <Loading show={prices.loading && !prices.data} />
        {prices.data && (
          <>
            <Table rowKey={(g) => g.id} rows={prices.data.items} empty="No genuine grade-level transaction data has been collected." columns={[
              { key: 'd', label: 'Date', render: (g) => fmtDate(g.auction_date) },
              { key: 'e', label: 'External grade', render: (g) => g.external_grade },
              { key: 'z', label: 'Size', render: (g) => g.external_size || '—' },
              { key: 'a', label: 'Auctioneer', render: (g) => g.auctioneer || '—' },
              { key: 'c', label: 'Control product / grade', render: (g) => g.control_grade_id ? `${cat?.product_name ?? g.control_product_id} / ${gradeName(cat, g.control_grade_id)}` : '—' },
              { key: 'q', label: 'Qty sold', render: (g) => qty(g.quantity_sold), align: 'right' },
              { key: 'p', label: 'Actual price', render: (g) => money(g.price), align: 'right' },
              { key: 's', label: 'Source', render: (g) => g.source },
              { key: 'm', label: 'Mapping', render: (g) => <span title={g.mapping_note ?? ''}><Badge value={g.mapping_status} /></span> },
            ]} />
            <Pager page={prices.data.page} pageSize={prices.data.page_size} total={prices.data.total} onPage={setPage} />
          </>
        )}
      </Card>
      <Card title="Weighted averages published to Control">
        <Table rowKey={(p) => p.id} rows={pubs.data?.items ?? []} empty="Nothing published yet." columns={[
          { key: 'd', label: 'Date', render: (p) => fmtDate(p.auction_date) },
          { key: 'g', label: 'Control grade', render: (p) => gradeName(cat, p.control_grade_id) },
          { key: 'w', label: 'Weighted avg', render: (p) => money(p.price), align: 'right' },
          { key: 'c', label: 'Stored by Control', render: (p) => money(p.published_price || null), align: 'right' },
          { key: 'q', label: 'Qty sold', render: (p) => qty(p.quantity_sold), align: 'right' },
          { key: 'r', label: 'Rows', render: (p) => p.source_rows, align: 'right' },
          { key: 's', label: 'Result', render: (p) => <span title={p.error ?? ''}><Badge value={p.status} /></span> },
        ]} />
      </Card>
    </>
  )
}
