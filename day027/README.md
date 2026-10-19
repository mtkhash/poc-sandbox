# day27: Go の API を外に出す（API キー・回数の制限・版の管理）

SNS の Go の API を、BFF を通らない外の利用者（自分のスクリプト・他社のシステム）にも開ける。アイデアメモの「主軸の構成の論点」に残した「Go の API を外にも出す」。day25 で「仕様を先に書き、権限を Go に置いておけば、後で足すのは入口だけで済む」と書いたのを確かめ、外に出すと増えるもの（2種類目の認証・回数の制限・版の管理・外向けのドキュメント）を足して、BFF 経由の道と並べる。

## ステータス

進行中

## 位置づけ

- コードは [products/sns/](../products/sns/README.md) を直接直す（day26 の終わりはタグ `day26`）。この day から複製をやめた
- lgtm（約 714 MiB）は profile `trace` に分け、トレースの送り先は既定で空（Go も Next.js も計装を止める）にした
- 起動: `products/sns` で `docker compose --profile web up -d --build`

## 進め方

1=API キー（発行・保存・確かめる・取り消し）、2=外向けの入口 `/v1`（公開する操作だけの仕様・BFF の道と並べる）、3=回数の制限・本文の大きさ、4=版の管理（`/v2`・oasdiff・古い版を残す）、5=外向けのドキュメントと Postman で外の利用者として叩く、6=まとめ

## ステップ1: API キー

外の利用者には、本人の代わりに呼ぶ API キー（GitHub の personal access token と同じ種類）を、本人が BFF の設定画面から発行する。パスワードで `POST /tokens` を呼ばせない（他社のシステムに本人のパスワードを預けることになる）。

