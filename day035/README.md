# day35: SNS の内部アーキテクチャ

アイデアメモ「アプリの中の構造」。SNS（[products/sns/](../products/sns/README.md)）の Go（api）のコードを、どう分けて、どちら向きに依存させるか。1日に収めず、区切りは進めながら決める。

## ステータス

進行中

## 進め方

1=今のコードの地図と困りごと、2=困りごとを変更で体験する、3=パスワードのリセットを構造別に書き分けて比べる、4=1つを選んで全体を移す、5=C#（ASP.NET）・Go の慣習と比べる、6=まとめ

## 記録

### ステップ1 今のコードの地図

`products/sns/api/` は、生成した `oapi/`（5803 行）を除いて 17 ファイル・約 4000 行が全部 `package main` の1つ。テストは `oidc_test.go`（ID トークンの検証）だけで、ハンドラー・表・リセットなどにはない（day31・32 は外から叩くスクリプトで確かめた）。

**登場するもの**（`main.go` が `server` に全部詰めて作る）

| 部品 | 中身 |
|---|---|
| `server` | 仕様から生成した `StrictServerInterface` を満たす。持っているのは `store`・`cfg`・`notify`・`ai`・`google`・`rs`・`fail`・`logins`・`pwned`・`mail`・`mails`・`appURL` の12個。どのハンドラーも、全部が見える |
| `store` | `pgxpool` を持つだけ。表を読み書きする関数 `func (s *store)` は **5ファイルに散らばる**（`store.go` 26・`apikeys.go` 4・`parts.go` 3・`verify.go` 3・`resets.go` 3・`auth.go` 2） |
| 外の相手 | PostgreSQL・Redis（回数のバケツ）・SMTP（メール）・Claude API・Google・HIBP（漏えい済みパスワード）・Next.js の再描画 |

**依存の向き**: ハンドラー → `s.store`（具体の型）／`s.mail`／`s.pwned`…と、すべて具体の型を直接呼ぶ。インターフェースは `oapi.StrictServerInterface` だけ。

```
 HTTP ─ミドルウェア(main.go: 検証・認証・回数・IP)─▶ server.<Handler>
                                                      │ 全部ここで直接呼ぶ
        ┌──────────┬───────────┬────────────┬─────────┴──┬──────────┐
        ▼          ▼           ▼            ▼            ▼          ▼
     s.store     s.mail      s.mails      s.pwned      s.ai      s.notify
   (pgx の SQL)  (SMTP)   (Redis/メモリ)   (HIBP)    (Claude)  (Next.js)
```

**分け方の混ざり**: `server.go`（ハンドラー33個が `s.store.` を呼ぶ）と `store.go`（SQL）は層ごと。`resets.go`・`verify.go` は、ハンドラー・SQL・メールの文面・期限の定数を1ファイルに置く機能ごと。`apikeys.go`・`parts.go` も同じく SQL を持つ。

**リセット1機能の中身**（`resets.go`、161 行）: 次の仕事が、2つのハンドラーの本文に混ざる。

| 仕事 | 場所 | 種類 |
|---|---|---|
| メールの正規化・回数の制限（`s.mails.allow`） | `RequestPasswordReset` | 入口の決まり |
| 登録の有無を言わない（いなくても 202） | 同上 | 業務の決まり |
| トークンの生成・ハッシュ・期限30分 | 同上 | 業務の決まり |
| リンクを `APP_URL` から作る・メールの文面 | 同上 | 外への出力 |
| 漏えい済みの確認（`s.pwned`） | `ConfirmPasswordReset` | 外への問い合わせ |
| 1回だけ使う・パスワード替え・世代を進める・リフレッシュ/API キーを止める | `usePasswordReset`（SQL 5本、表4つ） | 業務の決まりが SQL の中 |
| 応答の型（400・422・204） | 両方 | HTTP |

**見つけた困りごと**（ステップ2で変更をかけて確かめる）

