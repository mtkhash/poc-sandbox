# day36: モジュラーモノリス

アイデアメモ「システムの分け方」のうち、**モノリス → モジュラーモノリス**まで。SNS（[products/sns/](../products/sns/README.md)）の Go の API を、デプロイは1つのまま、モジュールの境界を作って分ける。マイクロサービスに分けるところは扱わない（「分けない判断」と、分ける時に何が足りないかを、まとめで書く）。

## ステータス

完了（ステップ1〜6）。PR はこれから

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
- `users` を触る SQL の数（ステップ1で数え直した）: follow 4・user 4・post 5（社会、計13）／account 4・identity 5・reset 3・verify 3・package main 2（認証、計17）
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

## ステップ1: 境界の確認と横断の一覧

境界の案（account / social）のまま、`users` を触る SQL を **何の列を何のために使うか** で分けて数えた。

**社会の側が `users` から取るもの（13 箇所）**

| 用途 | 使う列 | 箇所 |
|---|---|---|
| 名前 → id の解決 | id（と `is_private`） | follow の相手の解決・承認・拒否（3）、post の `Visibility`（1）、user の `Profile`（1）、ai の `u.name = $3`（1） |
| 行に名前・表示名を添える JOIN | name・display_name | `postSelect`（Get・タイムライン・その人の投稿・AI の検索の4問い合わせ）、post の投稿者の名前（1）、follow の申請一覧（1）、user の `Parts`（1） |
| 見える範囲 `canSeeSQL` | id・`is_private` | user `Profile`、post の Get・投稿者の id・投稿者の名前・`Visibility`・`LikeParts`、ai の検索（計7） |
| 自分のプロフィールの読み書き | display_name・bio・is_private・created_at | user の `Me`・`Update`（2） |

- 社会の側が認証の列（password_hash・email・token_generation）を触る SQL は 0 のまま。社会の側が要る `users` の列は **id・name・display_name・is_private**（と、自分のプロフィールの bio・created_at）
- `users` を分けると変わるのは、`users` と JOIN している所（`postSelect` の4問い合わせ、投稿者の id/名前、`LikeParts`、申請一覧、`canSeeSQL`）。**`name` が両方の側で要る**（認証は「ログインの名前」、社会は `@name` と投稿の書いた人）のが、分け方のいちばん重い論点

**認証の側が社会の列を使う所（論点1・4）は2つの入口だけ**

- パスワード登録 `pg.Account.Create`（`INSERT INTO users (name, display_name, password_hash) … RETURNING` で 6 列を返し、`account.Me` に詰める）
- Google 登録 `identityTx.CreateUser`（`INSERT INTO users (name, display_name)`）
- 登録で社会の側から要るのは **display_name だけ**。bio・is_private は既定値、created_at は `users` 自身の列。`Me` の応答（`POST /users`）に載る bio・isPrivate は、登録の直後は必ず既定値（空・false）
- 今も `account.Me` と `user.Me`、`scanAccountMe` と `scanMe` が別の型・別の関数で重複している（`meColumns` だけが pg パッケージで共有）。境界を作ると、この共有が最初に切れる所

**論点ごとの見立て（ステップ2以降で確かめる）**

| 論点 | 測ったこと | 見立て |
|---|---|---|
| 1 登録 | 入口は2つ。社会の側に渡すのは display_name だけ | 登録のトランザクションで social の行も作る形（ステップ4で、同期の口／同じトランザクション／通知を比べる） |
| 2 `users.name` | 認証 17 箇所・社会 13 箇所の両方で使う | 認証側が持ち主。社会は id で持ち、名前は口か JOIN で引く（ステップ3） |
| 3 JOIN | 投稿の書いた人の添え付けは 4 問い合わせ＋ `Parts` | 表を分けるなら、`Parts` 相当の口で一括に引く形（N+1 を避ける） |
| 4 `Me` | 登録の応答に載る社会の列は既定値 | 認証の側が display_name 以外は固定値で返しても動きは変わらない（確かめる） |
| 5 「誰か」 | `caller.Caller`（id・name）。認証 → ctx → 社会は受け取るだけ | 今のまま。`caller` は共有の小さな型として残す |

