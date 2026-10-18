# day23: 認証・認可（day14 の Go の掲示板 API に、セッション・JWT・GitHub のログインと持ち主の確認を入れる）

day14 の掲示板 API は誰でも他人の投稿を直せ、`authorName` も好きに名乗れた。自前の API に「誰か」を確かめる仕組み（認証）と、「その人が何をしてよいか」を決める仕組み（認可）を入れ、ログインの印の2つの方式（セッションの Cookie と JWT）を比べる。主軸の構成（Go の API ＋ Next.js の BFF）の、Go の側。Next.js とつなぐのは別の day。

## ステータス

進行中（2026-10-18〜）

## 位置づけ

- Go 1.27 の API（8095）→ PostgreSQL 18（5435）。Docker Compose で手元だけ（`127.0.0.1`）。day14 を複製して変えた
- 仕様が先（day14 と同じ）。[openapi.yaml](openapi.yaml) の `securitySchemes` に `sessionCookie`（Cookie の `sid`）と `bearerJWT` を書き、書き込みと `/me` の `security` にどちらかを要る、とした。読み取りは誰でも

## 進め方

1=準備とセッション、2=JWT とリフレッシュトークン、3=認可（持ち主・管理者）、4=仕様の `security` とテスト・Postman、5=GitHub の OAuth、6=まとめ

## ステップ1: 準備とセッション

```sh
docker compose up -d --build
curl -X POST localhost:8095/users -H 'content-type: application/json' -d '{"name":"alice","password":"alice-password-1"}'
curl -i -X POST localhost:8095/sessions -H 'content-type: application/json' -d '{"name":"alice","password":"alice-password-1"}'
```

**DB（[db/migrations/001_init.sql](db/migrations/001_init.sql)）**: `users`（bcrypt のハッシュ・`role`）、`sessions`、`refresh_tokens` を足し、投稿とコメントの `author_name` を `author_id`（`users` を指す）に替えた。名前は応答の時に `users` から引く。

**作り（[api/auth.go](api/auth.go)・[api/main.go](api/main.go)）**: 外側から `identify`（Cookie か `Authorization` から「誰か」を調べてリクエストに付けるだけ。止めない）→ 検証のミドルウェア（kin-openapi が操作の `security` を見て、`AuthenticationFunc` で止める）→ 生成したルーティング。**oapi-codegen は `security` を見ても認証のコードを何も生成しなかった**（作ったのは `Set-Cookie` を返すヘッダーの型だけ）ので、仕様と認証は `AuthenticationFunc` でつなぐ。ハンドラーでも「誰か」が付いているかをもう一度見る（仕様の `security` を書き忘れた操作を素通りさせない）。

| 試したこと | 結果 |
|---|---|
| 登録・同じ名前 | 201・409。DB には `$2a$10$`（bcrypt・コスト10） |
| ログインせずに投稿 | 401。`WWW-Authenticate: Bearer realm="day23-board"` |
| 違うパスワード | 401（「名前かパスワードが違います」。どちらが違うかは言わない） |
| ログイン | 204。`Set-Cookie: sid=<43文字>; Path=/; Max-Age=604800; HttpOnly; Secure; SameSite=Lax` |
| Cookie を付けて投稿 | 201。`authorId`・`authorName` はログインした自分 |
| `authorName` を送って名乗る（day14 ではできた） | 400（`property "authorName" is unsupported`） |
| ログアウト → 同じ Cookie | 204（`Max-Age=0` で消す）→ 401。DB の行を消すので、Cookie を手元に残していても使えない |
| Cookie ＋ `Origin: http://evil.example` で書き込み | 403（Origin なし・同じオリジンは 201。読み取りは 200） |

**DB に置くもの**: Cookie の値（32バイトのランダムな値）ではなく、その SHA-256 だけ。DB が漏れても、そのまま Cookie として使える値は出ない。元が十分に長いランダムな値なので、bcrypt のような遅いハッシュは要らない。

**ログインの時間で、登録されている名前が分かる**:

| | 中央値（20回） |
|---|---|
| いない名前（ダミーのハッシュで bcrypt を1回まわす） | 65.7ms |
| いる名前・違うパスワード | 65.6ms |
| 正しい | 66.3ms |
| いない名前（ダミーを外して測った） | **1.5ms** |

ダミーがないと、いない名前は bcrypt をまわさずに返るので、時間だけでどの名前が登録されているかが分かる。メッセージを言い分けないだけでは足りない。

**パスワードの長さ**: 仕様の `maxLength: 64` は文字の数。絵文字20文字は通るが 80 バイトで、bcrypt の上限（72バイト）を超えて Go の `bcrypt` が `ErrPasswordTooLong` を返したので、400（「UTF-8 で72バイト以内にしてください」）にした。18文字（72バイト）は登録できた。名前は `^[A-Za-z0-9_-]+$` で、全角の `ａlice` のような見た目の似た名前を止める。
