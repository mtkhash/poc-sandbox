# day13: day1トラッカーのDB化（Supabase / Firebase）

day1の進捗トラッカー（素のHTML/CSS/JS。データは localStorage と、gitの対象外の `101projects-progress.json`）を、BaaSのDBに載せ替える。**自前のAPIサーバーを書かず、ブラウザから直接DBを読み書きする代わりに、「誰が何をできるか」をDBの側（SupabaseのRLS / FirebaseのSecurity Rules）に書く**、という作り方を、day6（React → Go API → PostgreSQL）と比べる。同じトラッカーを Supabase（PostgreSQL）と Firebase（Firestore）の両方で動かし、RDBとドキュメントDBの違いも見る。

## ステータス

完了（2026-10-12〜2026-10-13）

## 位置づけ

- day1のコードは `day001/` に残し、`day013/` にコピーしてから書き換える（day1と見比べられるように）。うまくいったら、普段使いをday13に移すかを最後に決める
- 今のday1の困りごと: データが1台のブラウザ（localStorage）か、手元のファイルにしかない。別の端末からは見られず、UIで編集してもJSONファイルがあると次の読み込みで上書きされる
- 実データのnotesは非公開の前提。**GitHubでログインした自分だけが読み書きできる**ようにする。ログインしていない人・別のアカウントからは読めないことを、ブラウザの外（curlなど）からも確かめる
- ブラウザに配るキー（Supabaseのanon / publishableキー、Firebaseの設定値）は秘密ではない。守りはキーではなくRLS / Security Rulesにある。管理用のキー（Supabaseのservice_role / secretキー、Firebaseのサービスアカウント）は秘密で、ブラウザにもリポジトリにも置かない
- 依存ライブラリなし（ビルドなし）というday1の性質は、できれば保つ（SDKはCDNのESMで読む）。無理があればViteを入れる
- 両サービスの無料枠（DBの容量・リクエスト数・止まる条件。Supabaseの無料プロジェクトは使わないと一時停止する、など）を最初に確認する

## 進め方（案）

1. **準備**: Supabase・Firebaseでプロジェクトを作り、無料枠と、リージョン（東京があるか）を確認する。GitHubのOAuth Appを作る（コールバックURLはサービスごとに違うので、2つ要るかを確かめる）
2. **Supabase: テーブルとRLS**: `days` テーブル（`user_id`・`day`・`title`・`status`・`notes`・`updated_at`。`status` はCHECK制約、`(user_id, day)` を主キー）を作る。RLSを有効にし、「`auth.uid() = user_id` の行だけ読み書きできる」ポリシーを書く。マイグレーションのSQLはリポジトリに置く（Supabase CLI か、SQLのファイル）
3. **Supabase: ログインと読み書き**: `supabase-js` でGitHubログインし、`loadData` / `saveData` をDBの読み書きに置き換える。RLSを外す・ポリシーを間違えるとどうなるかをわざと試し、ログインなし（anonキーだけ）のcurlで何が返るかを見る
4. **データ移行**: `day001/101projects-progress.json` の101件を入れる（既存のJSONインポートのボタンを使うか、スクリプト）。day1の `date`（day1だけ 2026-09-20 で、`START_DATE` の 2026-09-21 とずれている）をDBに持つか、`day` から計算するかを決める
5. **Firebase: Firestoreとルール**: 同じアプリを Firestore（`users/{uid}/days/{day}` のドキュメント）と Firebase Auth のGitHubログインで動かす。Security Rulesで自分だけに絞り、Emulator（手元）でルールのテストを書く
6. **比べる実験**:
   - 2つのタブ・2つの端末で同時に編集した時（後から書いた方が勝つか。Supabase Realtime / Firestoreの `onSnapshot` で、もう片方の画面がすぐ変わるか）
   - オフラインの時（Firestoreは手元にキャッシュして後で送る。Supabaseは失敗する？）
   - 集計（完了数・連続達成日数）をクライアントで計算するか、DB（SQLのビュー・関数 / Firestoreの集計クエリ）でやるか
7. **Claudeに編集してもらう運用**: day1では「Claudeに `101projects-progress.json` を書き換えてもらう」運用だった。DBになると、Claudeは何で書き換えるか（Supabase CLI・`psql`・管理用のキー）と、その権限をどう絞るかを決める
8. **まとめ**: Supabase / Firebase / day6の自前API の比較表（データモデル・権限の書き方・テストのしやすさ・無料枠・ロックイン）と、普段使いをどうするか

## ステップ1: 準備（Supabase）（2026-10-12）

Supabaseでorganizationとプロジェクトを1つ作った。リージョンは Northeast Asia (Tokyo)（`ap-northeast-1`。中身はAWS）。

- **無料枠**（まとめ記事で確認した値。料金のページでも確かめる）: プロジェクトは2つまで、DBは500MB、APIのリクエスト数は無制限。**1週間使わないとプロジェクトが一時停止する**（データは残るが、ダッシュボードから戻すまでアプリが動かない）。毎日使うトラッカーなら止まらないはずだが、普段使いにするかの論点になる
- **作成画面の Security の設定**:
  - **Enable Data API: オン**: `supabase-js` はこのAPI（PostgREST）を通してDBを読み書きする
  - **Automatically expose new tables: オフ**: オンだと、作ったテーブルに `anon`（ログインしていない人）・`authenticated` の権限が自動で付く。オフにして、ステップ2のSQLで `GRANT` を自分で書く
  - **Enable automatic RLS: オン**: RLSの有効化を書き忘れた時の安全網（public スキーマの新しいテーブルで、イベントトリガーが自動で有効にする）
  - Supabaseの守りは2段ある。**`GRANT`（テーブル単位: どのロールが触れるか）** と **RLS（行単位: どの行が見えるか）**。上の設定で、どちらも自動では緩くならない
