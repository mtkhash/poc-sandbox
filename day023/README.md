# day23: 認証・認可（day14 の Go の掲示板 API に、セッション・JWT・GitHub のログインと持ち主の確認を入れる）

day14 の掲示板 API は誰でも他人の投稿を直せ、`authorName` も好きに名乗れた。自前の API に「誰か」を確かめる仕組み（認証）と、「その人が何をしてよいか」を決める仕組み（認可）を入れ、ログインの印の2つの方式（セッションの Cookie と JWT）を比べる。主軸の構成（Go の API ＋ Next.js の BFF）の、Go の側。Next.js とつなぐのは別の day。

## ステータス

完了（2026-10-18）

## 位置づけ

- Go 1.27 の API（8095）→ PostgreSQL 18（5435）。Docker Compose で手元だけ（`127.0.0.1`）。day14 を複製して変えた
- 仕様が先（day14 と同じ）。[openapi.yaml](openapi.yaml) の `securitySchemes` に `sessionCookie`（Cookie の `sid`）と `bearerJWT` を書いた。既定（ルートの `security`）はどちらかでのログインが要り、読み取り・登録・ログインにだけ `security: []` を書いて開けた（ステップ4で、既定で開ける形から変えた）

## 進め方

1=準備とセッション、2=JWT とリフレッシュトークン、3=認可（持ち主・管理者）、4=仕様の `security` とテスト、5=GitHub の OAuth、6=まとめ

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

## ステップ2: JWT とリフレッシュトークン

`POST /tokens` で、アクセストークン（JWT・HS256・5分）とリフレッシュトークン（32バイトのランダムな値・7日）を受け取る。DB に置くのはリフレッシュトークンの SHA-256 だけで、**アクセストークンはどこにも保存しない**（署名を確かめるだけ）。

**中身は誰でも読める**: アクセストークンは285文字の「ヘッダー.中身.署名」。前の2つは base64 を戻すだけで `{"alg":"HS256","typ":"JWT"}` と `{"name":"alice","role":"member","iss":"day23-board","sub":"<id>","aud":["day23-board"],"exp":…,"iat":…}` が読める。暗号化ではなく、改ざんを見つけるための署名（HMAC-SHA256・32バイト）だけ。秘密を入れてはいけない。

| 送ったトークン | 結果 |
|---|---|
| 役割を `admin` に書き換え（署名はそのまま） | 401（`signature is invalid`） |
| `alg: none`（署名なし） | 401（`signing method none is invalid`。`WithValidMethods` で HS256 だけにした） |
| 違う鍵で署名 | 401 |
| 中身の1文字だけ変える | 401（JSON として読めない） |
| **正しい鍵で署名した `admin`（鍵が漏れた場合）** | **通った**。bob の投稿を消せた（本物の member のトークンでは 403） |

鍵が漏れると、DB に何も書かずに誰にでも・管理者にでもなれる。HS256 は署名と確認に同じ鍵を使うので、確かめる側（ほかのサービス）にも鍵を配ることになる。

**期限・リフレッシュ・ログアウト**（`ACCESS_TTL=10s docker compose up -d` で期限を10秒にして試した）:

| 試したこと | 結果 |
|---|---|
| 10秒後のアクセストークン | 401（`token is expired`） |
| リフレッシュ | 新しい組。古いリフレッシュトークンには `used_at` が付く（1回だけ使える） |
| **使い終わったリフレッシュトークンをもう一度**（盗んだ人が使った想定） | 401。同じ鎖（`family`）の全部を `revoked_at` にし、**本人の新しいリフレッシュトークンも 401**（盗まれたと分かった時点で、両方にもう一度ログインさせる） |
| そのとき本人の新しいアクセストークン | 200（期限内なので止められない） |

| ログアウトから | JWT（リフレッシュトークンを revoke）で投稿 | セッション（DB の行を消す）で投稿 |
|---|---|---|
| 0秒 | **201** | 401 |
| 5秒 | **201** | 401 |
| 11秒 | 401 | 401 |

JWT はログアウトしても、手元のアクセストークンで期限まで書き込めた。止めたいなら、期限を短くするか、使えなくしたトークンの一覧（DB や Redis）を毎回引く。後者はセッションと同じ「台帳を引く」に戻る。

**速さ**: `GET /posts?limit=1` を curl で500回ずつ送ると、印なし・セッション・JWT の中央値が 1.8〜2.6ms の幅で順番に入れ替わり、差が見えなかった（Docker の転送のばらつきの方が大きい）。「誰かを調べる」部分だけを Go のベンチマーク（[api/auth_bench_test.go](api/auth_bench_test.go)）で測ると:

