# day13: day1トラッカーのDB化（Supabase / Firebase）

day1の進捗トラッカー（素のHTML/CSS/JS。データは localStorage と、gitの対象外の `101projects-progress.json`）を、BaaSのDBに載せ替える。**自前のAPIサーバーを書かず、ブラウザから直接DBを読み書きする代わりに、「誰が何をできるか」をDBの側（SupabaseのRLS / FirebaseのSecurity Rules）に書く**、という作り方を、day6（React → Go API → PostgreSQL）と比べる。同じトラッカーを Supabase（PostgreSQL）と Firebase（Firestore）の両方で動かし、RDBとドキュメントDBの違いも見る。

## ステータス

進行中（2026-10-12〜）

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

## 確かめたいこと

- RLS / Security Rules を書き忘れた・間違えた時に、何がどこまで見えてしまうか（BaaSで一番怖いところ）
- 自前のAPIサーバーがないと、入力の検証（`status` の値、`day` の範囲）はどこでやるのか
- 同じGitHubアカウントでも、SupabaseとFirebaseでユーザーのIDは別になる。サービスをまたいでデータを移す時に困るか
- 手元で開発する時、本物のプロジェクトにつなぐか、ローカル（Supabase CLIの `supabase start` / Firebase Emulator）で動かすか