- **キーは新しい形式**（`sb_publishable_...` / `sb_secret_...`）。古い形式は `anon` / `service_role` のJWT。ブラウザに配るのは publishable キーだけで、secret キー（RLSを無視できる）はブラウザ・リポジトリには置かない
- **GitHubのOAuth App**（`101projects-tracker (Supabase)`）を作り、Client IDとClient SecretをSupabaseの Authentication → Sign In / Providers → GitHub に入れた。Client Secretはチャットにもリポジトリにも出さず、Supabaseの画面に直接入れた。Supabaseの Site URL（ログイン後に戻る先）は `http://localhost:8000`
  - 画面の項目名が変わっていた。以前の「Authorization callback URL」は「**Redirect URI**」になっている（GitHubで認可した後に戻す先。値はSupabaseの `https://<project-ref>.supabase.co/auth/v1/callback`）
  - **Allow wildcard matching: オフ**: 戻し先の範囲が広がるほど、認可の結果が意図しないURLに渡る余地が増える。戻し先は1つに決まっている
  - **Enable Device Flow: オフ**: ブラウザのない機器（CLIなど）向けのログイン方式で、使わない
  - **Expire user access tokens: オン**: GitHubがSupabaseに渡すトークンに有効期限（8時間）を付ける。Supabaseはログインの時にこのトークンでユーザーを1回確かめるだけだが、トークンは `provider_token` としてブラウザのセッションにも渡ってくるので、漏れた時の被害を短くする。ログインの後にGitHubのAPIを使わないので困らない（将来のGitHub連携では、リフレッシュトークンでの更新が論点になる）
- プロジェクトのURLと publishable キーは `day013/config.js`（gitの対象外。見本は `config.example.js`）に置く。秘密ではないが、day12のDSNと同じく、知っていれば誰でもAPIを叩けるのでリポジトリには置かない

## ステップ2: テーブルとRLS（2026-10-12）

`supabase/migrations/` のSQLを、ダッシュボードの SQL Editor で流した（Supabase CLI・`psql` は手元に入れていない）。SQL Editorは、複数のクエリを実行しても最後のクエリの結果しか表示しないので、確認のクエリは1つずつ流す。

### テーブル（`20261012000000_create_days.sql`）

- `days`: 主キーは `(user_id, day)`。`day` は1〜101、`status` は4つの値だけをCHECK制約で受け付ける。APIサーバーがないので、入力の検証はDBに置く
- `user_id` の既定値は `auth.uid()`（クライアントが自分のIDを送らなくてよい）。`updated_at` はトリガーでDBが付ける
- `GRANT`: `authenticated` に `select` / `insert` / `update` だけ。101行は固定なので `delete` は許さない。`anon` には何も許さない
- RLS: 自分の行だけを読む・作る・変える3つのポリシー。`update` の `with check` で、`user_id` を他人のIDに書き換えることも防ぐ

### anon・authenticated・service_role

day6では、Go APIがDBに1つのユーザーで接続し、「誰が何をできるか」はGoのコードで判定していた。SupabaseのData API（PostgREST）は、権限のほとんどない `authenticator` ロールで接続しておき、**リクエストごとに付いてきたキー・トークンを見て、DBのロールを切り替えてから**SQLを実行する。

| リクエストに付いているもの | ロール |
|---|---|
| publishable キーだけ | `anon`（ログインしていない人） |
| publishable キー + ログインしたユーザーのJWT | `authenticated`。`auth.uid()` はJWTの `sub`（ユーザーID）を読む |
| secret キー | `service_role`（RLSを無視できる） |

publishable キーで入れるのは `anon` まで。`anon` は、ログインしなくても見せたいデータ（ブログの記事など）に使う。トラッカーにはないので何も許さない（ポートフォリオ向けに「タイトルとステータスだけ公開」するなら、ここを設計する）。

### ログインなしで叩く（curl、publishable キーだけ）

| 試したこと | 結果 |
|---|---|
| `GET /rest/v1/days` | HTTP 401、`42501 permission denied for table days` |
| `POST /rest/v1/days` | HTTP 401、`42501 permission denied for table days` |

止めたのは1段目の `GRANT`。RLSで止まった場合は、読み取りはエラーではなく空の配列 `[]`（見える行が0件）になるはず。エラーの `hint` は `GRANT SELECT ON public.days TO anon;` を勧めてくるが、エラーを消す方法を機械的に示しているだけで、従うと1段目が開く。RLSが間違っていればデータが見えてしまう、BaaSの事故の入口

### 「Automatically expose new tables: オフ」で外れるのは4つだけ

`information_schema.role_table_grants` で `days` の権限を見ると、`anon`・`authenticated`・`service_role` に `TRUNCATE`・`REFERENCES`・`TRIGGER` が残っていた。オフで外れるのは、Data APIで使う `SELECT` / `INSERT` / `UPDATE` / `DELETE` だけだった（Supabaseは public スキーマの新しいテーブルに、3つのロールへ全部の権限を付ける既定を持っていて、そこから4つを外していると思われる。推測）。

