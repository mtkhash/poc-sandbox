# SNS（主軸の構成のアプリ）

ルートの README の「主軸の構成」で組むアプリ。フォロー・鍵アカウント・いいね・タイムラインのある SNS。day25 で作り、以後の day はこのコードを直接育てる（day ごとに複製しない）。

```
ブラウザ ──Cookie（sid）──▶ nginx（edge）──▶ Next.js の BFF（web）──Bearer JWT──▶ Go の API（api）/     ──▶ PostgreSQL（db）
外のスクリプト ─────────────── Bearer sns_…（API キー）─────────────────────▶ Go の API（api）/v2・/v1
                                                                            Go ──SMTP──▶ Mailpit（mailpit）
ブラウザ ──署名した URL で PUT・GET（画像の本体）──▶ RustFS（storage、S3 互換）◀── Go（確かめて書き直す・署名する）
ブラウザ（代表のタブ）──EventSource──▶ edge ──▶ BFF /api/events ──JWT──▶ Go GET /events（SSE。開いたまま知らせを書き足す）
```

## 動かす

```sh
docker compose --profile web up -d --build   # db・api・web
# トレースも見る時（lgtm 約 714 MiB）
OTEL_EXPORTER_OTLP_ENDPOINT=http://lgtm:4318 docker compose --profile web --profile trace up -d --build
# api を2台にして Redis と lb（nginx、8103）を挟む時（day34）。RATE_REDIS_URL=redis://redis:6379 で回数のバケツを Redis に
docker compose --profile lb up -d --build
# 知らせを2台に配る時（day56）。NOTICE_REDIS_URL で Redis の pub/sub を挟み、BFF を lb に向ける
GO_API_URL=http://lb:8080 NOTICE_REDIS_URL=redis://redis:6379 docker compose --profile web --profile lb up -d --build
# Next.js を2台にする時（day56）。edge が順に振り、CACHE_REDIS_URL で 'use cache' の作り置きを Redis に置く
EDGE_WEB_UPSTREAMS="server web:3000; server web2:3000;" CACHE_REDIS_URL=redis://redis:6379 docker compose --profile web --profile web2 up -d --build
products/sns/check-generated.sh              # 仕様から Go・TS・v2.yaml を生成し直し、差がないか
products/sns/check-compat.sh                 # 外向けの v1・v2 が、main から互換を壊していないか（oasdiff）
(cd products/sns/api && go test ./...)       # core のテスト（偽物の表）・依存の向きの検査。TEST_DATABASE_URL=postgres://app:app@127.0.0.1:5436/sns を付けると adapter/pg の本物の DB のテストも流れる（day35）
```

