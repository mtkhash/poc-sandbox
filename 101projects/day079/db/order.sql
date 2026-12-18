CREATE TABLE orders (
  id uuid PRIMARY KEY,
  sku text NOT NULL,
  qty int NOT NULL,
  amount int NOT NULL,
  status text NOT NULL, -- pending / confirmed / failed
  created_at timestamptz NOT NULL DEFAULT now()
);
-- outbox（day79 ステップ5。ORDER_MODE=async の時だけ使う。order が起動の時にも CREATE TABLE IF NOT EXISTS で作る）
CREATE TABLE outbox (
  order_id uuid PRIMARY KEY,
  sku text NOT NULL,
  qty int NOT NULL,
  amount int NOT NULL,
  step text NOT NULL, -- reserve / pay
  attempts int NOT NULL DEFAULT 0,
  next_at timestamptz NOT NULL DEFAULT now(),
  last_error text
);