- `TRUNCATE`（全行を一度に消す）には**RLSが効かない**。Data APIには `TRUNCATE` に当たる操作がなく、3つのロールはDBに直接ログインもできないので、今すぐ外から使える穴ではないはずだが、使わない権限は残さない（`20261012000100_revoke_unused_privileges.sql`）
- 外した後は `authenticated` の `SELECT` / `INSERT` / `UPDATE` と、テーブルの持ち主の `postgres` だけになった
- `service_role`（secret キー）にも `days` の権限がないので、RLSを無視できるロールでも `GRANT` の段で止まる。ステップ7でsecret キーを使うなら、`service_role` への `GRANT` を明示的に書く

## ステップ3: ログインと読み書き、RLSの実験（2026-10-12）

### 組み込み方

- `supabase-js` 2.117.3 を、ビルドなしでCDN（jsDelivr）のESMから版を固定して読む（`app.js` を `<script type="module">` にした）
- **読み込み**: ログイン中はSupabaseの `days` を読み、行がない日は初期値（未着手）で埋める。ログインしていない時はサンプルデータを見るだけ（セルを押すと「ログインしてください」）。day1の localStorage と `101projects-progress.json` を読む処理は外した
- **保存**: `upsert`（`(user_id, day)` が既にあれば更新）。`user_id` は送らず、DBの既定値（`auth.uid()`）に任せる。insert と update の両方のポリシーが要る
- **JSONインポート**: 101件をまとめてDBに `upsert` する形にした（ステップ4のデータ移行で使う）
- **PKCE**（`flowType: "pkce"`）: ログイン後のリダイレクトに、トークンではなく一度きりのコード（`?code=`）を載せ、ログインを始めたブラウザにしかない `code_verifier` と一緒に送ってトークンと交換する。既定の implicit では、トークンそのものがURLのフラグメントに載る。`supabase-js` は交換した直後に `history.replaceState` でコードをURLから消すので、アドレスバーでは見えなかった（Networkタブの Preserve log で見られるはずだが、未確認）
- **HTMLのエスケープ**: DBの値（タイトル）を `innerHTML` に入れる所をエスケープした。ログインのセッション（トークン）が localStorage にあるので、XSSがあればそれを読まれる。GitHubのトークン（`provider_token`）がセッションに入っているかは未確認

ログイン → 1日分を編集して保存 → リロードしても残る、Table Editorに `user_id`・`updated_at` が入った1行がある、まで確かめた。

### クエリは「全件」で、絞っているのはDB

アプリの読み込みは `supabase.from("days").select(...).order("day")`（`GET /rest/v1/days?select=...&order=day`）で、`user_id` での絞り込みを書いていない。RLSが有効なテーブルでは、PostgreSQLがポリシーの条件（`where auth.uid() = user_id`）をクエリに足して実行する。`auth.uid()` は、リクエストの `Authorization: Bearer <JWT>` の `sub` で、Supabaseが署名を確かめてから渡すので、ブラウザの側で他人を名乗れない。

- **クライアントの絞り込みは守りにならない**: アプリに `.eq("user_id", 自分のid)` と書いても「頼み方」にすぎず、条件を外したリクエストをcurlで送れる。守りになるのは、DBの側で必ず足される条件だけ
- **day6との違い**: day6では、Goのハンドラーの `WHERE` がサーバーの責任で、ブラウザは変えられなかった。Supabaseでは、ブラウザがクエリ（列・条件・順）をかなり自由に組み立てられる代わりに、「どの行が見えるか」の最後の線をDBが引く

### RLSの実験

テスト用のユーザー（`test@example.com`）を作り、その人の行（Day 50、「中断」）を1つ入れて、自分（GitHubでログイン）のアプリから見えるかを比べた。SQLは `supabase/experiments/step3_rls.sql`。SQL Editorの Role の切り替えで `authenticated` とユーザーを選ぶと、そのユーザーとしてSQLを実行できる（テストユーザーとして `user_id` を書かずに insert し、返ってきた `user_id` がテストユーザーのIDと一致した）。

| 実験 | ログインなし（curl） | 自分のアプリ（Day 50） |
|---|---|---|
| 普段（RLS有効、ポリシーが正しい） | 401 `permission denied` | 未着手（見えない） |
| 1: RLSを無効にする | 401 `permission denied`（`GRANT` で止まる） | **中断（テストユーザーの行が、自分のデータとして混ざる）** |
| 2: 読むポリシーを `auth.uid() is not null`（ログインしていれば誰でも）にする | （試していない） | **中断（「RLS enabled」のままでも見える）** |

- 2段の守りは独立している。ログインなしで確かめて止まっても、それは1段目（`GRANT`）を見ただけで、RLSの穴には気づけない。**ログインした別のユーザーから見る**必要がある
- 実験1の状態では、`UPDATE` も通るので、curlで `PATCH /rest/v1/days?day=eq.50` を送れば他人の行を書き換えられる（試していない）
- 「RLSが有効か」だけでは安全かどうか分からない。確かめるのはポリシーの中身（`pg_policies` の `qual`・`with_check`）と、別のユーザーから何が見えるか。ポリシーは操作（`SELECT` / `INSERT` / `UPDATE`）ごとに別なので、操作ごとに確かめる

**実験3: UPDATEの `using` と `with check`**（Role: `authenticated`・自分）

| 試したこと | 結果 |
|---|---|
| 自分の行の `user_id` をテストユーザーのIDに書き換える | `ERROR: 42501: new row violates row-level security policy for table "days"` |
| テストユーザーの Day 50 のタイトルを書き換える | `Success. No rows returned`（エラーではなく0行） |