- **形**: `sns_` ＋32バイトのランダムな値（47文字）。`Authorization: Bearer` に付け、Go の `identify` が接頭辞で JWT（`eyJ`）と見分ける。表（[db/migrations/003_api_keys.sql](https://github.com/mtkhash/poc-sandbox/blob/day27/products/sns/db/migrations/003_api_keys.sql)）には SHA-256（32バイト）と一覧で見分ける先頭12文字だけを置き、キーそのものは発行の応答で1回だけ返す（[api/apikeys.go](https://github.com/mtkhash/poc-sandbox/blob/day27/products/sns/api/apikeys.go)）
- **範囲（scope）は仕様に書く**: 既定の `security` を `bearerJWT` か `apiKey: [read]`、書き込む9つの操作を `apiKey: [write]` にし、kin-openapi の `AuthenticationFunc` が渡す `Scopes` と、キーの範囲を比べる（[api/auth.go](https://github.com/mtkhash/poc-sandbox/blob/day27/products/sns/api/auth.go)）。キーの発行・一覧・取り消しは `bearerJWT` だけ（キーでキーを作れると、read のキーから write のキーを作れる）
- **ハンドラーと見える範囲の決まりは、そのまま**。キーの持ち主を JWT と同じ `principal` にするので、`canSeeSQL` もハンドラーも変えていない

[step1.sh](step1.sh)（curl）と [step1.mjs](step1.mjs)（Playwright で設定画面から発行・取り消し）の結果:

| 試したこと | 結果 |
|---|---|
| read のキーで `GET /me`・`GET /timeline` | 200・200 |
| read のキーで `POST /posts` | **403**、`WWW-Authenticate: Bearer error="insufficient_scope", scope="write"` |
| read＋write のキーで `POST /posts` | 201 |
| read＋write のキーで `POST /me/api-keys` | 403「この操作は API キーでは使えません」 |
| read のキーで、鍵アカウント（未承認）の投稿の一覧 | 403（JWT の時と同じ決まり） |
| 他人の JWT で、alice のキーを取り消す | 404（他人のキーは、ないものと同じ） |
| でたらめなキー `sns_xxx` | 401 `invalid_token` |
| 画面で範囲を1つも選ばずに発行 | 「範囲を確かめてください」（Go の `minItems` の 400 を BFF が日本語に） |
| 発行の後に設定画面を開き直す | HTML にキーはなく、先頭12文字だけ |
| **ログアウトした後のアクセストークン（JWT）** | **200**（期限の5分まで使える。day23 と同じ） |
| **取り消した直後のキー** | **401**（次のリクエストから） |

範囲が足りない時は、最初は 401 だった。kin-openapi は `security` のどれも通らなければ同じエラーを返すので、誰かが分かっている時（`identify` で印が付いた時）は 403 に分けた（[api/problem.go](https://github.com/mtkhash/poc-sandbox/blob/day27/products/sns/api/problem.go)）。401 だと「印を付け直せば通る」と読める。

**費用**: キーは来るたびに DB を引く（JWT は署名を確かめるだけ）。`ab -n 2000 -c 10` で `GET /me` を3回ずつ:

| | 1秒あたり | 中央値・99% |
|---|---|---|
| JWT | 4558・5180・4854 件 | 2 ms・5〜6 ms |
| API キー | 4235・4796・4159 件 | 2 ms・5〜7 ms |

1割ほど少ない（SQL が1本増える）。最後に使った時刻（`last_used_at`）は1分より古い時だけ書くので、キーでの 6000 回のリクエストの間の `api_keys` の UPDATE は1回だった。毎回書くと、読むだけのリクエストのたびに行を書き換える。

| | JWT（BFF の道） | API キー（外の道） |
|---|---|---|
| 期限 | 5分（リフレッシュで延ばす） | なし（取り消すまで） |
| 止める | 期限まで止まらない | 取り消せば次から 401 |
| 確かめる手間 | 署名だけ（DB なし） | 毎回 DB（SELECT 1本） |
| 範囲 | 本人のすべて | read・write |
| 漏れた時 | 5分で使えなくなる | 取り消すまで使える。接頭辞 `sns_` で secret scanning に見つけさせる（day30） |

## ステップ2: 外向けの入口 `/v1`

```
BFF ──JWT──▶ /     ─ identify（JWT だけ）─ 検証（openapi.yaml）─┐
                                                                 ├─▶ 同じハンドラー・同じ canSeeSQL
外  ──キー─▶ /v1/  ─ identify（キーだけ）─ 検証（v1.yaml）──────┘
```

- **外に出す操作は、仕様に `x-public: true` を付けて選ぶ**（15個）。外向けの仕様 [api/oapi/v1.yaml](https://github.com/mtkhash/poc-sandbox/blob/day27/products/sns/api/oapi/v1.yaml) は `redocly bundle v1` で openapi.yaml から作る。Redocly の組み込みの `filter-in` は「印の値が違うもの」を消し、印のない操作は残すので、付け忘れが外に出る。印のない操作を消し、`security` を `apiKey` だけにする decorator を書いた（[redocly/public.js](https://github.com/mtkhash/poc-sandbox/blob/day27/products/sns/redocly/public.js) 40行）。使われなくなった部品（`TokenPair`・`ApiKey`・`Entry` など15個）は `--remove-unused-components` で消える。説明・`servers`（`/v1`）は外向けに差し替える
- **Go は入口を2つにし、仕様だけを替える**（[api/main.go](https://github.com/mtkhash/poc-sandbox/blob/day27/products/sns/api/main.go)）。`/v1/` は `StripPrefix` してから v1.yaml で検証するので、v1.yaml にない操作は検証が 404 で断り、ハンドラーに届かない。v1.yaml は `go:embed` で埋め込み、`go generate` で作り直す（`check-generated.sh` で生成し忘れも見る）
- **入口ごとに受ける印を1つにする**: 内部は JWT だけ、`/v1` はキーだけ（[api/auth.go](https://github.com/mtkhash/poc-sandbox/blob/day27/products/sns/api/auth.go) の `identify`）。外の利用者に版の付かない内部の口を使わせない（ステップ4で `/v2` を足しても、内部の口は BFF の都合で変えられる）
- **ハンドラー（`server.go`）と SQL（`store.go`）は、day26 から1行も変えていない**。Go の手書きの変更は、入口・印・スパンの名前で約60行

[step2.sh](step2.sh) の結果:

| 試したこと | 結果 |
|---|---|
| 内部 `/timeline`（JWT）と `/v1/timeline`（キー） | 同じ本文。`nextCursor` で次のページも読める |
| `/v1` で鍵アカウント（承認待ち）の投稿の一覧 | 403（内部と同じ文） |
| `/v1/posts` に read のキー・read＋write のキー | 403（範囲）・201 |
| `/v1/parts/timeline`・`POST /v1/tokens`・`POST /v1/users`・`/v1/me/api-keys` | どれも 404「このパスはありません」 |
| `/v1/me` に JWT | 401「/v1 の API は API キーで呼んでください」 |
| 内部の `/me` にキー | 401「API キーは /v1 の API で使ってください」 |
| `/v1/users/{name}` に印なし | 401（内部では印なしで読める操作。`/v1` は全部キーが要る） |
| 画面からの発行・取り消し（[step1.mjs](step1.mjs) をキーで `/v1/me` に直して） | 200 → 取り消して 401 |

最初は、`/v1` に JWT を付けると 403（検証で「API キーではありません」）、内部の口にキーを付けると 401 で、扱いがずれていた。どちらも「この入口では受けない印」なので、`identify` で 401 にそろえた。

## ステップ3: 回数の制限・本文の大きさ

**本文の大きさ**: 上限がなく、検証は本文を最後まで読んでから「280文字を超えています」と 400 で断っていた。kin-openapi は `security` を確かめる段階で本文を先に全部読む（`AuthenticationFunc` が本文を読む場合のため）ので、印のないリクエストでも 401 の前に読む。

| 本文（`POST /v1/posts`） | 直す前 | 上限 16 KiB の後 |
|---|---|---|
| 1 MB | 400・0.08秒・Go 18.9 MiB | 413・0.002秒 |
| 10 MB | 400・0.19秒・80 MiB | 413・0.005秒 |
| 100 MB | 400・1.7秒・**595 MiB** | 413・0.004秒・10.7 MiB のまま |
| 100 MB（chunked、長さなし） | — | 413・0.03秒 |

[api/limits.go](https://github.com/mtkhash/poc-sandbox/blob/day27/products/sns/api/limits.go) の `limitBody` を両方の入口のいちばん外に置いた。`Content-Length` が上限を超えていれば読まずに 413、長さがなければ `http.MaxBytesReader` で読みながら止める。後者は最初 **403** になった。読めなかった失敗が、上の「security の段階で読む」ために `SecurityRequirementsError` の中に入って届き、「範囲が足りない」の分岐に入っていた。`http.MaxBytesError` を印の分岐より先に見る（[api/problem.go](https://github.com/mtkhash/poc-sandbox/blob/day27/products/sns/api/problem.go)）。一度に頼める量（`limit`）は仕様の `maximum: 100` で、もともと 400。

**回数の制限**: API キーごとのトークンバケット（`golang.org/x/time/rate`）を、`/v1` の `identify` の後・検証の前に置いた。バケツの大きさ 20、1秒に5個ずつ戻る（`V1_BURST`・`V1_RATE_PER_SEC`）。超えたら待たせずに 429 と `Retry-After`、全部の応答に IETF の草案の `RateLimit-Policy: "key";q=20;w=4`・`RateLimit: "key";r=<残り>;t=<戻るまでの秒>` を付ける。v1.yaml には decorator で全部の操作に 429、本文のある操作に 413 を足した。

[step3.sh](step3.sh) の結果:

| 試したこと | 結果 |
|---|---|
| 同じキーで続けて30回 | 200 が21回（20 ＋ 送っている間に戻った1）、22回目から 429・`Retry-After: 1` |
| すぐ別のキー・同じ人の JWT で内部の口 | 200・200（キーごとに数え、内部は数えない） |
| 1秒待って7回 | 200 が6回 |
| 5秒待って25回 | 200 が21回（満タンに戻る） |
| **Go を2台にし、同じキーで交互に60回** | **200 が44回**（1台の時は22回。台ごとにバケツがある） |

- **置き場所**: キーが分からないと数えられないので `identify` の後。そのため、429 で断るリクエストも DB を1回引く。印のないリクエストは検証が 401 で断り、数えない。でたらめなキーを大量に送られると DB を引き続けるので、手前に IP ごとの制限が要る（今回は入れていない）
- **内部の口は数えない**: BFF は1つの場所から全員の分を呼ぶので、IP やキーでは数えられない。数えるなら利用者ごと（JWT の `sub`）に、画面の操作に合う大きな値で
- **複数台**: 台数ぶん上限が増える。共有の置き場所（Redis などで数える）か、全部の台の前の1か所（API ゲートウェイ）で数える必要がある。day25・26 の「Next.js を複数台にする」の作り置きと同じ形の問題

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| 外に出す時、足すのは入口だけで済むか（見える範囲の決まり・ハンドラーをそのまま使えるか） | |
| API キーと JWT の違い（取り消しがすぐ効くか・毎回 DB を引く手間・漏れた時） | |
| 公開する操作だけの仕様を、1つの仕様から作れるか（内部の `/parts`・`/tokens` を外に出さない） | |
| 回数の制限を Go のどこに置くか。超えた時に何を返すか（429・`Retry-After`）。複数台では | |
| 互換を壊す変更を oasdiff が見つけるか。古い版を残す費用 | |
| 外の利用者が、ドキュメントと Postman だけで使い始められるか | |
