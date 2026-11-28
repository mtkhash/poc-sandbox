# day68: MCP の認可と残り

## ステータス

進行中

day37 の MCP サーバー（HTTP）は、利用者が貼った API キー（`sns_…`）を `/v2` にそのまま渡していた。SNS を OAuth の認可サーバー（AS）にし、MCP サーバーを「自分宛てのトークンだけ受け取るリソースサーバー（RS）」にする。あわせてリソース・プロンプト・MCP Apps と、OpenAPI から道具を自動で作る試しをする。

## 進め方

1=準備（仕様・SDK・決めること）、2=SNS に認可サーバー、3=MCP サーバーをリソースサーバーに（トークンの交換）、4=クライアントから通す（Go SDK・Claude Code）、5=リソース・プロンプト・MCP Apps、6=OpenAPI から道具を自動で作る（`/v2` で手書きと比べ、day14 にも当てる）、7=まとめ。

## ステップ1: 準備

**仕様 2026-07-28 の認可**（`basic/authorization`・changelog・security best practices）:

| 項目 | 決まり |
|---|---|
| PRM（RFC 9728） | RS は**必須**（`authorization_servers` を1つ以上）。401 の `WWW-Authenticate: resource_metadata=…` か well-known（`/.well-known/oauth-protected-resource/<パス>` → ルートの順）。クライアントは両方に対応する |
| AS のメタデータ | RFC 8414（`oauth-authorization-server`）→ OIDC（`openid-configuration`）の順。中の `issuer` が組み立てた URL と違えば使わない |
| クライアントの登録 | 事前の登録 → **CIMD**（`client_id_metadata_document_supported`）→ DCR（`registration_endpoint`）→ 利用者に聞く、の順。**DCR は 2026-07-28 で非推奨**（互換のため残る）。CIMD の `client_id` は https でパスのある URL で、文書に `client_id`・`client_name`・`redirect_uris`。AS は取ってきた文書の `client_id` が URL と完全に一致するか・`redirect_uri` が文書にあるかを確かめ、SSRF に気を付ける |
| PKCE | 必須。`code_challenge_methods_supported` が AS のメタデータに**なければ、クライアントは進めない** |
| `resource`（RFC 8707） | authorize と token の**両方**で必須。AS が対応していなくても送る。値は MCP サーバーの正規の URI（末尾の `/` なし） |
| 宛先 | RS は自分宛て（`aud`）の確認が必須。無効・期限切れは 401。**受け取ったトークンを下流に渡すのは禁止**。下流は「別の AS が出した別のトークン」で呼ぶが、取り方（RFC 8693 など）は決めていない |
| 範囲 | 401 の `scope` が最優先、なければ `scopes_supported` 全部。足りない時は 403 `insufficient_scope`（要る範囲を一度に全部）。クライアントは前の範囲との和でやり直す（数回まで） |
| 期限・`iss` | アクセストークンは短く、公開クライアントの refresh token は使うたびに替える。**2026-07-28 で `iss`（RFC 9207）**: AS は認可の応答に `iss` を付けるべき、付いていればクライアントは照らす（違えば `error` も表示しない） |

**go-sdk v1.8.0 にあるもの**: RS 側は `auth.RequireBearerToken`（Bearer を取り出し、確かめる関数を呼び、範囲・期限を見る。401・403 に `resource_metadata`・`scope` を付ける）と `ProtectedResourceMetadataHandler`（PRM の JSON、CORS は `*`）。クライアント側は `auth.AuthorizationCodeHandler`（401 → PRM → AS のメタデータ → CIMD か DCR → PKCE → token、`iss` の照合）。`oauthex.ExchangeToken`（RFC 8693）は企業の IdP 向け（SEP-990、ID-JAG）の形に寄っていて、下流のトークンの交換にはそのまま使えない。**AS はない**。

**Claude Code 2.1.312**: `claude mcp login <名前>`、事前の登録用に `--client-id`・`--client-secret`・`--callback-port`。CIMD・DCR のどちらで来るかはステップ4で見る。