- `using` は「変える前にどの行を変えられるか」、`with check` は「変えた後の行が満たすべき条件」。`using` だけだと、自分の行を他人の持ち物にできる（他人のデータに行を押し込める）
- 他人の行は `using` で「最初から見えない行」になるので、**「存在しない」と「権限がない」が区別できない**（存在しない日を指定した時と同じ0行）。他人の行があるかを外から探れないのは守りとして良いが、アプリから見ると「保存したつもりで何も変わっていない」に気づけない。`update` を使うなら、返ってきた行数を確かめる（今の `upsert` は、行がなければ作るので困らない）

実験の後、ポリシーの中身（3件とも `( SELECT auth.uid() AS uid) = user_id`）が元どおりなのを `pg_policies` で確かめた。テストユーザーと Day 50 の行は、RLSの目印として残す（自分の画面に Day 50 の赤が出たらおかしい）。

### 誰がログインできるか（Emailプロバイダーと新規登録を止める）

テストユーザーのパスワードは緩い。SupabaseはメールとパスワードでのログインとサインアップがEmailプロバイダーとして既定で有効なので、publishable キーだけで、外からテストユーザーとしてログインできてしまう。RLSが正しい間は Day 50 しか見えないが、実験2のようにポリシーを間違えた瞬間に、テストユーザーが外の人の踏み台になる。

- **Emailプロバイダーを無効にした**: このアプリのログインはGitHubだけ。curlで確かめると、パスワードログインは HTTP 422 `email_provider_disabled`（Email logins are disabled）、サインアップは HTTP 400（Email signups are disabled）。パスワードを確かめる前に断るので、パスワードが合っているかも外から分からない。SQL Editorの Role の切り替えはパスワードを使わないので、実験には使える
- **新しいユーザーの登録を止めた**（Allow new users to sign up: オフ）: GitHubログインは、初めてのGitHubアカウントでもその場でユーザーが作られる。誰でも `authenticated` になって自分の行を書ける（無料枠のDBを使われる）ので止めた。自分以外のGitHubアカウントは手元にないので、知らない人が入れないことは未確認

登録を止めた後も、登録済みの自分はログアウト → GitHubでログインし直して入れることを確かめた。

### RLSは新しい技術ではない

| DB | 機能 | いつから |
|---|---|---|
| Oracle | VPD（Virtual Private Database。パッケージ名は `DBMS_RLS`） | Oracle 8i（1999年ごろ） |
| SQL Server | Row-Level Security（`CREATE SECURITY POLICY`。FILTER述語 ≒ `using`、BLOCK述語 ≒ `with check`） | SQL Server 2016 |
| PostgreSQL | Row Level Security（`CREATE POLICY`） | 9.5（2016年） |

「今のユーザー」は、SQL Serverでは `SESSION_CONTEXT`、Oracleでは `SYS_CONTEXT`（アプリケーションコンテキスト）でアプリがDBに渡す。Supabaseの `auth.uid()` はJWTから来る。

業務システムで見かけないのは、アプリのサーバーが1つのDBアカウント（接続プール）でつなぎ、権限をアプリのコードの `WHERE` で判定するから（day6と同じ形）。DBは「どのエンドユーザーのためのクエリか」を知らないので、RLSを使うにはアプリが毎回ユーザーを渡す必要があり、手間の割に得が小さい。Supabaseでは、ブラウザが間にコードを挟まずにDBへクエリを投げるので、最後の線をDBにしか引けない。ほかには、マルチテナントのSaaSで、テナント間の漏れを防ぐ保険として使われる。

## ステップ4: データ移行（2026-10-12）

### 日付は持たない

day1のデータには `date` があり、day1だけ 2026-09-20 で、期間の開始（09-21）とずれていた。調べると、ずれの原因と、値の意味の混ざりが見つかった。

- **day1のコードのタイムゾーンのバグ**: `new Date("2026-09-21T00:00:00")` は日本時間の0時で、`toISOString()` でUTCに直すと前日の15時になる。日本時間で動かすと、計算した日付が全部1日前になっていた（UTCで動かすと 09-21）
- **「予定の日」と「実際の日」が1つの列に混ざっていた**: 未着手の日はバグで1日前の予定の日、day8・10〜12 などは、実際にやった日に書き換えた値（day11・12はどちらも10-11）。day13は予定では10-03だが、実際は10-12に始めている

予定の日も実際に完了した日も使っていないので、**日付は持たないことにした**。DBの `days` には最初から `date` の列を作っていない。アプリからは `dateForDay`（バグのあった関数）と、編集画面・ツールチップの日付の表示を外し、`example.101projects-progress.json` からも `date` を消した。上の「経過日数 ◯ / 101」は、各データではなく期間全体（09-21開始）から計算する集計なので残した。

### 実データを入れる

ログインした状態で、アプリの「JSONインポート」から `day001/101projects-progress.json` を入れた。インポートは `day`・`title`・`status`・`notes` だけを `upsert` するので、JSONに残っている `date` は無視される。ステップ3で試しに保存した1日分は、JSONの内容で上書きされた。

SQL Editor（Role: postgres）でユーザーごとに数えると、自分（GitHub）は101行・完了12、テストユーザーは1行（Day 50）だけで、day1のJSONと一致した。

## ステップ5: Firebase（Firestore + Security Rules）（2026-10-12）

### 準備

