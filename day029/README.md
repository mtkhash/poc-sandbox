# day29: Google でログイン（OIDC）

SNS に Google でのログインを足す。アイデアメモの「認証・認可」の「外部の IdP に任せる（OIDC）」。day23 の GitHub（OAuth 2.0 だけ）と違い、OIDC では「ログインした人は誰か」を署名付きの ID トークンで受け取り、Google の公開鍵（JWKS・RS256）で自分で確かめる。

## ステータス

完了（2026-10-21）

## 位置づけ

- コードは [products/sns/](../products/sns/README.md) を直接直す（day28 の終わりはタグ `day28`）
- Google のクライアント（種類はウェブ アプリケーション、戻り先は `http://localhost:8100/auth/google/callback`）の ID と秘密の値は `products/sns/.env` の `GOOGLE_CLIENT_ID`・`GOOGLE_CLIENT_SECRET`（コミットしない）
- 起動: `products/sns` で `docker compose --profile web up -d --build`

## 進め方

1=Google が公開しているもの（ディスカバリー・JWKS）、2=認可コードフロー＋PKCE・state・nonce と Go での確かめ、3=自前のアカウントとのひも付け、4=偽造・鍵の入れ替え・PKCE を崩して試す、5=まとめ

## ステップ1: Google が公開しているもの

`https://accounts.google.com/.well-known/openid-configuration`（ディスカバリー）と、そこに書かれた `jwks_uri` を取った。

| 項目 | 値 |
|---|---|
| `issuer` | `https://accounts.google.com`（`iss` はこれか `accounts.google.com`） |
| 署名の方式 | `RS256` だけ |
| PKCE | `S256`・`plain` |
| JWKS | 鍵が **2つ**（`kid` が違う RSA 2048ビット）。入れ替えの間、古い鍵と新しい鍵が重なって出る |
| JWKS のキャッシュ | `Cache-Control: max-age=24041`（約6.7時間） |

## ステップ2: 認可コードフロー＋PKCE・state・nonce

```
ブラウザ ─ GET /auth/google ─▶ BFF: state・nonce・verifier を作り、暗号化して Cookie oidc（10分・Path=/auth/google）に
        ◀─ 307 Google（code_challenge=SHA-256(verifier)・state・nonce）
        ─ Google でログイン ─▶ 307 /auth/google/callback?code&state
BFF: Cookie の state と照らす → code・verifier・秘密の値で ID トークンに交換 → ID トークン＋nonce を Go へ
Go:  JWKS の公開鍵で署名、iss・aud・exp・iat・nonce を確かめる → sub で利用者を引く → いつもの TokenPair（day25）
```