1. **業務の決まりが SQL の中にある**: 「リセットで API キーも止める」は `usePasswordReset` の `UPDATE api_keys` の1行で、DB なしでは確かめられない
2. **差し替えの口がない**: `s.mail`（`*mailer`）・`s.pwned`・`s.store` は具体の型なので、テストでメール送信や表を入れ替えられない。ハンドラーを試すには、本物の PostgreSQL と SMTP が要る
3. **同じ仕事が2か所**: 「メールを送って、失敗はログだけ」（`sendLater`）は resets.go にあり、verify.go も使う。ファイルをまたいで共有される
4. **生成した型が中まで入る**: `oapi.Me` が `store.go` で 29 回。仕様の形が変わると、SQL の読み書きまで直る

### ステップ2 困りごとを変更で体験する

**テストを書く**: リセットのハンドラー `RequestPasswordReset` を、DB と SMTP なしで go test から呼んだ（`server` に `mail`・`mails`・`appURL` だけ入れた）。1回目の呼び出しで `store.userByEmail`（resets.go:118）の `s.pool` が nil で落ちた（nil pointer dereference）。`store` が具体の型なので、表の代わりを渡す口がない。DB を使わずに通せたのは、回数の制限で止まる道（`s.mails.allow` の中）だけ。リセットの本体（登録の有無・トークン・メールの文面）は、本物の PostgreSQL がないと一行も動かせない。テストは実験のあとに消した。

**変更をかけて、直す場所を数える**（grep で数えた。実際に直したのは下の1〜3ではない）

| 変更 | 直す場所 | 気づいたこと |
|---|---|---|
| リセットの期限を 30→15 分 | `resets.go` の `resetTTL` と、メール本文の「30分以内」の2か所 | 定数だけ直すと、メールは「30分以内」のまま。ずれを見つけるテストがない |
| メールの送り方を SMTP から HTTP の API に替える | `mailer`（resets.go）・`server.mail` の型（server.go）・作る所（main.go）の3ファイル | 呼ぶ側は `sendLater` 経由で resets.go 2回・verify.go 3回。`mailer` が resets.go にあり、メールの確認（verify.go）もそれに依存する |
| 「パスワードを替えたら API キーも止める」を別の口に足す | 口が1つなので今は1か所（`usePasswordReset` の SQL）。口を足すなら、SQL 5本を写すか、関数に切り出す | `password_hash` を書くのはここだけ。決まりが1本の SQL 列の中にあり、名前が付いていない |
| DB の表の列を足す（`users`） | `users` を触るのは 7 ファイル | SQL の文字列が散らばり、`meColumns`（store.go）を通る分と通らない分がある |

**分かったこと**

- 困りごと1・2は確かめられた: 決まり（API キーも止める・登録の有無を言わない）は、DB と SMTP がある時だけ試せる。今は外から叩くスクリプト（`reset-flow.mjs` など）が唯一の確認で、go test はない
- 3（`sendLater` の共有）と4（`oapi.Me` が中まで入る）は、変更をかけた時に直す場所が増える形で現れた
- 直しにくさの正体は、層の数ではなく「決まりに名前と置き場所がない」「外の相手に差し替えの口がない」の2つ。ステップ3では、この2つにそれぞれ答える構造を比べる

### ステップ3 リセットを3つの構造で書き分ける

実装は [arch/](arch/)（標準ライブラリだけの Go モジュール）。同じ機能（リセットの依頼と確定。回数の制限・いない人に言わない・トークンは推測できず30分で1回だけ・漏えい済みを断る・確定で世代を進めてログインと API キーを止める）を3通りで書き、同じテスト（[conformance](arch/conformance/conformance.go)、7つの振る舞い）を通した。時計・回数の制限・漏えい済み・メールの偽物はどの構造でも同じものを使い、構造ごとに違うのは表の偽物だけ。SQL は PostgreSQL に流していない（Docker を起動していない）ので、実際に動くかはステップ4で確かめる。

**3つの形**