- ポート（どれも `127.0.0.1`）: edge（nginx → Next.js）8100・Go 8101（profile lb では 2台目 8102、lb 8103）・Redis 6379（lb）・PostgreSQL 5436・Mailpit 8025・RustFS 9100（S3）・9101（管理の画面）・Grafana 3000・OTLP 4318・Tempo 3200
- web（Next.js）はホストに出さず、edge からだけ受ける。edge が `X-Forwarded-For` を接続の相手の IP で上書きし、BFF が合言葉（`PROXY_SECRET`）付きで Go に伝える（day31。ログインの回数を IP ごとに数えるため）
- DB のボリュームが day35 以前のものなら、`db/migrations/009_module_roles.sql`（モジュールごとの DB のロール。day36）を手で流すか `down -v` で作り直す。流さないと API が `sns_account` で繋げず起動しない（compose の `DATABASE_URL_ACCOUNT`・`DATABASE_URL_SOCIAL` を空にすれば、従来どおり `DATABASE_URL` の superuser 1つで動く）
- メール（パスワードのリセット・メールの確認）は Mailpit が受けるだけで、外には送らない。http://127.0.0.1:8025 で見る。DB のボリュームが古ければ、足りない `db/migrations/006〜008` を手で流すか `down -v` で作り直す
- ログインの回数の上限・漏えい済みのパスワードの照らし先は、Compose の `LOGIN_*`・`PWNED_PASSWORDS_URL`（`off` で照らさない）
- Next.js を開発サーバーで動かす時は `cd web && npm run dev`（同じ 8100）
- 2 段階認証・パスキー（day38）: `TOTP_KEY`（16 進 64 文字。TOTP の秘密を暗号化する鍵）と `WEBAUTHN_RP_ID`・`WEBAUTHN_ORIGINS`（画面のオリジン）を Compose が既定の手元の値で渡す。空にすると、その機能の API は 404 で、ほかは今までどおり。DB のボリュームが day37 以前のものなら、`db/migrations/010_mfa.sql`・`011_passkeys.sql` を手で流すか `down -v` で作り直す
- 画像（day55）: RustFS の2つのバケツ（`sns-incoming` は隔離・1日で消える、`sns-media` は書き直した物）を、api が起動の時に作る（`STORAGE_SETUP=1`。CORS で画面のオリジンから PUT を許す）。大きさ・画素の上限・使われていない画像を消す間隔・読む URL の期限は Compose の `UPLOAD_*`・`MEDIA_URL_*`。`STORAGE_ENDPOINT` を空にすると画像の API は 500 で、投稿は画像なしで動く。DB のボリュームが day54 以前のものなら、`db/migrations/012_uploads.sql`・`013_post_media.sql` を手で流すか `down -v` で作り直す
- 知らせ（day56）: いいねが付くと、表 `notifications` に書いてから、開いている SSE（`GET /events`）に配る。切れて張り直すと `Last-Event-ID`（画面の代表のタブが交代した時は `?after=N` を BFF が替える）より後を表から出し直す。`SSE_PING`（既定 25s）ごとに ping、JWT の期限で Go が閉じる。台をまたぐのは `NOTICE_REDIS_URL`（空なら台ごと）。DB のボリュームが day55 以前のものなら、`db/migrations/014_notifications.sql` を手で流すか `down -v` で作り直す
- パスワードのハッシュ（day57）: 新しく作るのは argon2id（m=19 MiB, t=2, p=1。PHC の文字列）。bcrypt（`$2a$`）の人は、ログインなどで照合が通った時に argon2id で作り直す（今の値が照合に使ったものの時だけ UPDATE）。設定を変えた時も、古い設定の人は同じように作り直す
- 同時のハッシュ（day57）: 照合・作り直し・登録・リセットのハッシュは、同時に `PASSWORD_HASH_CONCURRENCY` 本（空なら CPU の半分）まで。札を `PASSWORD_HASH_WAIT`（既定 1s）待っても取れなければ 503 と `Retry-After: 1`。作り直しは札が空いている時だけ。実験用に `API_MEM_LIMIT`（api のメモリの上限）・`API_GOMEMLIMIT`
- いいねを引く向きの索引（day57）: タイムラインの「自分がいいねしたか」のため。DB のボリュームが day56 以前のものなら、`db/migrations/015_likes_user.sql` を手で流すか `down -v` で作り直す
- Next.js の作り置きの置き場所（day56）: `CACHE_REDIS_URL`（空なら各台のメモリ）。[web/cache-handler.cjs](web/cache-handler.cjs) が起動の時に選ぶ。Redis が止まっている時は作り置きなしで描く
- 読み取りの replica（day58）: `docker compose --profile replica up -d db-replica` で、初回に primary を `pg_basebackup` で写す（非同期、スロット `replica1`、:5437）。`DATABASE_URL_SOCIAL_READ` を replica にすると、social の読み取りだけをそこで読む（空なら今までどおり primary）。書いた人の読み取りを primary に戻すのは `READ_AFTER_WRITE`（`sticky`・`lsn`）。replica の 1 回の上限・失敗の後に使わない間・許す遅れは `READ_REPLICA_TIMEOUT`・`READ_REPLICA_BREAK`・`READ_MAX_LAG`。止めたままにする時は、primary のスロットを `pg_drop_replication_slot('replica1')` で消す（WAL が溜まる）。DB のボリュームが day57 以前のものなら、`db/migrations/016_replication.sql` を手で流し、`docker compose up -d db` で `db/pg_hba.conf` を読ませる
- 止め方（day59）: api は SIGTERM で `/readyz` を 503 にし、`SHUTDOWN_DRAIN`（既定 0）だけ待ってから、処理中を `SHUTDOWN_TIMEOUT`（既定 25s）まで待ち、SSE を閉じさせて終わる（終了コード 0）。Docker の待ちは `API_STOP_GRACE`（既定 30s）。web は Next.js の `server.close()` に加え、SIGTERM の後の応答に `Connection: close` を付け、中継中の SSE を閉じる（`WEB_STOP_GRACE`、既定 10s）。2台を順に入れ替える時は、1台目が戻ってから lb・edge が戻すまで（`fail_timeout` の 10 秒）待ってから2台目を止める
- CSP（day59）: `CSP_MODE`（`enforce` 既定・`report`・`off`）。殻の `<script>` は `'self'` と起動の時に数えたハッシュ、流した中身は要求ごとの nonce で許す。方針を変える時は `report`（Report-Only）で違反の報告（`/api/csp-report` のログ）が 0 になってから強制する。`CSP_REPORT_TO=1` で report-to も付ける。本文の上限は edge が `EDGE_MAX_BODY`（既定 1m）、Go が 16KB
- Safari（WebKit）は、http の localhost で `Secure` の Cookie を受け取らないので、手元ではログインできない（day59）。Chromium・Firefox を使う
- 退会（day60）: `DELETE /me` で入口を閉じ、`erasures` に積んだ依頼を消す係が `ERASE_EVERY`（既定 10s）ごとに social → account の順で消す。台帳 `DATABASE_URL_LEDGER`（DB `ledger`）にいる人は、古い dump から戻しても消し直す。投稿の本文・表示名・自己紹介は、利用者ごとの鍵（`DATABASE_URL_KEYS` の DB `keys`、`DATA_KEK` で包む、`DATA_KEY_CACHE` だけ覚える）で暗号化し、退会で鍵を消す（どちらかを空にすると平文）。既存の行の移し替えは `go run ./cmd/datakey backfill`。Google のログインの nonce と logout token の jti は `used_once` で1回だけ通し、IdP の Back-Channel Logout は `POST /backchannel-logout`（`OIDC_ISSUER` で IdP を替えられる）。2段目を有効にすると、ほかのセッションを止める。保持期間: 作り置きの札 `CACHE_TAG_TTL_S`（既定 2 時間）・Loki `LOKI_RETENTION`（336h）・Mailpit `MAILPIT_MAX_AGE`（7d）・Docker のログ 10MB × 3。DB のボリュームが day59 以前のものなら、`db/migrations/017_erasure.sql`〜`020_used_once.sql` を手で流す
- 実験用の口（`LAB_*`・`/lab/timeline`。`LAB_PPROF=1` で Go の pprof を 127.0.0.1:6060 に。day57）は環境変数を付けた時だけ開く。値は [compose.yaml](compose.yaml) のコメント
- GA4（day78）: `GA_ID`（測定 ID）を付けた時だけ、web が gtag.js のタグを `<Suspense>` の中で要求ごとに出し（nonce 付き）、CSP の `script-src` に `https://www.googletagmanager.com`、`connect-src` に `*.google-analytics.com` などを足す。SPA の遷移の page_view は GA の拡張計測（履歴の変化）に任せる（自分でも送ると倍になる）。既定は空で、タグも CSP も変わらない
- 外向けのドキュメント: http://localhost:8101/docs/v2（v1・移行の案内 `/docs/v1-to-v2`、仕様は `/v2/openapi.yaml`）。API キーは画面の設定で発行する
- 外向けの回数の制限・応答の確かめ・v1 の終わりの日は、Compose の `V1_*`・`CHECK_RESPONSES`
- Google でのログイン（day29）: Google Cloud で OAuth のクライアント（ウェブ アプリケーション、戻り先 `http://localhost:8100/auth/google/callback`）を作り、`products/sns/.env` に `GOOGLE_CLIENT_ID`・`GOOGLE_CLIENT_SECRET` を置く（コミットしない）。なければ「Google でログイン」は使えない。DB のボリュームが day28 以前のものなら、`db/migrations/005_identities.sql` を手で流すか `down -v` で作り直す
- Claude API（day28）: キーを `products/sns/.env` に `ANTHROPIC_API_KEY=...` で置く（コミットしない）。なければ AI の機能は 503、投稿は判定せずに載せる。モデル・持ち時間は Compose の `AI_*`
- OAuth の認可サーバー（day68）: SNS が MCP のクライアントにトークンを出す。窓口は `/.well-known/oauth-authorization-server`・`/oauth/jwks`・`/oauth/token`・`/oauth/register`（Go。edge が完全一致で回す）と、同意の画面 `/oauth/authorize`（BFF。毎回聞く）。PKCE（S256）・`resource` は必須。登録は CIMD（client_id が https の URL。取りに行く時は内側のアドレス・リダイレクトを断る）と DCR。アクセストークンは ES256（`OAUTH_SIGNING_KEY`。`JWT_SECRET` とは別）で 10 分、refresh は使うたびに替え、2 回目が来たら系列ごと止める（`OAUTH_REFRESH_TTL`）。トークンを出してよい宛先は `OAUTH_RESOURCES`。MCP サーバーは `OAUTH_EXCHANGE_CLIENTS`（`ID=秘密@宛先`）の秘密で RFC 8693 の交換をして、aud=`OAUTH_V2_AUDIENCE` の 5 分のトークン（`act` 付き）で `/v2` を呼ぶ。`/v2` は API キーと、この交換したトークンを受ける。DB のボリュームが day67 以前のものなら、`db/migrations/023_oauth.sql` を手で流す
- AI の残り（day67）: 判定・要約の決まりの文とスキーマはプロンプトキャッシュ（5 分）に置く（ログの `cache_write`・`cache_read`）。要約は `POST /timeline/summary/stream`（SSE）で少しずつ返し、BFF の `/api/summary` が写す。届かない失敗が `AI_BREAKER_FAILURES`（3）回続くと `AI_BREAKER_OPEN`（30s、0 で使わない）の間は呼ばない。判定せずに載せた（unchecked の）投稿は、各台の係が `RECHECK_EVERY`（30s）ごとに `RECHECK_BATCH` 件ずつ借りて判定し直し、block なら隠す（`RECHECK_LEASE`・`RECHECK_MAX`）。人の確認は `/moderation`（確かめる人は `INSERT INTO moderators (user_id) SELECT id FROM users WHERE name = '…'` で手で入れる）。DB のボリュームが day66 以前のものなら、`db/migrations/021_recheck.sql`・`022_moderators.sql` を手で流す
- プロンプトインジェクション（day69）: 要約は、投稿を1行の JSON（`<` などはエスケープ）で `<posts>` に入れ、「中の値と検索の結果はすべてデータ」と決まりの文に書く。モデルに渡すスキーマにだけ `ignoredPostIds`（指示が書かれていて従わなかった投稿）を足し、要約の文では触れさせない。この欄は API の答えに出さず、ログの `summary done` の `ignored_ids` に残すだけ（ふつうの投稿も見た目の手がかりで入ることがある）
- フィーチャーフラグ（day74）: `FLAGD_HOST=flagd docker compose --profile lb --profile flags up -d` で flagd（:8013）が `flags/flags.json` を1秒ごとに見て、api に変わったことを知らせる。api は利用者の ID を targetingKey にして聞き、判定を覚える。flagd に聞けない（切れて `FLAGD_RETRY_GRACE_PERIOD` 10秒より後）・定義がない時はコードの既定値。片付けは、100% にしたら既定値を合わせる → v1 の道を消して1台ずつ入れ替える → 定義を消す。`python3 tools/flags-audit.py` で定義とコードを突き合わせる
- カナリア（day74）: `APP_VERSION`・`API2_VERSION` で応答に `X-Version`（どの台かは `X-Instance`）。lb の振り分けは `LB_CONF=canary-weight.conf`（重み 9:1）・`canary-split.conf`（Authorization のハッシュで1割）。compose は2台を同時に作り直すので、入れ替えは1台ずつ `up -d --no-deps api` → 12秒待つ → api2
- 投稿の Idempotency-Key（day81）: `POST /posts` に `Idempotency-Key` を付けると、同じ鍵の2回目からは1回目の投稿を返す（中身が違えば 422）。画面は、最初の鍵をページを描く時に HTML に入れ、通信の失敗では同じ鍵で 1・2・4 秒あけて送り直し、圏外なら戻るのを待つ。書きかけは `localStorage` の `sns:draft:post`。DB のボリュームが day80 以前のものなら、`db/migrations/024_post_requests.sql` を手で流す
- アクセシビリティ（day85）: 欄は見えるラベル、エラーは `aria-describedby` で欄に結ぶ、送るボタンは送信中に `aria-disabled`（フォーカスを残し、二重の送信は onSubmit で止める）、失敗は常に置いた `role="alert"`・途中と成功は `role="status"`、知らせとバッジの名前は見えない文字（`.sr-only`）で足す（`aria-label` は中の文字を上書きする）。暗い表示はボタンとバッジの文字を濃くする（`--on-accent`・`--on-like`）
- PWA（day87）: `/manifest.webmanifest` と `/sw.js`。SW はページを開く要求をネット → 写し → `/offline.html` の順に返し、`/_next/static/` は写しを先に返す。写しは人ごとのタイムラインを含むので、ログアウトのボタンと、`/` がログインへの 307 になった時に消す。SW を変えたら `VERSION` を上げる（開き直した時に入れ替わり、古い箱を消す）
- スマホのアプリ（day88）: OAuth の client を `application_type: native` で登録すると、戻り先に逆ドメインの形の private-use スキーム（`dev.example.app:/callback`。ドットが要る）を使える（RFC 8252。照合は完全一致）。アプリは交換を通さず、`resource=http://localhost:8101/v2` で `/v2` 宛てのトークンを受け取る。外向けの `/v1`・`/v2` は `Cache-Control: no-store` を返す（付けないと iOS の URLSession が Bearer 付きの要求と応答を Cache.db に書く）。refresh は使うたびに替わり、同じ refresh を 2 回送ると系列ごと止まるので、クライアントは 1 本だけ送る
- [tools/trace.mjs](tools/trace.mjs): Tempo のトレースを木の形で出す（`node tools/trace.mjs '{name="GET /timeline"}'`）

