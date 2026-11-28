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

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 予想 | 結果 |
|---|---|---|
| 仕様 2026-07-28 の認可の変化 | 2025-11-25 から小さい | 小さい。DCR が非推奨、`iss` の照合、DCR の `application_type` 必須、クライアントの情報を AS ごとに持つ（ステップ1） |
| SDK でまかなえる範囲 | RS 側だけ。AS は Go 300〜400 行＋同意の画面 100 行 | RS 側とクライアント側はある。AS はない（ステップ1）。行数はステップ2 |
| `/v2` の呼び方 | トークン交換 | 仕様は渡すのを禁じるだけで、取り方は決めていない（ステップ1）。RFC 8693 で作る |
| Claude Code の登録の方式 | DCR | ステップ4 |