| | レイヤード | ヘキサゴナル | Vertical Slice |
|---|---|---|---|
| 置き方 | `handler` → `service` → `repository`（上から下） | 中心の `core` が自分で宣言したポートに、`pg`・`httpapi` が差し込まれる | `resetpw` 1パッケージに、HTTP・決まり・SQL・メールの文面 |
| 決まりの場所 | トークンの使用・世代・API キーの停止は `repository` の1つの SQL の中。`service` は呼ぶだけ | `core` の `ConfirmReset` に1行ずつ並ぶ。SQL は1行ずつの操作 | `confirm.go` に並ぶ。SQL は `store_pg.go` |
| ファイル・パッケージ | 4・3 | 4・3 | 4・1 |
| 本体の行数（テストを除く） | 247 | 300 | 289 |
| テスト（偽物を含む行数） | 97 | 106 | 140（HTTP 経由で叩く分が増える） |
| 表の偽物のメソッド数 | 4 | 10 | 10 |
| 偽物が決まりを写すか | **写す**（`UseReset` の16行に、使用済み・世代・API キーの停止） | 写さない（1行ずつの代入） | 写さない |

**決まりを1行消して、テストが気づくか**（[mutate.sh](arch/mutate.sh)）

| 消したもの | レイヤード | ヘキサゴナル | Vertical Slice |
|---|---|---|---|
| API キーを止める | 見逃す（SQL を消してもテストは通る） | 気づく | 気づく |
| 世代を進める | 見逃す | 気づく | 気づく |

レイヤードの `service` のテストは、表の偽物の中に決まりを書き写さないと「API キーも止める」を確かめられない。写した偽物は常に正しいので、本物の SQL から行が消えても落ちない。ヘキサゴナルと Vertical Slice は、決まりを「どの操作を・どの順で呼ぶか」として本体側に置き、表への操作は1行ずつにしたので、偽物は代入だけで、決まりは本体のテストで見える。

**同じ変更をかけた時（ファイル数を数えた）**

| 変更 | レイヤード | ヘキサゴナル | Vertical Slice |
|---|---|---|---|
| 期限 30→15 分 | 1ファイル（定数と本文の2か所） | 1ファイル（同） | 2ファイル（定数は `resetpw.go`、本文は `request.go`） |
| メールの送り方を替える | `Mailer` は元からある。実装1つと組み立て | 同じ | 同じ |
| 「API キーは止めない」に変える | SQL（repository）と偽物（テスト）の2か所 | `core` の1行 | `confirm.go` の1行 |

期限と本文の「30分」はどの構造でも別々に書いてあり、ずれてもテストは気づかない（構造では防げず、本文を `TTL` から作れば防げる）。

**分かったこと**

- ヘキサゴナルと Vertical Slice は、DB なしで決まりを試したい（偽物を渡す）という同じ望みに答えると、同じポート（`tx` の6操作）に行き着いた。違うのはパッケージの切り方だけ。ヘキサゴナルは HTTP も SQL も外に出すので `core` が HTTP を知らず、Vertical Slice は HTTP のハンドラーに決まりが入るので、テストは `httptest` を通る
- レイヤードの弱さは「層」ではなく、`repository` の1つの関数に決まりを閉じ込めたことで起きた。同じレイヤードでも `repository` を1行ずつの操作にして `service` が順番を決めれば、ヘキサゴナルとほぼ同じ形になる
- ここで試したのは1機能だけ。SNS 全体（33 のハンドラー、`oapi.Me` を表の読み書きにも使う所、ミドルウェア）に入れた時の重さは、ステップ4で測る

### ステップ4 リセットとメールの確認を、SNS の本体で移す

ステップ3の比較から、**役割で大きく分け、その中を機能で分ける**ヘキサゴナル寄りの形を選び、SNS の `products/sns/api/` で、リセットとメールの確認（変更・設定の表示を含む）の2機能だけ先に移した。**最初は全機能を同じ構造にそろえる**ことにした（下の「採らなかった案」）。