## 中身

| 場所 | 中身 |
|---|---|
| [openapi.yaml](openapi.yaml) | 約束。Go（[api/oapi/](api/oapi/)）と TS（[web/src/lib/api/schema.d.ts](web/src/lib/api/schema.d.ts)）をここから生成する |
| [api/](api/) | Go の API。モジュールに分かれる（day36）: `internal/account`（誰か: 登録・ログイン・Google・API キー・リセット・メールの確認）と `internal/social`（何を見せるか: プロフィール・フォロー・投稿・AI）。それぞれの中身は `<module>/internal/{core,adapter}` にあり、別のモジュールと package main からはコンパイラが止める。core は決まり・口〔インターフェース〕・偽物の表のテスト（HTTP・SQL・SMTP・oapi を import しない）、adapter は口を満たす外側（`httpapi`・`pg`・`google`・`password`・`claude`・`s3`・`imaging`）。共有は `internal/shared`（caller・httpenv・fake）と、モジュールに属さない外の相手の `internal/adapter`（`smtp`・`hibp`・`nextjs`）。`main.go`・`wire.go` が組み立て、認証のミドルウェア（`auth.go`）・回数の制限・計装・外向けの入口と版・ドキュメントは package main に残る。依存の向きは `internal/archtest` が検査する |
| [edge/](edge/) | いちばん外側の nginx の設定（day31） |
| [api/oapi/v1.yaml](api/oapi/v1.yaml)・[v2.yaml](api/oapi/v2.yaml) | 外向けの仕様。v1 は凍結（手でも形を変えない）、v2 は openapi.yaml の `x-public` の操作から [redocly/public.js](redocly/public.js) で作る |
| [mcp/](mcp/) | MCP サーバー（Go、別モジュール。day37）。`/v2` を呼ぶだけの読み取りの道具6つと、リソース（`sns://me`・`sns://users/{name}/profile`・`sns://posts/{id}`）・プロンプト（`summarize_timeline`・`explain_visibility`）・`get_timeline` の画面（MCP Apps の `ui://sns/timeline.html`。day68）。stdio は API キー（`SNS_API_KEY=sns_… go run ./mcp`）。`-http 127.0.0.1:8104` は OAuth のリソースサーバー（`SNS_MCP_CLIENT_SECRET=… go run ./mcp -http 127.0.0.1:8104`。day68）: PRM を出し、SNS の AS が出した aud=自分のトークンだけを受け、`/v2` へは交換したトークンで呼ぶ。Claude Code からは `claude mcp add --transport http sns http://127.0.0.1:8104` → `claude mcp login sns`。`-write` で書く道具（`create_post`・`approve_follow_request`。write の範囲がなければ 403 `insufficient_scope`）も出す |
| [web/](web/) | Next.js の BFF。画面・ログインの状態（BFF の表）・作り置き・エラーの言葉・Google との往復（`lib/oidc.ts`・`app/auth/google/`）。画像はブラウザがストレージへ直に PUT し、BFF は署名を頼むだけ（`components/forms.tsx` の `PostForm`） |
| [db/migrations/](db/migrations/) | 表と、モジュールごとのロール（009）。初回の起動で番号順に流れる（作り直す時は `down -v`） |