- **プロジェクト**: Sparkプラン（無料）のまま。プロジェクトIDは `projects-tracker-905db`（名前の頭の数字 `101` は外れた。IDは英小文字で始める決まり）。Gemini in Firebase・Googleアナリティクスはオフ
- **無料枠**（Firebaseの料金のページ）: Firestoreは保存1GiB、読み取り1日5万件、書き込み1日2万件、削除1日2万件。Sparkプランでは超えても課金されず、その日は止まるだけ（Blazeにすると超えた分を請求される）
- **Firestoreのデータベース**: Cloud Firestore（Realtime Databaseは、1つのJSONの木で持つ古い方の別のDB）。エディションは Standard、ロケーションは `asia-northeast1`（東京。後から変えられない）
- **セキュリティルールは本番環境モード**（`allow read, write: if false;` = 全部拒否）で始めた。テストモードは「30日間、誰でも読み書きできる」ルールで始まり、Supabaseの実験1（RLSを無効にする）と同じ状態を最初から作ることになる
- **GitHubのOAuth App**: Supabase用とは別に作った（Client Secretを別にしておけば、片方をやめる時にもう片方に影響しない）。Redirect URIはFirebaseの `https://<project-id>.firebaseapp.com/__/auth/handler`。3つのチェックボックスはSupabase用と同じ（wildcard: オフ・Device Flow: オフ・Expire user access tokens: オン）
- **Webアプリの登録**: Firebase Hostingはオフ、SDKは `<script>` タグ（gstaticのESM、13.0.0）を選んだ。`firebaseConfig`（`apiKey` など）はブラウザに配る値で秘密ではない。Supabaseと同じく `config.js`（gitの対象外）に置いた

### 守りの段の違い

| | Supabase | Firebase（Firestore） |
|---|---|---|
| 守りの段 | `GRANT`（テーブル）と RLS（行）の2段 | ルールの1段だけ。ロールや `GRANT` に当たるものがない |
| 書く場所 | SQL（DBの中） | 専用のルールの言語（DBの外の設定） |
| 何も書かないと | 今の設定では誰も触れない | 本番環境モードなら誰も触れない |
| 持ち主の表し方 | `user_id` の列 | パス（`users/{uid}/days/{day}`） |
| 管理用の鍵 | `service_role` はRLSを無視する | 管理用のSDK（サービスアカウント）はルールを無視する |

### 組み込み方

- 画面（`app.js`）は1つのまま、DBとログインを `backend-supabase.js` と `backend-firebase.js` に分け、URLの `?backend=firebase` で切り替える。2つのファイルは同じ形の関数（`onUserChange`・`login`・`logout`・`loadDays`・`saveDays`）を出すので、差分がそのままSupabaseとFirebaseの違いになる
- **データ**: `users/{uid}/days/{day}` のドキュメント（`title`・`status`・`notes`・`updatedAt`）。ドキュメントIDが `day`
- **ログインはポップアップ**（`signInWithPopup`）。リダイレクト方式は、authDomain（`firebaseapp.com`）とアプリのドメイン（`localhost`）が違うと、ブラウザのサードパーティのストレージの制限で失敗することがある
- **ルール**（`firebase/firestore.rules`。コンソールのルールのタブに貼って公開した）: Supabaseで `GRANT`・RLS・CHECK制約・トリガーに分けて書いていたことを、ルール1つで書く
  - `isOwner`: ログインしていて、パスの `{uid}` が自分（RLSの `auth.uid() = user_id`）
  - `isValidDay`: ドキュメントIDが `"1"`〜`"101"`（`day` のCHECK制約）
  - `isValidData`: フィールドは4つだけ（スキーマがないので、ほかのフィールドを足せないこともここで確かめる）、`status` は4つの値のどれか（CHECK制約）、`updatedAt` は `request.time`（クライアントの時計ではなくサーバーの時刻。トリガーの代わり）
  - `delete` は書かない（101件は固定）
- **書き込み**: 101件のインポートは `writeBatch` で1回にまとめる（1回に500件まで）。1件でもルールに引っかかると、バッチ全体が失敗する

ログイン（ポップアップ）→ JSONインポートで101件 → 完了12件、Firestoreのコンソールで `users/(uid)/days/1` に4つのフィールドが入っていることを確かめた。`backend-supabase.js` に移した後のSupabase側（`?backend=` なし）も、ログイン・Day 50が見えない・保存できる、を確かめ直した。

### ルールの実験（2026-10-13）

**ログインなしで叩く**（Firestore のREST API、`apiKey` だけ）

| 試したこと | Firebase | Supabase（ステップ2） |
|---|---|---|
| 自分の Day 1 を読む・一覧を読む・書き換える | 3つとも 403 `PERMISSION_DENIED`「Missing or insufficient permissions.」 | 401 `permission denied for table days` |

Supabaseはテーブル名と「`GRANT SELECT ... TO anon` を実行すれば？」というヒントまで返したが、Firestoreは「権限がない」だけで、どのルールで落ちたかも、ドキュメントがあるかも返さない。外から探られにくい代わりに、開発の時に原因が分かりにくい。それを補うのが、コンソールの**ルールのプレイグラウンド**（シミュレーター）。

**プレイグラウンド**: 「このユーザー（UID・プロバイダー）が、このパスを、get / create / update…できるか」を、**公開していない書きかけのルールで**試せる。Supabaseでは本番のポリシーを実際に壊してから戻したが、Firestoreは本番を壊さずに試せる。結果の「詳細情報」には、`request`（パス・`auth.token` = IDトークン（JWT）の中身）と、条件を1つずつ評価した値（トレース）が出るので、どの条件で落ちたかまで分かる。

