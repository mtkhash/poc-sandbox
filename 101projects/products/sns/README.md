# SNS（主軸の構成のアプリ）

ルートの README の「主軸の構成」で組むアプリ。フォロー・鍵アカウント・いいね・タイムラインのある SNS。day25 で作り、以後の day はこのコードを直接育てる（day ごとに複製しない）。

```
ブラウザ ──Cookie（sid）──▶ nginx（edge）──▶ Next.js の BFF（web）──Bearer JWT──▶ Go の API（api）/     ──▶ PostgreSQL（db）
外のスクリプト ─────────────── Bearer sns_…（API キー）─────────────────────▶ Go の API（api）/v2・/v1
                                                                            Go ──SMTP──▶ Mailpit（mailpit）か SES（SMTP_ADDR で切り替え）
                                                                            SES の bounce・苦情 ──Amazon SNS──▶ SQS ◀── Go が取りに行く
ブラウザ ──署名した URL で PUT・GET（画像の本体）──▶ RustFS（storage、S3 互換）◀── Go（確かめて書き直す・署名する）
ブラウザ（代表のタブ）──EventSource──▶ edge ──▶ BFF /api/events ──JWT──▶ Go GET /events（SSE。開いたまま知らせを書き足す）
```

## 動かす

```sh
docker compose --profile web up -d --build   # db・api・web。画面は http://localhost:8100
products/sns/check-generated.sh              # 仕様から Go・TS・v2.yaml を生成し直し、差がないか
products/sns/check-compat.sh                 # 外向けの v1・v2 が、main から互換を壊していないか（oasdiff）
(cd products/sns/api && go test ./...)       # TEST_DATABASE_URL=postgres://app:app@127.0.0.1:5436/sns を付けると、本物の DB のテストも流れる
```

どこを厚く試し、どこを試さないかは [TESTING.md](TESTING.md)。

足す時の構成:

```sh
# トレースを見る（lgtm 約 714 MiB）
OTEL_EXPORTER_OTLP_ENDPOINT=http://lgtm:4318 docker compose --profile web --profile trace up -d --build
# api を2台に（Redis と lb を挟む。RATE_REDIS_URL=redis://redis:6379 で回数のバケツを Redis に置く）
docker compose --profile lb up -d --build
# 知らせを2台に配る
GO_API_URL=http://lb:8080 NOTICE_REDIS_URL=redis://redis:6379 docker compose --profile web --profile lb up -d --build
# Next.js を2台に（作り置きを Redis に置く）
EDGE_WEB_UPSTREAMS="server web:3000; server web2:3000;" CACHE_REDIS_URL=redis://redis:6379 docker compose --profile web --profile web2 up -d --build
# 読み取りの replica（DATABASE_URL_SOCIAL_READ を replica に向けると、social の読み取りだけをそこで読む）
docker compose --profile replica up -d db-replica
# フィーチャーフラグ（flags/flags.json を flagd が見る）
FLAGD_HOST=flagd docker compose --profile lb --profile flags up -d
```

- **ポート**（どれも `127.0.0.1`）: edge 8100・Go 8101（2台目 8102、lb 8103）・PostgreSQL 5436（replica 5437）・Redis 6379・Mailpit 8025・RustFS 9100（S3）と 9101（管理の画面）・Grafana 3000・OTLP 4318・Tempo 3200
- **`.env`**（コミットしない）: `ANTHROPIC_API_KEY` がなければ AI の機能は 503 で、投稿は判定せずに載せる。`GOOGLE_CLIENT_ID`・`GOOGLE_CLIENT_SECRET`（戻り先 `http://localhost:8100/auth/google/callback`）がなければ「Google でログイン」は使えない
- **外向けのドキュメント**: http://localhost:8101/docs/v2 。API キーは画面の設定で発行する
- **画面だけ開発サーバーで**: `cd web && npm run dev`（同じ 8100）
- **トレースを木の形で**: `node tools/trace.mjs '{name="GET /timeline"}'`

### つまずく所