**横断のあるまま残る依存**: `post → ai`（要約の道具）、`apikey・follow・user・post → caller`、`account・apikey・reset・verify → token`。後者2つは「共有の小さな型」で、モジュールの境界の外に置く。

ベースライン（移す前の動き）は、`day035/compare.sh` を `BASE` なしで流して取った。

## ステップ2: モジュールの置き場所と `internal` の境界

`core`・`adapter` を機能ごとの分け方から、モジュールごと（account・social）に組み替えた。モジュールの中身は `<module>/internal/` の下に置き、外には口のパッケージ（`internal/account`・`internal/social`）だけを出す。

**置き場所**

| 場所 | 中身 | 外から見えるか |
|---|---|---|
| `internal/account/account.go` | 口: `Deps`・`Module`・`New`、認証のミドルウェア用の `AuthenticateKey`・`TokenGeneration` | 見える（package main が使う） |
| `internal/account/internal/core/` | account・apikey・identity・reset・verify・token | account の中だけ |
| `internal/account/internal/adapter/` | `pg`（5 ファイル）・`httpapi`・`google`・`password` | account の中だけ |
| `internal/social/social.go` | 口: `Deps`・`Module`・`New`（AI の設定と有効かどうかを持つ） | 見える |
| `internal/social/internal/core/` | follow・user・post・ai | social の中だけ |
| `internal/social/internal/adapter/` | `pg`（follow・user・post・ai・visibility）・`httpapi`・`claude` | social の中だけ |
| `internal/shared/` | `caller`（共有の「誰か」）・`httpenv`（`Env`）・`fake`（テストの偽物） | どちらからも |
| `internal/adapter/` | `smtp`・`hibp`・`nextjs`（どのモジュールの口も満たさない外の相手） | package main が作って渡す |
| package main | `wire.go`（口に部品を渡す）・`auth.go`（ミドルウェア）・`limits.go` など | — |

- 型は別名で出す（`account.User`・`account.Tokens` など）。口のメソッドを持つ `*httpapi.XxxAPI` は `Module` に埋め込み、server が `*accountModule`・`*socialModule` を埋め込む（StrictServerInterface を満たす）
- 共有していた `pg.go`・`problem.go` は、モジュールごとに複製した（`isUnique` 5 行、`problem` の 30 行）。`meColumns` も account の `pg` に複製（論点4の登録の応答の列）

**コンパイラが止めるか（一時ファイルで試した）**

| import する側 → される側 | 結果 |
|---|---|
| social の中 → `account/internal/core/token` | 止まる（`use of internal package … not allowed`） |
| package main → `account/internal/core/token` | 止まる |
| social の中 → 口 `internal/account` | **止まらない**（公開のパッケージなので） |
| account の core → account の adapter（モジュールの中の逆向き） | 止まらない（day35 と同じ） |

止まらない2行は archtest で受け持つ。`TestModulesDoNotKnowEachOther`（別モジュールの口も中身も import しない）・`TestInsideDoesNotImportItsOwnFacade`・`TestSharedDoesNotKnowModules` を足し、core・adapter の既存の規則は新しい置き場所に直した。わざと違反を置いて、検査が落ちることを確かめた。

**最初に止まったのは認証のミドルウェア**: `auth.go` が `account` の `apikey.Prefix`・`token.Hash` を import していて、コンパイルが落ちた。`api_keys` を引く SQL（`apikeys.go`）と `users.token_generation` を引く SQL（`auth.go`）が package main にあったので、account の口の `AuthenticateKey`・`TokenGeneration` に移した（SQL は `pg.APIKey.Owner`・`pg.Account.Generation`）。ミドルウェアが `users`・`api_keys` を直接触ることはなくなり、package main の SQL は 0 になった。

