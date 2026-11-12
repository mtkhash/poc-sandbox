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
```

## ステップ1: 準備

[seed.sql](lab/seed.sql) で load0001〜load2000（パスワードは全員同じ、bcrypt のハッシュを1つ使い回す）、1人10件の投稿（30 日に散らし、`uuidv7(-t)` で id の時刻を created_at にそろえる）、1人50フォロー、いいね（1投稿あたり平均2）を入れた。入れた後は users 2,493・posts 20,254・follows 100,047・likes 40,323。

[step1.js](lab/step1.js)（k6）は最初の 2 秒を warmup の scenario として捨て、10 秒を数える。1 VU、load0001 で、2 回流した。

| 経路 | 予想 | 結果（p50・p95・p99、RPS） |
|---|---|---|
| Go に直 `GET /timeline` | p50 数 ms・p95 10ms 以内 | 2.3〜2.4ms・2.8〜2.9ms・3.6〜3.8ms、391〜410 |
| edge → BFF の `GET /`（SSR、57 KB） | p50 40ms 前後 | **14.1〜14.8ms**・18.8〜19.9ms・23〜27ms、70 |
| Postman の performance | k6 と ±20% 以内 | 流せず |

edge は予想の約 1/3 で、Go に直の約 6 倍。40ms は day56 の SSE の応答のヘッダーまでの時間を使った予想で、画面の SSR とは別の処理だった。流している間、web のログに `Next.js encountered the unstable value Math.random() while prerendering`（Route "/"）が 5 分で 1,632 件出た（応答は全部 200）。

Postman の `postman performance run --runner local` は、手元で回す指定でも `postman login` が要り（「No authorization data found」）、`--duration` は分の整数で最短 1 分。ログインしないので比べていない（コレクションは [postman/](lab/postman/)）。

タイムラインの SQL（`EXPLAIN (ANALYZE, BUFFERS)`、Go と同じ PREPARE）は実行 2.1ms。posts は `posts_pkey` を新しい順に読み、`author_id = 自分 OR フォロー先（ハッシュ）` で 178 行中 157 行を捨てて 21 行。実行の大半（1.4ms）は「自分がいいねしたか」の EXISTS で、`likes` を **Seq Scan**（40,323 行を読んで 13 行）していた。likes の索引は `(post_id, user_id)` だけで、user_id が先頭の索引がない。likes が増えるほど、タイムラインの1回ごとに読む行が増える。
