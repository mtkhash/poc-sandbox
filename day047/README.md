# day47 2相コミットと分散ロック

DB が1つという前提（day11 の advisory lock、1つのトランザクション）が、DB が2つになると崩れる。PostgreSQL 2台の `PREPARE TRANSACTION` で 2相コミット（2PC）を組み、調整役が落ちた時を day42 の outbox と補償（Saga）で比べる。多重起動の防止を Redis と etcd のロックで組み、ロックの期限切れとフェンシングトークンを確かめる。使い捨ての実験なので `day047/` の中に置く。

1=準備、2=2相コミットを組む、3=調整役が落ちた時（outbox・Saga と比べる）、4=Redis のロックと期限切れ、5=フェンシングトークン（etcd）、6=まとめ

```sh
docker compose up -d   # pg1:55431・pg2:55432・redis:56379・etcd:52379
```

## ステップ1 準備

[compose.yaml](compose.yaml) で、PostgreSQL 17 の2台、Redis 8.0.6、etcd 3.6.5 を立てた。

- `max_prepared_transactions` の既定は 0。この状態では BEGIN と INSERT は通り、`PREPARE TRANSACTION` の時点で `ERROR: prepared transactions are disabled` になって、トランザクションは取り消された（行は 0）
- 10 にした pg2 では PREPARE が通った。psql を抜けても `pg_prepared_xacts` に残り、確定前なので行は見えなかった
- 設定の種類は `postmaster` で、起動時にしか変えられない。`ALTER SYSTEM` と `pg_reload_conf()` の後は `pending_restart = t` になり、再起動で効いた。再現しやすいように compose の `command` で渡す形にした
- メモリは pg1 19MB・pg2 42MB・Redis 12MB・etcd 12MB で、合計約 85MB