**分けて起きたこと**: 本物の DB のテスト（`pg_test.go`）を account と social に分けたら、2つのパッケージが並行で同じ DB を使い、片方の後片付け（`name LIKE 'pgt%'` の DELETE）がもう片方の利用者を消して 1 本落ちた。名前の頭をモジュールごと（`pga`・`pgs`）に分けて直し、5 回続けて通った。

**動き**: `day035/compare.sh` で、移す前（準備で取ったもの）と突き合わせて、behavior・holes・edges・change-email は同じ。reset-api は、取っておいたベースラインがメールの受信の前に落ちた記録だった（実行ごとの揺れ）ので、移す前のコミットを別の作業ツリーで動かして取り直し、同じだった。api の ERROR ログは 0。Go のテストは `-race` で全部通る（本物の DB を含む）。

**重さ（`internal` のテスト以外）**: 42 ファイル・3975 行 → 46 ファイル・4311 行（+4 ファイル・+336 行。口 2 つが 239 行、複製した `pg.go`・`problem.go`、`apikey` の `Owner`）。package main は 1703 → 1590 行。

## ステップ3: `users` を分けるか決め、表の持ち主を DB の権限で強制する

**決めたこと: `users` 表は分けない。列ごとの権限（`GRANT … (列)`）で持ち主を分ける**（[009_module_roles.sql](../products/sns/db/migrations/009_module_roles.sql)）。それまでの API は DB の superuser（`app`）で動いていて、コードで止めても DB は何も止めなかった。ロール `sns_account`・`sns_social` を作り、API は2つの接続（`DATABASE_URL_ACCOUNT`・`DATABASE_URL_SOCIAL`。なければ `DATABASE_URL`）でモジュールに渡す。

| 表・列 | sns_account | sns_social |
|---|---|---|
| users の id・name・created_at | 読む | 読む |
| users の password_hash・email・token_generation | 読む・書く（INSERT は password_hash だけ） | **読めない・書けない** |
| users の display_name・bio・is_private | 読む。書くのは登録の INSERT の display_name だけ | 読む・書く |
| users の行の作成・削除 | 作成のみ（name・display_name・password_hash） | どちらもなし。削除は誰にもなし |
| refresh_tokens・identities・api_keys・password_resets・email_verifications | 全部 | なし |
| follows・posts・likes・moderations | なし | 全部 |

- 2つのモジュールをまたぐ所が、権限の表にそのまま出た: account が **登録の INSERT で display_name を書く**ことと、**登録の応答 Me のためにプロフィールの列を読む**こと（論点1・4）。ここは消さずに、表に見えるまま残した
- 分けない理由: 分けると（`account.users` と `social.profiles`）`name` と `created_at` の写しが social に要り、登録で両方を作る整合（ステップ4）が先に要る。一方、守りたいのは「social が password_hash・email・token_generation を読み書きできない」「account が投稿・フォローを触れない」で、これは列ごとの権限で足りる。JOIN は消えず、社会の側の 13 箇所の SQL は変えていない。表を分けるのは、DB をモジュールごとに分ける時の前提で、まとめで扱う

**確かめたこと**