```
api/internal/
  core/reset/   reset.go（決まり）・ports.go（口）・token.go・reset_test.go
  core/verify/  verify.go・ports.go・token.go・verify_test.go
  adapter/pg/       reset.go・verify.go（機能ごとに型とファイル。1操作＝1つの SQL）
  adapter/smtp/     メールの送信
  adapter/httpapi/  reset.go・verify.go（oapi の型と core の呼び出しの橋。oapi の型はここで止める）
  fake/             時計・回数の制限・漏えい済み・メールの偽物（core のテストで共通）
api/wire.go     core に差す部品の組み立て（今の package main の部品を包む）
```

`server` は `*httpapi.Reset`・`*httpapi.Verify` を埋め込み、そのメソッドが `StrictServerInterface` の該当の6操作を満たす。`resets.go`（161 行）・`verify.go`（190 行）は消した。登録（`CreateUser`）は `verifySvc.Start` を呼ぶ。

**動きが変わらないことの確かめ**: 移す前に `db`・`api`・`mailpit` を起動して出力を取り、移した後（イメージを作り直して）に同じものを流し、数字以外の差がないことを見た。`PWNED_PASSWORDS_URL=off`。

| スクリプト | 見るもの | 結果 |
|---|---|---|
| [reset-api.mjs](reset-api.mjs)（新規。API だけでリセットを最後まで） | いない人に 202 でメール 0 通・リンクが APP_URL から・短いパスワード 400・1回だけ・知らせに「API キー 1 個」・古いアクセストークン/リフレッシュ/API キーが 401 | 同じ |
| day032 `holes.mjs`・`edges.mjs`・`change-email.mjs` | 打ち間違え・先取り・登録の有無・期限切れ・他人が先に確認・メール爆撃 3 通・世代・再確認・429 | 同じ |

api を再起動せずに続けて流すと、メールの IP ごとの上限（続けて10通）に当たり、`change-email.mjs` の途中でメールが届かなくなる。コードの差ではなく、上限の効き方（再起動してから流し直すと一致）。

**規模**

| | 移す前 | 移した後 |
|---|---|---|
| 本体（テストを除く） | `resets.go` 161 + `verify.go` 190 = 351 行・2ファイル | 855 行・15ファイル（core 438・httpapi 137・pg 180・smtp 23・wire.go 77）。偽物 90 行は共通 |
| テスト | 0 | 18 本・537 行（DB・SMTP なしで 0.5 秒） |
| インターフェース | — | reset 7 個・14 メソッド、verify 6 個・11 メソッド |

- 行数は 2.4 倍。増えたのは口（ポート）・adapter への分割・包み（`wire.go` の 6 つ）の分
- 薄い口（実装が代入や1行の呼び出しだけ）: `verify.Mine`（core は呼ぶだけ）・`Clock`（`time.Now`）・`Passwords.Hash`・`Limiter`・`Pwned`（`wire.go` の包み）
- 移した結果、変わった動き: ①時刻を SQL の `now()` ではなく core の時計で比べる（期限切れのテストで時計を動かせる。2台の api は元から `time.Now()` で期限を書いていた）、②メール本文の「30分」「24時間」を定数から作る（期限と本文がずれない）

**気づいたこと**

- `loginLimiter.allow` は名前・IP・`trusted` を取り、`mustPrincipal`・`checkPassword`・`hashPassword` も package main にあるので、core が宣言した口との間に包み（`wire.go`）が要る。他の機能（ログイン・投稿など）を移すと、この包みが adapter 側へ移っていく
- トークンの生成とハッシュ（`newToken`・`hashToken`）が、`auth.go`・`reset/token.go`・`verify/token.go` の3か所に同じ形である。DB にすでにある行のハッシュと揃える必要があり、変えられない。機能ごとに口を宣言する方針の複製の分
- `oapi` の型（`oapi.Me` など）は `httpapi` だけが使い、core は `uuid.UUID` と自前の小さな型で話す

