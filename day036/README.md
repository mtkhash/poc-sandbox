# day36: モジュラーモノリス

アイデアメモ「システムの分け方」のうち、**モノリス → モジュラーモノリス**まで。SNS（[products/sns/](../products/sns/README.md)）の Go の API を、デプロイは1つのまま、モジュールの境界を作って分ける。マイクロサービスに分けるところは扱わない（「分けない判断」と、分ける時に何が足りないかを、まとめで書く）。

## ステータス

準備中（題材と進め方の案、出発点の数字まで。着手は次のセッション）

## 何に対する解決策か

day35 で、API の中は機能ごと（`internal/core/*`）に分かれ、依存の向きは `archtest` で検査している。ただし、まだ**機能同士・表・認証のミドルウェアは、誰でも誰の中身にも触れる**。たとえば `adapter/pg` は1つのパッケージで、`users` 表はどの機能の SQL からも読み書きできる。モジュラーモノリスは、デプロイを増やさずに「他のモジュールの中身には触れない」を仕組みにする。

## 出発点（day35 の終わりに測ったもの）

**core 同士の import**: `account`・`apikey`・`reset`・`verify` → `token`、`apikey`・`follow`・`user`・`post` → `caller`、`post` → `ai`。機能同士の直接の依存は、これだけ。

**表の使われ方**（`adapter/pg` の各ファイルが触る表）:

| ファイル | 表 |
|---|---|
| account / identity / reset / verify / apikey | refresh_tokens・identities・password_resets・email_verifications・api_keys、と `users` |
| follow / user / post（ai の検索を含む） | follows・posts・likes・moderations、と `users` |
| package main（認証のミドルウェア） | api_keys（キーから持ち主を引く）、users の `token_generation`（世代の確認） |

- **共有されているのは `users` 表だけ**。社会の側（follow・user・post）の SQL が `password_hash`・`token_generation`・`email` を触る箇所は 0。認証の側が `display_name`・`bio`・`is_private` を使うのは、登録の時の INSERT と、`Me` を返す所だけ
- `users` を触る SQL の数: follow 3・user 4・post 5（社会）／account 4・identity 5・reset 3・verify 3（認証）
- 見える範囲（`canSeeSQL`）は follows・users・posts・likes を使うが、社会の側で閉じる

## 境界の案（まだ決めない。ステップ1で確かめる）

| モジュール | 機能 | 持つ表 |
|---|---|---|
| account（誰か） | account・identity・apikey・reset・verify、と認証のミドルウェア | users の認証の列（password_hash・email・token_generation）、refresh_tokens・identities・api_keys・password_resets・email_verifications |
| social（何を見せるか） | follow・user〔プロフィール〕・post・ai | プロフィールの列（display_name・bio・is_private）、follows・posts・likes・moderations |

2つのモジュールをまたぐ所（論点）:

1. **登録**（パスワード・Google）で、認証の側が利用者を作る時に、社会の側のプロフィールも要る
2. **`users.name`**（一意）は、ログインの名前であり、画面の `@name`。どちらの持ち物か
3. 投稿の書いた人の名前・表示名を、投稿の一覧に添える（今は JOIN）。表を分けると、JOIN が使えなくなる所
4. `POST /users` が返す `Me`（bio・isPrivate・createdAt を含む）は、認証の側が作る応答に、社会の側の列が入る
5. 認証のミドルウェアが ctx に入れる「誰か」は、今のまま（id と名前）で、社会の側は受け取るだけ

## 進め方（案）

1=境界の確認と、横断の一覧（上の論点を SQL と呼び出しの数で測る）、2=モジュールの置き場所を決めて、Go の `internal` で境界を作る（コンパイラが止めるかを確かめる）、3=`users` 表を分けるか決め、表の持ち主を DB の権限（スキーマ・ロール）でも強制できるか試す、4=横断の呼び出し（登録→プロフィール）を、同期の口／同じトランザクション／通知で試し、失敗した時の振る舞いを見る、5=動きが変わらないことの確認、6=まとめ（分けない判断のコスト表と、マイクロサービスにする時に足りないもの）

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| Go の `internal` ディレクトリは、モジュールをまたぐ import をコンパイラが止めるか（day35 では、core → adapter はコンパイラが止めなかった） | |
| `users` 表を分けた時、どの SQL が JOIN から別の問い合わせ・別の口に変わるか（社会の側で `users` を使う 9 箇所） | |
| 表の持ち主を、DB の権限（スキーマ・ロール）でも強制できるか（day13 の GRANT、`002_bff.sql` の別ユーザーが近い） | |
| 登録→プロフィール作成を、同じトランザクション／別々にした時、片方が失敗した時の状態 | |
| 動きは変わらないか | |
| 重さ（day35 の終わりは 54 ファイル・5678 行、core のインターフェース 38 個・91 メソッド） | |

## 次のセッションの始め方

- ブランチは `day36-modular-monolith`（作成済み・未 push）。AGENTS のとおり、ステップごとにコミットし、PR を作る時に push する
- **ベースラインを先に取る**（移す前の動き）: `products/sns` で `PWNED_PASSWORDS_URL=off docker compose up -d --build db mailpit api` のあと、`AFTER=<置き場> day035/compare.sh`（`BASE` を付けない。特性テスト・リセット・day32 の3本を流して出力を置く）。移した後は `BASE=<置き場> AFTER=<別の置き場> day035/compare.sh` で突き合わせる。準備で、同じコードを2回流して同じ出力になることを確かめた
- 本物の DB のテスト: `TEST_DATABASE_URL=postgres://app:app@127.0.0.1:5436/sns go test -race ./...`（`products/sns/api` で。db の起動が要る）
- 依存の検査は [internal/archtest](../products/sns/api/internal/archtest/arch_test.go)。モジュールの規則に書き直す・足す
- 特性テストの揺れ: `change-email.mjs` の「リセットの宛先」の2行は、`compare.sh` が比べる所から外している。部品の「まとめて」の並び順は、SQL に `ORDER BY` がなく実行ごとに変わるので、`behavior.mjs` が名前でそろえて出すようにした（準備で見つけた）
- day35 の続きの案（アイデアメモ「アプリの中の構造」）: 認証のミドルウェア・回数の制限・計装・版の変換は package main に残っている。アカウントのモジュールに入れるか、全体にかかる所として別にするかも、境界の話に含まれる