| | 1回 | |
|---|---|---|
| JWT の確認（`parseAccessToken`） | **3.6µs**（46回のメモリ確保） | DB を見ない |
| セッションの検索（`sessionUser`） | **350µs** | ホストから Docker の DB へ1往復 |

約100倍の差だが、1リクエストの中ではどちらも小さい。送るヘッダーは Cookie 55バイト、`Authorization` 307バイト（毎回送る）。

## ステップ3: 認可（持ち主と管理者）

決まりは Go のハンドラー（[api/server.go](api/server.go) の `canModify`）に書いた。DB からは判断の材料（`posts.author_id`・`comments.author_id`・`users.role`）を読むだけ。API は DB の持ち主（`app`）として接続するので、DB の側では何も絞られない（day13 は判断を RLS に書き、`auth.uid()` で DB が絞った）。

| 操作 | 本人 | ほかの member | 管理者 |
|---|---|---|---|
| 投稿を直す | 200 | 403 | **403**（管理者でも他人の文章は書き換えない） |
| 投稿を消す | 204 | 403 | 204 |
| コメントを消す | 204 | 403（投稿の持ち主でも） | 204 |

- ない投稿は 404。他人のコメントを、別の投稿の URL で消そうとすると 404（`post_id` も条件に入れる。day14 と同じ）
- 他人の投稿は **403**。投稿は誰でも読めるので、404 にして「ある」ことを隠す意味がない。非公開のもの（下書きなど）なら、403 は「ある」と教えてしまうので 404 にする
- 管理者は、登録した後に DB で `role` を `admin` にした（管理者を作る手続きは API にない）

**管理者を外した時**（carol がセッションと JWT の両方でログインした後、DB で `role` を `member` に下げた）:

| carol の印 | bob の投稿を消す |
|---|---|
| セッション | **403**（リクエストのたびに `users` から役割を読む） |
| 下げる前に発行した JWT（中身は `"role":"admin"`） | **204**。期限（5分）まで管理者のまま |
| リフレッシュした後の JWT（`"role":"member"`） | 403（`rotateRefresh` が `users` から読み直す） |

ステップ2の「ログアウトしても期限まで止まらない」と同じことが、権限でも起きる。役割を JWT の中に入れると、外してから最大でアクセストークンの期限のあいだ、古い役割で操作できる。急いで外したい権限（管理者・停止した利用者）は、JWT の中の値を信じず、その都度 DB を見る。

## ステップ4: 仕様の `security` とテスト

**`security` の書き忘れ**: ステップ1〜3の仕様は「既定で開け（ルートの `security: []`）、書き込みにだけ `security` を書く」形だった。`deletePost` の `security` を消して試すと:

- 検証のミドルウェアは素通りし、ハンドラーの `mustPrincipal` でだけ止まった（401。`WWW-Authenticate` が付かないので、どこで止まったか見分けられる）
- Redocly の lint（`recommended` の `security-defined`）は**通った**。ルートの `security: []` で「書いてある」とみなされる。ルートのものも消すと、今度は読み取りの操作まで全部エラー

**既定で閉じる形に変えた**: ルートの `security` を `sessionCookie` か `bearerJWT`（ログインが要る）にし、誰でも呼べる8つ（読み取り3・登録・ログイン2・リフレッシュ・revoke）にだけ `security: []` を書いた。`listPosts` の `security: []` を消して試すと、一覧が **401**（閉じた側に倒れる）。書き忘れが「誰でも消せる」ではなく「誰も読めない」になり、すぐ気づける。lint も通る。

**テスト（[api/auth_test.go](api/auth_test.go)）**: day14 のテストは `authorName` を自由に送る前提で成り立たなくなったので消し、今日 curl で確かめたことをテストにした。`TEST_DATABASE_URL=postgres://app:app@127.0.0.1:5435/board go test ./...` で8つ通る（2.5秒）。

| テスト | 確かめること |
|---|---|
| `TestSecurityDefaultClosed`（DB なし） | 既定が閉じていて、開いているのは決めた8つだけ。`deletePost` の `security`（旧形）・`listPosts` の `security: []`（新形）を消すと落ちた |
| `TestSessionLoginLogout`・`TestCookieWriteFromOtherOrigin` | ステップ1 |
| `TestForgedJWT`・`TestRefreshReuseRevokesFamily` | ステップ2 |
| `TestAuthorization`・`TestDemotedAdmin` | ステップ3（下げる前の JWT が 204 のままなことも、期待する振る舞いとして書いた） |

**ドキュメント**: `npx @redocly/cli build-docs` の HTML では、ログインが要る7つの操作に「Authorizations」（`sessionCookie` か `bearerJWT`）の欄が出て、誰でも呼べる操作には出ない。

