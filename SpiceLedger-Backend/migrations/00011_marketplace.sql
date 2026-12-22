-- +goose Up
-- Version 10 is reserved by the Pulse branch.
--
-- reserved_qty is stock that sits in an open marketplace listing. It is still
-- owned (remaining_qty and positions do not change) but it cannot be sold or
-- listed a second time. It only changes while the position row is locked.
ALTER TABLE buy_lots
  ADD COLUMN reserved_qty DECIMAL(18,4) NOT NULL DEFAULT 0 AFTER remaining_qty,
  ADD CONSTRAINT chk_buy_lots_reserved CHECK (reserved_qty >= 0 AND reserved_qty <= remaining_qty);

-- All DATETIME columns below are UTC, written with UTC_TIMESTAMP or a UTC
-- value, so expiry does not depend on the MySQL session time zone.
--
-- The highest bid is kept on the listing row. A bid locks that row, so two
-- bids cannot both believe they are the highest.
CREATE TABLE IF NOT EXISTS market_listings (
  id                  CHAR(27)      NOT NULL,
  seller_id           CHAR(27)      NOT NULL,
  spice_grade_id      CHAR(27)      NOT NULL,
  quantity            DECIMAL(18,4) NOT NULL CHECK (quantity > 0),
  min_price           DECIMAL(18,4) NULL,
  status              ENUM('open','sold','cancelled','expired') NOT NULL DEFAULT 'open',
  expires_at          DATETIME      NULL,
  highest_bid_price   DECIMAL(18,4) NULL,
  highest_bidder_id   CHAR(27)      NULL,
  bid_count           INT UNSIGNED  NOT NULL DEFAULT 0,
  sell_transaction_id CHAR(27)      NULL,
  buy_transaction_id  CHAR(27)      NULL,
  idempotency_key     VARCHAR(64)   NULL,
  created_at          DATETIME      NOT NULL,
  closed_at           DATETIME      NULL,

  PRIMARY KEY (id),
  UNIQUE KEY uq_listing_seller_key (seller_id, idempotency_key),
  INDEX idx_listing_status_created (status, created_at),
  INDEX idx_listing_due (status, expires_at),
  CONSTRAINT fk_listing_seller   FOREIGN KEY (seller_id) REFERENCES accounts (id),
  CONSTRAINT fk_listing_bidder   FOREIGN KEY (highest_bidder_id) REFERENCES accounts (id),
  CONSTRAINT fk_listing_grade    FOREIGN KEY (spice_grade_id) REFERENCES grade (id),
  CONSTRAINT fk_listing_sell_txn FOREIGN KEY (sell_transaction_id) REFERENCES transactions (id),
  CONSTRAINT fk_listing_buy_txn  FOREIGN KEY (buy_transaction_id) REFERENCES transactions (id)
) ENGINE=InnoDB;

-- One row per purchase lot in the listing. purchase_date is copied from the lot.
CREATE TABLE IF NOT EXISTS market_listing_lots (
  listing_id    CHAR(27)      NOT NULL,
  buy_lot_id    CHAR(27)      NOT NULL,
  quantity      DECIMAL(18,4) NOT NULL CHECK (quantity > 0),
  purchase_date DATE          NOT NULL,

  PRIMARY KEY (listing_id, buy_lot_id),
  CONSTRAINT fk_listing_lot_listing FOREIGN KEY (listing_id) REFERENCES market_listings (id),
  CONSTRAINT fk_listing_lot_lot     FOREIGN KEY (buy_lot_id) REFERENCES buy_lots (id)
) ENGINE=InnoDB;

-- Bids are append-only. price is per kg for the whole listing.
CREATE TABLE IF NOT EXISTS market_bids (
  id         CHAR(27)      NOT NULL,
  listing_id CHAR(27)      NOT NULL,
  bidder_id  CHAR(27)      NOT NULL,
  price      DECIMAL(18,4) NOT NULL CHECK (price > 0),
  created_at DATETIME      NOT NULL,

  PRIMARY KEY (id),
  UNIQUE KEY uq_bid_listing_price (listing_id, price),
  INDEX idx_bid_bidder (bidder_id, listing_id),
  CONSTRAINT fk_bid_listing FOREIGN KEY (listing_id) REFERENCES market_listings (id),
  CONSTRAINT fk_bid_bidder  FOREIGN KEY (bidder_id) REFERENCES accounts (id)
) ENGINE=InnoDB;

INSERT IGNORE INTO schema_migrations (version, name, description)
VALUES (11, 'marketplace', 'Marketplace listings, purchase lots, bids, and reserved stock');

-- +goose Down
DROP TABLE IF EXISTS market_bids;
DROP TABLE IF EXISTS market_listing_lots;
DROP TABLE IF EXISTS market_listings;
ALTER TABLE buy_lots
  DROP CHECK chk_buy_lots_reserved,
  DROP COLUMN reserved_qty;
DELETE FROM schema_migrations WHERE version = 11;
