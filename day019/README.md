# day19: MEAN / MERN（Express + MongoDB + React）で掲示板

Webスタックの変遷の5つ目（2010年代）。day15〜18 と同じ掲示板を、**フロントからDBまで JavaScript** で作り直す。サーバーは HTML ではなく JSON を返し、描画（＝エスケープ）はブラウザの React が受け持つ。DB はスキーマのない MongoDB。基準線は day18（Laravel）と day14（Go）。

## ステータス

完了（2026-10-16）

## 位置づけ

- nginx（8087）→ Express（3000。外には出さない）→ MongoDB（27018）。day18 の Rails・Django と同じく、常駐するアプリの前に nginx が `proxy_pass` で立つ
- Docker Compose で手元だけ（`127.0.0.1`）

## 進め方

1=準備（nginx + Express + MongoDB）と一覧API、2=投稿・削除キー・ページング・検証、3=React（Vite）の画面・エスケープとXSS、4=イベントループ（重い処理で全員が待つか）、5=CSRF・NoSQLインジェクション、6=横並びの比較・まとめ

## ステップ1: 準備と一覧API

**Express 5.3**・MongoDB ドライバー **7.7**（Mongoose は使わない）・Node.js **24**（LTS）・**MongoDB 8.3**。`node_modules/` は 76 パッケージ・12MB（day18 の Laravel の `vendor/` は 69MB）。lock ファイルはコンテナで作った（手元の npm は使わない）。

```sh
docker run --rm -v "$PWD/api":/app -w /app node:24-alpine npm install --package-lock-only
docker compose up -d --build
curl localhost:8087/api/posts
```

**サーバー（[api/server.js](api/server.js)）**: 起動時に `MongoClient` で1回つなぎ、その接続プールをプロセスが生きている間ずっと使い回す（day17 の PHP-FPM はリクエストごとに PDO でつないでいた）。`GET /api/posts` は新しい順に20件を JSON で返す。`projection` で除かないと `delete_key_hash` まで返る（day18 の `select` と同じ注意）。応答には `X-Powered-By: Express` が付いて、使っている技術が外から分かる。

**Express が足すもの（素の `node:http` と比べた）**: ルーティング・`res.json()`・例外の受け止め。素の `node:http` でハンドラーが例外を投げると、**プロセスごと終了**し、他の利用者のリクエストにも応えなくなった（PHP は1リクエストだけが失敗する）。Express 5 は、async の中の例外も受け止めて 500 にする。ただし既定のエラー画面と 404（`Cannot GET /nope`）は JSON の API でも HTML で返す。`NODE_ENV` を設定しないと development 扱いになり、500 の画面にスタックトレース（ファイルのパス入り）が出た。`NODE_ENV=production` なら `Internal Server Error` だけになった（day18 の `APP_DEBUG` に当たる）。

**DB（[db/init/01_users.js](db/init/01_users.js)）**: 初回の起動時に mongosh が1回だけ実行する。テーブルの定義（CREATE TABLE）はなく、45件を `insertMany` した時点でコレクションができる。

| | day18（MySQL） | day19（MongoDB） |
|---|---|---|
| 認証 | 常に必要 | `MONGO_INITDB_ROOT_USERNAME` を渡した時だけ有効。認証なしの `find` は `Command find requires authentication` |
| アプリのユーザー | `SELECT, INSERT, UPDATE, DELETE` だけ | 組み込みの `readWrite`。**`drop()` でコレクションを丸ごと消せた**（これより狭くするには、自分でロールを作る） |
| 主キー | `AUTO_INCREMENT`（1, 2, 3…） | ObjectId（12バイト。先頭4バイトが作成時刻の秒） |
| 接続先 | `DATABASE_URL` など | `mongodb://user:pass@db:27017/bbs?authSource=bbs`（ユーザーを作った DB を `authSource` で指定） |

