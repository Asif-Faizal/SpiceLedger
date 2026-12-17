# SpiceLedger Portal — Pulse Desk

Read-only web back office for **Pulse**, SpiceLedger's market-intelligence service (small cardamom e-auctions).
React + TypeScript + Vite. Admin-only; it signs in through the Gateway (`/rest/accounts/login`) and reads
Pulse only through the Gateway (`/api/v1/pulse/*`). There are no buttons or APIs that change anything:
collection, validation, scheduling and publishing run automatically in the backend.

## Run

```bash
npm install
npm run dev        # http://localhost:5173, proxies /rest and /api to GATEWAY_URL (default http://localhost:8080)
npm test           # parser, reconnection, formatting, read-only API tests
npm run build      # static build in dist/
```

Docker: `make up-full-build` in `SpiceLedger-Backend` builds this image and serves it on `PULSE_DESK_PORT` (default 8081).

## Live updates

The app loads a REST snapshot per page, then listens to `GET /api/v1/pulse/events` (Server-Sent Events).
A fetch-based client sends the access token in the `Authorization` header (never in the URL), resumes with
`Last-Event-ID`, honours the server `retry`, backs off exponentially, refreshes an expired token and re-syncs the
snapshot after a reconnect. Pages re-fetch only when a relevant event arrives; there is no timer polling.

All times are shown in Asia/Kolkata. Prices are decimal strings from the API and are formatted without float math.