- **役割**: 秘密の値を持つのは BFF だけ（[web/src/lib/oidc.ts](https://github.com/mtkhash/poc-sandbox/blob/day29/products/sns/web/src/lib/oidc.ts)）。Go はクライアント ID だけを持ち、`aud` に使う。ID トークンを確かめるのは Go（[api/oidc.go](https://github.com/mtkhash/poc-sandbox/blob/day29/products/sns/api/oidc.go)。`POST /tokens/google`）で、BFF が乗っ取られても Google が署名していないトークンでは入れない。Google の `access_token` は使わないので捨てる
- **3つの合言葉**: state = ログインの CSRF（攻撃者の認可コードの URL を踏ませ、攻撃者のアカウントでログインさせる）、PKCE = 認可コードだけを盗まれた時の交換、nonce = 別の時に発行された ID トークンの差し込み（OIDC で足されたもの。ID トークンの中に入る）
- **Cookie**: `SameSite=lax`。Google からの戻りは別のサイトからのトップレベルの GET で、`strict` だと付かず state を照らせない
- **鍵**: `kid` で引き、`max-age` の間は覚える。知らない `kid` なら取り直す（1分に1回まで）。取りに行けなくても、知っている鍵なら古いまま使う
- 開始の Route Handler は、リクエストを読む前に終わるのでビルドの時に作り置きされ、環境変数のない時の「設定されていない」の 307 が返り続けた。`await connection()` でリクエストごとに動かした（state・nonce は毎回違う値でなければならない）
- 最初のログインは 500。利用者を引く SQL で `users` と `identities` を JOIN し、どちらにもある `created_at` が曖昧（`column reference "created_at" is ambiguous`）だった。Google との往復と ID トークンの確かめは通っていた

`aud` を確かめないと、Google が**別のサイト向けに**発行した本物の ID トークンでも通る。day23 の HS256 は鍵が自分だけのものなので「署名が通る＝自分が出した」だったが、公開鍵では「署名が本物」と「自分宛て」は別。

## ステップ3: 自前のアカウントとのひも付け

| 決まり | 理由 |
|---|---|
| 1人を指すのは `(provider, sub)`（[005_identities.sql](https://github.com/mtkhash/poc-sandbox/blob/day29/products/sns/db/migrations/005_identities.sql)） | メールは変えられ、手放したメールは他人が使いうる。`sub` は Google が変えない |
| メールが同じでも自動でつながない。つなぐのは、ログインしている本人が Google でもう一度ログインした時だけ（`PUT /me/identities/google`） | 先回りの乗っ取り: 攻撃者が被害者のメールでパスワードの口座を先に作ると、Google（`email_verified=true`）から来た被害者が攻撃者の口座につながる。`email_verified` は Google の側の確認で、SNS の側の口座の持ち主のことは何も言わない |
| 初めての `sub` は 404 → 名前を選ぶ画面（`/register/google`）→ `POST /users/google` | 最初はメールの @ の前から名前を作ったが、`@名前` は誰でも見られ、メールがほぼ分かる |
| 名前を選ぶまで、ID トークン＋nonce を暗号化して Cookie（10分・`Path=/register/google`）に預ける。登録の時に Go がもう一度確かめる | BFF の預かり物を Go が信じない |
| パスワードがない人は、最後のひも付けを外せない（409） | 外すとログインできなくなる |
| パスワードのない人の名前で `POST /tokens` は、いない名前と同じ 401（bcrypt も1回まわす） | 応答の時間でも見分けられない |

ブラウザで、Google での新規登録（名前を選ぶ）、パスワードの利用者に同じ Google をつなぐ（409「別の利用者にひも付いています」）を確かめた。表の名前の候補（Google の名前）は、BFF が ID トークンを署名を確かめずに読んで入力欄の初期値にだけ使う。

## ステップ4: 崩して試す

偽の IdP（自分の RSA の鍵で署名し、ディスカバリーと JWKS を出す httptest のサーバー）で、1か所ずつ崩した ID トークンを Go に通した（[api/oidc_test.go](https://github.com/mtkhash/poc-sandbox/blob/day29/products/sns/api/oidc_test.go)。`go test -run 'TestVerifyIDToken|TestKeyRotation' -v`）。

| 崩したところ | 結果 |
|---|---|
| `alg: none` | 断る（`signing method none is invalid`） |
| 公開鍵を HS256 の鍵にして署名 | 断る（`signing method HS256 is invalid`）。`alg` をトークンの頭に決めさせず、RS256 だけを受けるので |
| 署名の後に `sub` を書き換え・別の IdP の鍵で署名（`kid` は同じ） | 断る（`crypto/rsa: verification error`）。`kid` は名札で、鍵は Go が取った JWKS から引く |
| `aud` が別のサイト・`iss` が別・`exp` がない・1分前に期限切れ | 断る |
| 10秒前に期限切れ | 通る（時計のずれを30秒まで許す） |
| 別のログインの `nonce`・`nonce` なし | 断る |

鍵の入れ替え（時計を差し替え。`max-age` 3600秒）:

| 状況 | 結果 | 取りに行った回数（累計） |
|---|---|---|
| 1回目・2回目 | 通る | 1 |
| IdP が新しい鍵 k2 で署名し始めた | 通る | 2 |
| でたらめな `kid`、続けて 100回 | 断る | 3（1分の間は取りに行かない） |
| 覚えた鍵の期限切れ・IdP が落ちている・知っている `kid` | 古い鍵で通る | 4 |
| IdP が落ちている・知らない `kid` | 503 | 5 |

PKCE は Google の本物で試した（BFF の `LAB_PKCE`。既定は空）:

| 交換の時の verifier | Google の応答 |
|---|---|
| 正しいもの | 200・ID トークン |
| 別の値（`wrong`） | 400 `invalid_grant` |
| 送らない（`omit`） | 400 `invalid_grant`「Missing code verifier.」 |

challenge を付けて始めたら、verifier を省いても交換できない。PKCE は付けた側が選べる飾りではなく、Google がコードと結んで覚えている。

## ステップ5: まとめ

| | day23（GitHub・OAuth 2.0） | day29（Google・OIDC） |
|---|---|---|
| 「誰か」の知り方 | トークンで GitHub の `/user` を呼んで聞く | ID トークン（署名付きの JWT）を公開鍵で自分で確かめる |
| 署名の鍵 | （自前の JWT は HS256。作る側と確かめる側が同じ鍵） | Google の秘密鍵。こちらは公開鍵（JWKS）だけ |
| 確かめること | | 署名・`iss`・`aud`・`exp`・`nonce`。`aud` がないと別のサイト向けのものが通る |
| 鍵の入れ替え | | `kid`・`max-age` で覚え、知らない `kid` で取り直す（回数を絞る） |

手書きは約700行（Go の確かめとテスト・BFF の流れ・表）と、ハンドラー・画面で約300行。ログインの後は day25 の JWT・リフレッシュトークン・BFF のセッションにそのまま乗り、Google を使うのは「誰か」を確かめる1回だけ。

**ここまでの流れ**: OIDC で外から受け取る側になると、確かめることが「自分の署名か」から「誰の鍵で・誰宛てに・いつ・どのログインのために出されたか」に増えた。署名の本物さは JWKS で、自分宛ては `aud` で、このログインのためかは `nonce` で、と1つずつ別の項目が守る。ひも付けでは、IdP が確かめたメールを、SNS の側の口座の持ち主の証明に流用しないことが大事で、つなぐのは両方の持ち主だと示せた本人の操作にした。

### 直していないこと

- **nonce を使用済みにしない**: 同じ ID トークン＋nonce の組を Go に2回送ると2回とも通る。ID トークンはブラウザを通らず（BFF と Google・Go の間だけ）、BFF の `oidc` の Cookie は1回で消すので、使い回すにはサーバーの側から2つを盗む必要がある
- OpenTelemetry の pg の計装が、Next.js のプリレンダーの中でスパンの ID に `Math.random()` を使い、警告が出る（day26 から。ログインには関係ない）

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| ID トークンを JWKS の公開鍵（RS256）で確かめる | Go が自分で確かめた（ディスカバリー → JWKS → `kid` の鍵）。`alg: none`・公開鍵を HS256 の鍵に・別の IdP の鍵は断る（2・4） |
| `iss`・`aud`・`exp`・`nonce` を確かめる | 全部確かめ、1つずつ崩すと断った。`exp` は30秒のずれまで許す（4） |
| PKCE・state・nonce がそれぞれ何を防ぐか | state = ログインの CSRF（Cookie なしの戻りで止まる）、PKCE = 盗んだコードの交換（Google は違う verifier・なしの両方を 400）、nonce = 別のログインの ID トークン（2・4） |
| 公開鍵の入れ替え（鍵のキャッシュ） | Google は2つの鍵を重ねて出し、`max-age` 約6.7時間。知らない `kid` で1回だけ取り直し、でたらめな `kid` 100回でも取りに行かない。落ちていれば知っている鍵で通す（1・4） |
| 同じメールで、パスワードと Google の両方から来た時に1人にするか | 自動ではつながない。先回りの乗っ取りのため。`email_verified` は Google の側の確認で、SNS の口座の持ち主の証明にならない。つなぐのはログインした本人の操作だけ（3） |

## 後片付け

- 手元: `docker compose --profile web down -v`（コンテナと DB のボリューム）、`sns-api`・`sns-web` のイメージを消した
- Google の OAuth のクライアントと `products/sns/.env` の値は、後の day で使うので残す