- **DB のボリュームが古い**: 足りない番号の `db/migrations/` を順に手で流すか、`down -v` で作り直す。流さないと api が起動しないことがある（009 のロールなど）。016 の後は `docker compose up -d db` で `db/pg_hba.conf` を読ませる
- **PostgreSQL のメジャー版を上げた後、db が起動しない**（`there appears to be PostgreSQL data in: /var/lib/postgresql/18/docker`）: 古い版のデータがあると、イメージは空の DB を作らずに止まる。中身が要らなければ `down -v`。残すなら、api・web・edge を止め、古い版の db から新しい版の `pg_dumpall` で取り、別の空のボリュームで起動した新しい版に戻し（`CREATE ROLE app;` の行は除く）、止めてから `<新しい版>/docker` を元のボリュームに写す。replica は版をまたげないので、ボリュームを消して作り直す
- **Safari でログインできない**: WebKit は http の localhost で `Secure` の Cookie を受け取らない。Chromium・Firefox を使う
- **replica を止めたままにする**: primary で `pg_drop_replication_slot('replica1')` を流す（WAL が溜まる）
- **api を1台ずつ入れ替える**: compose は2台を同時に作り直す。`up -d --no-deps api` → 12 秒待つ（lb が戻すまで）→ api2
- **Service Worker を変えた**: `web/public/sw.js` の `VERSION` を上げる
- **人の確認（`/moderation`）を使う**: 確かめる人を `INSERT INTO moderators (user_id) SELECT id FROM users WHERE name = '…'` で入れる
- **api が起動しない（`DATA_KEK が…違います`）**: 復元で鍵の控えを取り違えている（[day90](../../day090/README.md)）。元の値に直す
- **暗号化の前の行が平文で残っている**: `go run ./cmd/datakey backfill`
- **フラグを片付ける**: 100% にしたら、コードの既定値を合わせる → 古い道を消して1台ずつ入れ替える → 定義を消す。`python3 tools/flags-audit.py` で定義とコードを突き合わせる

### 設定

値と既定は [compose.yaml](compose.yaml)、仕組みと測った値は右端の day にある。

| 機能 | 設定 | 空・既定の時 | 詳しく |
|---|---|---|---|
| ログインとメールの回数 | `LOGIN_*`・`RATE_REDIS_URL`・`RATE_FAIL` | 台ごとのメモリで数える | [day31](../../day031/README.md)・[day34](../../day034/README.md) |
| 漏えい済みのパスワード | `PWNED_PASSWORDS_URL` | `off` で照らさない | [day31](../../day031/README.md) |
| パスワードのハッシュ | `PASSWORD_HASH_CONCURRENCY`・`PASSWORD_HASH_WAIT` | CPU の半分。待ち切れなければ 503 | [day57](../../day057/README.md) |
| 2段階認証・パスキー | `TOTP_KEY`・`WEBAUTHN_RP_ID`・`WEBAUTHN_ORIGINS` | 空ならその API は 404 | [day38](../../day038/README.md) |
| 外向けの `/v1`・`/v2` | `V1_*`・`CHECK_RESPONSES` | | [day27](../../day027/README.md) |
| OAuth の認可サーバー | `OAUTH_*` | 署名の鍵が空なら窓口は 404 | [day68](../../day068/README.md)・[day88](../../day088/README.md) |
| BFF だと証明させる | `BFF_AUTH`（`token`・`mtls`） | 証明を求めない | [day76](../../day076/README.md) |
| 画像 | `STORAGE_*`・`UPLOAD_*`・`MEDIA_URL_*` | `STORAGE_ENDPOINT` が空なら画像なしで動く | [day55](../../day055/README.md) |
| 知らせ（SSE） | `NOTICE_REDIS_URL`・`SSE_PING` | 台ごとに配る | [day56](../../day056/README.md) |
| Next.js の作り置き | `CACHE_REDIS_URL`・`CACHE_TAG_TTL_S` | 台ごとのメモリ | [day56](../../day056/README.md)・[day60](../../day060/README.md) |
| 読み取りの replica | `DATABASE_URL_SOCIAL_READ`・`READ_*` | primary で読む | [day58](../../day058/README.md) |
| トークンの世代を覚える | `TOKEN_GEN_TTL`・`TOKEN_GEN_STALE` | 毎回 DB に聞く | [day64](../../day064/README.md) |
| 退会・利用者ごとの鍵 | `ERASE_EVERY`・`DATABASE_URL_LEDGER`・`DATABASE_URL_KEYS`・`DATA_KEK` | 鍵がなければ平文で書く | [day60](../../day060/README.md) |
| メールの送り先（SES） | `SMTP_ADDR`・`SMTP_USER`・`SMTP_PASS`・`MAIL_FROM`・`MAIL_FEEDBACK_QUEUE`・`MAIL_AWS_*` | Mailpit に送る。bounce の知らせを取りに行かない | [day95](../../day095/README.md) |
| ログとメールの保持 | `LOKI_RETENTION`・`MAILPIT_MAX_AGE` | 14 日・7 日 | [day60](../../day060/README.md) |
| 止め方 | `SHUTDOWN_*`・`API_STOP_GRACE`・`WEB_STOP_GRACE` | | [day59](../../day059/README.md) |
| CSP・本文の上限 | `CSP_MODE`・`CSP_REPORT_TO`・`EDGE_MAX_BODY` | 強制する | [day59](../../day059/README.md) |
| AI | `AI_*`・`RECHECK_*` | | [day28](../../day028/README.md)・[day67](../../day067/README.md)・[day69](../../day069/README.md) |
| フラグ・カナリア | `FLAGD_*`・`APP_VERSION`・`API2_VERSION`・`LB_CONF` | フラグはコードの既定値 | [day74](../../day074/README.md) |
| GA4 | `GA_ID` | タグを出さない | [day78](../../day078/README.md) |
| 実験用 | `LAB_*`・`API_MEM_LIMIT`・`API_GOMEMLIMIT` | 閉じている | [day57](../../day057/README.md) |