| 実験 | 結果 | トレースで分かったこと |
|---|---|---|
| 1: 別のユーザー（UID `someone-else`）が自分の Day 1 を get | 拒否 | `request.auth != null` は true、`request.auth.uid == uid` が false |
| 2: 読むルールを `request.auth != null`（ログインしていれば誰でも）に書き換えて（公開せずに）同じことをする | **許可** | Supabaseの実験2と同じ。FirebaseもGitHubログインで誰でもユーザーになれ、uidは秘密ではないので、パスを組み立てれば読める。書き換えは戻し、拒否に戻ることを確かめた |
| 3: 自分として、`isAdmin: true` を足して create | 拒否 | `hasAll` は true、`hasOnly` が false。`&&` は false が出た所で止まるので、後ろの条件は評価されない |
| 3の続き: フィールドは4つにし、`updatedAt` に自分で選んだ時刻を入れて create | 拒否 | `hasOnly`・型・`status` は true、最後の `updatedAt == request.time` だけが false（02:30:00 と 02:28:35.176）。通るのはサーバーが書き込みの瞬間の時刻で埋める `serverTimestamp()` だけ |

- **スキーマがないDBでは、中身の検証もルールの仕事**: Supabaseは表にない列をDBがエラーにする（何も書かなくても）。Firestoreは `hasOnly` を書かなければ、知らないフィールド（後で別の機能が読むかもしれない `isAdmin` など）もそのまま保存される
- `updatedAt` は、Supabaseではトリガーが `now()` で上書きした。Firestoreでは「その値しか受け付けない」というルールで同じ役割を果たす
- **プレイグラウンドは一覧性が悪い**: フィールドを1つずつ手で入れ、トレースも1つずつ開く必要がある。`update` のシミュレーションは「不明なエラー」で動かなかった（書き換える前のドキュメントを読む部分だと推測。`create` では動いた）。SupabaseのSQL Editorは、クエリを流せば結果がそのまま出て、なりすましも Role の切り替えでできた。ルールを何度も変えて確かめるなら、Firebase Emulator（手元のFirestore）と `@firebase/rules-unit-testing` でテストをコードにするのが定番（今回は見送り）

## ステップ6: 比べる実験（見送り）

同時編集・リアルタイムの反映・オフラインは、トラッカーを1つの画面で使うことがほとんどなので、試さずに概念だけを整理した。

- **リアルタイムの反映**: Firestoreは、別のタブ・端末で書き換えると、もう片方の画面がすぐ変わる仕組み（`onSnapshot`）が標準。SupabaseはRealtimeを別に有効にする（テーブルの変更を購読する。RLSも効く）
- **同時編集**: どちらも、後から書いた方が勝つ（今の作りでは、1日分を丸ごと上書きする）
- **オフライン**: Firestoreは手元にキャッシュし、つながった時に送る仕組みを持つ。Supabaseはただのリクエストなので失敗する
- **集計**（完了数・連続達成日数）: 101件なので、どちらもクライアントで計算する

Firebaseの検証も、ルールの実験で確かめたかったこと（ルール1つで書く・書き間違えると見える・スキーマがない分の検証）が押さえられたので、Emulatorでのテストと、新しいユーザーの登録の制限は深追いしない。Firebaseを普段使いにしないなら、ステップ8でGitHubログインを無効にするか、プロジェクトごと消す。

## ステップ7: Claudeに編集してもらう運用（2026-10-13）

day1では「Claudeに `101projects-progress.json` を書き換えてもらう」運用だった。DBになると、Claudeはブラウザのログインを使えないので、何かの鍵をClaudeが読める場所に置くことになる。その鍵でできることが、Claudeに（間違いや、読んだ文章に紛れた指示で）できてしまうことの上限になる。

| | 方法 | Claudeにできること |
|---|---|---|
| A | secret キー（`service_role`）でRESTを叩く | RLSを無視して全テーブル。ユーザーの作成・削除などの管理用API（`/auth/v1/admin`）も |
| B | `postgres` のパスワードで `psql` | DBのほぼ全部（テーブルの削除、RLSを外す…） |
| C | SupabaseのMCPサーバー | 個人のアクセストークンで、SQLの実行・マイグレーションなどプロジェクトの管理（読み取り専用のモードもある） |
| **D** | **専用のDBロール（`tracker_editor`）** | **`days` の自分の行を読む・変えるだけ** |
| E | 今までどおりJSONを介す（Claudeが書き換え、自分がインポート） | DBには触れない。手順が1つ増える |

**Dにした**。ステップ2・3の `GRANT` とRLSを、「人ではなくClaudeに、必要な分だけ権限を渡す」ことに使う。Firebaseには、DBのロールに当たるものがない。管理用の鍵（サービスアカウント）はルールを無視してプロジェクト全体に届き、IAMで絞っても「`users/自分/days` だけ」のような細かさにはできない。**最小限の権限の鍵を作りやすいのはSupabase**。

### 組み込み方

