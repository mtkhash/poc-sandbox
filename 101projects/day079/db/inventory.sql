CREATE TABLE stock (sku text PRIMARY KEY, qty int NOT NULL CHECK (qty >= 0));
CREATE TABLE reservations (
  order_id uuid PRIMARY KEY,
  sku text NOT NULL REFERENCES stock(sku),
  qty int NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO stock VALUES ('SKU-1', 10000000);
