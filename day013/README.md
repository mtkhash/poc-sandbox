# day13: day1トラッカーのDB化（Supabase / Firebase）

day1の進捗トラッカー（素のHTML/CSS/JS。データは localStorage と手元のJSON）を、BaaSのDBに載せ替える。**自前のAPIサーバーを書かず、ブラウザから直接DBを読み書きする代わりに、「誰が何をできるか」をDBの側（SupabaseのRLS / FirebaseのSecurity Rules）に書く**作り方を、day6（React → Go API → PostgreSQL）と比べる。同じトラッカーを Supabase（PostgreSQL）と Firebase（Firestore）の両方で動かす。

## ステータス

完了（2026-10-12〜2026-10-13）

## 方針

- day1のコードは `day001/` に残し、`day013/` にコピーして書き換える。ビルドなし（SDKはCDNのESMで読む）は保つ
- notesは非公開なので、**GitHubでログインした自分だけが読み書きできる**ようにし、ログインしていない人・別のアカウントから読めないことを、ブラウザの外（curl）からも確かめる
- ブラウザに配るキー（Supabaseの publishable キー、Firebaseの設定値）は秘密ではない。守りはキーではなくRLS / ルールにある。管理用のキー（Supabaseの secret キー、Firebaseのサービスアカウント）は、ブラウザにもリポジトリにも置かない
- プロジェクトのURLとキーは `day013/config.js`（gitの対象外。見本は `config.example.js`）に置く

## ステップ1: 準備（Supabase）

リージョンは Tokyo（`ap-northeast-1`）。無料枠は、プロジェクト2つ・DB 500 MB・APIのリクエスト無制限。**1週間使わないとプロジェクトが一時停止する**（データは残るが、ダッシュボードから戻すまで動かない）。

作成画面の Security の設定:

- **Enable Data API: オン**（`supabase-js` はこのAPI（PostgREST）で読み書きする）
- **Automatically expose new tables: オフ**: オンだと、作ったテーブルに `anon`・`authenticated` の権限が自動で付く。`GRANT` は自分で書く
- **Enable automatic RLS: オン**（RLSの有効化を書き忘れた時の安全網）

Supabaseの守りは2段ある。**`GRANT`（テーブル単位: どのロールが触れるか）** と **RLS（行単位: どの行が見えるか）**。

GitHubのOAuth Appを作り、Client ID と Secret をSupabaseの画面に直接入れた（Secretはチャットにもリポジトリにも出さない）。

- 以前の「Authorization callback URL」は「**Redirect URI**」になっていた（値は `https://<project-ref>.supabase.co/auth/v1/callback`）
- Allow wildcard matching: オフ（戻し先の範囲を広げない）、Enable Device Flow: オフ（使わない）
- **Expire user access tokens: オン**: GitHubがSupabaseに渡すトークンに8時間の期限を付ける。このトークンは `provider_token` としてブラウザのセッションにも届くので、漏れた時の被害を短くする

## ステップ2: テーブルとRLS

`supabase/migrations/` のSQLを、ダッシュボードの SQL Editor で流した（最後のクエリの結果しか表示しないので、確認のクエリは1つずつ）。

- `days`: 主キーは `(user_id, day)`。`day` は1〜101、`status` は4つの値だけをCHECK制約で受け付ける（APIサーバーがないので、入力の検証はDBに置く）
- `user_id` の既定値は `auth.uid()`（クライアントは自分のIDを送らない）。`updated_at` はトリガーでDBが付ける
- `GRANT`: `authenticated` に `select` / `insert` / `update` だけ（101行は固定なので `delete` は許さない）。`anon` には何も許さない
- RLS: 自分の行だけを読む・作る・変える3つのポリシー。`update` の `with check` で、`user_id` を他人に書き換えることも防ぐ

### anon・authenticated・service_role

day6では、Go APIが1つのDBユーザーでつなぎ、権限をGoのコードで判定していた。Data APIは、権限のほとんどない `authenticator` ロールでつなぎ、**リクエストに付いたキー・トークンを見てロールを切り替えてから**SQLを実行する。

| リクエストに付いているもの | ロール |
|---|---|
| publishable キーだけ | `anon`（ログインしていない人） |
| publishable キー + ログインしたユーザーのJWT | `authenticated`。`auth.uid()` はJWTの `sub` を読む |
| secret キー | `service_role`（RLSを無視できる） |

### ログインなしで叩く

`GET`・`POST /rest/v1/days` とも、HTTP 401 `42501 permission denied for table days`。止めたのは1段目の `GRANT`（RLSで止まるなら、読み取りは空の配列 `[]` になる）。エラーの `hint` は `GRANT SELECT ON public.days TO anon;` を勧めてくるが、エラーを消す方法を機械的に示しているだけで、従うと1段目が開く。