- `supabase/migrations/20261013000000_create_tracker_editor.sql`: `tracker_editor`（ログインできる、同時接続2本まで）。1段目の `GRANT` は `days` の `select`・`update` だけ（101行は既にあるので、作る・消すは不要）。2段目のRLSは、`tracker_editor` がJWTなしで直接つなぐので `auth.uid()` がなく、自分のユーザーIDを書いて絞る（IDは秘密ではない）
- パスワードはClaudeが乱数で作り、`day013/.env`（gitの対象外、権限 `600`）に直接書いた（画面には出さない）。SQL Editorで `alter role tracker_editor password '...'` を別に流した（パスワードがマイグレーションのファイルに残らないように）。`.env` の書き換えはClaude Codeの権限の設定で止められたので、ホストは手で入れてもらった
- 接続は **Session pooler**（`aws-0-ap-northeast-1.pooler.supabase.com:5432`、ユーザー名は `tracker_editor.<project-ref>`）。Direct connection（`db.<ref>.supabase.co`）は無料プランではIPv6だけ。Transaction pooler（6543）は短い接続を大量にさばく用
- `psql` は `brew install libpq` で入れた（PATHに入らない形なので `/opt/homebrew/opt/libpq/bin/psql` で使う）。`.env` の `PG*` の環境変数を読んでつなぐ

### できること・できないこと（`psql`。書き込みはトランザクションの中で試して rollback）

| 試したこと | 結果 |
|---|---|
| 読む | `tracker_editor` として、自分の101行・完了12だけ |
| Day 50 を読む | 自分の Day 50（空）だけ。テストユーザーの行は見えない |
| 自分の Day 1 を変える | 1行。`updated_at` のトリガーも動く |
| テストユーザーの行を変える | 0行 |
| `user_id` を書き換える | `new row violates row-level security policy` |
| 行を作る・消す・`TRUNCATE` | `permission denied for table days` |
| RLSを外す | `must be owner of table days` |
| `auth.users` を読む | `permission denied for schema auth` |
| テーブルを作る | `permission denied for schema public` |

## ステップ8: まとめ（2026-10-13）

### Supabase / Firebase / day6の自前API の比較

| | Supabase（PostgreSQL + RLS） | Firebase（Firestore + Security Rules） | day6（React → Go API → PostgreSQL） |
|---|---|---|---|
| データの形 | テーブル（列の型・CHECK制約・主キー） | コレクション → ドキュメント（スキーマなし） | テーブル |
| ブラウザから | Data API（PostgREST）にクエリを組み立てて投げる | SDKでパスを指定して読み書き | 決まったAPIだけ |
| 「誰が何をできるか」 | `GRANT`（テーブル）+ RLS（行）の2段。SQLで書く | ルールの1段。専用の言語で書く | Goのコード（`WHERE`・ハンドラー） |
| 持ち主の表し方 | `user_id` の列（既定値 `auth.uid()`） | パス（`users/{uid}/...`） | アプリが決める |
| 入力の検証 | 列の型・CHECK制約（知らない列はDBがエラー） | ルール（`hasOnly`・`is string`・`in`）。書かなければ何でも入る | Goのコード |
| サーバーの時刻 | トリガー（`now()`） | `serverTimestamp()` と、ルールの `== request.time` | Goのコード / DBの既定値 |
| 拒否された時の応答 | 401 + テーブル名 + `GRANT` のヒント | 403「Missing or insufficient permissions.」だけ | アプリが決める |
| 権限の確かめ方 | SQL Editor の Role の切り替え（本番で、なりすまして実行） | ルールのプレイグラウンド（公開していないルールで試せる。トレースは手で開く） | テストのコード |
| 最小限の権限の鍵 | 専用のDBロール（`tracker_editor`）を作れる | 管理用の鍵はルールを無視し、プロジェクト全体に届く | DBのユーザーを分ける |
| リアルタイム・オフライン | Realtimeを別に有効にする。オフラインは失敗 | `onSnapshot` が標準。オフラインはキャッシュして後で送る | 自分で作る |
| 無料枠 | 2プロジェクト・DB 500MB・リクエスト無制限。**1週間使わないと一時停止** | 保存1GiB・読み取り5万/日・書き込み2万/日。超えたらその日は止まる | 自分のマシン / クラウドの費用 |

使い分け: **データの形が決まっていて、権限を細かく分けたいならSupabase**（RDBの知識がそのまま使え、`GRANT`・RLS・ロールで「誰に・どこまで」を分けられる）。**画面の間で即座に同期したい・オフラインでも動かしたいならFirebase**。どちらも、自前のAPIサーバーを書かない代わりに、守りの最後の線をDB（ルール）に引く。

### day13で決めたこと

| 決めたこと | 理由 | ステップ |
|---|---|---|
| テーブルの自動公開はオフ、`GRANT` は自分で書く。残った `TRUNCATE`・`REFERENCES`・`TRIGGER` も外す | 権限が自動で緩くならないようにする。`TRUNCATE` にはRLSが効かない | 1・2 |
| `anon` には何も許さない | ログインせずに見せるデータがない | 2 |
| `delete` はどちらでも許さない | 101件は固定 | 2・5 |
| PKCEでログインする | URLにトークンを載せない | 3 |
| Emailプロバイダーと新しいユーザーの登録を止める（Supabase） | 緩いパスワードのテストユーザーが、ポリシーを間違えた時の踏み台になる。誰でもユーザーになれる | 3 |
| 日付は持たない | day1のタイムゾーンのバグと、予定の日・実際の日の混ざりが分かり、どちらも使っていない | 4 |
| Firestoreは本番環境モードで始め、`hasOnly` でフィールドを絞る | テストモードは「誰でも読み書き」で始まる。スキーマがないので、検証もルールの仕事 | 5 |
| GitHubのOAuth Appはサービスごとに分ける | 片方をやめる時に、もう片方に影響しない | 5 |
| Claudeは専用のDBロール（`tracker_editor`）で書き換える | secret キー・`postgres`・MCPは広すぎる。`days` の自分の行を読む・変えるだけにする | 7 |

