# day27: Go の API を外に出す（API キー・回数の制限・版の管理）

SNS の Go の API を、BFF を通らない外の利用者（自分のスクリプト・他社のシステム）にも開ける。アイデアメモの「主軸の構成の論点」に残した「Go の API を外にも出す」。day25 で「仕様を先に書き、権限を Go に置いておけば、後で足すのは入口だけで済む」と書いたのを確かめ、外に出すと増えるもの（2種類目の認証・回数の制限・版の管理・外向けのドキュメント）を足して、BFF 経由の道と並べる。

## ステータス

完了（2026-10-20）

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

## ステップ4: 版の管理（`/v2`・oasdiff・古い版を残す）

```
openapi.yaml（最新）─ redocly bundle v2 ─▶ v2.yaml ──▶ /v2/ ─ 検証（v2.yaml）─────────────────┐
                                                                                          ├─▶ 同じハンドラー（最新の形を返す）
            凍結した v1.yaml（手でも形を変えない）──▶ /v1/ ─ 検証（v1.yaml）─ 古い形に戻す ─┘
内部の口（BFF）は openapi.yaml のまま、最新に追従する
```

- **v1 を凍結**: ステップ2で生成した v1.yaml を、もう生成し直さない（[api/oapi/v1.yaml](https://github.com/mtkhash/poc-sandbox/blob/day27/products/sns/api/oapi/v1.yaml)）。足したのは15の操作の `deprecated: true` と説明の1文だけで、oasdiff は info が15件・互換を壊す変更は0件。生成するのは v2.yaml（[redocly.yaml](https://github.com/mtkhash/poc-sandbox/blob/day27/products/sns/redocly.yaml)）
- **互換を壊す変更を2つ**: 投稿の `likeCount`・`likedByMe` を `likes: {count, byMe}` にまとめる、`limit` の上限を 100 → 50 にする。`oasdiff breaking v1.yaml v2.yaml`（v1.33.0）は**エラー10件**（応答から必須の項目が消えた8件・`limit` の上限を下げた2件）。`--fail-on ERR` で終了コード 1
- **ハンドラーは最新の形だけを返し、v1 の入口で古い形に戻す**（[api/versions.go](https://github.com/mtkhash/poc-sandbox/blob/day27/products/sns/api/versions.go)。Stripe の版の変換と同じ考え方）。版の変更ごとに「新しい形 → 前の版の形」の関数を持ち、v1 では全部を新しい順に当てる。`limit` は応答ではなくリクエストの決まりなので、v1 は凍結した v1.yaml で検証すれば 100 まで通る。古い版を残すと、絞りたかった決まり（50件まで）も古い版のために残る
- **内部の口は追従させる**: BFF は同じリポジトリで直せるので、変換を挟まない。BFF を直す前は `tsc` が5か所で止めた（`Property 'likedByMe' does not exist`）
- **終わりの知らせ**: v1 の全部の応答に `Deprecation: @1792454400`（RFC 9745。2026-10-20）・`Sunset: Tue, 20 Apr 2027 00:00:00 GMT`（RFC 8594）・`Link: </v2>; rel="successor-version"` と案内のページの `rel="deprecation"`
- **回数のバケツは版で分けない**（版を替えれば2倍呼べる、にしない）

[step4.sh](step4.sh)・[step4.mjs](step4.mjs) の結果:

| 試したこと | 結果 |
|---|---|
| 同じ投稿を `/v1`・`/v2` で | `{"likeCount":1,"likedByMe":true}`・`{"likes":{"byMe":true,"count":1}}` |
| `/v1/timeline` の項目・`POST /v1/posts` の応答 | どちらも `likeCount`・`likedByMe` の形 |
| `limit=100` | v1 は 200（62件）、v2 と内部は 400 `maximum: got 100, want 50` |
| BFF の画面でいいね | ♥ 0 → ♥ 1（内部は最新の形） |
| **古い形に戻す変換を一時的に外す** | `CHECK_RESPONSES=1` なら 500、ログに `"/items/0/likeCount": property "likeCount" is missing`。外すと 201 で、新しい形が v1 の利用者にそのまま漏れた |

**応答の確かめ**（`CHECK_RESPONSES=1`）: 外向けの応答を、その版の仕様で kin-openapi の `ValidateResponse` にかけ、合わなければ 500 にする。変換の書き忘れは、型にもビルドにも出ない（v1 の形の Go の型はもうない）ので、手元と CI で応答を確かめるしか気づく所がない。本番では切る前提で、Compose の既定だけを 1 にした。

**費用**（20件のタイムライン、`ab -n 2000 -c 10` を3回、1秒あたりの件数）:

| | 確かめなし | 確かめあり |
|---|---|---|
| v2（変換なし） | 3124・3617・3632 | 2523・2570・2537 |
| v1（古い形に戻す） | 3237・3163・2757 | 2571・2468・2587 |

v1 の変換は応答を一度 JSON から読み直して書き直すので1割ほど、応答の確かめは3割弱減る。版を残す費用は、この変換と、版ごとの仕様・確かめ・知らせを、止めるまで持ち続けること。

**門**: [check-compat.sh](https://github.com/mtkhash/poc-sandbox/blob/day27/products/sns/check-compat.sh) で、main にある v1.yaml・v2.yaml と今のものを oasdiff で比べ、互換を壊していれば止める（出した版は互換を壊さず、壊す変更は次の版として足す）。[check-generated.sh](https://github.com/mtkhash/poc-sandbox/blob/day27/products/sns/check-generated.sh) は v2.yaml を生成し直して差を見る。

## ステップ5: 外向けのドキュメントと Postman

**ドキュメントは Go が出す**（[api/docs.go](https://github.com/mtkhash/poc-sandbox/blob/day27/products/sns/api/docs.go)。印なし）: `/v1/openapi.yaml`・`/v2/openapi.yaml`（動いている版と同じ、埋め込んだ仕様）、`/docs/v1`・`/docs/v2`（それを Redoc 2.5.4 で表示。3.0 は公開から7日たっていない）、`/docs/v1-to-v2`（手で書いた移行の案内。v1 の `Link: rel="deprecation"` の先）。別の所に置くと、仕様を直してデプロイした時にずれる。[step5-docs.mjs](step5-docs.mjs) で開くと、v1・v2 とも15の操作、v1 は15個に Deprecated、`/parts`・`/tokens`・`api-keys`・`bearerJWT`・`password` は載っていない。

書いていて2つ直した: 案内に「止めた後は v1 がエラーになる」と書いたのに Go がしていなかったので、`Sunset` を過ぎたら 410 Gone と移る先を返す（`V1_SUNSET_AT=2026-10-19` で 410、v2 は 200）。v2 の説明が v1 を写したまま「`limit` は100まで」だった。

**Postman で外の利用者として**（Postman CLI 1.73.0。ログインせずにローカルだけで）:

| 試したこと | 結果 |
|---|---|
| `/v2/openapi.yaml` を取り、`postman spec generate collection` | 15の操作・タグごとのフォルダー・`baseUrl`（`servers` から）・Bearer の `{{bearerToken}}`。エラーの応答は例になる。ファイル名は `summary` を約23文字で切ったもの（「投稿を1つ（見えない投稿は 404。あることも教」） |
| そのままキーだけ渡して流す | 15本で `failed 0`。ただし 201 は投稿の1本だけで、ほかは 404（`{name}` に `pattern` から作ったでたらめな名前、`postId` に仕様の例の UUID）と 400（`cursor=string`）。`pm.test` がないので何も落ちない |
| 流れを手で書いたコレクション（[external/postman/collections/SNS 使い始め](external/postman/collections/)）| 11本・13の確かめが全部通った: 自分 → 2回投稿 → いいね → `likes` の形 → カーソルで2ページ → `limit=51` は 400 の Problem Details → 消す → 404 → v1 は `Deprecation`・`Sunset`・`Link` |
| 同じものを3回続けて（`-n 3`、33本を 0.54秒） | **11本が 429** で11の確かめが落ち、終了コード 1 |
| 1本ごとに 250 ms 空けて（`--delay-request 250`） | 33本・39の確かめが全部通る（9.4秒。1秒に4本は補充の5枚より少ない） |
| `postman spec ai-readiness` で v2.yaml | 50/100（Good）。キーの手に入れ方・カーソルの意味など、説明に書いたことも「書け」と出る。足りないのは、エラーごとに「やり直せるか・入力を直すか・印を付け直すか」と、応答の例 |

仕様から作ったコレクションは「呼び方の見本」で、使えることの確かめにはならない（day14 と同じ）。API キーはファイルに置かず `--env-var "apiKey=…"` で渡す（環境のファイル [external/postman/environments/local.yaml](external/postman/environments/local.yaml) は空の `secret`）。仕様から作ったコレクションとダウンロードした仕様は、作り直せるのでコミットしない。

## ステップ6: まとめ

### 2つの道

| | BFF の道（内部 `/`） | 外の道（`/v2`・`/v1`） |
|---|---|---|
| 呼ぶ人 | Next.js の BFF だけ | アカウントを持つ人のスクリプト・ボット |
| 印 | JWT（5分。BFF がリフレッシュ） | API キー（取り消すまで。read・write） |
| 止める | 期限まで止まらない | 取り消せば次から 401 |
| 印を確かめる手間 | 署名だけ | 毎回 DB（1割ほど少なく捌ける） |
| 約束 | openapi.yaml（同じリポジトリなので、互換を壊しても `tsc` が止める） | 凍結した v1.yaml・v2.yaml（oasdiff で互換を壊さない。壊す時は次の版） |
| 出す操作 | 全部（`/parts`・`/tokens` など） | `x-public` の15個。ほかは 404 |
| 上限 | 本文 16 KiB | 本文 16 KiB、キーごとに続けて20回・1秒に5回 |
| エラー | `code` を BFF が日本語に | Problem Details と `code`・`RateLimit`・`Retry-After` をそのまま |
| ドキュメント | なし（仕様を読む） | `/docs/v2`・`/docs/v1`・移行の案内 |
| 見える範囲の決まり・ハンドラー | **同じ**（`canSeeSQL`・`server.go`） | ← |

### 外に出して増えたもの

Go の手書きで約 1170 行（生成を除く）。そのうち新しいファイルは、キー（146）・上限（110）・版（151）・ドキュメント（44）と、Redocly の decorator（43）。ハンドラーの `server.go` は0行、SQL の `store.go` は v2 の形に合わせた1行。増えたのは、入口・印・上限・版の変換という**つなぎ目の仕事**で、day25 の BFF と同じく、中身（データと決まり）は1か所のまま。

| 足したもの | 何に備えるか | 測ったこと |
|---|---|---|
| API キー | 外の人に本人のパスワードを預けさせない・止められる印 | 取り消して次から 401。JWT は期限まで 200（1） |
| 入口ごとの仕様と印 | 出すつもりのない口が約束になる | 内部の操作は `/v1` で 404。ハンドラーは変えずに済んだ（2） |
| 本文の上限 | 読ませるだけでメモリを使わせる | 100MB で 595 MiB → 413・10.7 MiB（3） |
| 回数の制限 | ループの書き間違い・使いすぎ | 続けて21回で 429。2台にすると2倍通る（3） |
| 版と変換・終わりの知らせ | 外の人のコードは直せない | oasdiff がエラー10件。変換の書き忘れは応答の確かめでしか見つからない（4） |
| ドキュメント・案内 | 外の人は README もコードも読めない | 手で書いた流れで13の確かめが通る。生成したコレクションだけでは何も確かめない（5） |

**ここまでの流れ**: day25 で「権限を Go に置いておけば、外に出す時に足すのは入口だけ」と書いたのは、そのとおりだった。ただ、その「入口」は1行ではなく、印・上限・版・ドキュメントの4つの仕事を抱える。どれも、呼ぶ側を自分で書いていた BFF の道では要らなかったもので、**呼ぶ側を信じない・約束を変えない**ための費用。複数台にした時の回数の数え方（3）と、v1 を誰がまだ使っているかを知る仕組み（4）は残した。

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| 外に出す時、足すのは入口だけで済むか（見える範囲の決まり・ハンドラーをそのまま使えるか） | 済んだ。`server.go` は0行、`store.go` は v2 の形の1行。ただし入口に、印・上限・版・ドキュメントで約1170行（2・6） |
| API キーと JWT の違い（取り消しがすぐ効くか・毎回 DB を引く手間・漏れた時） | キーは取り消して次から 401、JWT は期限まで 200。キーは毎回 SELECT 1本で1割ほど少なく捌ける。漏れたら取り消すまで使えるので、接頭辞 `sns_` で見つけさせる（1） |
| 公開する操作だけの仕様を、1つの仕様から作れるか（内部の `/parts`・`/tokens` を外に出さない） | 作れた。`x-public` と自前の decorator（組み込みの `filter-in` は印のない操作を残す）。Go はその仕様で検証し、ほかは 404（2） |
| 回数の制限を Go のどこに置くか。超えた時に何を返すか（429・`Retry-After`）。複数台では | `identify` の後・検証の前に、キーごとのトークンバケット。429・`Retry-After`・`RateLimit`。補充は来た時の掛け算1回（169 ns）。2台で2倍通るので、共有の置き場所か前の1か所が要る（3） |
| 互換を壊す変更を oasdiff が見つけるか。古い版を残す費用 | 見つける（エラー10件、`--fail-on ERR` で止まる）。v1 は凍結して入口で変換（1割）、応答の確かめ（3割弱）、終わりの知らせと 410。絞りたい決まりも古い版のために残る（4） |
| 外の利用者が、ドキュメントと Postman だけで使い始められるか | 使い始められる。ただし仕様から作ったコレクションは呼び方の見本で、値の受け渡しと確かめは手で書く。続けて回すと 429 で落ちる（5） |

## 後片付け

- 手元: `docker compose --profile web down -v`（コンテナと DB のボリューム）、`sns-api`・`sns-web`・Playwright（`mcr.microsoft.com/playwright:v1.64.1-noble`）のイメージ、`web/node_modules`・`web/.next` を消した。`golang:1.27-alpine`・`postgres:18-alpine`・`node:24-alpine` のイメージは残す
