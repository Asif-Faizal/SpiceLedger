export interface DailyPrice {
  source: string
  auction_date: string
  avg_price: string
  max_price: string
  min_price: string | null
  qty_arrived: string
  qty_sold: string
  lots: number
  session_count: number
  validation_status: string
  validation_notes: string | null
  revision: number
  raw_response_id: number | null
  first_seen_at: string
  updated_at: string
}

export interface Session {
  id: number
  source: string
  auction_date: string
  auctioneer: string
  source_record_id: string | null
  lots: number
  qty_arrived: string
  qty_sold: string
  avg_price: string
  max_price: string
  min_price: string | null
  source_created_at: string | null
  source_updated_at: string | null
  validation_status: string
  validation_notes: string | null
  revision: number
  raw_response_id: number | null
  first_seen_at: string
  updated_at: string
}

export interface GradePrice {
  id: number
  source: string
  auction_date: string
  auctioneer: string
  external_grade: string
  external_size: string
  quantity_sold: string
  price: string
  min_price: string | null
  max_price: string | null
  lots: number
  mapping_status: string
  mapping_note: string | null
  control_product_id: string | null
  control_grade_id: string | null
  revision: number
  raw_response_id: number | null
  updated_at: string
}

export interface Mapping {
  id: number
  source: string
  external_grade: string
  external_size: string
  control_product_id: string
  control_grade_id: string
  active: boolean
  notes: string
}

export interface ControlGrade {
  id: string
  product_id: string
  name: string
  status: string
}

export interface Catalog {
  product_id: string
  product_name: string
  found: boolean
  grades: Record<string, ControlGrade>
  error?: string
}

export interface Mappings {
  mappings: Mapping[]
  control_catalog: Catalog | null
  control_product: string
  unmapped: GradePrice[]
  managed_by: string
  grade_data_sources: string[]
}

export interface SyncRun {
  id: number
  trigger: string
  status: string
  from_date: string
  to_date: string
  started_at: string
  finished_at: string | null
  records_fetched: number
  records_inserted: number
  records_updated: number
  records_unchanged: number
  prices_published: number
  error_count: number
  pending_dates: string[]
  error: string | null
}

export interface Schedule {
  name: string
  spec: string
  description: string
  next: string | null
  prev: string | null
}

export interface SyncStatus {
  timezone: string
  running: string
  schedules: Schedule[]
  last_run: SyncRun | null
  last_success_run: SyncRun | null
  pending_dates: string[]
  backfill_days: number
  auto_publish: boolean
  configured_via: string
  started_at: string
  sse_clients: number
}

export interface Observation {
  source: string
  auction_date: string
  availability: string
  first_checked_at: string
  first_available_at: string | null
  last_checked_at: string
  last_success_at: string | null
  last_modified_at: string | null
  source_published_at: string | null
  source_updated_at: string | null
  publication_delay_minutes: number | null
  last_http_status: number
  check_count: number
  change_count: number
  last_error: string | null
}

export interface RawMeta {
  id: number
  source: string
  endpoint: string
  http_status: number
  body_sha256: string
  body_bytes: number
  error: string | null
  sync_run_id: number | null
  fetched_at: string
  body?: string
}

export interface SourceStatus {
  source: string
  role: string
  available: boolean
  last_check: RawMeta | null
  last_success_at: string | null
  latest_auction_date: string | null
  latest_observation: Observation | null
  recent_errors_24h: number
}

export interface PublishRecord {
  id: number
  auction_date: string
  control_product_id: string
  control_grade_id: string
  price: string
  published_price: string
  quantity_sold: string
  source_rows: number
  status: string
  error: string | null
  sync_run_id: number | null
  published_at: string
}

export interface LogEvent {
  id: number
  type: string
  level: string
  payload: Record<string, unknown>
  created_at: string
}

export interface Overview {
  latest_auction: DailyPrice | null
  latest_sessions: Session[] | null
  today: string
  today_status: string
  today_observation: Observation | null
  last_success_run: SyncRun | null
  last_run: SyncRun | null
  last_publish: PublishRecord | null
  sources: SourceStatus[]
  running: string
  timezone: string
  last_event_id: number
  benchmark_note: string
}

export interface DelaySummary {
  samples: number
  median_minutes: number | null
  earliest_minutes: number | null
  latest_minutes: number | null
  median_time_of_day: string | null
  suggested_first_poll: string | null
}

export interface PublicationTimes {
  items: Observation[]
  page: number
  page_size: number
  total: number
  summary: DelaySummary
}

export interface History {
  source: string
  from: string
  to: string
  days: DailyPrice[]
  auctioneers: { auctioneer: string; points: Session[] }[]
}
