-- +goose Up
-- Pulse-owned tables. Pulse never writes Control tables (products, grade, daily_price);
-- prices reach daily_price only through Control's UpsertDailyPrices RPC.
-- Money and quantities use DECIMAL(18,4); timestamps are UTC DATETIME(3).

CREATE TABLE IF NOT EXISTS pulse_raw_responses (
  id             BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  source         VARCHAR(32)     NOT NULL,
  endpoint       VARCHAR(512)    NOT NULL,
  http_status    INT             NOT NULL DEFAULT 0,
  body           MEDIUMTEXT      NULL,
  body_sha256    CHAR(64)        NOT NULL DEFAULT '',
  error          TEXT            NULL,
  sync_run_id    BIGINT UNSIGNED NULL,
  fetched_at     DATETIME(3)     NOT NULL,
  INDEX idx_raw_source_time (source, fetched_at),
  INDEX idx_raw_run (sync_run_id)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS pulse_auction_daily (
  id                BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  source            VARCHAR(32)     NOT NULL,
  product_type      VARCHAR(32)     NOT NULL DEFAULT 'SMALL_CARDAMOM',
  auction_date      DATE            NOT NULL,
  avg_price         DECIMAL(18,4)   NOT NULL,
  max_price         DECIMAL(18,4)   NOT NULL,
  min_price         DECIMAL(18,4)   NULL,
  qty_arrived       DECIMAL(18,4)   NOT NULL,
  qty_sold          DECIMAL(18,4)   NOT NULL,
  lots              INT             NOT NULL DEFAULT 0,
  session_count     INT             NOT NULL DEFAULT 0,
  validation_status VARCHAR(16)     NOT NULL DEFAULT 'unvalidated',
  validation_notes  TEXT            NULL,
  content_hash      CHAR(64)        NOT NULL,
  revision          INT             NOT NULL DEFAULT 1,
  raw_response_id   BIGINT UNSIGNED NULL,
  first_seen_at     DATETIME(3)     NOT NULL,
  updated_at        DATETIME(3)     NOT NULL,
  UNIQUE KEY uq_daily (source, product_type, auction_date),
  INDEX idx_daily_date (auction_date)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS pulse_auction_sessions (
  id                BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  source            VARCHAR(32)     NOT NULL,
  auction_date      DATE            NOT NULL,
  auctioneer        VARCHAR(255)    NOT NULL,
  auctioneer_key    VARCHAR(255)    NOT NULL,
  source_record_id  VARCHAR(64)     NULL,
  lots              INT             NOT NULL DEFAULT 0,
  qty_arrived       DECIMAL(18,4)   NOT NULL,
  qty_sold          DECIMAL(18,4)   NOT NULL,
  avg_price         DECIMAL(18,4)   NOT NULL,
  max_price         DECIMAL(18,4)   NOT NULL,
  min_price         DECIMAL(18,4)   NULL,
  source_created_at DATETIME(3)     NULL,
  source_updated_at DATETIME(3)     NULL,
  validation_status VARCHAR(16)     NOT NULL DEFAULT 'unvalidated',
  validation_notes  TEXT            NULL,
  content_hash      CHAR(64)        NOT NULL,
  revision          INT             NOT NULL DEFAULT 1,
  raw_response_id   BIGINT UNSIGNED NULL,
  first_seen_at     DATETIME(3)     NOT NULL,
  updated_at        DATETIME(3)     NOT NULL,
  UNIQUE KEY uq_session (source, auction_date, auctioneer_key),
  INDEX idx_session_date (auction_date),
  INDEX idx_session_auctioneer (auctioneer_key)
) ENGINE=InnoDB;

-- Genuine grade-level transaction data only. Overall auction averages are never stored here.
CREATE TABLE IF NOT EXISTS pulse_grade_prices (
  id                 BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  source             VARCHAR(64)     NOT NULL,
  auction_date       DATE            NOT NULL,
  auctioneer         VARCHAR(255)    NOT NULL DEFAULT '',
  auctioneer_key     VARCHAR(255)    NOT NULL DEFAULT '',
  external_grade     VARCHAR(128)    NOT NULL,
  external_size      VARCHAR(64)     NOT NULL DEFAULT '',
  quantity_sold      DECIMAL(18,4)   NOT NULL,
  price              DECIMAL(18,4)   NOT NULL,
  min_price          DECIMAL(18,4)   NULL,
  max_price          DECIMAL(18,4)   NULL,
  lots               INT             NOT NULL DEFAULT 0,
  mapping_status     VARCHAR(16)     NOT NULL DEFAULT 'unmapped',
  mapping_note       VARCHAR(255)    NULL,
  control_product_id CHAR(27)        NULL,
  control_grade_id   CHAR(27)        NULL,
  content_hash       CHAR(64)        NOT NULL,
  revision           INT             NOT NULL DEFAULT 1,
  raw_response_id    BIGINT UNSIGNED NULL,
  first_seen_at      DATETIME(3)     NOT NULL,
  updated_at         DATETIME(3)     NOT NULL,
  UNIQUE KEY uq_grade_price (source, auction_date, auctioneer_key, external_grade, external_size),
  INDEX idx_grade_date (auction_date),
  INDEX idx_grade_mapping (mapping_status),
  INDEX idx_grade_control (control_grade_id, auction_date)
) ENGINE=InnoDB;

-- External-to-internal grade mappings. Maintained only through migrations (never via Pulse Desk).
-- source '*' applies to every source. Control IDs must reference existing Control grades.
CREATE TABLE IF NOT EXISTS pulse_grade_mappings (
  id                 BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  source             VARCHAR(64)     NOT NULL DEFAULT '*',
  external_grade     VARCHAR(128)    NOT NULL,
  external_size      VARCHAR(64)     NOT NULL DEFAULT '',
  control_product_id CHAR(27)        NOT NULL,
  control_grade_id   CHAR(27)        NOT NULL,
  active             TINYINT(1)      NOT NULL DEFAULT 1,
  notes              VARCHAR(255)    NULL,
  created_at         DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  UNIQUE KEY uq_mapping (source, external_grade, external_size)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS pulse_sync_runs (
  id                BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  trigger_type      VARCHAR(32)     NOT NULL,
  status            VARCHAR(16)     NOT NULL,
  from_date         DATE            NOT NULL,
  to_date           DATE            NOT NULL,
  started_at        DATETIME(3)     NOT NULL,
  finished_at       DATETIME(3)     NULL,
  records_fetched   INT             NOT NULL DEFAULT 0,
  records_inserted  INT             NOT NULL DEFAULT 0,
  records_updated   INT             NOT NULL DEFAULT 0,
  records_unchanged INT             NOT NULL DEFAULT 0,
  prices_published  INT             NOT NULL DEFAULT 0,
  error_count       INT             NOT NULL DEFAULT 0,
  pending_dates     VARCHAR(512)    NOT NULL DEFAULT '',
  error             TEXT            NULL,
  INDEX idx_runs_started (started_at),
  INDEX idx_runs_status (status)
) ENGINE=InnoDB;

-- One row per (source, auction date): when it was first seen, last changed and how late it was.
CREATE TABLE IF NOT EXISTS pulse_source_observations (
  id                        BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  source                    VARCHAR(32)     NOT NULL,
  auction_date              DATE            NOT NULL,
  availability              VARCHAR(16)     NOT NULL,
  first_checked_at          DATETIME(3)     NOT NULL,
  first_available_at        DATETIME(3)     NULL,
  last_checked_at           DATETIME(3)     NOT NULL,
  last_success_at           DATETIME(3)     NULL,
  last_modified_at          DATETIME(3)     NULL,
  source_published_at       DATETIME(3)     NULL,
  source_updated_at         DATETIME(3)     NULL,
  publication_delay_minutes INT             NULL,
  last_http_status          INT             NOT NULL DEFAULT 0,
  check_count               INT             NOT NULL DEFAULT 0,
  change_count              INT             NOT NULL DEFAULT 0,
  content_hash              CHAR(64)        NOT NULL DEFAULT '',
  last_error                TEXT            NULL,
  UNIQUE KEY uq_observation (source, auction_date),
  INDEX idx_obs_date (auction_date)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS pulse_publish_history (
  id                 BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  auction_date       DATE            NOT NULL,
  control_product_id CHAR(27)        NOT NULL,
  control_grade_id   CHAR(27)        NOT NULL,
  price              DECIMAL(18,4)   NOT NULL,
  published_price    VARCHAR(32)     NOT NULL DEFAULT '',
  quantity_sold      DECIMAL(18,4)   NOT NULL,
  source_rows        INT             NOT NULL DEFAULT 0,
  status             VARCHAR(16)     NOT NULL,
  error              TEXT            NULL,
  sync_run_id        BIGINT UNSIGNED NULL,
  published_at       DATETIME(3)     NOT NULL,
  INDEX idx_publish_date (auction_date),
  INDEX idx_publish_grade (control_grade_id, auction_date, published_at)
) ENGINE=InnoDB;

-- Durable SSE event log: gives stable event IDs and Last-Event-ID replay across restarts.
CREATE TABLE IF NOT EXISTS pulse_events (
  id         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  event_type VARCHAR(64)     NOT NULL,
  level      VARCHAR(8)      NOT NULL DEFAULT 'info',
  payload    TEXT            NOT NULL,
  created_at DATETIME(3)     NOT NULL,
  INDEX idx_events_time (created_at),
  INDEX idx_events_type (event_type, id)
) ENGINE=InnoDB;

INSERT IGNORE INTO schema_migrations (version, name, description)
VALUES (10, 'pulse_schema', 'Pulse market intelligence tables (raw responses, auctions, grade prices, sync, monitoring, publishing, events)');

-- +goose Down
DROP TABLE IF EXISTS pulse_events;
DROP TABLE IF EXISTS pulse_publish_history;
DROP TABLE IF EXISTS pulse_source_observations;
DROP TABLE IF EXISTS pulse_sync_runs;
DROP TABLE IF EXISTS pulse_grade_mappings;
DROP TABLE IF EXISTS pulse_grade_prices;
DROP TABLE IF EXISTS pulse_auction_sessions;
DROP TABLE IF EXISTS pulse_auction_daily;
DROP TABLE IF EXISTS pulse_raw_responses;
DELETE FROM schema_migrations WHERE version = 10;