## ステップ5: GitHub の OAuth

day13 では Supabase Auth が中で行っていたことを、Go で書いた（[api/auth_github.go](api/auth_github.go)）。GitHub に OAuth App を登録し（戻り先 `http://localhost:8095/auth/github/callback`）、Client ID と秘密の値は `day023/.env`（git に入れない）から Compose が渡す。

| 手順 | 中身 |
|---|---|
| ① `GET /auth/github/start` | `state`（ログインのすり替えを防ぐ）と PKCE の `code_verifier` を作り、10分の Cookie `gh_oauth`（`Path=/auth/github; HttpOnly; Secure; SameSite=Lax`）に置いて、`github.com/login/oauth/authorize?client_id=…&state=…&code_challenge=<verifier の SHA-256>&code_challenge_method=S256&scope=` へ 302。`SameSite=Lax` は、github.com から戻る（別のサイトからの画面ごとの GET）時にも Cookie を付けるため |
| ② `GET /auth/github/callback?code=…&state=…` | `state` を Cookie と比べる |
| ③ code をトークンに | Go から GitHub へ `code`・`client_secret`・`code_verifier` を POST（ブラウザは秘密の値を見ない）。受け取ったのは `gho_` で始まるトークン、`scope` は空（公開の情報だけ） |
| ④ 誰か | そのトークンで `GET api.github.com/user` を呼び、数字の `id` と `login` を受け取る。GitHub は OIDC ではないので、ID トークンがなく API に聞くしかない。トークンはここで捨てる（day13 では `provider_token` としてブラウザまで届いていた） |
| ⑤ ひも付け | `users.github_id` で探し、いなければ作る（パスワードのハッシュはなし。名前は login、使われていれば `-gh` を付ける）。login は変えられるので数字の id で探す |
| ⑥ ログイン | ステップ1と同じセッション。`sid` を付け、`gh_oauth` を消して `/me` へ 302 |

**ブラウザで確かめた**（ユーザーの GitHub アカウント）: `/me` に `{"name":"mtkhash","role":"member",…}`。DB には `github_id` があり、`password_hash` は NULL。2回目は同意画面が出ずに戻り、利用者は1人のまま・セッションが2つになった。

| curl で試した失敗 | 結果 |
|---|---|
| Cookie なし・`state` が違う | 400（`state が一致しません`） |
| 同意画面で Cancel（`error=access_denied`） | 400 |
| でたらめな code | 401。GitHub は **HTTP 200** で本文に `bad_verification_code` を返したので、状態コードでなく本文の `error` を見る |

**動かすまでに止まった所**:

- **CA の証明書がない**: day14 から引き継いだ Dockerfile の最後が `FROM scratch` で、GitHub への https が `x509: certificate signed by unknown authority` で失敗した（day14 の API は外へ https で通信しなかったので出なかった）。ビルドの段（Alpine）から `/etc/ssl/certs/ca-certificates.crt` を写した
- **Set-Cookie を2つ返せない**: 生成した 302 の応答の型はヘッダーを1つしか持てない（`w.Header().Set`）。`sid` を付けて `gh_oauth` を消すため、`VisitGithubCallbackResponse` を自分で書いた型を返した
- 仕様の `security: []` を付けて足した（既定で閉じる形なので、書かないと 401 になる）。`TestSecurityDefaultClosed` は「開いているのに一覧にない」で落ちたので、一覧に足した
- Redocly の lint が、302 だけの2つに `operation-2xx-response`・`operation-4xx-response` の警告を出した。リダイレクトが本来の応答なので、決まりは切らずに、この3か所だけを [.redocly.lint-ignore.yaml](.redocly.lint-ignore.yaml) に記録した

## ステップ6: まとめ

### 「誰か」と「何をしてよいか」をどこで確かめてきたか

| | 誰か（認証） | 何をしてよいか（認可） | 守りの置き場所 |
|---|---|---|---|
| day14 | なし（`authorName` を誰でも名乗れた） | なし | — |
| day13（Supabase・Firebase） | BaaS に任せた GitHub のログイン。BaaS の JWT がブラウザの localStorage に | **DB**（RLS・Firestore のルール）。ブラウザが DB を直接読み書きするので DB が絞る | DB |
| day21（Next.js ＋ Supabase） | なし（削除キー） | DB の関数（security definer）と GRANT | DB |
| day22（T3） | なし（削除キー） | アプリ（tRPC の手続き） | アプリ |
| **day23（Go）** | 自前のパスワード・GitHub の OAuth → セッションか JWT | **Go のハンドラー**（`canModify`）。DB は判断の材料を持つだけ | API の入口（仕様の `security`）＋ハンドラー |