**採らなかった案: 決まりの重さで構造を使い分ける**

単純な読み書きの機能（投稿・フォロー・いいね）は口を作らず、`adapter` の中で SQL を直接書き、テストは本物の PostgreSQL にする案。決まりが重い機能（リセット・ログイン・API キーの失効）だけ core に出す。口の数が減り、薄い口が減る利点がある。ただ、重さの判断が機能ごとに要り、判断がぶれると構造がそろわない。最初は全機能を同じ構造にそろえ、薄い口の多さが実際に重くなってから、この案を戻して使う（上の表の「薄い口」の数が、その時の材料）。

### ステップ5 残りの全機能を移す準備（特性テスト）

ステップ4の2機能のあと、残りのハンドラー（登録・ログイン・リフレッシュ・Google・自分とプロフィール・フォロー・投稿・いいね・タイムライン・部品・AI・API キー）を、同じ構造で移すことにした（1日分をまとめて day35 で進める）。移す前に、**今の動きを記録する**特性テストを作った。

[behavior.mjs](behavior.mjs) は API の外から 100 を超える操作を流し、状態コードと本文を、uuid・時刻・トークンを別名（`<id3>` など。同じ人・投稿は同じ別名）に置き換えて出す。同じプロセスに、偽の BFF（作り置きを消す知らせの受け口。**どのタグが送られたか**も記録）・偽の Google（RS256 の JWKS と ID トークン）・偽の Claude（判定は `BLOCKME`・`REVIEWME`・`FAILMOD` で変わり、道具を呼ぶ要約も返す）を立てる。[run-behavior.sh](run-behavior.sh) が api をそれらに向けて起動し直して流し、終わったら通常の api に戻す。DB の判定の記録（`moderations`）も出す。2回流して同じ出力になることを確かめた（ベースライン）。

| 範囲 | 見るもの |
|---|---|
| アカウント | 登録（重複 409・72バイト超 400・短い 400）・ログイン・端末の印・リフレッシュ（古いものの再利用で鎖ごと止まる）・取り消し |
| 自分とプロフィール | GET/PATCH /me・プロフィール（鍵アカウント・viewer の関係）・知らせのタグ |
| フォロー | 鍵は pending・自分 400・承認と断る（2回目は 404）・知らせのタグ |
| 投稿 | 判定 ok/review/block(422)/AI 失敗(unchecked で載る)・鍵アカウントの投稿が見えない・いいね・消す・タイムラインのカーソル |
| 部品・AI | /parts の4つ・判定の操作・要約（道具を呼ぶ問い・作り話の id を落とす） |
| API キー | 作る（キーは1回だけ）・一覧・取り消し・他人のは 404・内部の口では使えない |
| Google | 未登録 404・nonce/aud/署名の違い 401・登録・重複 409・ひも付け/外す・最後の手段は外せない |

リセットとメールの確認は、ステップ4の `reset-api.mjs` と day32 の3本で見る。

### ステップ6 フォロー・自分とプロフィール・部品の利用者

`core/follow`（フォロー・解除・承認待ちの一覧・承認と断る）と `core/user`（/me・/me の更新・プロフィール・部品の利用者）を作り、`adapter/pg/follow.go`・`user.go`・`adapter/httpapi/follow.go`・`user.go` と、BFF への知らせの `adapter/nextjs`（`notify.go` を移した）で満たした。決まり（鍵なら pending・自分は 400・鍵を外したら承認待ちを全部承認・変えたら作り置きを消す）は core に出した。