### 自動公開をオフにしても、4つしか外れない

`information_schema.role_table_grants` で見ると、3つのロールに `TRUNCATE`・`REFERENCES`・`TRIGGER` が残っていた。オフで外れるのは `SELECT`/`INSERT`/`UPDATE`/`DELETE` だけ。`TRUNCATE`（全行を一度に消す）には**RLSが効かない**ので、使わない権限も外した（`20261012000100_revoke_unused_privileges.sql`）。**設定の名前と中身が一致しないことがあるので、変えたら実際の状態を見る**。

## ステップ3: ログインと読み書き、RLSの実験

- `supabase-js` 2.117.3 をCDNから版を固定して読む
- 読み込み: ログイン中は `days` を読み、行がない日は未着手で埋める。ログインしていない時はサンプルデータを見るだけ
- 保存: `upsert`（`user_id` は送らず、DBの既定値に任せる）。insert と update の両方のポリシーが要る
- **PKCE**（`flowType: "pkce"`）: ログイン後のリダイレクトに、トークンではなく一度きりのコードを載せ、ログインを始めたブラウザにしかない値と一緒にトークンと交換する（既定の implicit では、トークンがURLに載る）
- DBの値を `innerHTML` に入れる所をエスケープした（セッションのトークンが localStorage にあるので、XSSがあれば読まれる）

### クエリは「全件」で、絞っているのはDB

アプリの読み込みは `select(...).order("day")` で、`user_id` での絞り込みを書いていない。RLSが有効なテーブルでは、PostgreSQLがポリシーの条件（`auth.uid() = user_id`）を足して実行する。`auth.uid()` はSupabaseが署名を確かめたJWTから来るので、ブラウザの側で他人を名乗れない。**アプリに `.eq("user_id", 自分)` と書いても「頼み方」にすぎず、守りにならない**（条件を外したリクエストをcurlで送れる）。day6では、`WHERE` はサーバーの責任で、ブラウザは変えられなかった。

### RLSの実験

テスト用のユーザーを作り、その人の行（Day 50、「中断」）を1つ入れて、自分のアプリから見えるかを比べた（`supabase/experiments/step3_rls.sql`。SQL Editorの Role の切り替えで、そのユーザーとしてSQLを実行できる）。

| 実験 | ログインなし（curl） | 自分のアプリの Day 50 |
|---|---|---|
| 普段 | 401 | 未着手（見えない） |
| RLSを無効にする | 401（`GRANT` で止まる） | **中断（他人の行が自分のデータとして混ざる）** |
| 読むポリシーを `auth.uid() is not null`（ログインしていれば誰でも）にする | — | **中断（RLS enabled のままでも見える）** |

- **2段の守りは独立している。ログインなしで確かめても、RLSの穴には気づけない。ログインした別のユーザーから見る**必要がある
- 確かめるのは「RLSが有効か」ではなく、ポリシーの中身（`pg_policies`）と、別のユーザーから何が見えるか。ポリシーは操作ごとに別なので、操作ごとに

**UPDATEの `using` と `with check`**:

| 試したこと | 結果 |
|---|---|
| 自分の行の `user_id` をテストユーザーにする | `new row violates row-level security policy` |
| テストユーザーの Day 50 を書き換える | `No rows returned`（エラーではなく0行） |

`using` は「変える前にどの行を変えられるか」、`with check` は「変えた後の行が満たすべき条件」。他人の行は最初から見えない行なので、**「存在しない」と「権限がない」が区別できない**。外から探られない代わりに、アプリからは「保存したつもりで何も変わっていない」に気づけない（`update` を使うなら行数を確かめる）。

テストユーザーと Day 50 は、RLSの目印として残す（自分の画面に Day 50 の赤が出たらおかしい）。

### 誰がログインできるか

- テストユーザーのパスワードは緩い。SupabaseはメールとパスワードでのログインとサインアップがEmailプロバイダーとして既定で有効なので、外からテストユーザーとしてログインでき、ポリシーを間違えた時の踏み台になる。**Emailプロバイダーを無効にした**（ログインは HTTP 422 `email_provider_disabled`、パスワードを確かめる前に断る）
- **新しいユーザーの登録を止めた**: GitHubログインは、初めてのアカウントでもその場でユーザーが作られ、誰でも `authenticated` になれる

### RLSは新しい技術ではない

Oracle の VPD（8i、1999年ごろ）、SQL Server の Row-Level Security（2016）、PostgreSQL の RLS（9.5、2016年）。業務システムで見かけないのは、アプリのサーバーが1つのDBアカウント（接続プール）でつなぎ、権限をコードの `WHERE` で判定するから（DBはどのエンドユーザーのクエリかを知らない）。Supabaseは、ブラウザが間にコードを挟まずにDBへ投げるので、最後の線をDBにしか引けない。