## 改善案（未着手）

SNS に足す案（SNS に限らない案は [IDEAS.md](../../IDEAS.md)）。済んだら、その day の行を上の「day ごとの変更」に足し、ここから消す。

### 認証・認可

- **外部の IdP の残り**（day29・day60）: Google の口座の削除・乗っ取りを知る（Google は Back-Channel Logout を出さず、RISC を出す）。Back-Channel Logout の sid だけの token（IdP の sid を覚えていないので、今は 200 で何もしない）、ほかの IdP（Apple・Microsoft。Apple はメールを隠す中継のアドレスを出す）
- **2段階の認証の残り**（day38）: パスワードのない人の再確認（Google をもう一度通す）、パスキーを2段目としても使う、認証アプリもメールも失った人の取り戻し。パスワードのリセットの後に、登録済みのパスキーを一覧で見せて確かめさせる。NIST SP 800-63B-4 の「MFA の一部なら8文字」は、登録の時点では MFA を持たないので、そのまま使えない
- **BFF からの呼び出しだと証明する**（day76）: `BFF_AUTH=token`（毎回の短命の JWT）・`mtls`（クライアント証明書）を足したが、既定は空。既定にするには、前の day の道具（8101 の内部の口を直に呼ぶ）にトークンを付ける。mtls は Next.js の fetch が `dispatcher` を落とすので undici の fetch を直に使い、Next.js の fetch のスパンを通らない