- `core/caller`: リクエストを送った人（id と名前）の型。ステップ4の2機能以外は、これで受ける。`httpapi.Env` が、認証のミドルウェアが ctx に入れた結果（caller・viewer・IP）の取り出し口
- `Notifier.Invalidate(ctx, users, posts)`: 知らせのタグ（`user:`・`posts:`）の文字列は `adapter/nextjs` だけが知る。core は「どの利用者・どの人の投稿が変わったか」を言うだけ
- 見える範囲の決まり（`canSeeSQL`）は、「1件の投稿」ではなく問い合わせの絞り込みなので、core に出せず `adapter/pg/visibility.go` の SQL に残した（偽物では確かめられない）。実 DB のテストが要る所
- 型の名前: 埋め込む `httpapi.Follow` は、操作 `Follow` と名前がぶつかる（埋め込みの欄の名前は型の名前）。`httpapi` の型は `FollowAPI`・`UserAPI` のように `API` を付けた
- 表の偽物のテスト: follow 6本・user 5本（DB なし）

`compare.sh`（特性テスト・リセット・day32 の3本を流してベースラインと突き合わせる）は全部一致。`change-email.mjs` の「リセットの宛先」の2行は、直前に送ったメールが窓に入るかの揺れで、**元のコードでも実行ごとに変わる**（元のイメージを別に動かして3回流して確かめた）ので、比べる所から外した。

### ステップ7 投稿・いいね・タイムライン・部品・AI

`core/post`（投稿を載せる前の判定・取得・消す・いいね・タイムライン・その人の投稿・部品としての投稿とカーソル）と `core/ai`（判定・要約。AI を呼べない設定では `ErrDisabled`）を作った。Claude を呼ぶ `ai.go`（305 行）は `adapter/claude` に移し、`ai.Moderator`・`ai.Summarizer` を満たす。`adapter/pg/post.go`・`ai.go` と `httpapi/post.go`・`ai.go` を足した。

- 判定は `post.Service` が `ai.Service` を `Moderator` として受け、`ErrDisabled`（設定なし）は黙って unchecked、それ以外の失敗は警告して unchecked、block は `BlockedError`（422）。AI を呼ぶ口は、設定がなくても nil にせず、`*ai.Service` を差す
- ページ送り（limit+1 件読んで余りがあれば次がある）は、`post.Page[T]` の `paginate` に出した。カーソルの読み書き（UUID の文字列）は `httpapi`
- Claude の答えの形は、仕様の JSON Schema で縛る（`claude.New` に仕様を渡す）。答えを読む型は adapter の中だけ（oapi を import しない）
- 要約に見せるタイムラインの件数: 元は 30 を頼むと 31 件（ページ取りの余りの1件を含めていた）を AI に渡していた。**30 件にした**（唯一の意図した変えた動き。偽の Claude では差が出ない）
- 偽物の表のテスト: post 10本・ai 3本

`compare.sh` は全部一致（特性テストの 100 を超える操作・DB の判定の記録・BFF への知らせのタグを含む）。

### ステップ8 登録・ログイン・Google・API キー（全機能が core に）

`core/account`（登録・ログイン・リフレッシュ・Google 用のログインの組）・`core/identity`（Google のログイン/登録/ひも付け/外す）・`core/apikey` を作り、`adapter/pg/account.go`・`identity.go`・`apikey.go`、`adapter/password`（bcrypt）、`adapter/hibp`（`pwned.go` を移した）、`adapter/google`（`oidc.go` とそのテストを移した）、`httpapi/account.go`・`identity.go`・`apikey.go` で満たした。`server.go` に残るのは、埋め込む9つの API と、`mustPrincipal` だけになった。

