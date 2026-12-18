CREATE TABLE payments (
  order_id uuid PRIMARY KEY,
  amount int NOT NULL,
  status text NOT NULL, -- authorized / voided
  created_at timestamptz NOT NULL DEFAULT now()
);