- [day036/check-grants.sh](check-grants.sh) が、ロールで SET ROLE して1文ずつ流す（ROLLBACK するのでデータは変わらない）。**通るべき 10 文は通り、断られるべき 18 文は `permission denied` で断られた**。断られた文は、social から password_hash・email・token_generation の読み書き・`SELECT *`・利用者の作成と削除・account の表の読み書き、account から bio・is_private の書き込み・登録での bio の指定・利用者の削除・social の表の読み書き
- 本物の DB のテスト（account 4 本・social 2 本）を、テストする側だけロールの接続（`TEST_ACCOUNT_DATABASE_URL`・`TEST_SOCIAL_DATABASE_URL`）にして流して全部通る。`token_generation` の UPDATE の権限を外すと、リセットのテストが `permission denied for table users` で落ちる（ロールの接続で動いている証拠）。CI にも同じ環境変数を足した
- API を2つのロールで動かし（`pg_stat_activity` に `sns_account`・`sns_social` の接続が各 1）、`day035/compare.sh` の 5 本はベースラインと同じ、API の ERROR ログは 0、API 由来の `permission denied` は 0
- 見つけた欠点・限り: ① 表の持ち主（owner）は `app` のまま。マイグレーションは superuser で流すので、権限は「実行時の接続」にだけ効く ② 接続が2組になる（プールが2つ） ③ `name` は両方が読む列なので、DB は「どちらの持ち物か」を表せない（論点2は、ここでは未解決のまま共有）

## ステップ4: 登録 → プロフィールの渡し方（同期の口／同じトランザクション／知らせ）

ステップ3で `users` を分けないと決めたので、本番のコードには横断がまだない（同じ行に書くため）。**表を分けた場合**（`account.users` と、`name` の写しを持つ `social.profiles`）を捨て用の DB に作り、失敗を注入して、2つの表がどう残るかを見た（[day036/step4/](step4/)。`step4/run.sh`。account・social は別のロールで繋ぎ、相手の表は触れない）。

| 渡し方 | 社会の側が失敗した時 | account が途中で落ちた時 | 見えた性質 |
|---|---|---|---|
| A 同期の口（commit の後に呼ぶ） | 登録はあるのにプロフィールがない。同じ名前でやり直すと 409 で**詰む** | プロフィールはできているのに、クライアントにはエラー（やり直すと 409） | 結果が曖昧で、手で直す所が残る |
| A2 A＋補償（失敗したら account の行を消す） | 行が消えて、やり直せる | — | 補償の DELETE も失敗すると A と同じ状態に戻る（補償は失敗しうる） |
| B1 同じトランザクション・account の接続から social の表に直接 | `permission denied`（登録できない） | — | ステップ3の権限と両立しない |
| B2 同じトランザクション・social の関数（口）を呼ぶ | 両方巻き戻り、やり直すと成功 | commit の前に落ちると両方巻き戻る | 常に「両方ある」か「両方ない」 |
| C outbox（account が自分の表に知らせを同じトランザクションで書き、別の処理が social に渡す） | 登録は成功。social が戻るまでプロフィールがない。戻ってから配達され揃う | 渡した後・印を付ける前に落ちると、もう一度渡す（冪等なので行は1つ） | 揃うまでの間がある。至る所で「プロフィールがない」を許す必要 |

- **B2 の「口」は DB の関数**（`social.create_profile`）。`SECURITY DEFINER` で social の権限で動かし、account には EXECUTE だけ渡す。ステップ3の「相手の表は触れない」を保ったまま、1つのトランザクションにできた。ただし関数は DB の中に置く決まりになり、DB を分けたら使えない。実験では関数の持ち主が superuser（`app`）だったので、実際には social の表だけを持つロールを持ち主にする
- **同じトランザクションは、2つのモジュールが同じ DB・同じ接続を使う前提**。今の構成（1つの DB・account の接続）では成り立つが、モジュールごとの接続（ステップ3）の中に、相手のモジュールの SQL が入り込む
- **C は DB を分けても成り立つ**（知らせの箱は account の表、配達は social の口を呼ぶだけ）。代わりに、揃う前の状態（ログインできるのにプロフィールがない）を、画面と API で許す必要がある。配達は少なくとも1回で、受ける側を冪等にする
- **判断**: 1つの DB の間は **B2（同じトランザクション＋社会が出す口）**。表を分けるなら、社会の側が出す口を1つの関数にして、account が同じトランザクションの中で呼ぶ。DB を分ける（サービスにする）時に **C** へ替える。A は失敗後の状態が残るので採らない
- 論点の見直し: 論点1（登録）は上の判断。論点3（JOIN）は、`name` の写しを social が持つので social の中の JOIN は残る。論点2（`name`）は、登録の時に account → social へ写し、名前を変える機能が入ったらこの写しの更新が増える（今は名前の変更はない）

