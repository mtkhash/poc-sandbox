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

## 確かめたいこと

- RLS / Security Rules を書き忘れた・間違えた時に、何がどこまで見えてしまうか（BaaSで一番怖いところ）
- 自前のAPIサーバーがないと、入力の検証（`status` の値、`day` の範囲）はどこでやるのか
- 同じGitHubアカウントでも、SupabaseとFirebaseでユーザーのIDは別になる。サービスをまたいでデータを移す時に困るか
- 手元で開発する時、本物のプロジェクトにつなぐか、ローカル（Supabase CLIの `supabase start` / Firebase Emulator）で動かすか