- **使い捨てトークンの作り方を `core/token` に1つにした**。ステップ4で「3か所に同じ形」だった `newToken`・`hashToken`（リセット・メールの確認・リフレッシュ・API キー・認証のミドルウェア）が1つ
- **リフレッシュトークンの鎖**（使用済みが再利用されたら鎖ごと止める）は、ステップ3の教訓どおり、SQL 1本ではなく 5 つの操作（`Find`・`RevokeChain`・`Use`・`Insert`・`User`）に割って core に出した。止めた記録を残すため、再利用を断る時もトランザクションはコミットする。偽物の表のテストで、鎖が止まること・取り消し済みでは止め直さないことを確かめる
- **Google のひも付けを外す**（最後のログインの手段は外せない）も、1本の `DELETE ... WHERE (パスワードあり OR 他にひも付けあり)` から、`LockUser`・`Linked`・`HasPassword`・`CountIdentities`・`DeleteIdentity` に割った。同時に2つ外されて両方通らないよう、先にその人の行をロックする
- **認証のミドルウェア・回数の制限・計装は package main に残した**（機能ではなく、全部の操作にかかる所）。`store`（世代の確認・API キーから持ち主を引く）も、ミドルウェア用の入れ物として `auth.go` に残る。core が宣言した口との間は、`wire.go` の薄い包み（`jwtTokens`・`loginRate`・`nameLimiter`・`loginSessions` など）
- パスワードの NFC 化は、`adapter/password`（ハッシュ・照合）と `adapter/hibp`（漏えい照合）が別々に持つ。ライブラリの1行だが、同じ決まりが2か所にある
- ログインの 429（11回目から、Retry-After 60）は特性テストに入れていないので、実機で確かめた。core のテストでは「パスワードを確かめる前に断る」「端末の印は名前ごとの上限の判断にだけ渡す」を見る

`compare.sh` は全部一致。ここまでで、リセット・メールの確認・フォロー・自分とプロフィール・投稿・AI・アカウント・Google・API キーの 9 機能がすべて core + adapter になった。

### ステップ9 依存の向きの検査と、本物の DB のテスト

ステップ3で、core が pg を import すると落ちたのは「たまたまの循環」で、コンパイラが向きを知っているわけではなかった。偽物の表では、SQL の中の決まり（見える範囲・巻き戻し・同時使用）が確かめられない。この 2 つを、テストで受け持った。

**[internal/archtest](../products/sns/api/internal/archtest/arch_test.go)**: import を読んで、次を検査する（`go test` で流れる）。core は adapter・oapi・外に触る標準ライブラリ（`net/http`・`database/sql` など）・uuid 以外の外のライブラリを import しない。adapter は別の adapter を import しない。oapi を import してよいのは `httpapi` だけ。core に `net/http`・oapi・pgx、pg に smtp・oapi を足して試すと、5 か所が落ちた。C# なら csproj の参照（Domain が Infrastructure を参照できない）が受け持つ所。

**[adapter/pg/pg_test.go](../products/sns/api/internal/adapter/pg/pg_test.go)**（`TEST_DATABASE_URL` がなければ飛ばす。手元の compose の db に対して流した）:

| テスト | 見るもの |
|---|---|
| 鍵アカウントの投稿 | 本人・承認済み・承認待ち・他人・ログインなしの 5 通りで、投稿の取得・書いた人の確認・いいね・部品のいいね・プロフィールの `canSeePosts`・タイムライン・AI の検索が、同じ答えになる |
| 鍵を外す | 承認待ちのフォローが、同じトランザクションで承認済みになる |
| リセットの途中の失敗 | API キーを止める所で失敗させると、パスワード・世代・トークンの使用済みが全部戻り、同じリンクがまた使える |
| 同じリンクの同時使用 | 8 本で同時に確定すると、通るのは 1 回で、世代も 1 |
| リフレッシュトークンの再利用 | 鎖を止めた記録が、断る応答でもコミットされる（止まった行が 2） |
| 同じリフレッシュトークンの同時使用 | 合図で一斉に 8 本、20 回くり返して、通るのは毎回 1 回 |

SQL の決まりを 1 つずつ壊して流した（[mutate-pg.sh](mutate-pg.sh)）。**6 つとも落ちた**: canSeeSQL を常に真に・AI の検索から canSeeSQL を外す・失敗しても巻き戻さない・`used_at IS NULL` を外す・`FOR UPDATE` を外す・鍵を外した時の承認を外す。最初の同時使用のテストは、1 回だけ流すと順番に動いて `FOR UPDATE` の有無が見えず、**ロックを外しても通った**。合図で一斉に始めて 20 回くり返すようにして、初めて落ちた。