## ステップ5: 動きは変わらないか・重さ

- `day035/compare.sh` を移す前のベースラインと突き合わせて、behavior・reset-api・holes・edges・change-email の5本が全部同じ。api の ERROR ログは 0
- `go vet`・gofmt はきれい。`go test -race ./...` は全部通る。本物の DB のテストは、テストする側をロールの接続（`TEST_ACCOUNT_DATABASE_URL`・`TEST_SOCIAL_DATABASE_URL`）にして通る。`check-grants.sh` は「全部、期待どおり」
- 重さ（oapi・archtest・テストを除く本体）: 54 ファイル・5678 行 → 58 ファイル・5912 行（+4 ファイル・+234 行）。core のインターフェースは 35 個のまま（ステップ2の前後で同じ数え方）。増えたのは口 2 つと、account・social それぞれの `pg.go`・`problem.go` の複製、`apikey` の `Owner`

## まとめ（ステップ6）

**やったこと**: SNS の Go の API を、デプロイ・DB は1つのまま account と social のモジュールに分けた。境界は Go の `internal`（コンパイラ）、口の import と core → adapter は archtest、表の持ち主は列ごとの GRANT と2つのロールの接続で守る。動きは移す前と同じ（5本の突き合わせ）。

**分けない判断のコスト**（`users` を1つの表のままにして得たもの・払ったもの）:

| | 内容 |
|---|---|
| 得た | SQL の変更なし（社会の 13 箇所の JOIN はそのまま）。登録は1つのトランザクションで済む。`name` の持ち主の論点を先送りできる |
| 払った | 2つのモジュールが `users` を共有する（列の権限で触れる列を分けるだけ）。DB を分ける時は表の分割・`name` の写し・JOIN の書き直しが残る |
| 重さ | +4 ファイル・+234 行。インターフェースの数は増えない |

**スキーマ分割＋ビュー**: 表を分けない限り、スキーマを分けても見える先は同じで、守りは列の GRANT で足りた。別スキーマの表を読むビューは、既定では作った人の権限で動くので（PG15 以降は `security_invoker` で呼ぶ人の権限にできる）、権限の境界が曖昧になる。表を分ける時に、スキーマ＋ロールを足す。

**マイクロサービスにすると足りなくなるもの**:

| 今 | サービスに分けると | 代わりに要るもの |
|---|---|---|
| 同じトランザクション（B2） | 使えない | outbox（C）＋受ける側の冪等＋再送 |
| 常に揃っている | 揃うまでの間がある | 「プロフィールがない」を許す画面と API |
| 関数呼び出し | ネットワーク呼び出し（失敗・遅延） | タイムアウト・リトライ・冪等キー |
| 補償が失敗しない前提 | 補償も失敗する（A2） | 状態を表に持つ・止まった件数の警告・定期的な突き合わせ・手順書 |
| 1つのログ・1つのトレース | 横断する | 相関 ID・分散トレース（day34 の計装の延長） |

失敗パターンごとに要る運用は、①補償も失敗＝リトライして止まった印を付け人に回す、②片方だけ成功で通知が落ちる＝outbox で再送、③落ちて応答がない＝冪等キーと結果の問い合わせ、④二重配達＝受ける側を冪等に、⑤順序の入れ替わり＝版番号で古いものを捨てる、⑥誰も気づかない＝状態の表と突き合わせと警告。実験で確かめたのは①〜④で、⑤⑥は一般論。

**残った論点**: `name` の持ち主（名前変更の機能が入ったら、写しの更新が要る）。