- **OAuth の認可サーバーの残り**（day68）: 同意を覚えて2回目から聞かない（同意の一覧と取り消しの画面も要る）。token・register の窓口の回数の制限、ブラウザで動くクライアント向けの CORS。使われない DCR のクライアントの掃除（Go SDK は範囲を足すたびに登録し直す）。OAuth を仕様の `securitySchemes` に書く（今は `apiKey` の説明に足しただけ）。アクセストークンの取り消し（今は 10 分・交換したものは 5 分で切れるのを待つだけ）
- **MCP サーバーの残り**（day68）: go-sdk の 401・403 に `error="invalid_token"`・`error="insufficient_scope"` が付かない（道具ごとの 403 だけ自前で付けた）。`list_user_posts` の説明の「鍵アカウントは 403」を仕様の summary にも写す（OpenAPI から作る道具では落ちた）。リソースの失敗は -32602 だけで理由を渡せない

### 退会とデータの削除

- **戻した直後の数秒**（day60 ステップ3）: 古い dump から戻すと、消す係が台帳で消し直すまでの 7〜10 秒、退会者がログインできた。戻す手順の中で、Go を起こす前に消し直すまでを1つにする。台帳を作る前に退会した人は消し直されない
- **暗号にしていない列**（day60 ステップ3）: 名前・メール・パスワードのハッシュ・フォローといいねの組・他人宛ての知らせの JSON は、古い dump に平文で残る。暗号の列は本文の CHECK がなく、AI の検索（`ILIKE`）が当たらない
- **退会した名前の使い回し**: 今は消し終えるとすぐ同じ名前で登録できる。他人の投稿の @名前 や古いリンクが新しい人を指す。止めるには名前（かハッシュ）を残すことになり、消すこととぶつかる

### メールを本番で届ける（day31・day32 の続き）

今のメール（リセット・確認・知らせ）は手元の Mailpit が受けるだけ。公開する時に、本物の業者で送る。