### セッションと JWT

| | セッション（Cookie） | JWT（アクセス5分＋リフレッシュ7日） |
|---|---|---|
| サーバーが持つもの | セッションの表（Cookie の SHA-256） | 署名の鍵。リフレッシュトークンの表 |
| 1回の確かめ | DB を1往復（350µs） | 署名の計算だけ（3.6µs） |
| ログアウト・利用の停止 | **すぐ効く** | 最大でアクセストークンの期限ぶん遅れる（実測: 期限まで書き込めた） |
| 役割を変えた時 | すぐ効く | 次のリフレッシュまで古い役割（実測: 下げた管理者が消せた） |
| 鍵・台帳が漏れたら | 台帳はハッシュなので、そのまま使える札は出ない | 鍵が漏れると、DB に何も書かずに誰にでも・管理者にでもなれた |
| 向いている所 | ブラウザ ↔ 自分のサーバー（主軸の構成のブラウザ ↔ Next.js） | 確かめる側が台帳を共有できない所（別のサービス・スマホ） |
| クライアントの手間 | なし（ブラウザが Cookie を自動で付ける） | 期限の前に更新し、更新を同時に1本にまとめる（2本同時だと使い回しと判定され、鎖ごと止まった） |

コードは、認証 418行（`auth.go`・`auth_github.go`）、ハンドラーと DB 699行（day14 の同じ2つは 313行）、仕様 710行（day14 は 474行）、テスト 359行。

| | 楽になった・はっきりした | 追いにくくなった・新しい落とし穴 |
|---|---|---|
| 仕様 | `securitySchemes` で認証が仕様とドキュメントに出る。kin-openapi の `AuthenticationFunc` で、仕様が実際に止める | oapi-codegen は `security` から何も生成しない。既定で開ける形だと、書き忘れが素通りし lint も気づかない（既定で閉じる形に変えた） |
| ログイン | bcrypt と Cookie の属性（HttpOnly・Secure・SameSite）・Origin の確かめで、自前でも一通り守れる | ダミーのハッシュがないと、登録された名前がログインの時間で分かる。絵文字のパスワードが bcrypt の72バイトを超える |
| JWT | DB を見ずに確かめられ、中身に役割まで入る | 中身は誰でも読める。止められない時間がある。鍵が全て |
| GitHub | パスワードを持たずに済む。中身（state・PKCE・code の交換）が見えた | scratch のイメージに CA の証明書がない。GitHub は 200 でエラーを返す。誰でも同意できるので、公開すると誰でも利用者になれる |

**ここまでの流れ**: day13 は「誰か」を BaaS に任せ、権限を DB に書いた。day23 は両方を自分の API に持ち、どこで何を確かめるかを仕様・ミドルウェア・ハンドラーに分けた。JWT は「DB を見ない速さ」と引き換えに「止められない時間」と「鍵が全て」を抱えるので、すぐ止めたい情報（ログアウト・権限）ほど、結局 DB を見ることになる。主軸の構成では、ブラウザ ↔ Next.js をセッションの Cookie にし、Next.js ↔ Go を短い期限のトークンにするのが自然。

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| セッションと JWT は、何が違うか | 速さは 3.6µs と 350µs だが1リクエストの中では埋もれた。違いが大きいのは、ログアウトと役割の変更がすぐ効くか（セッション）、期限まで効かないか（JWT）（2・3） |
| JWT の偽造・期限・失効 | 書き換え・`alg: none`・違う鍵は 401。鍵が漏れると管理者を名乗れた。リフレッシュの使い回しで鎖ごと止まる（2） |
| 持ち主と管理者の認可、403 か 404 か | Go のハンドラーで決め、他人の公開の投稿は 403（3） |
| 仕様の `security` で、どこまで守れるか | 生成したコードは何もせず、`AuthenticationFunc` で止まる。書き忘れに備えて、既定で閉じる形とテストにした（1・4） |
| GitHub の OAuth の中身（day13 で Supabase が行っていたこと） | state・PKCE・サーバーからの code の交換・`/user`・`github_id` でのひも付けを書き、ユーザーの GitHub でログインできた（5） |

## 後片付け

- 手元: `docker compose down -v`（コンテナと DB のボリューム）、API のイメージを消した。`golang:1.27-alpine`・`postgres:18-alpine` のイメージは残す
- GitHub（ユーザーが行う）: Authorized OAuth Apps から `day23-board-local` の許可を取り消し、Developer settings の OAuth Apps から App を消す（秘密の値も無効になる）。`day023/.env`（git に入らない）も消す
