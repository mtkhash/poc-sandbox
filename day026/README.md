# day26: トレースでつなぐ（day25 の SNS に OpenTelemetry）

day25 の SNS（ブラウザ → Next.js の BFF → Go の API → PostgreSQL）に OpenTelemetry を入れ、1回の表示が Next.js と Go をまたぐ様子を1本のトレースで見る。アイデアメモの「主軸の構成の論点」に残した「追いかけ方」。day25 で数字だけで確かめたこと（往復の段の数・Suspense・401 の後の更新・Go からの知らせ・問い合わせ番号）を、トレースで見直す。day10（day6 の Go と nginx に OTel・LGTM）の続き。

## ステータス

完了（2026-10-19）

## 位置づけ

- 土台は [day025](../day025/README.md) の複製（day25 は完了なので触らない）。Compose のプロジェクト名だけ `day26` に変え、ポートは day25 と同じ（Next.js 8100・Go 8101・PostgreSQL 5436）。JWT の発行者・画面の題名などの `day25` の名前は、複製のまま残している
- 見る道具は day10 と同じ `grafana/otel-lgtm`（Grafana・Tempo・Loki・Prometheus を1つにまとめた学習用のイメージ。Grafana はホストの 3000番）
- 起動: `docker compose --profile web up -d --build`（day25 と同じ。web は profile `web`）

## 進め方

1=LGTM を足し、Go に計装（HTTP の入口・pgx の SQL）、2=Next.js に計装（`instrumentation.ts`）と `traceparent` の受け渡し、3=day25 の結果をトレースで見直す、4=ログとトレースをつなぐ、5=載せてはいけないもの・サンプリング、6=まとめ

## ステップ1: LGTM と Go の計装