## 進め方（案）

1=境界の確認と、横断の一覧（上の論点を SQL と呼び出しの数で測る）、2=モジュールの置き場所を決めて、Go の `internal` で境界を作る（コンパイラが止めるかを確かめる）、3=`users` 表を分けるか決め、表の持ち主を DB の権限（スキーマ・ロール）でも強制できるか試す、4=横断の呼び出し（登録→プロフィール）を、同期の口／同じトランザクション／通知で試し、失敗した時の振る舞いを見る、5=動きが変わらないことの確認、6=まとめ（分けない判断のコスト表と、マイクロサービスにする時に足りないもの）

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| Go の `internal` ディレクトリは、モジュールをまたぐ import をコンパイラが止めるか（day35 では、core → adapter はコンパイラが止めなかった） | 中身（`<module>/internal/…`）への import は、別モジュールからも package main からも止まる。口のパッケージへの import と、モジュールの中の core → adapter は止まらず、archtest で受け持つ（ステップ2） |
| `users` 表を分けた時、どの SQL が JOIN から別の問い合わせ・別の口に変わるか（社会の側で `users` を使う箇所） | 数え直して社会は 13 箇所（準備では 12）。要る列は id・name・display_name・is_private の4つ（ステップ1）。分けない判断にしたので SQL は変えていない（ステップ3） |
| 表の持ち主を、DB の権限（スキーマ・ロール）でも強制できるか（day13 の GRANT、`002_bff.sql` の別ユーザーが近い） | できた。スキーマは分けず、列ごとの GRANT で足りた（ステップ3）。断られるべき 18 文は断られ、通るべき 10 文と API・テストは通る |
| 登録→プロフィール作成を、同じトランザクション／別々にした時、片方が失敗した時の状態 | 別々（A）は片方だけ残り、同じトランザクション（B2）は両方ある／両方ない、知らせ（C）は揃うまでの間がある（ステップ4の表） |
| 動きは変わらないか | 変わらない。5 本の突き合わせは全部同じ、ERROR ログ 0、`-race` のテストと権限の検査も通る（ステップ5） |
| 重さ（day35 の終わりは 54 ファイル・5678 行、core のインターフェース 38 個・91 メソッド） | 58 ファイル・5912 行（+4・+234）。core のインターフェースは 35 個で増減なし（ステップ5） |

## 次のセッションの始め方

- ブランチは `day36-modular-monolith`（作成済み・未 push）。AGENTS のとおり、ステップごとにコミットし、PR を作る時に push する
- **ベースラインを先に取る**（移す前の動き）: `products/sns` で `PWNED_PASSWORDS_URL=off docker compose up -d --build db mailpit api` のあと、`AFTER=<置き場> day035/compare.sh`（`BASE` を付けない。特性テスト・リセット・day32 の3本を流して出力を置く）。移した後は `BASE=<置き場> AFTER=<別の置き場> day035/compare.sh` で突き合わせる。準備で、同じコードを2回流して同じ出力になることを確かめた
- 本物の DB のテスト: `TEST_DATABASE_URL=postgres://app:app@127.0.0.1:5436/sns go test -race ./...`（`products/sns/api` で。db の起動が要る）
- 依存の検査は [internal/archtest](../products/sns/api/internal/archtest/arch_test.go)。モジュールの規則に書き直す・足す
- 特性テストの揺れ: `change-email.mjs` の「リセットの宛先」の2行は、`compare.sh` が比べる所から外している。部品の「まとめて」の並び順は、SQL に `ORDER BY` がなく実行ごとに変わるので、`behavior.mjs` が名前でそろえて出すようにした（準備で見つけた）
- day35 の続きの案（アイデアメモ「アプリの中の構造」）: 認証のミドルウェア・回数の制限・計装・版の変換は package main に残っている。アカウントのモジュールに入れるか、全体にかかる所として別にするかも、境界の話に含まれる