## 中身

| 場所 | 中身 |
|---|---|
| [openapi.yaml](openapi.yaml) | 約束。Go（[api/oapi/](api/oapi/)）と TS（[web/src/lib/api/schema.d.ts](web/src/lib/api/schema.d.ts)）をここから生成する |
| [api/](api/) | Go の API。モジュールに分かれる（day36）: `internal/account`（誰か: 登録・ログイン・Google・API キー・リセット・メールの確認）と `internal/social`（何を見せるか: プロフィール・フォロー・投稿・AI）。それぞれの中身は `<module>/internal/{core,adapter}` にあり、別のモジュールと package main からはコンパイラが止める。core は決まり・口〔インターフェース〕・偽物の表のテスト（HTTP・SQL・SMTP・oapi を import しない）、adapter は口を満たす外側（`httpapi`・`pg`・`google`・`password`・`claude`・`s3`・`imaging`）。共有は `internal/shared`（caller・httpenv・fake）と、モジュールに属さない外の相手の `internal/adapter`（`smtp`・`hibp`・`nextjs`）。`main.go`・`wire.go` が組み立て、認証のミドルウェア（`auth.go`）・回数の制限・計装・外向けの入口と版・ドキュメントは package main に残る。依存の向きは `internal/archtest` が検査する |
| [edge/](edge/) | いちばん外側の nginx の設定（day31） |
| [api/oapi/v1.yaml](api/oapi/v1.yaml)・[v2.yaml](api/oapi/v2.yaml) | 外向けの仕様。v1 は凍結（手でも形を変えない）、v2 は openapi.yaml の `x-public` の操作から [redocly/public.js](redocly/public.js) で作る |
| [mcp/](mcp/) | MCP サーバー（Go、別モジュール。day37）。`/v2` を呼ぶだけの読み取りの道具6つと、リソース（`sns://me`・`sns://users/{name}/profile`・`sns://posts/{id}`）・プロンプト（`summarize_timeline`・`explain_visibility`）・`get_timeline` の画面（MCP Apps の `ui://sns/timeline.html`。day68）。stdio は API キー（`SNS_API_KEY=sns_… go run ./mcp`）。`-http 127.0.0.1:8104` は OAuth のリソースサーバー（`SNS_MCP_CLIENT_SECRET=… go run ./mcp -http 127.0.0.1:8104`。day68）: PRM を出し、SNS の AS が出した aud=自分のトークンだけを受け、`/v2` へは交換したトークンで呼ぶ。Claude Code からは `claude mcp add --transport http sns http://127.0.0.1:8104` → `claude mcp login sns`。`-write` で書く道具（`create_post`・`approve_follow_request`。write の範囲がなければ 403 `insufficient_scope`）も出す |
| [web/](web/) | Next.js の BFF。画面・ログインの状態（BFF の表）・作り置き・エラーの言葉・Google との往復（`lib/oidc.ts`・`app/auth/google/`）。画像はブラウザがストレージへ直に PUT し、BFF は署名を頼むだけ（`components/forms.tsx` の `PostForm`） |
| [docs/adr/](docs/adr/README.md) | 戻しにくい判断（構成・トークン・パスワード・退会など）の ADR と、今の決定の一覧 |
| [db/migrations/](db/migrations/) | 表と、モジュールごとのロール（009）。初回の起動で番号順に流れる（作り直す時は `down -v`） |

## 改善案（未着手）