Compose に `lgtm`（`grafana/otel-lgtm:0.35.0`。Grafana 3000・OTLP 4318・Tempo の API 3200、どれも `127.0.0.1`）を足し、Go に [api/otel.go](https://github.com/mtkhash/poc-sandbox/blob/day26/day026/api/otel.go) を足した。作りは day10 と同じ: `otelhttp` をいちばん外側、pgx に `otelpgx.NewTracer()`、送り先は `OTEL_EXPORTER_OTLP_ENDPOINT`（空なら無効）。スパンの名前にルートを付ける `withRoute` は、生成したルーティングの `Middlewares`（mux の内側でルートごとに動く）に渡した。

トレースは [e2e/trace.mjs](https://github.com/mtkhash/poc-sandbox/blob/day26/day026/e2e/trace.mjs) で木の形に出す（`node e2e/trace.mjs '{name="GET /timeline"}'`。列は始まり・長さ ms）。Tempo の検索は `start`・`end` を付けないと空が返り、送ってから検索に出るまで 5〜10 秒かかる。

```text
   0.0   2.7  GET /timeline          200
   0.3   0.0    pool.acquire
   0.3   2.3    SELECT               rows_affected=21（limit+1）
   0.3   1.2      SELECT             prepare（その接続で初めての時だけ）
```

- `db.query.text` は `$1` のままで、値は載らない（day10 と同じ）。同じ接続の2回目からは prepare の子が消える（pgx が文を作り置く）
- トークンなしの `/timeline`（401）はスパンの名前が `GET` だけ。kin-openapi の検証が mux より前で断るので、ルートが決まっていない
- `POST /tokens`（108 ms）は、SELECT の後 75 ms ほど子のスパンがない。bcrypt の時間で、計装していない区間は空白になる
- 直接の依存 7 → 13（ステップ4でログも足して 16）、イメージ 22.4 MB。day10 と同じく使わない gRPC のライブラリまで入る

## ステップ2: Next.js の計装と traceparent

[web/src/instrumentation.ts](https://github.com/mtkhash/poc-sandbox/blob/day26/day026/web/src/instrumentation.ts) で `@vercel/otel` の `registerOTel` を呼ぶ（Next.js の手引きのやり方）。送り先は Go と同じ環境変数。Next.js 自身が、リクエスト・描画・`fetch` のスパンを最初から出す。

**`traceparent` は既定では渡らなかった**。`@vercel/otel` は、`fetch` にトレースの文脈を付ける相手を既定で Vercel のデプロイの URL だけにしていて、Next.js の `fetch GET http://api:8080/timeline` と Go の `GET /timeline` が別々のトレースになった。`propagateContextUrls: [GO_API_URL]` を足すとつながった（外のサービスにトレースの ID を渡さないよう、Go だけにする）。BFF のセッションの表を引く所は出ないので、`@opentelemetry/instrumentation-pg` も足した（`NEXT_RUNTIME === "nodejs"` の時だけ読み込む）。

ログイン中のホーム（`GET /`）:

```text
   0.0  29.9  web  GET /
   2.0  25.9  web    render route (app) /
   7.0   2.9  web      pg.query:SELECT bff        ← セッション（1回目）
  11.0   5.6  web      fetch GET http://api:8080/timeline?limit=20
  12.3   1.8  api        GET /timeline
  12.6   1.3  api          SELECT
  14.0   1.1  web      pg.query:SELECT bff        ← セッション（2回目）
```

- Next.js の `fetch` 5.6 ms のうち、Go の中は 1.8 ms。残りはコンテナの間の往復と Node.js の側
- **セッションの SELECT が1回の表示で2回**。一時的にスタックを出すと、2回ともレイアウトの Nav からだった（ページの `requireLogin` は `cache` で1回目とまとまる）。day25 で「React の `cache` で1リクエストに1回」と書いたが、`cache` が効くのは描画1回の中だけで、Nav は1回の表示で2回描かれていた。数字だけでは気づけなかった
- 1回の表示で、`GET /` のほかに、名前が `GET` だけの1スパンのトレース（`next.bubble=true`）と `middleware GET` のトレースが別にできる。proxy.ts を通す呼び出しで、`x-middleware-next` で抜けた後、描画は新しいトレースとして始まる（受け取った `traceparent` がないため）。proxy.ts の中の処理は、描画とは別のトレースになる

## ステップ3: day25 の結果をトレースで見直す

**集約のやり方（day25 ステップ4）**: `LAB=1`・`LAB_DELAY=5ms` で `/lab/timeline` を呼び、`SUMMARY=1 node e2e/trace.mjs <id>` で数えた。段は Go の入口のスパンで数える（Next.js のスパンの時刻は 1 ms 単位に丸められていて、続けて呼んだものが重なって見え、順に41回が37段に数えられた）。

| やり方 | 全体 | Go を呼んだ数 | 段 | Go の中の合計 |
|---|---|---|---|---|
| JOIN | 11.4 ms | 1 | 1 | 6.3 ms |
| 1件ずつ順に | 384.7 ms | 41 | 41 | 286.6 ms |
| 全部を同時に | 35.7 ms | 41 | 2 | 279.1 ms |
| まとめて聞く | 18.5 ms | 3 | 2 | 19.6 ms |

段の数は day25 の表と同じ。同時に41回の時、2段目の40回は Go に 1.1 ms の間にそろって届き、接続を待つ時間（`pool.acquire`）は最大 1.9 ms だった。順に41回は、Go の外（往復と BFF）で 1回あたり約 2.4 ms かかっている。

**Suspense（day25 ステップ4）**: `LAB_SLOW_PATH=/users/u01/posts LAB_SLOW=2s` でプロフィールを開くと、`GET /u/[name]` のスパンは 2.2 秒（流し終わるまで）で、その中の `start response` は 51 ms（curl の最初の1バイトは 0.09 秒）。Go の `GET /users/{name}/posts` は、2秒の空白の後に SQL が並ぶ。

ほかに、数字では見えなかったことが出た:

- ログイン中のプロフィールで、Go の `GET /users/{name}` が2回。作り置き（`'use cache'` の `publicProfile`、トークンなし）と、その人向けの `fetchProfile` で、作り置きの方は描画の外（`GET /u/[name]` の直下）に付く。作り置きが当たると1回になる
- セッションを2回読む理由（ステップ2）が分かった。**リクエストの時にも Next.js は先に一度描いて捨てていて、Nav はその中でも動く**。アクセストークンの期限が近い時、2回とも `BEGIN` → `SELECT … FOR UPDATE` に入り、先読みの方は `fetch` が `HANGING_PROMISE_REJECTION`（「先読みが終わると fetch() は断られる」）で落ちて `ROLLBACK`、本番の方がロックを取ってリフレッシュした。Go への `POST /tokens/refresh` は1回だけ。day25 ステップ3の `FOR UPDATE` が、ここでもリフレッシュの二重送信を防いでいた
- 先読みの描画の中で、pg の計装がスパンの ID に `Math.random()` を使い、Next.js が `blocking-prerender-random` のエラーをログに出す（`/u/[name]` で4回。画面は 200 のまま）

**401 の後の更新と呼び直し（day25 ステップ6）**: Go の `JWT_SECRET` を替えてホームを開くと、1本のトレースに順に並んだ:

```text
  63.0   3.9  web  fetch GET /timeline
  66.2   0.3  api    GET                    401（identify が mux より前で断るので、ルート名なし）
  67.0        web  BEGIN・SELECT … FOR UPDATE
  68.0  11.2  web  fetch POST /tokens/refresh
  69.3   9.6  api    POST /tokens/refresh   200
  79.0        web  UPDATE・COMMIT
  80.0   3.8  web  fetch GET /timeline
  81.2   2.7  api    GET /timeline          200
```

**Go から BFF への知らせ（day25 ステップ5）**: 直す前は、Go の `POST /posts` と BFF の `POST /api/revalidate` が別々のトレースで、Go には送り出しのスパンもなかった。知らせの goroutine が `context.Background()` から始まり、HTTP クライアントも計装していないため。[api/notify.go](https://github.com/mtkhash/poc-sandbox/blob/day26/day026/api/notify.go) の `tags` に `ctx` を渡して `context.WithoutCancel(ctx)` から始め（応答の後も送り切る）、クライアントを `otelhttp.NewTransport` にした:

```text
   0.0   3.8  api  POST /posts                 201
   3.9  26.0  api    HTTP POST /api/revalidate  ← 応答を返した後に始まる子
  15.8   5.8  web      POST                    （proxy.ts を通す呼び出し）
  20.8   0.7  web      middleware POST
  22.8   7.7  web      POST /api/revalidate
```

`traceparent` を受け取ったので、ブラウザからの時は別々だった proxy.ts の呼び出しも同じトレースに入った。

## ステップ4: ログとトレースをつなぐ

- Go: ログを標準出力の JSON（`trace_id`・`span_id` 付き）と Loki（`otelslog`）の両方に出す（day10 と同じ。[api/otel.go](https://github.com/mtkhash/poc-sandbox/blob/day26/day026/api/otel.go)）。知らせの失敗のログも `ctx` 付きにした
- Next.js: [instrumentation.ts](https://github.com/mtkhash/poc-sandbox/blob/day26/day026/web/src/instrumentation.ts) の `onRequestError`（描画・Route Handler・Server Action の失敗で Next.js が呼ぶ）で、`digest`・`trace_id`・ルートを1行の JSON に出し、その時のスパン（`render route (app) /`）に `error.digest` を付ける

Go の `posts` の表の名前を一時的に変えてホームを開くと:

| どこ | 出たもの |
|---|---|
| ブラウザの HTML | 「問い合わせ番号」の `1984118745` だけ（`$RX("B:1","1984118745")`）。trace_id は入らない |
| web の標準出力 | `{"digest":"1984118745","trace_id":"dfece40a…","route":"/","kind":"render","err":"timeline: 500"}` |
| Tempo `{span.error.digest="1984118745"}` | そのトレース。Go の `GET /timeline` が 500、SQL のスパンが ERROR |
| Loki `{service_name="api"} \| trace_id="dfece40a…"` | Go の `handler error`（`relation "posts" does not exist`） |

day25 で「digest だけを見せ、中身はサーバーのログ」にしたが、web の digest と Go のログをつなぐものはなかった。digest をスパンに付けると、**番号1つから、Tempo の検索だけで Go の SQL のエラーまでたどれる**。外に見せる番号（digest）と内部の番号（trace_id）を分けるのは、day10 の request_id と trace_id と同じ考え方。

## ステップ5: 載せてはいけないもの・サンプリング

**載らないもの**: 画面から登録・投稿・ログアウト・ログインを通し（[e2e/sensitive.mjs](https://github.com/mtkhash/poc-sandbox/blob/day26/day026/e2e/sensitive.mjs)、Playwright はコンテナで動かす）、その間の全部のトレースの属性（リソース・スパン・イベント、69種類）と Loki のログから、パスワード・2つの `sid`・`Bearer`・JWT（`eyJ`）・`cookie`・`authorization` を探した（[e2e/scan.mjs](https://github.com/mtkhash/poc-sandbox/blob/day26/day026/e2e/scan.mjs)）。当たったのは SQL の文の列名 `password_hash` だけ。otelhttp・Next.js・`@vercel/otel`・pg の計装は、どれもヘッダーと本文を既定で載せず、SQL は `$1` のまま。URL は載るので、`/parts/users?ids=…` の利用者の id は入る（秘密ではないが、トークンを URL に入れると載る）。

**外から来た `traceparent`**: web に自分で決めた ID を付けて送ると、そのままその ID のトレースになった（別々のリクエストを1本に混ぜられる）。「記録しない」の印（`-00`）は、web（`@vercel/otel` の既定は `always_on`）は無視して記録し、Go（SDK の既定 `parentbased_always_on`）は従って記録しなかった。BFF はブラウザとの境目なので、[instrumentation.ts](https://github.com/mtkhash/poc-sandbox/blob/day26/day026/web/src/instrumentation.ts) で、受け取った文脈を使わず、送る時だけ付ける propagator（`outboundOnly`）にした。外から送った ID は使われなくなり（Tempo で 404）、Go は web のトレースに入ったまま。代わりに、ステップ3でつないだ Go からの知らせは、BFF の側で新しいトレースになる。

**入口で間引く**: web を `traceidratio` 0.2 にして、ログイン中のホームを50回開いた。

| Go の設定 | web の `GET /` | Go の `GET /timeline` | うち Go が根のトレース |
|---|---|---|---|
| 既定（`parentbased_always_on`） | 15 | 50 | 35 |
| `parentbased_always_off` | 13 | 13 | 0 |

`@vercel/otel` の `fetch` の計装は、記録しないと決めたリクエストでは `traceparent` を付けずに送るので、Go は「親がない」とみなし、自分で記録を始めていた。Go を `parentbased_always_off` にして、記録するかどうかは入口の web だけで決める（Go を直接呼ぶ時は記録されなくなる）。1回の表示の3本（proxy.ts を通す `GET`・`middleware GET`・`GET /`）は、それぞれ別に間引かれる。

**間引いたリクエストの失敗**: web を `always_off` にしてステップ4と同じ失敗を起こすと、web のログ（`a7df…`）と Go のログ（`9d47…`）で trace_id が違い、突き合わせられなかった。理由は上と同じで、`traceparent` が付かないため。[web/src/lib/api/client.ts](https://github.com/mtkhash/poc-sandbox/blob/day26/day026/web/src/lib/api/client.ts) の `goClient` で、記録しない時も自分で `traceparent`（`-00`）を付けると、両方のログが同じ trace_id になった。Tempo には残らない（404）が、Loki では Go のログをその trace_id で引ける。

- digest はエラーの文言から作る値で、同じ失敗は毎回同じ番号（3回とも `1984118745`）。1回の出来事を指す番号ではなく、Tempo を digest で探すと、同じ失敗のトレースが全部出る
- 失敗したトレースを間引かずに残すには、出そろってから決める tail サンプリング（day10 ステップ7の Collector）が要る。入口の head サンプリングだけでは、失敗も同じ割合で捨てる

## ステップ6: まとめ

### 1本につなぐために要ったもの

| つなぎ目 | 既定のまま | 足したもの |
|---|---|---|
| Next.js → Go | `traceparent` が付かず、別のトレース | `propagateContextUrls` を Go だけに（2） |
| Next.js → Go（記録しない時） | `traceparent` が付かず、Go が別の ID で記録を始める | Go は `parentbased_always_off`、`goClient` で `-00` を付ける（5） |
| Go → BFF の知らせ | `context.Background()` で別のトレース、送り出しのスパンもない | `ctx` と `otelhttp.NewTransport`（3）。ただし BFF は外からの文脈を受け取らない（5） |
| ブラウザ → Next.js | 外の `traceparent` の ID をそのまま使う | 受け取らず、送る時だけ付ける（5） |
| 画面の digest → ログ・トレース | つなぐものなし | `onRequestError` で digest と trace_id を1行に、スパンに `error.digest`（4） |
| BFF のセッションの表 | スパンが出ない | pg の計装（2） |

### トレースで初めて分かったこと

数字（day25 の `ms` や回数）だけでは見えず、トレースの図で見えたもの:

- セッションを1回の表示で2回読む。リクエストの時の先読みの描画で Nav が動くためで、期限が近い時は2本がロックを取り合い、先読みの方は `fetch` が断られて `ROLLBACK` になる（2・3）
- プロフィールは、作り置きが外れると Go に同じプロフィールを2回聞く（トークンなしの作り置きの分と、その人向けの分）（3）
- 1回の表示が3本のトレース（proxy.ts を通す呼び出し・middleware・描画）に分かれ、間引く時もそれぞれ別に決まる（2・5）
- 401 の後の更新と呼び直し、`FOR UPDATE` の待ちが、1本に順に並ぶ（3）

### 費用

| | 増えたもの |
|---|---|
| Go | 直接の依存 7 → 16、イメージ 22.8 MB、[api/otel.go](https://github.com/mtkhash/poc-sandbox/blob/day26/day026/api/otel.go) 105行 |
| Next.js | `dependencies` に OTel の10個（`node_modules` の数 98 → 120）、[instrumentation.ts](https://github.com/mtkhash/poc-sandbox/blob/day26/day026/web/src/instrumentation.ts) 55行 |
| 動かす時 | `lgtm` 約 714 MiB（web 53 MiB・api 23 MiB・db 41 MiB と比べて桁が違う） |
| 待ち | Tempo の検索に出るまで 5〜20 秒 |

**ここまでの流れ**: day10 は1つの Go と nginx で、トレースは「どこで待ったか」を見る道具だった。2つのサービスにまたがると、トレースがつながること自体に、既定のままでは足りないものが多かった。`traceparent` を渡す先・受け取る元・記録するかどうかを、境目ごとに決める必要がある。決めておけば、day25 で数字から推し量っていたこと（段の数・ロック・作り置き）を図で確かめられ、気づいていなかった二重の読み込みも見えた。

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| Next.js から Go への `fetch` で `traceparent` が自動で渡り、Next.js と Go のスパンが1本につながるか。つながらなければ何が要るか | 渡らない。`@vercel/otel` の `propagateContextUrls` に Go を入れるとつながった。記録しない時は付かないので、`goClient` で自分で付ける（2・5） |
| Go の1リクエストの中で、SQL がどう並ぶか（pgx の計装） | `pool.acquire` → SQL。接続の初回だけ prepare の子が付く。値は `$1` のまま。bcrypt のような計装していない区間は空白（1） |
| day25 ステップ4の「41段の N+1」と「JOIN の1段」が、トレースの図でどう見えるか | 段の数は 1・41・2・2 で day25 と同じ。同時の40回は 1.1 ms の間に Go に届く。Next.js の時刻は 1 ms 単位なので、段は Go の側で数える（3） |
| Suspense で先に送った部分・401 の後の更新と呼び直し・Go から BFF への知らせ（逆向きの呼び出し）がどう見えるか | `start response` 51 ms・全体 2.2 秒。401 → 更新 → 200 が1本に並ぶ。知らせは `ctx` を渡すまで別のトレースだった（3） |
| Go のログに `trace_id` を出し、day25 ステップ6の問い合わせ番号（digest）からトレースにたどり着けるか | 着ける。`onRequestError` でスパンに digest を付け、Tempo の検索から Go の SQL のエラーと Loki のログまで。digest は同じ失敗で同じ番号（4・5） |
| `Authorization`・Cookie・トークンがスパンの属性に載らないか。サンプリングをどこで決めるか | 載らない（URL と SQL の文は載る）。入口の web で決め、外の `traceparent` は受け取らず、Go は親に従う（`parentbased_always_off`）（5） |

## 後片付け

- 手元: `docker compose --profile web down -v`（コンテナと DB のボリューム。lgtm はボリュームなし）、`day26-api`・`day26-web`・`grafana/otel-lgtm:0.35.0`・Playwright（`mcr.microsoft.com/playwright:v1.64.1-noble`）のイメージ、`web/node_modules`・`web/.next`・`e2e/node_modules` を消した。`golang:1.27-alpine`・`postgres:18-alpine`・`node:24-alpine` のイメージは残す