ObjectId は、だいたい作った順に増えるので、`_id` の降順で新しい順に並ぶ。ただし、作成時刻はクライアント側で決まる。シードでは `created_at` を過去にずらしたが、`_id` の時刻は実際に入れた時刻（`getTimestamp()` → 投入した瞬間）になった。並べ替えに使うのは `_id`、表示に使うのは `created_at`、と分けて考える。

## ステップ2: 投稿・削除・ページング・検証

| API | 成功 | 失敗 |
|---|---|---|
| `GET /api/posts?before=<_id>` | 200 `{posts, next}`（20件。1件多く読んで次の有無を知る） | `before` がおかしければ無視して最新 |
| `POST /api/posts` | 201 `{_id}` | 422 `{errors: {項目: 文言}}` |
| `DELETE /api/posts/:id`（本文に `delete_key`） | 204 | 403（投稿なし・キー違いを言い分けない） |

Express は Laravel の `validate()` などが自動でやっていた分を何も持たないので、[api/server.js](api/server.js) に1つずつ書いた。

- **本文を読む**: `express.json()` を書かないと `req.body` は `undefined`。上限の既定 100KB を 10KB に（超えると 413）。フォーム（`application/x-www-form-urlencoded`）は読まないので、本文なしの 422 になる
- **型**: JSON なので `{"body": 123}`・`["a"]`・`{"$ne": ""}` も届く。`typeof` で文字列だけ通す
- **文字数**: `.length` は UTF-16 の数（絵文字1つ＝2）。`[...v].length` で文字の数を数え、絵文字30個の名前を通した
- **空白**: `trim()` は全角スペース（U+3000）も取る
- **文字コード**: 不正な UTF-8 のバイト（`\xff\xfe`）は、**エラーにならず `�`（U+FFFD）に置き換わって保存された**。`express.json({ verify })` で、文字列にする前に `isUtf8(buf)` で確かめて 400 にした。JSON の `"\ud800"`（片割れのサロゲート）は `isWellFormed()` で 422
- **エラーの形**: 404・500・413・400 を、自分のミドルウェアで JSON にした（既定は HTML）。`NODE_ENV=production` を `compose.yaml` に明示し、`X-Powered-By` は外した
- **削除キー**: 標準の `crypto.scrypt`（Laravel は bcrypt）。ソルトとハッシュを `salt:hash` で1つの文字列にし、`timingSafeEqual` で比べる
- **ID**: `new ObjectId('zzz')` は例外を投げるので、24桁の16進数かを正規表現で先に確かめる

**DB 側の検証**: アプリを通さずに mongosh で入れると、名前1000文字・本文が数値・本文なし・余計な項目（`admin: true`）・項目名の打ち間違い（`bdy`）の**5件とも入った**。[db/init/02_posts.js](db/init/02_posts.js) でコレクションに `$jsonSchema` を付けると、5件とも `121 Document failed validation` で拒否され、どの規則に違反したか（`maxLength`・`missingProperties: ["body"]`・`additionalProperties: ["bdy"]`）が返った。`maxLength` は文字の数で数える（絵文字30個は通り、31個は拒否）。

**ロール**: 組み込みの `readWrite` だと、アプリのユーザーで `drop()` でき、**消すと検証も一緒に消えて、次の insert で検証なしのコレクションが勝手にできた**（`collMod` で検証を外すことはできない）。[db/init/01_users.js](db/init/01_users.js) で `posts` への `find・insert・update・remove` だけのロールを作り、`drop`・他のコレクションへの書き込み・`createIndex` を `Unauthorized` にした。

## ステップ3: React の画面・エスケープと XSS

`npm create vite@latest web -- --template react` をコンテナで実行（**React 19.2**・**Vite 8.3**）。画面は [web/src/App.jsx](web/src/App.jsx) の1ファイル（一覧・投稿フォーム・もっと読む・削除）。ビルドもコンテナで行い、出来た `web/dist`（`dist/` は `.gitignore` 済み）を nginx が配る。Node.js はビルドの時だけ使い、ブラウザに届くのは静的ファイルだけ。