## ステップ4: データ移行

day1のデータの `date` は、day1だけ 2026-09-20 で開始日（09-21）とずれていた。

- **day1のコードのタイムゾーンのバグ**: `new Date("2026-09-21T00:00:00")` は日本時間の0時で、`toISOString()` でUTCにすると前日の15時になり、日付が全部1日前になっていた
- **「予定の日」と「実際の日」が1つの列に混ざっていた**: 未着手の日はバグで1日前の予定の日、完了した日の一部は実際にやった日に書き換えた値

どちらも使っていないので、**日付は持たないことにした**（DBに列を作らず、アプリから日付の表示を外した）。実データは「JSONインポート」で入れ、自分の101行・完了12がday1のJSONと一致した。

## ステップ5: Firebase（Firestore + Security Rules）

- Sparkプラン（無料）。Firestoreの無料枠は、保存1 GiB・読み取り5万/日・書き込み2万/日。超えても課金されず、その日は止まる
- Firestore（Realtime Database は1つのJSONの木で持つ古い別のDB）、ロケーションは `asia-northeast1`（後から変えられない）
- **セキュリティルールは本番環境モード**（全部拒否）で始めた。テストモードは「30日間、誰でも読み書きできる」で始まり、RLSを無効にしたのと同じ状態を最初から作る
- GitHubのOAuth Appは、Supabase用とは別に作った（片方をやめる時に影響しない）

| | Supabase | Firebase（Firestore） |
|---|---|---|
| 守りの段 | `GRANT`（テーブル）と RLS（行）の2段 | ルールの1段だけ |
| 書く場所 | SQL（DBの中） | 専用のルールの言語 |
| 持ち主の表し方 | `user_id` の列 | パス（`users/{uid}/days/{day}`） |
| 管理用の鍵 | `service_role` はRLSを無視 | サービスアカウントはルールを無視 |

### 組み込み方

- 画面（`app.js`）は1つのまま、DBとログインを `backend-supabase.js` と `backend-firebase.js` に分け、`?backend=firebase` で切り替える。2つのファイルは同じ形の関数を出すので、差分がそのまま2つの違いになる
- ログインはポップアップ（リダイレクト方式は、authDomain とアプリのドメインが違うと、サードパーティのストレージの制限で失敗することがある）
- **ルール**（`firebase/firestore.rules`）に、Supabaseで `GRANT`・RLS・CHECK制約・トリガーに分けて書いていたことを、1つで書く:
  - `isOwner`: パスの `{uid}` が自分（RLSに当たる）
  - `isValidDay`: ドキュメントIDが `"1"`〜`"101"`
  - `isValidData`: フィールドは4つだけ（`hasOnly`）、`status` は4つの値、`updatedAt` は `request.time`（サーバーの時刻。トリガーの代わり）
- 101件のインポートは `writeBatch` で1回に（1件でもルールに引っかかると全体が失敗）

### ルールの実験

- ログインなしでFirestoreのREST APIを叩くと、403「Missing or insufficient permissions.」だけ。Supabaseはテーブル名と `GRANT` のヒントまで返した。外から探られにくい代わりに、原因が分かりにくい
- **ルールのプレイグラウンド**: 公開していない書きかけのルールで、「このユーザーがこのパスを get / create できるか」を試せ、条件を1つずつ評価したトレースで、どの条件で落ちたかが分かる。Supabaseでは本番のポリシーを壊してから戻したが、Firestoreは本番を壊さずに試せる

| 実験 | 結果 |
|---|---|
| 別のユーザーが自分の Day 1 を get | 拒否（`request.auth.uid == uid` が false） |
| 読むルールを「ログインしていれば誰でも」にして同じことをする | **許可**（uidは秘密ではないので、パスを組み立てれば読める） |
| `isAdmin: true` を足して create | 拒否（`hasOnly` が false） |
| `updatedAt` に自分で選んだ時刻を入れて create | 拒否（通るのは `serverTimestamp()` だけ） |

- **スキーマがないDBでは、中身の検証もルールの仕事**。Supabaseは表にない列をDBがエラーにするが、Firestoreは `hasOnly` を書かなければ知らないフィールドもそのまま保存される
- プレイグラウンドは一覧性が悪い（1つずつ手で入れる）。ルールを何度も確かめるなら、Firebase Emulator と `@firebase/rules-unit-testing` でテストをコードにする（見送った）

同時編集・リアルタイムの反映・オフラインは、1つの画面で使う道具なので試さなかった（Firestoreは `onSnapshot` とオフラインのキャッシュが標準、SupabaseはRealtimeを別に有効にし、オフラインは失敗する）。

