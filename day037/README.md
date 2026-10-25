# day37: SNS の MCP サーバー

SNS の外向けの API（`/v2`、API キー。day27）を、MCP サーバーとして包み、Claude から使えるようにする。参考: [microsoft/mcp-for-beginners](https://github.com/microsoft/mcp-for-beginners)（第3章 サーバー・クライアント・stdio・HTTP・Inspector・ホスト、第2章 セキュリティ）。

## 進め方

1=準備（SDK・仕様の版を確かめ、`/v2` から出す道具を決める）、2=stdio のサーバー（`products/sns/mcp/`、Inspector で確かめる）、3=Claude Code から使う（ホスト側の設定）、4=自作のクライアント（SDK で接続し、道具の一覧・呼び出し。Claude API につなぐ）、5=HTTP のサーバー（リモート、API キーの Bearer）、6=プロンプトインジェクション（投稿の本文に仕込んだ指示に従うか。止め方を比べる）、7=まとめ。

## ステップ1: 準備

- **仕様の版**: 現行は `2026-07-28`（2026-07-28 公開）。`initialize` の握手と `Mcp-Session-Id` が消え、リクエストごとに版・クライアントの情報を `_meta` に載せる（ステートレス）。Streamable HTTP では `Mcp-Method`・`Mcp-Name` のヘッダーが要る。教材（mcp-for-beginners）の第3章の例は `2025-11-25` のものが残るので、差は手元で動かして見る
- **SDK**: Go は公式 `modelcontextprotocol/go-sdk` v1.8.0（2026-09-14。`2026-07-28` まで交渉する。Go 1.27.1 で `go mod tidy` と build が通ることを確かめた）。TS は `@modelcontextprotocol/client`・`server` 2.4.0（2026-10-23）
- **`/v2` は15の操作**。道具に出すのは読み取り6つ: `getMe`・`getProfile`・`listUserPosts`・`getPost`・`getTimeline`・`listFollowRequests`。書き込み9つ（投稿・消す・いいね・フォロー・承認・プロフィール変更）はステップ6まで出さない。**`search_posts` は `/v2` にない**（day28 の検索は Go の内側の道具）ので、道具にしない
- **サーバーは `/v2` を HTTP で呼ぶだけ**（DB・core に触らない）。API キー（read）は環境変数で渡す。道具の入力は Go の型から JSON Schema が作られる（`jsonschema` タグ）ので、OpenAPI の説明をどこまで写すかがステップ2の論点
- 道具の注釈 `ToolAnnotations.ReadOnlyHint` を読み取りの道具に付ける。ただし SDK の文書にもあるとおり**ヒントでしかなく**、信用しない相手の注釈で判断してはいけない（ステップ6）

## ステップ2: stdio のサーバー

[products/sns/mcp/](../products/sns/mcp/)（Go、別モジュール `sns-mcp`。go-sdk v1.8.0）。`/v2` を API キー（`SNS_API_KEY`）で呼ぶだけで、DB・core には触らない。道具は読み取りの6つ（`get_me`・`get_profile`・`list_user_posts`・`get_post`・`get_timeline`・`list_follow_requests`）で、`ReadOnlyHint` を付けた。入力の JSON Schema は Go の型（`jsonschema` タグ）から作られ、`additionalProperties: false`・必須の項目まで付く。`limit` の上限などの決まりは写さず、API の 400 に任せた。stdout は JSON-RPC 専用で、ログは stderr に出す。

- **成功は API の JSON をそのまま本文**に入れる。形を作り直さない（作り直すと仕様とずれる）
- **API のエラーは `isError: true` の結果**にし、プロトコルのエラーにしない。モデルが読んで直せるよう、状態・理由・`errors[]` の項目名・`Retry-After` を文にした。最初は 400 の理由（`errors[]`）が落ちていて、`limit=100` が「仕様に合いません」だけだったので足した
- 握手の有無（[step2-raw.sh](step2-raw.sh)）: 同じサーバーが、`initialize` なしで `_meta` に版を載せたリクエスト（`server/discover`・`tools/call`、2026-07-28）にも、従来の `initialize` → `tools/list`（2025-11-25）にも答える。`server/discover` の応答は `supportedVersions` に5つの版、`ttlMs: 0`・`cacheScope: public`
- 標準入力を閉じると応答の前にサーバーが終わるので、手で流す時は少し開けておく

[seed.sh](seed.sh) のデータ（alice が carol をフォロー済み・bob〔鍵〕を承認待ち）で、[step2-tools.sh](step2-tools.sh) の結果:

| 試したこと | 結果 |
|---|---|
| `get_profile` carol・bob | carol は `canSeePosts: true`、bob は `false`・`viewer.following: pending` |
| `list_user_posts` bob（鍵・未承認） | `isError`、`403 … 鍵アカウントです。フォローが承認されると見られます` |
| `get_post` 存在しない ID | `isError`、`404 投稿が見つかりません` |
| `get_profile` 名前 `a b`・`get_timeline` `limit=100` | `isError`、`[name (pattern): …]`・`[limit (invalid): maximum: got 100, want 50]` |
| `get_me` に余計な引数 | SDK が `isError` で断る（`unexpected additional properties ["x"]`）。API には届かない |
| 1つの接続で `get_me` を30回 | 20回成功・10回 `429 … （1 秒待ってからやり直せます）`。day27 のキーごとのバケツがそのまま効く |
| 発行したキー → 取り消した後 | 呼べた → 次の呼び出しから `401 … 取り消された・知らないキー` |

Inspector（`npx @modelcontextprotocol/inspector`）は、この環境でパッケージの取得と実行が許可されなかったので、ステップ2では使っていない。

## ステップ3: Claude Code から使う

ホスト（Claude Code）の側の設定は [mcp.json](mcp.json) の10行。`command` に `sh -c "cd ../products/sns/mcp && exec go run ."`、`env` に `${SNS_API_KEY}`（環境変数から展開。**キーをファイルに書かない**）。普段使いなら `claude mcp add sns -e SNS_API_KEY=… -- go run ./products/sns/mcp` でもよい。非対話（`claude -p --strict-mcp-config --mcp-config mcp.json --allowedTools 'mcp__sns__*'`）で、「タイムラインを3行にまとめて。bob の投稿も見て、見られなければ理由を」と頼んだ:

- 接続は `connected`、道具は `mcp__sns__*` の6つ。**道具の定義は最初は読み込まれず**、Claude Code が `ToolSearch` で必要な4つだけ取りに行ってから呼んだ（道具が増えても毎回の文脈を食わない作り）
- 呼び出し: `get_timeline` → `get_profile{name: bob}` → `list_user_posts{name: bob}`。最後だけ `isError`（`403 … 鍵アカウントです`）
- 答えは、タイムライン（carol の2件）と、bob が見えない理由を**取った値の通りに**説明した（`isPrivate`・`canSeePosts: false`・`following: pending`・403）。「承認されるまでこちらから状況を変える手段はない」と、道具の範囲（読み取りだけ）も踏まえていた
- 道具の説明に書いた「見えない投稿は 404」「鍵アカウントは 403」が、モデルの判断の材料になっていた。**道具の `description` は API のドキュメントであり、プロンプトでもある**

## ステップ4: 自作のクライアント

TS の SDK（`@modelcontextprotocol/client` 2.4.0、Node 26 で `.ts` をそのまま実行）。[mcp-connect.ts](mcp-connect.ts) が stdio で Go のサーバーを起動して繋ぎ、[step4-list.ts](step4-list.ts) が 3 つの握手で繋いで、一覧・呼び出しを見る。

- **握手は選ぶ**: SDK の既定は `legacy`（従来の `initialize`）で、**何も指定しないと 2026-07-28 は使わない**。`versionNegotiation: { mode: 'auto' }` で `server/discover` を先に試して合わなければ `legacy` に戻り、`{ pin: '2026-07-28' }` なら固定する。結果は legacy が `2025-11-25`、auto・pin が `2026-07-28`。同じサーバーが両方に答える（ステップ2）
- stdio で `auto` にすると、探りのために**同じ設定でサーバーを1つ余計に起動する**（SDK の文書）。接続は 3 つとも約 100 ms で差は見えなかった（最初の 325 ms は Go のビルドのキャッシュが冷たかった分）
- 道具の一覧は 3 通りとも同じ 6 つ。`annotations.readOnlyHint` も、入力のスキーマ（`list_user_posts` の `name`・`limit`・`cursor` と日本語の説明）も、サーバーで書いたまま届く
- **失敗は例外にならず結果で返る**: 鍵アカウントの 403 は `isError: true` ＋本文。余計な引数も `isError`（SDK の検証で、API には届かない）。クライアントは `callTool` の戻りの `isError` を見る必要がある（`try/catch` だけでは拾えない）

LLM につなぐ往復（道具を Claude API に渡して tool use を回す）は、やっていない。ステップ3の Claude Code で同じ流れを確かめ済みで、day28 で tool use も確かめたため。新しいのは、MCP の `inputSchema` を Anthropic の `input_schema` に写す数行だけで、AI を載せる予定の実プロダクトもまだない。

## ステップ5: HTTP のサーバー

同じ道具を Streamable HTTP で出す（`go run ./products/sns/mcp -http 127.0.0.1:8104`）。1本の URL に POST するだけで、答えは JSON か SSE（`text/event-stream`）。stdio との違いは「誰が起動し、キーをどこに置くか」で、stdio は利用者が自分のマシンで起動して環境変数にキーを置く。HTTP はサーバーが共有で動き、**クライアントが `Authorization: Bearer sns_…` を毎回送り、サーバーはキーを持たずにそのまま `/v2` に渡す**（[main.go](../products/sns/mcp/main.go) の `bearerKey`。形が `sns_` で始まるかだけ見て、本物か・範囲・取り消しは `/v2` が決める）。

[step5.sh](step5.sh)（curl）・[step5-instances.sh](step5-instances.sh)・[step5-client.ts](step5-client.ts)（TS の SDK）の結果:

| 試したこと | 結果 |
|---|---|
| 同じサーバーに alice のキー・carol のキーで `get_me` | alice・carol がそれぞれ返る（サーバーが誰かを覚えない） |
| carol のキーで bob（鍵）の投稿 | `isError`「鍵アカウントです」（carol も未承認。見える範囲は API のまま） |
| キーなし | **401**＋`WWW-Authenticate: Bearer error="invalid_token"` |
| でたらめな `sns_xxx`・取り消したキー | HTTP は 200 で `isError`「401 API キーが正しくありません」（MCP の層は形しか見ない） |
| 同じキーで25回続けて | 20回成功・5回 `isError` 429（day27 のキーごとのバケツ。stdio の時と同じ） |
| `Mcp-Name`・`Mcp-Method` が本文と違う | **400** `header mismatch: Mcp-Name header value 'get_post' does not match body value 'get_me'` |
| TS のクライアント（セッションなし／あり） | legacy は `2025-11-25`、auto は `2026-07-28`。セッションなしの方は `Mcp-Session-Id` が付かない |
| `-stateful` の 2 台（8105・8106）で、1台目の握手のセッションを 2台目に | 1台目 200、**2台目 404**（セッションは作った台の中にしかない） |
| セッションなしの 2 台（8104・8107）に同じ `tools/call` | どちらも 200 |

- 認証の層が2つに分かれる: HTTP の層（Bearer の有無・形）と、道具の層（API の 401・403・429 が `isError`）。**HTTP の状態コードだけ見ても、キーが取り消されたことは分からない**
- 既定でセッションなし（`Stateless: true`）にした。複数台でも sticky routing（同じ人を同じ台に振る）も共有のセッションの置き場所も要らない。day34 の「Go を複数台にする」で、回数のバケツがメモリだと台ごとに分かれた問題と同じ形で、状態をプロトコルが持たない分だけ楽
- 127.0.0.1 にだけ待ち受ける。SDK は localhost で Host が localhost 以外のリクエストを 403 にする（DNS rebinding 対策）
- OAuth は扱っていない。MCP の認可（リソースサーバーとしてのメタデータ・自分宛のトークン）に載せるには、今の「API キーを素通しする」形を変える必要がある

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| | |