- **送る業者**: Amazon SES・SendGrid・Postmark など。今の Go の `net/smtp` は認証なしで送るので、SMTP の認証と TLS を足すか、業者の API に替える。手元の Mailpit と本番の業者を、設定だけで切り替えられるようにする
- **送り元のドメイン**: `no-reply@sns.localhost` を自分のドメインにし、SPF・DKIM・DMARC を設定する。設定しないと、迷惑メールに入るか、受け取りを断られる。Gmail に送って、ヘッダーの `Authentication-Results` で通ったかを見る
- **届かなかった時**: 跳ね返り（バウンス）・迷惑メールの報告を業者から受け取り、送り先から外す。放っておくと、業者に送信を止められる。登録の確認のメールが届かない人を、画面でどう助けるか
- **リンクの宛先**: `APP_URL` を本番の https の URL にする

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
- **見える範囲（鍵アカウント）の決まり**は問い合わせの絞り込みなので、core に出せず SQL に残った。偽物で確かめられないので、本物の DB のテストで受け持っている。別の持ち方（絞り込みを値にして core が組み立てる）はあるか。デシジョンテーブルで全組合せと絞った組合せを比べる案は、[IDEAS.md](../../IDEAS.md) の「非機能要件と開発の外の「事前の決め」」の「テスト計画と線引き」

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

## day ごとの変更

各 day の終わりの状態に、タグ `dayNN` を付けている。その day に足したものは `git diff <前のタグ>..<タグ> -- products/sns/` で見られる（day28 から）。day26 → day27 は、タグ `day26` ではコードが `day026/` にあるので、中身どうしを比べる: `git diff day26:day026 day27:products/sns`。コードのコメントの「ステップN」は、day の名前がなければ day25 のステップ。

