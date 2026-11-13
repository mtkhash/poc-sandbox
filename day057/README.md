# day57: SNS: 負荷をかけて遅い所を探す

## ステータス

進行中

SNS（[products/sns/](https://github.com/mtkhash/poc-sandbox/tree/day57/products/sns/)）に k6 で負荷をかけ、p95・p99 と pprof で遅い所を探す。bcrypt から argon2id へ移し、同時のハッシュを絞る（SNS の改善案「2段階の認証の残り」）。

## 進め方

1=準備（種のデータ・k6・Postman）、2=読む API を測る（膝・開いたモデル）、3=pprof で探して直す、4=ログインの負荷と巻き込まれ、5=argon2id への移行、6=同時のハッシュを絞る、7=まとめ。

```sh
brew install k6
cd products/sns && docker compose --profile web up -d
docker compose exec -T db psql -v ON_ERROR_STOP=1 -U app -d sns < ../../day057/lab/seed.sql   # 種（23 秒。何度流しても同じ）
cd ../../day057/lab && ln -sfn ../../day056/lab/node_modules node_modules   # Playwright は day56 のを使う
k6 run -e TARGET=go step1.js                                  # Go に直 GET /timeline
k6 run -e TARGET=edge -e COOKIE="$(node cookie.mjs)" step1.js # edge 経由 GET /（SSR）
(cd ../../products/sns && LOGIN_NAME_BURST=100000 LOGIN_IP_BURST=100000 docker compose --profile web up -d)   # 200 人分ログインするので緩める
bash step2.sh                                                 # 段ごとに k6・docker stats・pg_stat_activity（記録は out2/）
k6 run -q -e MODE=closed -e VUS=50 step2.js                   # 1 段だけ（MODE=open -e RATE=2000 も）
```

## ステップ1: 準備

[seed.sql](lab/seed.sql) で load0001〜load2000（パスワードは全員同じ、bcrypt のハッシュを1つ使い回す）、1人10件の投稿（30 日に散らし、`uuidv7(-t)` で id の時刻を created_at にそろえる）、1人50フォロー、いいね（1投稿あたり平均2）を入れた。入れた後は users 2,493・posts 20,254・follows 100,047・likes 40,323。

[step1.js](lab/step1.js)（k6）は最初の 2 秒を warmup の scenario として捨て、10 秒を数える。1 VU、load0001 で、2 回流した。

| 経路 | 予想 | 結果（p50・p95・p99、RPS） |
|---|---|---|
| Go に直 `GET /timeline` | p50 数 ms・p95 10ms 以内 | 2.3〜2.4ms・2.8〜2.9ms・3.6〜3.8ms、391〜410 |
| edge → BFF の `GET /`（SSR、57 KB） | p50 40ms 前後 | **14.1〜14.8ms**・18.8〜19.9ms・23〜27ms、70 |
| Postman（`collection run`、3,000 回） | k6 と ±20% 以内 | 平均 **7ms**（最小 3・最大 61）、53 |

edge は予想の約 1/3 で、Go に直の約 6 倍。40ms は day56 の SSE の応答のヘッダーまでの時間を使った予想で、画面の SSR とは別の処理だった。流している間、web のログに `Next.js encountered the unstable value Math.random() while prerendering`（Route "/"）が 5 分で 1,632 件出た（応答は全部 200）。

Postman は `postman login` の後も、`performance run` に手元の JSON を渡すと、読んだ直後に `error while parsing createbBy`（`PERFORMANCE_TEST_FAILED`）で止まった（使い方の例はどれもクラウドのコレクションの ID）。代わりに `postman collection run`（1 本ずつ順に回す）で同じ `GET /timeline` を 3,000 回流した。`--output`（1 回ずつの記録）は Enterprise のチームだけなので、p95 などは出ず、平均だけを比べた。k6 も同じ 1 分（`-e DURATION=60s`）に揃えると、24,725 回・398/秒・p50 2.28ms・p99 3.52ms で、10 秒の時と同じ。Postman は応答の平均が k6 の約 3 倍、1 回の繰り返しは約 19ms（57 秒 ÷ 3,000）で、応答の 7ms の外に約 12ms かかっていた。コレクションは [postman/](lab/postman/)。

タイムラインの SQL（`EXPLAIN (ANALYZE, BUFFERS)`、Go と同じ PREPARE）は実行 2.1ms。posts は `posts_pkey` を新しい順に読み、`author_id = 自分 OR フォロー先（ハッシュ）` で 178 行中 157 行を捨てて 21 行。実行の大半（1.4ms）は「自分がいいねしたか」の EXISTS で、`likes` を **Seq Scan**（40,323 行を読んで 13 行）していた。likes の索引は `(post_id, user_id)` だけで、user_id が先頭の索引がない。likes が増えるほど、タイムラインの1回ごとに読む行が増える。

## ステップ2: 読む API を測る

[step2.js](lab/step2.js) で Go に直の `GET /timeline` を、VU ごとに別の利用者（load0001〜）で叩いた。各段 20 秒、最初の 3 秒は捨てる。[step2.sh](lab/step2.sh) は、負荷中に `docker stats` と `pg_stat_activity`（sns_social の接続）も取る。失敗はどの段も 0。

閉じたモデル（VU を固定）:

| VU | RPS | p50 | p95 | p99 | api の CPU | db の CPU |
|---|---|---|---|---|---|---|
| 1 | 404 | 2.3ms | 3.0 | 3.9 | 17% | 65% |
| 5 | 1,504 | 3.0 | 4.5 | 5.8 | 94% | 301% |
| 10 | 1,762 | 5.2 | 8.6 | 11.5 | 121% | 397% |
| 20 | **1,867** | 10.1 | 15.7 | 20.3 | 125% | 450% |
| 50 | 1,814 | 26.4 | 35.9 | 47.4 | 119% | 459% |
| 100 | 1,788 | 54.3 | 68.1 | 84.9 | 122% | 464% |
| 200 | 1,744 | 111.0 | 137.7 | 165.1 | 125% | 467% |

開いたモデル（`constant-arrival-rate`、maxVUs 400）:

| 毎秒 | 実際の RPS | p50 | p95 | p99 | dropped |
|---|---|---|---|---|---|
| 500 | 500 | 2.5ms | 4.2 | 9.4 | 0 |
| 1,000 | 1,000 | 2.6 | 9.2 | 31.1 | 0 |
| 1,500 | 1,500 | 3.5 | 17.0 | 36.1 | 0 |
| 1,750 | 1,740 | 99.3 | 233.9 | 247.5 | 168 |
| 2,000 | 1,670 | 235.2 | 270.5 | 285.4 | 5,605 |
| 3,000 | 1,669 | 236.9 | 262.7 | 302.7 | 22,633 |
| 6,000 | 1,661 | 237.3 | 266.8 | 308.5 | 73,766 |

| 予想 | 結果 |
|---|---|
| 膝は 10〜20 VU・2,000〜3,000 回/秒 | 10〜20 VU は当たり。上限は **1,867 回/秒** |
| 200 VU で p50 約 80ms、p99 はその 1.5〜2 倍 | p50 111ms（200 ÷ 1,744 ≈ 115ms でリトルの法則どおり）、p99 は 1.49 倍 |
| CPU を一番使うのは db | 当たり。db は約 465%（8 コア中 4.7）で頭打ち、api 約 120%、k6 約 65% |
| 開いた 1,000 回/秒で p99 10ms 未満 | p99 31ms（p95 は 9ms）。上限の半分強でも、しっぽは伸びた |
| 開いた 4,000 回/秒で p99 が秒の単位 | 0.3 秒で止まった。上限を超えた段は、どれも p50 230〜240ms |

上限を外したのは、1 回の db の CPU を「SQL の実行 2.1ms」で見積もった所。実際は 4.65 コア ÷ 1,800 回/秒 ≈ 2.6ms で、SQL を受け取る・計画する・返す分が乗る。接続は pgxpool の既定の最大 8 本まで開き、同時に active なのは 4〜7 本で、db の CPU は 8 コアを使い切っていない。開いたモデルで上限を超えた段の p50 が 235ms でそろったのは、k6 の maxVUs（400）が溜まる数の上限になり、400 ÷ 約 1,700 回/秒 ≈ 235ms で止まったため。dropped（送れなかった分）が、本当なら溜まって遅れる分で、本物の利用者に上限はないので、遅れは時間とともに伸び続ける。