**SNS の今の JWT は HS256**（`JWT_SECRET` の共有の秘密。[api/auth.go](https://github.com/mtkhash/poc-sandbox/blob/day68/products/sns/api/auth.go)）。同じ秘密を MCP サーバーに渡すと、MCP サーバーが誰のトークンでも作れてしまう。そこで MCP 用は別の非対称の鍵（ES256）で署名し、公開鍵を JWKS で出す。`/v2` の仕様（`securitySchemes`）は `bearerJWT`・`apiKey` の2つ。

## ステップ2: SNS に認可サーバー

SNS を OAuth の AS にした。窓口は、外向けの4つ（メタデータ・JWKS・`/oauth/token`・`/oauth/register`）が Go の手書きのルートで、edge は `location =` でこの4つのパスだけを Go に回す。RFC 6749・7591・8414 の応答の形は決まっていて、仕様の検証を通すと problem+json の 400 になるため、手書きにした。同意の画面 `/oauth/authorize` は BFF に置いた（ログインの Cookie があるのは BFF）。BFF が呼ぶ内側の2つ（`POST /oauth/requests` で頼みを確かめ、`POST /oauth/grants` で許可・拒否を伝える。bearerJWT）は `openapi.yaml` に載せた。**確かめて code を作るのは Go** で、BFF は画面を出すだけ。

- **鍵**: アクセストークンは ES256 の別の鍵（`OAUTH_SIGNING_KEY`）で署名する。`JWT_SECRET`（HS256）とは分け、公開鍵を JWKS で出す。header は `typ: at+jwt`（RFC 9068）、`kid` は RFC 7638 の指紋。鍵が空なら窓口は 404
- **表**（`023_oauth.sql`）: code と refresh は SHA-256 だけを置く。code を1回だけ使えるようにするのは `UPDATE … WHERE used_at IS NULL`。refresh は系列（`family_id`）で持ち、使い済みや止めた行が来たら系列ごと止める
- **ログインの後に戻す**: proxy が戻り先を Cookie `oauth_return`（10分）に預け、ログインの4通り（パスワード・2段目・パスキー・Google）の後に、値が `/oauth/authorize?` で始まる時だけ戻す
- **CIMD の SSRF**: つなぐ直前の IP を `net.Dialer.Control` で見て、loopback・private・link-local・100.64/10 を断る（DNS rebinding も防ぐ）。リダイレクトは追わず、3 秒・5KB まで、5分覚える。手元で試す時だけ `LAB_OAUTH_CIMD_LOCAL=1` で http と内側のアドレスを許す
- **戻り先**: 完全に一致するものだけ通す。127.0.0.1・[::1] はポートだけ違ってもよい（RFC 8252。ネイティブのアプリは空いているポートで待つため）

アクセストークンの claims（[step2.sh](step2.sh)）: `{"scope":"read","client_id":"dcr_…","iss":"http://localhost:8100","sub":"<alice の ID>","aud":["http://127.0.0.1:8104"],"exp":…,"iat":…,"jti":…}`。exp − iat は 600 秒で、refresh token も付く。

| 試したこと | 結果 |
|---|---|
| 未ログインで authorize（[step2-consent.mjs](step2-consent.mjs)、Playwright） | 307 `/login`。ログインの後に同意の画面へ戻る |
| 同意の画面で許可・拒否 | 戻り先に `code`・`state`・`iss`。拒否は `error=access_denied` |
| 登録と違う戻り先 | **画面に残り、戻り先へ移動しない**（「redirect_uri がクライアントの登録にありません」） |
| `resource` が違う・ない／scope が不正／PKCE なし・`plain` | 戻り先へ `invalid_target`／`invalid_scope`／`invalid_request` |
| code を2回目 | 400 `invalid_grant`。1回目で受け取った refresh も系列ごと止まる |
| verifier が違う → 同じ code を正しい verifier で | どちらも 400 `invalid_grant`（verifier が違った時点で code は使った扱い） |
| token の `resource` が authorize と違う | 400 `invalid_target` |
| refresh R1 → R2 → R1 をもう一度 → R2 | 200 → 400 → **400**（盗まれた疑いとして系列ごと止める） |
| refresh で scope を read → read write | 400 `invalid_scope`（狭めるのだけ許す） |
| DCR: `application_type` なし／戻り先が `http://evil.example` | 400 `invalid_client_metadata`／`invalid_redirect_uri` |
| edge から内側の `/oauth/requests` | 404（Next.js に届き、Go には届かない） |

CIMD（[step2-cimd.sh](step2-cimd.sh)、文書はホストの Python で出した）: 既定では、http の URL・`https://localhost`・`127.0.0.1`・`169.254.169.254`・パスのない URL を、どれも**戻り先へ戻さずに 400** で断った。`LAB_OAUTH_CIMD_LOCAL=1` の時は、正しい文書なら同意の画面に「CIMD の試し」と出て、token まで通った（`client_id` は文書の URL）。文書の `client_id` が URL と違うもの・6KB・302・404・文書にない戻り先は断った。

**行数は予想の約3倍**: Go の手書きは約 1015 行（core 469・httpapi 191・CIMD 111・署名 101・pg 95・組み立て 48）で、予想は 350 行。テストは別に 302 行。BFF は約 96 行、SQL は 45 行で予想どおり。予想では「正しい流れ」しか数えていなかった。行の多くは、失敗をどの形で返すかの枝分かれと、CIMD の取得の守りが占めた。失敗の返し方は3通りある。戻り先へ返す、戻さずに画面に出す、token の窓口の JSON で返す。

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 予想 | 結果 |
|---|---|---|
| 仕様 2026-07-28 の認可の変化 | 2025-11-25 から小さい | 小さい。DCR が非推奨、`iss` の照合、DCR の `application_type` 必須、クライアントの情報を AS ごとに持つ（ステップ1） |
| SDK でまかなえる範囲 | RS 側だけ。AS は Go 300〜400 行＋同意の画面 100 行 | RS 側とクライアント側はある。AS はない（ステップ1）。AS は Go 約 1015 行（失敗の返し方と CIMD の守り）＋BFF 約 96 行（ステップ2） |
| `/v2` の呼び方 | トークン交換 | 仕様は渡すのを禁じるだけで、取り方は決めていない（ステップ1）。RFC 8693 で作る |
| Claude Code の登録の方式 | DCR | ステップ4 |