```sh
docker run --rm -v "$PWD/web":/w -w /w node:24-alpine npm run build   # dist/assets/index-<ハッシュ>.js（222KB・gzip 70KB）
```

**nginx（[nginx/default.conf](nginx/default.conf)）**: `/api/` は Express へ、それ以外は `try_files $uri /index.html`（どのパスでも同じ index.html を返し、画面はブラウザで決める）。`/assets/` はファイル名にハッシュが入るので1年キャッシュさせる。同じソースからのビルドは同じハッシュになった。

**1画面の流れ**: `GET /` → JS・CSS → `GET /api/posts`。サーバーの HTML は `<div id="root"></div>` だけで、投稿は1件も入っていない（day15〜18 はサーバーが一覧入りの HTML を返した）。投稿は `fetch` で送り、ページの移動はない。

| day18（Laravel） | day19（React） |
|---|---|
| 入力ミスは 302 で戻し、セッション経由でエラーを表示 | 422 の `{errors}` を state に入れて、その場で表示 |
| 投稿後は 303 で一覧へ | 201 の後に一覧を読み直す |
| `maxlength`・`required` は HTML に書くだけ | 同じ。外して送るとサーバーの 422 が表示された（ブラウザ側の制限は使いやすさのためで、守りはサーバー） |

**XSS**（本文 `<img src=x onerror=…><script>…</script>` と `javascript:…` を Playwright で表示）:

| 書き方 | 結果 |
|---|---|
| `{p.body}` | 文字として表示（DOM は `&lt;img …`）。スクリプトは動かない |
| `dangerouslySetInnerHTML={{ __html: p.body }}` | **`<img onerror>` が動いた**。`<script>` は DOM に入るが実行されない（`innerHTML` で入れたスクリプトはブラウザが実行しない） |
| `<a href={p.body}>` に `javascript:…` | React 19 が `javascript:throw new Error('React has blocked a javascript: URL …')` に差し替えた |

エスケープする場所が、サーバー（Blade の `{{ }}`）からブラウザ（React の `{}`）に移った。API の JSON には `<script>` がそのまま入っている。

## ステップ4: イベントループ（重い処理で全員が待つか）

実験用のルートを一時的に足し（確認後に削除）、重い処理を同時に投げている間、`GET /api/posts` を20msおきに叩いて待ち時間を測った。重い処理は `scrypt` の N=2^17（1回約250ms・メモリ128MB。本物の削除キーの N=2^14 は1回28ms）。手元は8コア（性能4＋効率4）、Docker の VM は 8CPU・4GB。

| 重い処理 | 重い側の完了（ms） | その間の一覧（中央・最大） |
|---|---|---|
| なし | — | 9ms・72ms |
| `scryptSync`（同期）×1 | 298 | **324ms**（終わるまで1回も応えない） |
| `scryptSync` ×4 | 262, 490, 724, 961（1本ずつ順番） | 680ms・680ms（約1秒で2回しか応えない） |
| `scrypt`（非同期）×1 | 251 | 3ms・36ms |
| `scrypt` ×4 | 356〜360（4本同時） | 7ms・35ms |
| `scrypt` ×8 | 306〜316, 565〜588（**4本ずつ2回**） | 6ms・40ms |
| `scrypt` ×8 の間の `fs.readFile` | 同上 | **303ms**（ファイルの読み込みも同じ4本を待った） |