## ステップ7: Claudeに編集してもらう運用

day1では「Claudeに `101projects-progress.json` を書き換えてもらう」運用だった。DBになると、何かの鍵をClaudeが読める場所に置くことになり、**その鍵でできることが、Claudeに（間違いや、読んだ文章に紛れた指示で）できてしまうことの上限になる**。

| 方法 | Claudeにできること |
|---|---|
| secret キーでREST | RLSを無視して全テーブル。ユーザーの管理も |
| `postgres` のパスワードで `psql` | DBのほぼ全部 |
| SupabaseのMCPサーバー | SQLの実行・マイグレーションなどプロジェクトの管理 |
| **専用のDBロール `tracker_editor`**（採用） | **`days` の自分の行を読む・変えるだけ** |

- `20261013000000_create_tracker_editor.sql`: ログインできる・同時接続2本まで。`GRANT` は `days` の `select`・`update` だけ。JWTなしで直接つなぐので `auth.uid()` がなく、RLSは自分のユーザーIDを書いて絞る
- パスワードはClaudeが乱数で作り、`day013/.env`（gitの対象外、権限 `600`）に直接書いた（画面に出さない）。マイグレーションのファイルに残らないよう、`alter role ... password` は別に流した
- 接続は Session pooler（Direct connection は無料プランではIPv6だけ）。`psql` は `brew install libpq`

| 試したこと（書き込みはトランザクションの中で試して rollback） | 結果 |
|---|---|
| 読む | 自分の101行だけ（テストユーザーの行は見えない） |
| 自分の Day 1 を変える | 1行 |
| テストユーザーの行を変える | 0行 |
| `user_id` を書き換える | RLSで拒否 |
| 行を作る・消す・`TRUNCATE` | `permission denied for table days` |
| RLSを外す・テーブルを作る・`auth.users` を読む | 拒否 |

Firebaseには、DBのロールに当たるものがない。管理用の鍵はルールを無視してプロジェクト全体に届く。**最小限の権限の鍵を作りやすいのはSupabase**。

## まとめ

| | Supabase（PostgreSQL + RLS） | Firebase（Firestore + ルール） | day6（自前のAPI） |
|---|---|---|---|
| データの形 | テーブル | コレクション → ドキュメント（スキーマなし） | テーブル |
| ブラウザから | クエリを組み立てて投げる | パスを指定して読み書き | 決まったAPIだけ |
| 誰が何をできるか | `GRANT` + RLS（SQL） | ルール（専用の言語） | Goのコード |
| 入力の検証 | 列の型・CHECK制約 | ルール（書かなければ何でも入る） | Goのコード |
| 拒否された時 | 401 + テーブル名 + ヒント | 403だけ | アプリが決める |
| 権限の確かめ方 | SQL Editor でなりすまして実行（本番） | プレイグラウンド（本番を壊さない） | テストのコード |
| 最小限の権限の鍵 | 専用のDBロールを作れる | 管理用の鍵はプロジェクト全体 | DBのユーザーを分ける |
| 無料枠 | **1週間使わないと一時停止** | 超えたらその日は止まる | 自分のマシン |

**データの形が決まっていて、権限を細かく分けたいならSupabase**、**画面の間ですぐ同期したい・オフラインでも動かしたいならFirebase**。どちらも、APIサーバーを書かない代わりに、守りの最後の線をDB（ルール）に引く。

- **BaaSの守りは、キーではなくDBの側にある**。アプリのクエリは「全件ちょうだい」で、絞っているのはDB
- **ログインなしで確かめても、RLSの穴には気づけない**。ログインした別のユーザーから見る。GitHubログインで誰でもユーザーになれるので、「ログインしていれば」は「誰でも」に近い
- **「存在しない」と「権限がない」は区別できない**（RLSの更新は0行、Firestoreは403だけ）
- **エラーのヒントに従うと穴が開く**（`GRANT SELECT ... TO anon`）
- **Claudeに渡す鍵も、人と同じく最小限に**

画面の項目名が案内と違う所が何度かあった（Redirect URI など）。画面の名前は変わるので、案内には「何をする設定か」を添える方がよい。

## 後片付け（2026-10-13）

- day13のアプリ（Supabase）で使える状態。day1の `101projects-progress.json` も残している（どちらを普段使いにするかは決めていない）
- Supabaseのプロジェクトは残す。テストユーザーと Day 50 は、RLSの目印として残す
- Firebaseは普段使いにしないので、プロジェクトごと削除し、Firebase用のOAuth Appも消した。`backend-firebase.js` と `firestore.rules` は比較の記録として残す（`?backend=firebase` では動かない）
