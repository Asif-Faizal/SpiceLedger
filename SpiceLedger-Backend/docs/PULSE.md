# Pulse — market intelligence service

Pulse collects daily small-cardamom auction data, keeps raw responses and source
attribution, and publishes **genuine grade-level** prices to Control. It is
read-only toward everyone else: Control stays the sole owner of products, grades
and `daily_price`.

```
Spicesinfo API ─┐                      ┌─ REST + SSE (private :50053) ─ Gateway /api/v1/pulse/* ─ Pulse Desk
Spices Board ───┼─ pulse (cron, IST) ──┤
CSV grade feeds ┘     MySQL pulse_*    └─ gRPC UpsertDailyPrices ─ Control (daily_price)
```

## Sources

| Source | Role | Data |
|---|---|---|
| Spicesinfo (`/auction-history/daily`, `/auction-all`) | primary | daily + per-auctioneer sessions (avg, max, qty, lots) |
| Spices Board India (HTML, 10 rows/page) | validation | sessions with min price; slow (10–45 s), needs a browser-like UA |
| CSV feeds in `PULSE_GRADE_CSV_DIR` | grade source | `date,auctioneer,grade,size,quantity_sold,price[,min_price,max_price,lots]` |

Neither public site exposes grade-wise prices, so with the default config Pulse
stores auction benchmarks but publishes nothing. Overall averages are never spread
across grades.

## Grade mapping

Rows in `pulse_grade_mappings` (added by migration, never by Pulse or the UI)
map `(source, external_grade, external_size)` to a Control grade; `source='*'`
applies to all sources. Without one, an exact normalized name match inside the
configured product (`PULSE_CONTROL_PRODUCT_NAME`) is used. Anything else is
`unmapped`/`invalid`, shown in Pulse Desk and never published. Grade prices are
weighted by sold quantity, kept at 4 dp; Control stores `DECIMAL(10,2)` and rounds
half-up.

## Schedule (Asia/Kolkata)

| Job | Default | Purpose |
|---|---|---|
| morning | `40 13 * * *` | today |
| afternoon | `25 18 * * *` | today |
| delayed_retry | `*/20 19-22 * * *` | today, only if not yet available |
| reconciliation | `0 7 * * *` | previous `PULSE_RECONCILE_DAYS` days |

Startup backfills `PULSE_BACKFILL_DAYS` (7) days. Runs are serialized; all writes
are content-hash UPSERTs, so reruns report `unchanged`, and corrections bump a revision
and emit `records.corrected`. Publishing skips prices equal to the last accepted publish.

## API (GET only, `X-Pulse-Internal-Token` required)

`/health`, `/ready`, `/api/v1/` + `overview`, `prices/daily`, `prices/history`,
`auctions`, `grades/prices`, `grades/mappings`, `sync/status`, `sync/history`,
`sources/status`, `sources/publication-times`, `publishing/history`, `logs`,
`raw-responses[/{id}]`, `events`. Filters: `from`, `to`, `date` (YYYY-MM-DD),
`page`, `page_size` (≤500). Decimals are strings.

The Gateway exposes these at `/api/v1/pulse/*` for `admin`/`super_admin` Bearer
tokens only (session checked with Control), strips client credentials and adds the
internal token. Any non-GET returns 405.

## SSE

`GET /api/v1/pulse/events`: durable event IDs (`pulse_events`), replay via
`Last-Event-ID`, `retry: 5000`, heartbeat comments every `PULSE_SSE_HEARTBEAT`,
bounded per-client buffers (slow clients are dropped and reconnect), stream closes
at JWT expiry. Pulse Desk uses a fetch-based client so tokens never go in URLs.

## Configuration

See the Pulse block in `.env.local.example`. Production requires non-`dev-`
`PULSE_INTERNAL_TOKEN` (shared by Gateway and Pulse) and `PULSE_SERVICE_TOKEN`
(shared by Pulse and Control).

## Running

```bash
make run-pulse          # native
make up-full            # compose: pulse (no public port) + pulse-desk on :8081
make test-pulse
```

Pulse Desk: `cd ../SpiceLedger-Portal && npm install && npm run dev` (proxies to
`GATEWAY_URL`, default `http://localhost:8080`).

To start publishing: create the Cardamom product and grades in Control, add mapping
rows by migration, and drop authorized grade CSVs into `pulse/feeds/`.