- **同期の処理は、そのプロセスの全員を止める**。JS を実行するスレッドは1本で、`scryptSync` の間はイベントループが回らない。本物の削除キーを `scryptSync` で書くと、削除1回で全員が28ms止まる
- **非同期の `scrypt` は、libuv の裏方スレッド（既定4本）で動く**。一覧（MongoDB との通信はソケットなので、裏方スレッドを使わない）は待たない。ただし `crypto`・`fs`・`dns.lookup`・`zlib` が同じ4本を取り合い、5本目からは順番待ち
- **`UV_THREADPOOL_SIZE=8`**: 8本が同時に走ったが、1本が 720〜870ms に遅くなり、全体（888ms）は4本の時（609ms）より遅かった（1本128MBのメモリの取り合い）。メモリを食わない N=2^14 の64本では 503→414ms と速くなった。増やして効くのは、ハードウェアに余裕がある分だけ
- **プロセスを2つに（`--scale api=2`）**: 同期×4 は2本ずつ同時に進んだ（257, 258, 516, 516）。同期×1 の間の一覧は、5回中3回は待たされた（約300ms）。nginx は worker（8つ）ごとに順番に振り分けるだけで、相手が空いているかは見ない

day17 の PHP-FPM（子プロセスを並べる）では、重い処理は1つの子を止めるだけで、他の子は応える。Node.js は1つのプロセスで全員を受けるので、CPU を使う処理は、非同期の API（裏方スレッド）・`worker_threads`・プロセスを並べるのどれかで、イベントループの外に出す。

## ステップ5: NoSQL インジェクション・CSRF

### NoSQL インジェクション

別の DB（`lab`。確認後に削除）に、受け取った値をそのまま検索条件に入れる、素朴な Express を立てて試した。

| 送ったもの | 素朴な書き方の結果 |
|---|---|
| `GET /search?name[$ne]=x`（Express 5 の既定 `query parser: simple`） | `{"name[$ne]": "x"}` という名前の文字列になり、0件 |
| 同じ（Express 4 の既定 `extended`） | `{name: {$ne: "x"}}` になり、**全件と、表示しない項目（`secret`）まで返った** |
| `POST /delete` に `{"id":1, "delete_key":{"$ne":""}}` | **キーを知らずに消せた**（`{"id":{"$gt":0}}` でも、`{"$regex":"^a"}` でも消せた。正規表現は先頭から1文字ずつ当てられる） |
| 同じものを `{ delete_key: { $eq: 値 } }` で検索 | 0件（オブジェクトも「この値と等しいか」として比べる） |

SQL インジェクション（day16）は文字列を連結した所から命令が混ざった。NoSQL では、文字列のはずの所に**オブジェクト（演算子）**が入る。JSON の本文は、設定に関係なくオブジェクトを運べる。本物の API は、`typeof` で文字列以外を 422 にし（ステップ2）、検索に使う `before` は24桁の16進数だけを通すので、`?before[$gt]=…` は無視されて最新を返した。

### CSRF

被害側に、Cookie でログインする小さな掲示板（`localhost:8090`）、攻撃側に、開くと勝手に送る罠のページ（8091）を手元で立て（確認後に停止）、Playwright のブラウザで Cookie が届くかを見た。`localhost:8091` は**同じサイトで別オリジン**（サイトはポートを区別しない）、`127.0.0.1:8091` は**別サイト**。

| Cookie の SameSite | 罠 | 別サイト（127.0.0.1） | 同じサイト（localhost:8091） |
|---|---|---|---|
| 指定なし | フォームの POST | **ログインから2分以内は届いた**（130秒後は届かない） | 届いた |
| Lax | フォームの POST | 届かない | **届いた** |
| Strict | フォームの POST | 届かない | **届いた** |
| 指定なし | `fetch`（`no-cors`・`text/plain`） | 届かない | — |
| Lax | `fetch`（`no-cors`・`text/plain`） | — | 届いた |

- Chrome は、SameSite を指定しない Cookie を Lax として扱うが、作られてから2分間だけ、別サイトからのトップレベルの POST にも付ける。**SameSite は明示する**
- SameSite は「サイト」で分けるので、同じドメインの別ポート・別サブドメインからの罠は Strict でも防げない
- どの場合も `Origin` と `Sec-Fetch-Site`（`cross-site`・`same-site`）が届いた。サーバーでこれを見れば、トークンなしで弾ける
- **JSON だけを受けるルート**（`Content-Type` が `application/json` でなければ 415）では、`enctype="text/plain"` のフォームで JSON に似せた本文は 415、`application/json` の `fetch` は、ブラウザが先に送る確認（プリフライト）に CORS の許可がないので POST まで行かなかった