SNS に足す案（SNS に限らない案は [IDEAS.md](../../IDEAS.md)）。済んだら、ここから消す。

### 認証・認可

- **外部の IdP の残り**（day29・day60）: Google の口座の削除・乗っ取りを知る（Google は Back-Channel Logout を出さず、RISC を出す）。Back-Channel Logout の sid だけの token（IdP の sid を覚えていないので、今は 200 で何もしない）、ほかの IdP（Apple・Microsoft。Apple はメールを隠す中継のアドレスを出す。Apple でログインには Apple Developer Program が要り、中継のアドレスへ送るには送り元のドメインを Apple に登録する。SPF・DKIM は day95 で通した）
- **2段階の認証の残り**（day38）: パスワードのない人の再確認（Google をもう一度通す）、パスキーを2段目としても使う、認証アプリもメールも失った人の取り戻し。パスワードのリセットの後に、登録済みのパスキーを一覧で見せて確かめさせる。NIST SP 800-63B-4 の「MFA の一部なら8文字」は、登録の時点では MFA を持たないので、そのまま使えない
- **BFF からの呼び出しだと証明する**（day76）: `BFF_AUTH=token`（毎回の短命の JWT）・`mtls`（クライアント証明書）を足したが、既定は空。既定にするには、前の day の道具（8101 の内部の口を直に呼ぶ）にトークンを付ける。mtls は Next.js の fetch が `dispatcher` を落とすので undici の fetch を直に使い、Next.js の fetch のスパンを通らない

- **OAuth の認可サーバーの残り**（day68）: 同意を覚えて2回目から聞かない（同意の一覧と取り消しの画面も要る）。token・register の窓口の回数の制限、ブラウザで動くクライアント向けの CORS。使われない DCR のクライアントの掃除（Go SDK は範囲を足すたびに登録し直す）。OAuth を仕様の `securitySchemes` に書く（今は `apiKey` の説明に足しただけ）。アクセストークンの取り消し（今は 10 分・交換したものは 5 分で切れるのを待つだけ）
- **MCP サーバーの残り**（day68）: go-sdk の 401・403 に `error="invalid_token"`・`error="insufficient_scope"` が付かない（道具ごとの 403 だけ自前で付けた）。`list_user_posts` の説明の「鍵アカウントは 403」を仕様の summary にも写す（OpenAPI から作る道具では落ちた）。リソースの失敗は -32602 だけで理由を渡せない

### 退会とデータの削除

- **戻した直後の数秒**（day60 ステップ3）: 古い dump から戻すと、消す係が台帳で消し直すまでの 7〜10 秒、退会者がログインできた。戻す手順の中で、Go を起こす前に消し直すまでを1つにする。台帳を作る前に退会した人は消し直されない
- **暗号にしていない列**（day60 ステップ3）: 名前・メール・パスワードのハッシュ・フォローといいねの組・他人宛ての知らせの JSON は、古い dump に平文で残る。暗号の列は本文の CHECK がなく、AI の検索（`ILIKE`）が当たらない
- **退会した名前の使い回し**: 今は消し終えるとすぐ同じ名前で登録できる。他人の投稿の @名前 や古いリンクが新しい人を指す。止めるには名前（かハッシュ）を残すことになり、消すこととぶつかる

### バックアップと復旧（day90）

- **定期のバックアップがない**: `archive_mode=off` で、db のボリュームを失えば全部消える。base backup＋WAL の保管（`archive_timeout=60`、gzip）と、画像のボリューム、鍵の控え（DB とは別の場所）をセットで取る。戻す手順は day90 の [step4-drill.sh](../../day090/lab/step4-drill.sh)
- **監視が 200 を成功と数える**: api・db が落ちても画面は 200 を返す。投稿が載っているかまで見る
- **画面は毎秒 100 回で崩れる**: web 1 台で、超えるとさばける数が 26〜44 回に落ちる。web の CPU は約 200% だが、何に使っているかは調べていない。edge で早めに断るか、web を増やす

### メールを本番で届ける の残り（day95）

SES（ap-northeast-1）・Easy DKIM・独自の MAIL FROM（`bounce.mtkhash.com`）・DMARC（`p=reject`）・bounce と苦情の SQS は day95 で作った。

