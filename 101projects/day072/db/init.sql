-- 注文。status は pending → paid（webhook で）。shipped は発送した回数で、2 以上なら二重の発送
create table orders (
  id             bigserial primary key,
  item           text not null,
  amount         int  not null,
  status         text not null default 'pending',
  session_id     text unique,
  payment_intent text,
  shipped        int  not null default 0,
  created_at     timestamptz not null default now(),
  paid_at        timestamptz
);

-- 何がいつ届いたか（ステップ1: success_url と webhook の順、ステップ2: 署名の結果）
create table arrivals (
  id         bigserial primary key,
  kind       text not null,          -- success_url / webhook
  session_id text,
  event_id   text,
  event_type text,
  sig_ok     boolean,
  note       text,
  at         timestamptz not null default clock_timestamp()
);

-- 受け手の冪等（ステップ3）。処理済みの evt_ を覚える
create table processed_events (
  event_id     text primary key,
  processed_at timestamptz not null default now()
);