### day13で分かったこと

- **BaaSの守りは、キーではなくDBの側にある**: publishable キーも `firebaseConfig` もブラウザに配る値。守りになるのは、Supabaseの `GRANT` とRLS、Firestoreのルールだけ。アプリのクエリは「全件ちょうだい」で、絞っているのはDB。クライアントの絞り込み（`.eq("user_id", ...)`）は守りにならない
- **ログインなしで確かめても、RLSの穴には気づけない**: Supabaseではログインなしは `GRANT` で止まる。RLSを無効にしても、ポリシーを「ログインしていれば誰でも」に書き間違えても、ログインなしの結果は同じだった。**ログインした別のユーザーから見る**必要がある。どちらのサービスも、GitHubログインで誰でもユーザーになれるので、「ログインしていれば」は「誰でも」に近い
- **「存在しない」と「権限がない」は区別できない**: RLSで他人の行を更新するとエラーではなく0行。Firestoreの403も中身を言わない。外から探られにくい代わりに、開発の時に原因が分かりにくい
- **エラーのヒントに従うと穴が開く**: Supabaseの `hint` は `GRANT SELECT ON public.days TO anon;` を勧めてくる。エラーを消す方法を機械的に示しているだけ
- **設定の名前と中身が一致しないことがある**: 「Automatically expose new tables: オフ」で外れたのは4つの権限だけだった。設定を変えたら、`information_schema.role_table_grants` などで実際の状態を見る
- **RLSは新しい技術ではない**: Oracle（VPD、1999年ごろ）・SQL Server（2016）にもある。業務システムで見かけないのは、アプリのサーバーが1つのDBアカウントでつなぎ、権限をコードで判定するから。BaaSはブラウザが直接DBに投げるので、DBにしか線を引けない
- **Claudeに渡す鍵も、人と同じく最小限に**: Supabaseなら、`GRANT` とRLSで「どのテーブルの、どの行を、何をできるか」までロールに絞れる。Firebaseは管理用の鍵がルールを無視するので、細かく絞れない

### 振り返り

2日（2026-10-12〜13）で進めた。最初に、題材・使うサービス・置き場所・認証を選択肢から決め、手順を案内して、画面で1つずつ確かめる形にした。途中で、準備の手順を飛ばして先の実験まで一度に渡してしまい、「先走りすぎ」と指摘を受けた。それからは1つの操作ごとに結果をもらって次に進めた。画面の名前が案内と違う所が何度かあった（GitHubの「Authorization callback URL」→「Redirect URI」、SupabaseのConnectの画面、SQL EditorのRoleの切り替えの場所）。画面の名前は変わるので、案内には「何をする設定か」を添える方がよい。Firebaseは、ルールの考え方を確かめた所で区切り、Emulatorのテストや同時編集の実験は見送った（1つの画面で使う道具なので）。

### 後片付けと残っていること（2026-10-13）

- **普段使い**: day13のアプリ（Supabase）で使える状態。day1（`day001/`）の `101projects-progress.json` は、そのまま残している。どちらを普段使いにするかは決めていない
- **Supabase**: プロジェクトは残す（無料。1週間使わないと一時停止する）。テストユーザーと、その Day 50 の行は、RLSの目印として残す
- **Firebase**: 普段使いにしないので、プロジェクト（`projects-tracker-905db`）ごと削除した（新しいユーザーの登録を止めていなかったため。裏のGoogle Cloudのプロジェクトは30日ほど復元できる期間を経て消える。IDは再利用できない）。GitHubのFirebase用のOAuth Appも削除し、手元の `config.js` からFirebaseの設定値を消した。`backend-firebase.js` と `firebase/firestore.rules` は比較の記録として残す（`?backend=firebase` では動かない）
- **未確認**: PKCEの `?code=` をNetworkタブで見ること、`provider_token` がセッションに入っているか、知らないGitHubアカウントがSupabaseに入れないこと
- 手元の `python3 -m http.server`（`localhost:8000`）は止めた

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| RLS / Security Rules を書き忘れた・間違えた時に、何がどこまで見えてしまうか | ログインした誰からでも、全員の行が見える（Supabaseの実験1・2、Firebaseの実験2）。ログインなしの確認では気づけない。UPDATEが通れば書き換えもできる（ステップ3・5） |
| 自前のAPIサーバーがないと、入力の検証はどこでやるのか | DBの側。Supabaseは列の型とCHECK制約、Firestoreはルール（スキーマがないので、フィールドの名前も型も値もルールで確かめる）（ステップ2・5） |
| 同じGitHubアカウントでも、SupabaseとFirebaseでユーザーのIDは別になる。サービスをまたいで移す時に困るか | 別になった（SupabaseはUUID、Firebaseは28文字）。このアプリは、持ち主をログインした人のIDで決め（Supabaseは `auth.uid()` の既定値、Firebaseはパス）、JSONには `day` と中身だけを書くので、JSONのエクスポート → インポートで困らずに移せた（ステップ4・5） |
| 手元で開発する時、本物のプロジェクトにつなぐか、ローカルで動かすか | 本物のプロジェクトにつないだ。Supabaseは本番のポリシーを壊して戻す実験になった（1人なので許容）。Firebaseはプレイグラウンドで本番を壊さずに試せた。人が使うアプリなら、`supabase start` / Firebase Emulator で試す方がよい |