- **sandbox の解除**: SES は sandbox のままで、認証済みの宛先と mailbox simulator にしか送れない。本番の利用を AWS に申請する（送る量・bounce の扱い・送るメールの種類を書く）
- **DMARC の報告**: `_dmarc` に `rua` がなく、受け手からの集計の報告を受けていない。なりすましの試みや、知らないところから送られているメールに気づけない
- **止めた宛先を外す**: bounce を一時的なものと誤って止めた時に、利用者や管理者が外す手段がない。苦情の宛先を外すかどうかも決めていない
- **送り直しのボタン**: 確認のメールの送り直しは、変更のフォームに同じアドレスを入れる形のまま
- **リンクの宛先**: `APP_URL` を本番の https の URL にする（公開する時）

### 複数台・データベース

- **Go を複数台にする の残り**（day34）: （トークンの世代の覚え置きは day64 ステップ4 で `TOKEN_GEN_TTL` に、能動的なヘルスチェックは day64 ステップ3 で測り nginx のままにした）API キー・BFF 経由を Redis に通した形の測定
- **primary が落ちると読むだけも止まる**（day64 ステップ4）: 世代は覚え（`TOKEN_GEN_STALE`）で通るようにしたが、replica で読む時も、利用者ごとの鍵（`keys` の DB）とプロフィール（`Profile`）を primary から引く。鍵の失敗を replica の失敗と数えてブレーカーを開く（`reads_health.go`）のも直す
- **web と web2 が別にビルドされる**（day64 ステップ2）: compose の web2 は web と別のイメージになり、版がずれると Server Action の ID が合わず POST が 409（`Failed to find Server Action`）。同じイメージ名を使う
- **書いた人の覚えを台の間で持つ**: sticky・LSN の覚えは Go のメモリだけにあり、Go が複数台だと、書いた台と読む台が違えば効かない（day58 ステップ3）。BFF のセッションか Cookie に LSN を持たせる、Redis に置く
- **時間切れがない**: api の HTTP サーバーにも DB の問い合わせにも時間切れがない。replica を固めると、直す前は返事が来ないまま 10 秒（道具の上限）待った（day58 ステップ5）。replica の読み取りにだけ 200ms を付けた

### 知らせ（day56 の続き）

- **表が増え続ける**: `notifications` の行を消していない。出し直すのは張り直しの間の分だけなので、数日より古い行を消して回る。未読の数・既読も、今は画面のメモリだけ（読み直すと 0）で、表に持っていない
- **edge を HTTP/2 にする**: HTTP/1.1 では1つのホストへの接続が6本までで、SSE がそれを占めると画面の取得まで止まる（day56 ステップ3）。今は代表のタブ1つだけが接続を持つ形で避けている。TLS を付けて h2 にすると1本に多重化される
- **BFF の中継の重さ**: SSE の接続1本で BFF（Node）が約 113KB、Go は約 45KB。2000 本を閉じた後も BFF のメモリは下がらなかった（day56 ステップ3）。接続が多い時は、知らせだけ BFF を通さない道（Go の前に認証を置く）も考える
- **Redis が止まった時のいいねの遅さ**: 知らせを Redis に流せない間、いいねの PUT が約 470ms かかった（`no such host`。時間切れの設定では変わらない。day56 ステップ4）

### 負荷と速さ（day57 の続き）

- **仕様の検査器を使い回す**: 届いたリクエストを仕様で確かめる所（kin-openapi の ValidateRequest）が、JSON Schema の検査器をリクエストごとに作り、Go の CPU の 13.7% を使っていた（day57 ステップ3）
- **何も頭打ちでないのに 3,200 回/秒で止まる**: 索引の後、db 355%・api 160%・k6 約 100% で、どれも使い切らずに止まった（day57 ステップ3）。ホストから Docker のポートの中継を通る分を、VM の中から k6 を流して比べる
- **すぐ断る**: 札の待ちの上限（1 秒）を待ち切ってから 503 を返すので、断るのも 1 秒かかる（day57 ステップ6）。待っている数が多い時は、待たずに断る
- **ログインの SQL の回数**: 1 回のログインで account の DB を 4 回以上引き、混んだ時は接続 8 本の待ちが、ハッシュの待ちより多かった（day57 ステップ6）

### AI（day28・day67 の続き）

- **判定のスキーマの順番**（day67 ステップ2）: Go の map が `properties` を名前の順に並べるので、判定は `categories` → `reason` → `verdict`（理由を書いてから判定）で動いてきた。`verdict` を先にすると判定が変わるかを、day66 の eval で比べる
- **2 往復の要約の待ち**（day67 ステップ2）: 流しても最初の字は全体の 8 割の所（約 3.2 秒）。道具を呼んでいる間に「検索しています」を送る、考える塊を `display: "summarized"` で見せる、など待ちの見せ方
- **ブレーカーは台ごと**（day67 ステップ4）: Go が 2 台なら、それぞれが 3 回失敗して開く。Redis で共有するか
- **決定の種類**（day67 ステップ5）: 残す・隠すの 2 つでは、自傷の心配（`self_harm`）のような投稿を扱えない（相談先を知らせる・本人に連絡する）。確かめる人が鍵アカウントの投稿を開いたこと自体は記録していない（決めた時だけ）