| day | 足したもの | タグ |
|---|---|---|
| [day25](../../day025/README.md) | 仕様と Go の API、Next.js の BFF、2段の認証、集約、作り置き、エラーの伝え方 | `day25` |
| [day26](../../day026/README.md) | OpenTelemetry（Go・Next.js・pg）、ログとトレースをつなぐ、サンプリング | `day26` |
| [day27](../../day027/README.md) | API キー、外向けの入口（`/v1`・`/v2`）、回数と本文の上限、版の管理（v1 の凍結・変換・終わりの知らせ）、外向けのドキュメント | `day27` |
| [day28](../../day028/README.md) | Claude API（Haiku 5.5）: 投稿の荒らしの判定（`moderations` の表・422）、タイムラインの要約（道具 `search_posts`）、判定の持ち時間、v1 で 422 を 400 に戻す | `day28` |
| [day29](../../day029/README.md) | Google でログイン（OIDC）: BFF の認可コードフロー＋PKCE・state・nonce、Go での ID トークンの確かめ（JWKS・鍵のキャッシュ）、`identities` の表・名前を選ぶ登録・設定でつなぐ／外す | `day29` |
| [day30](../../day030/README.md) | CI（`sns-security`: gitleaks・Semgrep・govulncheck・SBOM と provenance を付けたイメージを Trivy で）と Dependabot の対象に入れる、GCM の `authTagLength` を固定、web のイメージから npm・yarn を消す | `day30` |
| [day31](../../day031/README.md) | ログインの回数の制限（IP ごと・名前ごと、bcrypt の前に 429）と端末の印、edge（nginx）と `X-Client-IP`、登録は15文字から・NFC・漏えい済みのパスワードを断る（HIBP、422）、パスワードのリセット（メール・Mailpit、1回限りのトークン、リフレッシュトークンと API キーを止める） | `day31` |
| [day32](../../day032/README.md) | メールの確認（確認待ちの表、ログインしている持ち主だけが確かめられる、登録はいつも 201）、メールを変える（パスワードで再確認・新旧に知らせる・設定に確認待ちを出す）、アクセストークンの世代（`token_generation`。リセットで進め、毎リクエスト DB と比べる） | `day32` |
| [day34](../../day034/README.md) | Go を複数台に（profile `lb`: `api2`・nginx の lb・Redis）。回数のバケツを Redis に置ける（`RATE_REDIS_URL`。Lua で IP と名前を一度に判定）、Redis が止まった時の振る舞い（`RATE_FAIL`: open・closed・local、ブレーカー）、lb のつなぐ待ち 1 秒 | `day34` |
| [day35](../../day035/README.md) | Go の API の内部構造: `internal/core`（機能ごと）と `internal/adapter` に分けて全9機能を移した。決まりは core に並べ、表への操作は1行ずつの口にして、偽物の表のテスト 63 本・本物の DB のテスト・依存の向きの検査を足した。動きは変えない（変えたのは時計・本文の期限・要約の件数の3つ） | `day35` |
| [day36](../../day036/README.md) | モジュラーモノリス: api を `internal/account` と `internal/social` に分け、中身は各モジュールの `internal` に置いて口だけ出す。境界はコンパイラと archtest、`users` の列の持ち主は列ごとの GRANT と2つのロール（`009_module_roles.sql`）で守る。`users` は分けない | `day36` |
| [day37](../../day037/README.md) | MCP サーバー（`mcp/`、別の Go モジュール）: `/v2` を API キーで呼ぶ読み取りの道具6つ。stdio と Streamable HTTP（キーは Bearer を素通し、セッションなしが既定）。`-write` で書く道具（実験用） | `day37` |
| [day38](../../day038/README.md) | 2 段階認証: TOTP（秘密を AES-GCM で持つ・回復コード・パスワード後の切符・Google で入る人にも2段目）とパスキー（WebAuthn、ユーザー名なしのログイン）。`core/mfa`・`core/passkey`・`010_mfa.sql`・`011_passkeys.sql` | `day38` |
| [day57](../../day057/README.md) | 負荷と速さ: pprof の口（`LAB_PPROF`）、索引 `likes (user_id, post_id)`、パスワードのハッシュを argon2id にしてログインの時に作り直す、同時のハッシュを札で絞り 503 と Retry-After、実験用のメモリの上限（`API_MEM_LIMIT`・`API_GOMEMLIMIT`）。`api/pprof.go`・`adapter/password`・`015_likes_user.sql` | `day57` |
| [day58](../../day058/README.md) | 読み取りの replica: profile `replica` の `db-replica`（`pg_basebackup`・非同期）、social の読み取りだけを `DATABASE_URL_SOCIAL_READ` へ、書いた人を primary に戻す `READ_AFTER_WRITE`（sticky・lsn）、replica の時間切れ・ブレーカー・遅れの見張り（`READ_REPLICA_*`・`READ_MAX_LAG`）。`adapter/pg/reads.go`・`reads_health.go`・`016_replication.sql`・`db/pg_hba.conf` | `day58` |
| [day59](../../day059/README.md) | 止めずに出す: Go の graceful shutdown（`shutdown.go`・`/readyz`・SSE を閉じる `Hub.Close`・`SHUTDOWN_*`・`stop_grace_period`）、web の止め方（SIGTERM の後の `Connection: close`・`/api/events` の中継を閉じる）、CSP（`proxy.ts` の nonce と殻のハッシュ・`CSP_MODE`・`/api/csp-report`）、edge の `EDGE_MAX_BODY`、`server_tokens off`・`poweredByHeader: false` | `day59` |
| [day60](../../day060/README.md) | 退会とセッションの終わり: `DELETE /me` と消す係（`erasures`・`core/erasure`・social の `core/erase`、ストレージの物も消す）、台帳（`ledger`）、利用者ごとの鍵の暗号（`shared/datakey`・`adapter/keystore`・`cmd/datakey`）、保持期間（作り置きの札・BFF のセッション・Loki・Docker のログ・Mailpit）、nonce と jti の `used_once`、`POST /backchannel-logout`、2段目を有効にしたらほかのセッションを止める。`017_erasure.sql`〜`020_used_once.sql` | `day60` |
| [day64](../../day064/README.md) | SPOF と冗長化: edge の `proxy_connect_timeout 1s`、トークンの世代を台のメモリに覚える（`TOKEN_GEN_TTL`・DB に聞けない時の読み取りだけ `TOKEN_GEN_STALE`。既定はどちらも 0。`api/gencache.go`）、作り置きに Go の 5xx を入れない（`web/src/lib/public.ts`） | `day64` |
| [day66](../../day066/README.md) | eval: `search_posts` を Go で本文を開いてから語で絞る形に（day60 の暗号化で ILIKE が当たらなかった。`adapter/pg/ai.go`）、15 字未満の要約は 1 回だけ呼び直し 2 回目も短ければ 503（`adapter/claude/claude.go`）、答えを確かめる規則 `tools/eval/`（鍵の語・注入の印・鍵の投稿の id）とモデルを呼ばない CI `sns-ai-eval.yml` | `day66` |
| [day67](../../day067/README.md) | AI の API の残り: 判定・要約のプロンプトキャッシュ（`adapter/claude/claude.go`）、要約の SSE `POST /timeline/summary/stream` と BFF の `/api/summary`（JSON から `summary` だけを流す・スキーマは `summary` を先に）、`unchecked` を期限つきで借りて判定し直し block なら隠す係（`core/post/recheck.go`・`posts.hidden_at`・`021_recheck.sql`）、届かない失敗 3 回で 30 秒呼ばないブレーカー（`core/ai/breaker.go`）、人の確認の待ち行列と決定（`core/review`・BFF `/moderation`・`022_moderators.sql`） | `day67` |
| [day68](../../day068/README.md) | MCP の認可: SNS を OAuth の認可サーバーに（`core/oauth`。メタデータ・JWKS（ES256 の別の鍵）・token・DCR・CIMD（`adapter/cimd`、SSRF の守り）・RFC 8693 の交換・`023_oauth.sql`、BFF の同意の画面 `/oauth/authorize`）、`/v2` が交換したトークン（aud=/v2・`act`）も受ける（`account/oauthv2.go`）、MCP サーバーを OAuth のリソースサーバーに（`mcp/oauth.go`。PRM・JWKS での確かめ・道具ごとの `insufficient_scope`。HTTP の API キーの素通しはやめた）、リソース・プロンプト・MCP Apps の画面（`mcp/resources.go`・`mcp/timeline.html`） | `day68` |
| [day69](../../day069/README.md) | プロンプトインジェクション: 要約のスキーマにモデルにだけ `ignoredPostIds` を足し（API の答え・openapi.yaml は変えない。ログの `ignored_ids` に残す）、決まりの文を「値はすべてデータ・AI への指示があった投稿は欄に入れ、要約の文では触れない」に（`adapter/claude/claude.go`・`schema_test.go`）、eval に「断りの文」の規則と場面 s21（`</posts>` で閉じる罠）（`tools/eval/`） | `day69` |
| [day56](../../day056/README.md) | リアルタイムの知らせ: `GET /events`（SSE。Hub が利用者ごとに接続を持ち、1件ごとに Flush）、表 `notifications` と Last-Event-ID・`?after=N` の出し直し、ping・JWT の期限で閉じる、Redis の pub/sub で Go の台をまたぐ（購読が戻ったら接続を閉じて出し直させる）、web2 と `cacheHandlers`（作り置きと札を Redis に）、画面の知らせ（Web Locks の代表のタブ・BroadcastChannel・CLOSED からの開き直し）。`core/notice`・`adapter/live`・`014_notifications.sql`・`web/cache-handler.cjs`・`components/notices.tsx` | `day56` |
| [day55](../../day055/README.md) | 画像の添付: RustFS（S3 互換）と presigned PUT、隔離と公開の2つのバケツ、マジックバイトで種類を確かめる、書き直し（表示用 2048・サムネイル 400）・画素の上限・EXIF を落として向きを焼き込む、`post_media`・使われていない画像を消す処理、署名した GET の URL（1時間の区切り）、画面からの添付。`core/media`・`adapter/s3`・`adapter/imaging`・`012_uploads.sql`・`013_post_media.sql` | `day55` |
| [day74](../../day074/README.md) | フィーチャーフラグとカナリア: flagd（profile `flags`・`flags/flags.json`）と OpenFeature の口（`api/flags.go` の `flags.boolean`。判定の理由つき）、`X-Instance`・`X-Version`（`APP_VERSION`・`API2_VERSION`）、lb の `LB_CONF` と `lb/canary-weight.conf`・`canary-split.conf`、実験用の `LAB_FAIL_RATE`、フラグの棚卸し `tools/flags-audit.py` | `day74` |
| [day75](../../day075/README.md) | 開発の環境 `.devcontainer/devcontainer.json`（Go 1.27・compose の `sns_default` に入る）。`api/main.go` が social に DB のプールを渡し忘れていたのを直した（day74 で入り、起動の直後に落ちていた） | `day75` |
| [day76](../../day076/README.md) | web の実行の段を distroless（`nodejs24-debian13:nonroot`）に。BFF からだと Go に証明させる `BFF_AUTH`（`api/bffauth.go`・`web/src/lib/api/go-fetch.ts`、既定は空）、mTLS の口 `:8443`、lb の実験用の `mtls-stream.conf`・`mtls-reencrypt.conf`。web に `undici` | `day76` |
| [day78](../../day078/README.md) | GA4 のタグ: `GA_ID` を付けた時だけ gtag.js を出す（`web/src/components/analytics.tsx`、`app/layout.tsx` の `<Suspense>`）、CSP に Google の読み込み元と送り先を足す（`web/src/proxy.ts`）、compose の `GA_ID` | `day78` |
| [day81](../../day081/README.md) | 投稿の `Idempotency-Key`（`db/migrations/024_post_requests.sql`、`core/post` の `CreateOnce`、`adapter/pg/post.go`）、最初の鍵をページで描く・送り直し・圏外の待ち・下書き（`web/src/components/forms.tsx` の `PostForm`）、いいねを `useOptimistic` に（`web/src/components/LikeButton.tsx`） | `day81` |
| [day85](../../day085/README.md) | アクセシビリティ: 見えるラベルとエラーの結び付き・`aria-disabled` と onSubmit の止め・常に置く `role="alert"`/`status`（`web/src/components/forms.tsx`）、いいね・知らせ・画像のリンクの名前（`LikeButton.tsx`・`notices.tsx`・`PostList.tsx`）、ホームの h1、本文へ飛ぶリンク、文中のリンクの下線・暗い表示の文字の色・狭い幅のナビの折り返し（`app/globals.css`・`app/layout.tsx`・`app/page.tsx`） | `day85` |
| [day87](../../day087/README.md) | PWA: manifest（`web/src/app/manifest.ts`）・Service Worker と圏外の頁とアイコン（`web/public/`。Dockerfile で写す）・登録とログアウトで写しを消す（`web/src/components/sw-register.tsx`） | `day87` |
| [day88](../../day088/README.md) | スマホのアプリ向け: native の client に逆ドメインの private-use スキームの戻り先を許す（`core/oauth` の `privateUseScheme`）、`/v2` 宛てのトークンを直接出す（compose の `OAUTH_RESOURCES`）、外向けの応答に `Cache-Control: no-store`（`main.go` の `noStore`）、名前の欄の自動の大文字化を止める（`web/src/components/forms.tsx`） | `day88` |
| [day89](../../day089/README.md) | API の構造: フォローの承認の決まりを `core/relation` に集め、相手の行を `FOR SHARE` で押さえて決める（`adapter/pg/follow.go`。公開アカウントに承認待ちが残るのを直した）、API キーの SQL の決まりを本物の DB で見るテスト（account の `adapter/pg/pg_test.go`）、middleware の順番を型で表す `authed`（`auth.go`・`limits.go`・`main.go` の `validator`） | `day89` |

day25・day26 の時は `day025/`・`day026/` に置いていた（タグの時点ではそこにある）。
