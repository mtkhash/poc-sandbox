# day43: レプリケーションと冗長化（PostgreSQL）

## ステータス

進行中

PostgreSQL 17 の primary と standby（ストリーミングレプリケーション）で、非同期の遅れ・同期の重さ・primary が落ちた時の昇格と消える書き込みを確かめる。day44 の CockroachDB と比べる相手にする。使い捨ての実験なので `day043/` の中に置く。

## 進め方

1=非同期の遅れと書いた直後に読むと古い、2=`synchronous_commit` ごとの重さ、3=primary を落として手で昇格・消えた書き込み、4=Patroni＋etcd で自動の昇格、5=まとめ。

```sh
docker compose up -d   # primary（:5443）と standby（:5444）。standby は初回に pg_basebackup -R -C -S standby1
go run ./step1               # 1件書いて、すぐ standby で読む ×1000
go run ./step1 -writers 8    # 裏で 8 接続が書き続ける間に同じことをする
```

## ステップ1: 非同期の遅れと、書いた直後に読むと古い

[step1/main.go](step1/main.go): primary に1行 INSERT し、確定が返ったらすぐ standby で同じ id を読む。見えなければ見えるまで読み直す。1,000回 × 3回（負荷ありは2回）。

| | 予想 | 結果 |
|---|---|---|
| すぐ読んで見えなかった | 2〜3割 | 93〜98% |
| 確定から standby で見えるまで | — | 中央値 0.32 ms・最大 1.9 ms |
| 裏で 8 接続が書く時（9,600 件/秒） | 数 ms | 見えるまで中央値 0.8 ms・最大 4.5 ms、`replay_lag` 0.7〜0.8 ms、primary との差 約 1.7 KB |
| 参考: standby の `fsync=off` | — | 見えなかった 2〜8% |

- 参考: standby との往復（`SELECT 1`）0.17〜0.31 ms、primary の INSERT 0.27 ms、standby のディスクの `fdatasync` 77 µs（`pg_test_fsync`）
- standby は、受け取った WAL を**自分のディスクに flush してから**当てる（walreceiver が flush した所までしか startup は進まない）。この flush の約 80 µs のぶん、クライアントの「確定を受け取る → standby に問い合わせる」に負ける。`fsync=off` にすると勝ち負けが逆になり、予想の割合に近づいた
- 遅れはふつう 1 ms 未満で、`replay_lag` だけを見ると問題ないように見える。それでも、書いた人がすぐ読み返すと、ほぼ毎回古い。対策は、書いた人の読み取りを primary に向けるか、次のステップの `remote_apply`
