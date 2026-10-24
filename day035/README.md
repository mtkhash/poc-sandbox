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