### Go の API の構造（day35・day36・day89 の続き）

- **いいねの数を持つ**（day89 ステップ4）: 一覧は `count(*)` で数えていて、1 投稿 10,000 件で 12.1ms（VACUUM の前は 58.8ms）。そこまで増えたら `posts.like_count` を持つ。退会で `likes` が CASCADE で消える時に数も減らす
- **見える範囲（鍵アカウント）の決まり**は問い合わせの絞り込みなので、core に出せず SQL に残った。偽物で確かめられないので、本物の DB に全組合せを流すテスト（day91）で受け持っている。別の持ち方（絞り込みを値にして core が組み立てる）はあるか

### テスト（day91）

- **プロフィールの投稿の数が、隠した投稿も数える**: 他人には、見える件数と合わない数が出る。数にも `shownSQL` を付ける
- **起動を自動で確かめていない**: day75 は、`go test` が通るのに起動の直後に落ちた。CI で compose を起動し、ログイン → 投稿 → タイムラインを 1 回通す

### 画像（day55 の続き）

- **色の範囲**: iPhone の写真は Display P3 の ICC プロファイルを持つが、Go は読まずに sRGB として書き直すので、ICC は落ちる。プロファイルを読んで変換するか、残すか（色の差を並べて見る）
- **書き出す形式**: Go の標準と `x/image` には WebP・AVIF を書く道具がなく、今は JPEG と PNG。libvips（cgo）や別のサービスで書くと、大きさと時間はどう変わるか
- **配る仕組み**: 署名した URL の前に CDN を置く（CloudFront の署名付き Cookie など、URL ごとの署名をやめる）。今は URL が1つ 435 文字で、20 件 × 4 枚のタイムラインの応答の 88KB のうち 70KB が URL
- **大きい物**: 動画や 100MB を超える物は、マルチパートのアップロード（部分ごとに署名）と、途中からの再開が要る
- **元のファイルを配る時**: 書き直さずに配るなら（原寸のダウンロードなど）、ウイルスの検査（ClamAV）と、別のドメイン・`Content-Disposition: attachment` が要る

### 前処理・後処理とイメージ

- **止めずに出す の残り**（day59）: BFF 経由の SSE がある時に web を2台で順に入れ替えると、直した後も 209・213 件が `no live upstreams` で失敗した（原因は未確認）。lb・edge は受け身のヘルスチェックなので、入れ替えの時に1回 refused を受けた台を 10 秒外し、その間に別の台を止めると両方が外れた（ステップ2〜4 で3回）。LB に台を戻したかを聞くか、能動的なヘルスチェック（上の「Go を複数台にする の残り」）。マイグレーションの道具（今は `initdb.d` と手で流す `psql`）と、`lock_timeout` を付けて流す決まり
- **BFF が Go のエラーの説明を捨てる**: Go の 413 の `本文は 16384 バイトまでです` を、`toFormState` が「いま処理できません」にする（day59 ステップ6）。web の `bodySizeLimit` を超えると 500 のエラー画面になる
- **残りのセキュリティヘッダー**（day59）: HSTS・`X-Content-Type-Options`・`Referrer-Policy`・`Permissions-Policy` を付けていない。https に出す時に
- **イメージの残り**（day30・day76）: day76 で web を distroless にし、cosign の鍵ありの署名を手元で試した。CI で署名して、デプロイの前にダイジェストで確かめる流れは未着手（SNS にはデプロイ先がない）。`google/uuid`（2024-01 から更新なし）を Go 1.27 の標準の `uuid` に替える（`NewSHA1` の1か所を除く）

## その時点のコード

各 day の終わりに、タグ `dayNN` を付けている。その day の変更は `git diff <前のタグ>..<タグ> -- products/sns/`、理由と測った値はルートの README の [Log](../../README.md#log) から各 day を見る。

- day25・day26 の時は、コードが `day025/`・`day026/` にある。day27 との差は `git diff day26:day026 day27:products/sns`
- コードのコメントの「ステップN」は、day の名前がなければ day25 のもの
