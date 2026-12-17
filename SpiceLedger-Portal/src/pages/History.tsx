import { useMemo, useState } from 'react'
import { Bar, BarChart, CartesianGrid, Legend, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { Card, ErrorBox, Filters, Loading, type FilterState } from '../components/ui'
import { fmtDate, todayIST } from '../lib/format'
import type { History as H } from '../lib/types'
import { useApi } from '../lib/useApi'

const COLORS = ['#3f6e35', '#c2783a', '#2f6690', '#8a4fa3', '#b03a48', '#4c8c8a', '#7a6a2f', '#5b5b5b']
// Charts need numbers; Number() is used for plotting only, never for stored or published values.
const n = (v: string | null | undefined) => (v == null ? null : Number(v))

export default function History() {
  const [f, setF] = useState<FilterState>({ from: todayIST(-30), to: todayIST() })
  const { data, error, loading } = useApi<H>('/prices/history', { ...f }, ['records.'])
  const days = useMemo(() => (data?.days ?? []).map((d) => ({
    date: d.auction_date, label: fmtDate(d.auction_date).slice(0, 6),
    avg: n(d.avg_price), min: n(d.min_price), max: n(d.max_price), arrived: n(d.qty_arrived), sold: n(d.qty_sold),
  })), [data])
  const compare = useMemo(() => {
    const rows = new Map<string, Record<string, number | string | null>>()
    data?.auctioneers.forEach((a) => a.points.forEach((p) => {
      const r = rows.get(p.auction_date) ?? { date: p.auction_date, label: fmtDate(p.auction_date).slice(0, 6) }
      r[a.auctioneer] = n(p.avg_price)
      rows.set(p.auction_date, r)
    }))
    return [...rows.values()].sort((a, b) => String(a.date).localeCompare(String(b.date)))
  }, [data])
  const names = data?.auctioneers.map((a) => a.auctioneer) ?? []
  return (
    <>
      <Card title="Price history" actions={<Filters value={f} onChange={setF} />}>
        <ErrorBox error={error} />
        <Loading show={loading && !data} />
        <div className="chart">
          <ResponsiveContainer width="100%" height={300}>
            <LineChart data={days}>
              <CartesianGrid strokeDasharray="3 3" stroke="#e5e1d8" />
              <XAxis dataKey="label" />
              <YAxis domain={['auto', 'auto']} tickFormatter={(v) => `₹${v}`} width={70} />
              <Tooltip formatter={(v) => `₹${v}`} />
              <Legend />
              <Line dataKey="max" name="Maximum" stroke="#c2783a" dot={false} strokeWidth={2} />
              <Line dataKey="avg" name="Average" stroke="#3f6e35" strokeWidth={3} />
              <Line dataKey="min" name="Minimum" stroke="#2f6690" dot={false} strokeWidth={2} connectNulls />
            </LineChart>
          </ResponsiveContainer>
        </div>
      </Card>
      <div className="grid-2">
        <Card title="Quantity trend (kg)">
          <ResponsiveContainer width="100%" height={260}>
            <BarChart data={days}>
              <CartesianGrid strokeDasharray="3 3" stroke="#e5e1d8" />
              <XAxis dataKey="label" />
              <YAxis width={70} />
              <Tooltip />
              <Legend />
              <Bar dataKey="arrived" name="Arrived" fill="#d9c7a3" />
              <Bar dataKey="sold" name="Sold" fill="#3f6e35" />
            </BarChart>
          </ResponsiveContainer>
        </Card>
        <Card title="Auctioneer comparison (average ₹/kg)">
          <ResponsiveContainer width="100%" height={260}>
            <LineChart data={compare}>
              <CartesianGrid strokeDasharray="3 3" stroke="#e5e1d8" />
              <XAxis dataKey="label" />
              <YAxis domain={['auto', 'auto']} width={70} />
              <Tooltip />
              {names.map((name, i) => (
                <Line key={name} dataKey={name} name={name} stroke={COLORS[i % COLORS.length]} connectNulls={false} dot />
              ))}
            </LineChart>
          </ResponsiveContainer>
          <p className="note">Each auctioneer runs on its own days; points appear only for days it held an auction.</p>
        </Card>
      </div>
    </>
  )
}