JSON だけ受ける守りを、同じサイトの罠（Cookie は届く）から細かく見た。

| 罠 | 正しい（JSON 以外は 415） | `express.json({ type: () => true })`（何でも JSON として読む） | 来たオリジンをそのまま許可する CORS |
|---|---|---|---|
| フォーム（urlencoded・text/plain） | POST は届き、415 | text/plain の JSON もどきを**処理した** | — |
| `fetch`（`text/plain`） | POST は届き、415。JS は応答を読めない | **処理した**（JS は応答を読めないが、書き込みは終わっている） | — |
| `fetch`（`application/json`・独自ヘッダー） | `OPTIONS` だけ届き、POST は送られない | — | OPTIONS → POST が通り、**処理して、JS が応答（非公開データ）まで読んだ** |

CORS は、`text/plain` などの「単純なリクエスト」の送信は止めず、応答を JS に読ませないだけ。止まるのは、プリフライトが要るリクエスト（`application/json`・独自ヘッダーなど）の時だけ。守りは「JSON 以外を断る」と「CORS で許可しない」の両方が揃って成り立つ。

本物の API は、Cookie もセッションも使わない（本人の確認は、本文で送る削除キー）ので、罠のページから送っても、誰が送っても同じ匿名の投稿になる。CSRF が問題になるのは、ブラウザが自動で付ける Cookie で本人を確かめる時。別オリジンからの `OPTIONS` には 404 を返し、CORS の許可を出していないので、別サイトの JS からは応答も読めない。`text/plain`・フォームで送った本文は `express.json()` が読まず、422 になった。

## ステップ6: まとめ

### day15〜19 を並べる

| | day15 CGI | day16・17 素の PHP | day18 MVC（Laravel） | day19 MERN | day14 Go |
|---|---|---|---|---|---|
| 1リクエストの流れ | 毎回プロセスを起動 | プロセス（FPM の子）が1件ずつ | 同じ（PHP-FPM） | **1プロセス・1スレッドのイベントループで全員** | 常駐。1件ごとに goroutine |
| HTTP を受けるもの | Apache | Apache・nginx | nginx（FastCGI） | nginx → Node（HTTP） | nginx → Go（HTTP） |
| 返すもの | HTML | HTML | HTML | **JSON**（HTML は空の div だけ） | JSON |
| 描画・エスケープ | サーバー（自分の関数） | サーバー（`htmlspecialchars`） | サーバー（Blade） | **ブラウザ（React）** | —（API だけ） |
| 入力の検証 | 自分で書く | 自分で書く | `validate()`＋書き足し | **全部自分で書く**＋DB の `$jsonSchema` | 自分で書く＋OpenAPI |
| DB の形 | テキストファイル | テーブル（MySQL） | マイグレーション | **決めなければ何でも入る** | テーブル（PostgreSQL） |
| セッション・CSRF | 削除キー | セッション＋トークン | `@csrf` | **使わない**（Cookie なし） | 使わない |
| 1つの重い処理 | そのプロセスだけ | その子だけ | その子だけ | **全員が待つ**（非同期にしないと） | その goroutine だけ |

一覧の API は nginx 経由で中央 1.6ms（day17 の掲示板は約5ms。測り方が違うので参考）。常駐して DB の接続を使い回し、HTML を作らないので速い。Node のメモリは 47MB、MongoDB は 277MB。コードは api 114行・画面 89行・DB の初期化 39行。

