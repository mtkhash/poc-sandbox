# day58: SNS: PostgreSQL のレプリカ

## ステータス

進行中

SNS（[products/sns/](https://github.com/mtkhash/poc-sandbox/tree/day58/products/sns/)）の Compose にストリーミングレプリケーションの replica を足し、social の読み取りだけを向ける。投稿の直後に自分の投稿が見えない場面を再現し、対策を比べる（SNS の改善案「PostgreSQL のレプリカ」）。day43 の続き。

## 進め方

1=準備（replica・読み取り用の接続）、2=自分の投稿が見えない場面の再現と遅れ、3=対策を比べる（primary へ寄せる・sticky・LSN を待つ・`remote_apply`）、4=負荷をかけて読み取りを逃がす、5=replica が落ちた・大きく遅れた時、6=まとめ。

```sh
cd products/sns
docker compose exec -T db psql -U app -d sns < db/migrations/016_replication.sql   # 既にあるボリュームだけ（レプリケーション用のロール）
docker compose up -d db --wait                                  # hba_file を db/pg_hba.conf に替える
docker compose --profile replica up -d db-replica --wait        # 初回に pg_basebackup（スロット replica1）
DATABASE_URL_SOCIAL_READ=postgres://sns_social:sns_social@db-replica:5432/sns docker compose up -d --wait api
bash ../../day058/lab/step1.sh                                  # 種（day57）を入れ、タイムラインを primary・replica で2回ずつ
```

## ステップ1: 準備

- primary（`db`）: レプリケーション用のロール `sns_repl`（[016_replication.sql](https://github.com/mtkhash/poc-sandbox/blob/day58/products/sns/db/migrations/016_replication.sql)）と、replica からの接続の許可（[db/pg_hba.conf](https://github.com/mtkhash/poc-sandbox/blob/day58/products/sns/db/pg_hba.conf) を `hba_file` で読ませる。データの中の pg_hba.conf を書き換えないので、既にあるボリュームにも効く）
- replica（`db-replica`、profile `replica`、:5437）: 初回に `pg_basebackup -R -X stream -C -S replica1`、非同期。`REPLICA_ARGS` で設定を足せる
- Go: `DATABASE_URL_SOCIAL_READ` があれば、social の読み取り（`Get`・`Timeline`・`UserPosts`・`Visibility`・`Entries`・`LikeParts`）だけをその pool で読む（[pg/post.go](https://github.com/mtkhash/poc-sandbox/blob/day58/products/sns/api/internal/social/internal/adapter/pg/post.go)）。書く前の確かめ（`Author`、`Like` の中の SELECT）と account は primary のまま。既定（空）は今までどおり

| 確かめたこと | 予想 | 結果 |
|---|---|---|
| replica の作成（36 MB） | 数秒 | `up --wait` まで 3.4 秒 |
| 書いた後の `replay_lag` | 1ms 未満 | 0.45〜1.4ms（10 回） |
| replica への書き込み | 断られる | `cannot execute INSERT in a read-only transaction` |
| `sns_social` で繋げるか | 繋げる | 繋げる。列の権限も写り、`password_hash` は `permission denied` |
| タイムラインの p50・p99（Go に直、1 VU、2 回） | 今と同じ 2.3ms 前後 | primary 1.42〜1.45ms・3.3〜3.7ms、replica 1.40〜1.43ms・3.3〜3.8ms |

p50 は予想より低いが、2.3ms は day57 の索引（`likes_user`）の前の値で、primary と replica の差はない。replica へ向いていることは、2 秒の k6 の間に replica の `xact_commit` が約 1,800 増えたことで確かめた。

## 後片付け

（まとめで書く）
