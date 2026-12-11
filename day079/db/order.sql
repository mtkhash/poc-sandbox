CREATE TABLE orders (
  id uuid PRIMARY KEY,
  sku text NOT NULL,
  qty int NOT NULL,
  amount int NOT NULL,
  status text NOT NULL, -- pending / confirmed / failed
  created_at timestamptz NOT NULL DEFAULT now()
);
