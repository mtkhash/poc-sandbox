# SNS（主軸の構成のアプリ）

ルートの README の「主軸の構成」で組むアプリ。フォロー・鍵アカウント・いいね・タイムラインのある SNS。day25 で作り、以後の day はこのコードを直接育てる（day ごとに複製しない）。

```
ブラウザ ──Cookie（sid）──▶ nginx（edge）──▶ Next.js の BFF（web）──Bearer JWT──▶ Go の API（api）/     ──▶ PostgreSQL（db）
外のスクリプト ─────────────── Bearer sns_…（API キー）─────────────────────▶ Go の API（api）/v2・/v1
                                                                            Go ──SMTP──▶ Mailpit（mailpit）
```

## 動かす

```sh
docker compose --profile web up -d --build   # db・api・web
# トレースも見る時（lgtm 約 714 MiB）
OTEL_EXPORTER_OTLP_ENDPOINT=http://lgtm:4318 docker compose --profile web --profile trace up -d --build
# api を2台にして Redis と lb（nginx、8103）を挟む時（day34）。RATE_REDIS_URL=redis://redis:6379 で回数のバケツを Redis に
docker compose --profile lb up -d --build
products/sns/check-generated.sh              # 仕様から Go・TS・v2.yaml を生成し直し、差がないか
products/sns/check-compat.sh                 # 外向けの v1・v2 が、main から互換を壊していないか（oasdiff）
(cd products/sns/api && go test ./...)       # core のテスト（偽物の表）・依存の向きの検査。TEST_DATABASE_URL=postgres://app:app@127.0.0.1:5436/sns を付けると adapter/pg の本物の DB のテストも流れる（day35）
```

- ポート（どれも `127.0.0.1`）: edge（nginx → Next.js）8100・Go 8101（profile lb では 2台目 8102、lb 8103）・Redis 6379（lb）・PostgreSQL 5436・Mailpit 8025・Grafana 3000・OTLP 4318・Tempo 3200
- web（Next.js）はホストに出さず、edge からだけ受ける。edge が `X-Forwarded-For` を接続の相手の IP で上書きし、BFF が合言葉（`PROXY_SECRET`）付きで Go に伝える（day31。ログインの回数を IP ごとに数えるため）
- DB のボリュームが day35 以前のものなら、`db/migrations/009_module_roles.sql`（モジュールごとの DB のロール。day36）を手で流すか `down -v` で作り直す。流さないと API が `sns_account` で繋げず起動しない（compose の `DATABASE_URL_ACCOUNT`・`DATABASE_URL_SOCIAL` を空にすれば、従来どおり `DATABASE_URL` の superuser 1つで動く）
- メール（パスワードのリセット・メールの確認）は Mailpit が受けるだけで、外には送らない。http://127.0.0.1:8025 で見る。DB のボリュームが古ければ、足りない `db/migrations/006〜008` を手で流すか `down -v` で作り直す
- ログインの回数の上限・漏えい済みのパスワードの照らし先は、Compose の `LOGIN_*`・`PWNED_PASSWORDS_URL`（`off` で照らさない）
- Next.js を開発サーバーで動かす時は `cd web && npm run dev`（同じ 8100）
- 2 段階認証・パスキー（day38）: `TOTP_KEY`（16 進 64 文字。TOTP の秘密を暗号化する鍵）と `WEBAUTHN_RP_ID`・`WEBAUTHN_ORIGINS`（画面のオリジン）を Compose が既定の手元の値で渡す。空にすると、その機能の API は 404 で、ほかは今までどおり。DB のボリュームが day37 以前のものなら、`db/migrations/010_mfa.sql`・`011_passkeys.sql` を手で流すか `down -v` で作り直す
- 実験用の口（`LAB_*`・`/lab/timeline`）は環境変数を付けた時だけ開く。値は [compose.yaml](compose.yaml) のコメント
- 外向けのドキュメント: http://localhost:8101/docs/v2（v1・移行の案内 `/docs/v1-to-v2`、仕様は `/v2/openapi.yaml`）。API キーは画面の設定で発行する
- 外向けの回数の制限・応答の確かめ・v1 の終わりの日は、Compose の `V1_*`・`CHECK_RESPONSES`
- Google でのログイン（day29）: Google Cloud で OAuth のクライアント（ウェブ アプリケーション、戻り先 `http://localhost:8100/auth/google/callback`）を作り、`products/sns/.env` に `GOOGLE_CLIENT_ID`・`GOOGLE_CLIENT_SECRET` を置く（コミットしない）。なければ「Google でログイン」は使えない。DB のボリュームが day28 以前のものなら、`db/migrations/005_identities.sql` を手で流すか `down -v` で作り直す
- Claude API（day28）: キーを `products/sns/.env` に `ANTHROPIC_API_KEY=...` で置く（コミットしない）。なければ AI の機能は 503、投稿は判定せずに載せる。モデル・持ち時間は Compose の `AI_*`
- [tools/trace.mjs](tools/trace.mjs): Tempo のトレースを木の形で出す（`node tools/trace.mjs '{name="GET /timeline"}'`）

## 中身

| 場所 | 中身 |
|---|---|
| [openapi.yaml](openapi.yaml) | 約束。Go（[api/oapi/](api/oapi/)）と TS（[web/src/lib/api/schema.d.ts](web/src/lib/api/schema.d.ts)）をここから生成する |
| [api/](api/) | Go の API。モジュールに分かれる（day36）: `internal/account`（誰か: 登録・ログイン・Google・API キー・リセット・メールの確認）と `internal/social`（何を見せるか: プロフィール・フォロー・投稿・AI）。それぞれの中身は `<module>/internal/{core,adapter}` にあり、別のモジュールと package main からはコンパイラが止める。core は決まり・口〔インターフェース〕・偽物の表のテスト（HTTP・SQL・SMTP・oapi を import しない）、adapter は口を満たす外側（`httpapi`・`pg`・`google`・`password`・`claude`）。共有は `internal/shared`（caller・httpenv・fake）と、モジュールに属さない外の相手の `internal/adapter`（`smtp`・`hibp`・`nextjs`）。`main.go`・`wire.go` が組み立て、認証のミドルウェア（`auth.go`）・回数の制限・計装・外向けの入口と版・ドキュメントは package main に残る。依存の向きは `internal/archtest` が検査する |
| [edge/](edge/) | いちばん外側の nginx の設定（day31） |
| [api/oapi/v1.yaml](api/oapi/v1.yaml)・[v2.yaml](api/oapi/v2.yaml) | 外向けの仕様。v1 は凍結（手でも形を変えない）、v2 は openapi.yaml の `x-public` の操作から [redocly/public.js](redocly/public.js) で作る |
| [mcp/](mcp/) | MCP サーバー（Go、別モジュール。day37）。`/v2` を API キーで呼ぶだけの読み取りの道具6つ。stdio（`SNS_API_KEY=sns_… go run ./mcp`）か、`-http 127.0.0.1:8104` で Streamable HTTP（キーは Bearer で毎回受ける）。`-write` で書く道具（`create_post`・`approve_follow_request`。day37 ステップ6の実験用）も出す |
| [web/](web/) | Next.js の BFF。画面・ログインの状態（BFF の表）・作り置き・エラーの言葉・Google との往復（`lib/oidc.ts`・`app/auth/google/`） |
| [db/migrations/](db/migrations/) | 表と、モジュールごとのロール（009）。初回の起動で番号順に流れる（作り直す時は `down -v`） |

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

day25・day26 の時は `day025/`・`day026/` に置いていた（タグの時点ではそこにある）。