| | 楽になった | 追いにくくなった・新しい落とし穴 |
|---|---|---|
| 言語 | ブラウザからサーバーまで JS 1つ。データも JSON のまま | `.length` が文字の数ではない（UTF-16）。不正な UTF-8 は黙って `�` に置き換わる |
| サーバー | Express は薄く、`server.js` に全部見える（ミドルウェア0段から） | Laravel が既定でやっていた本文の読み込み・検証・JSON のエラー・`NODE_ENV` を全部自分で書く。例外の受け止めを忘れるとプロセスごと落ちる |
| DB | テーブル定義なしで入れられる | DB が何も守らない（打ち間違いの項目名も入る）。`readWrite` は `drop` まで。演算子のオブジェクトが入ると NoSQL インジェクション |
| 画面 | ページ移動なしで投稿・エラー表示。エスケープと `javascript:` の遮断は React が既定で | 最初は空の HTML（JS が動くまで何も出ない）。222KB の JS |
| 同時処理 | 待ちの多い仕事（DB・ネットワーク）を1人で捌ける | 待ちのない計算は全員を止める。裏方スレッドは4本を `crypto`・`fs` で取り合う |
| CSRF | Cookie を使わなければ的がない。JSON だけ受ければフォームの罠は届かない | ログインを足すと戻ってくる。CORS を緩めると崩れる |

**次の時代へ**: SPA は、最初が空の HTML なので、表示が遅く、検索エンジンや共有のプレビューに中身が見えない。Jamstack は、ビルドの時に HTML を作って CDN から配り、動く部分だけ JS を載せる（Vite がビルドの時だけ Node.js を使ったのと同じ発想を、ページ全体に広げる）。

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| イベントループで、重い処理を置くと全員が待たされるか | 同期の `scryptSync` 1本（約300ms）の間、一覧は1回も応えなかった。非同期の `scrypt` なら 3〜7ms のままだが、裏方は4本で、5本目と `fs` は順番待ち（4） |
| エスケープの場所がブラウザに移ると何が変わるか。`dangerouslySetInnerHTML` で XSS が戻るか | `{}` は DOM に文字として入れるので安全。`dangerouslySetInnerHTML` で `<img onerror>` が動いた（`<script>` は動かない）。`javascript:` の URL は React 19 が止めた（3） |
| CSRF は Cookie のセッションかトークンかでどう変わるか | Cookie を使わない API には的がない。Cookie のログインでは、SameSite 指定なしは2分間だけ別サイトから届き、Lax・Strict でも同じサイトの別ポートからは届いた。JSON だけ受けて CORS を許可しなければ届かない（5） |
| スキーマがない DB に不正なデータが入るか。アプリと DB のどちらで守るか | 検証なしでは5件とも入った。`$jsonSchema` で DB でも拒否できるが、`readWrite` の `drop` で検証ごと消せたので、ロールを絞った。利用者向けの文言はアプリで返す（2） |
| NoSQL インジェクション（`{"$ne": null}`）は SQL インジェクションとどう違うか | 文字列の連結ではなく、値の位置に演算子のオブジェクトが入る。JSON の本文でキーを知らずに消せた。クエリ文字列は Express 4 の既定なら全件、5 の既定なら文字列のまま。型の確認か `$eq` で防げた（5） |
| Go（day14）と比べて、同じ「常駐して JSON を返す」形で何が違うか | どちらも nginx の後ろで常駐し、HTTP を自分で受ける。Go は1リクエストごとに goroutine で、重い処理は他を止めにくい。Node は JS が1スレッドなので、計算を外に出す工夫が要る（1・4） |

## 後片付け

- `docker compose down` でコンテナを消した（ボリューム `db-data` は残す。消すなら `down -v`）
- 実験で一時的に入れたもの（実験用のルート・`UV_THREADPOOL_SIZE=8`・2つ目の api・`dangerouslySetInnerHTML` の書き換え・`lab` DB・CSRF の被害側と攻撃側のサーバー）は、確認後すべて元に戻した
- 記録として残す: `compose.yaml`・`nginx/default.conf`・`api/`（`server.js`・`Dockerfile`・`package*.json`）・`db/init/`・`web/`（`dist/`・`node_modules/` は除く）
