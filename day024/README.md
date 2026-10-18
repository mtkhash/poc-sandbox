# day24: day1 トラッカーの React 化（Vite + React + TypeScript）

day13 のトラッカー（素の JS。`renderGrid` が `innerHTML` で101マスを毎回作り直し、`addEventListener` を貼り直す）を React に書き換え、仮想 DOM で何が変わるかを確かめる。データは day13 と同じ Supabase の `days` の表と RLS を、**手元の Supabase** に流して使う（本物の進捗のデータには触れない）。

## ステータス

進行中（2026-10-18〜）

## 位置づけ

- React のアプリ（Vite の開発サーバー 5174）→ 手元の Supabase（54321。`npx supabase start`）。どちらも手元だけ
- ログインは、手元ではメールとパスワード（day13 は GitHub。手元の Supabase で GitHub を使うには OAuth App をもう1つ登録する必要があるので使わない）

## 進め方

1=準備と書き直し、2=画面で確かめる（ログイン・RLS・編集・XSS）、3=素の JS と比べる（DOM の変わり方・イベント・フォーカス・JS の大きさ）、4=まとめ

## ステップ1: 準備と書き直し

```sh
npx supabase start        # day13 の表と RLS（supabase/migrations/ の2本）を流す
./scripts/seed-local.sh   # テスト用の利用者 me@example.test・other@example.test と、me の進捗（見本の JSON の4日分）
docker compose up -d      # Vite の開発サーバー → http://localhost:5174/
```

**道具**: `create-vite 9.2`（`react-ts`）で Vite 8.3・React 19.3・TypeScript 6.0（雛形のまま。`tsc -b` を使う）・supabase-js 2.118。`app/node_modules/` は 97MB（day22 の T3 は 725MB）。

**手元の Supabase（[supabase/config.toml](supabase/config.toml)）**: day21 と同じく `auto_expose_new_tables = false`、Realtime・Storage・メールの受け口・Edge Functions・ログ分析を止めた。マイグレーションは day13 の `create_days`・`revoke_unused_privileges` の2本を写した（3本目の `tracker_editor` は本物の利用者 id を書いた day13 のステップ7専用なので使わない）。利用者は管理用の API（secret キー）で、メールの確認を済ませた状態で作る（[scripts/seed-local.sh](scripts/seed-local.sh)）。

**書き直し**: day13 の `app.js`（281行）・`backend-supabase.js`（57行）を、次に分けた。

| ファイル | 中身 | day13 で当たる所 |
|---|---|---|
| [src/lib/tracker.ts](app/src/lib/tracker.ts) | データの形・初期値・統計・Markdown（画面に依存しない） | `app.js` の前半 |
| [src/lib/backend.ts](app/src/lib/backend.ts) | Supabase のログインと読み書き | `backend-supabase.js` |
| [src/App.tsx](app/src/App.tsx) | state（利用者・データ・編集中の日・トースト）と、書き出し・読み込み | `app.js` の変数と `render()` |
| [src/components/](app/src/components/) | `Grid`（`DayCell` は `memo`）・`Stats`・`EditorModal` | `renderGrid`・`renderStats`・モーダルの `getElementById` |

- day13 は変数を書き換えた後に `render()` を自分で呼んでいた。React は state を変えると、それを使う部品が描き直される
- `escapeHtml` が要らない（`{}` で入れた文字はエスケープされる）
- 保存した時は、変えた1日だけを新しいオブジェクトにし、ほかの100日は前と同じものを使う。`DayCell` の `memo`（props が同じなら描画を飛ばす）が効くように、マスを押した時の関数も `useCallback` で使い回す

`npm run build`（`tsc -b && vite build`）・`oxlint` が通った。JS は1本・442KB（gzip 127KB）。

## ステップ2: 画面で確かめる

Playwright 1.64 の Chromium（コンテナ）で [e2e/browser-check.mjs](e2e/browser-check.mjs) を流した。

```sh
docker run --rm -v "$PWD/e2e":/pw -w /pw mcr.microsoft.com/playwright:v1.64.1-noble \
  sh -c 'npm i -s playwright@1.64.1 >/dev/null 2>&1 && node browser-check.mjs'
```

コンテナの中のブラウザから見るために、2か所を合わせた。アプリは Supabase を `http://127.0.0.1:54321` と書いているが、コンテナの中の `127.0.0.1` はコンテナ自身なので、テストの中で宛先を `host.docker.internal` に書き換える（`page.route`）。Vite の開発サーバーは知らない `Host` ヘッダーを **403** で断る（DNS リバインディング対策）ので、[vite.config.ts](app/vite.config.ts) の `server.allowedHosts` で `host.docker.internal` だけを許した。

| 確かめたこと | 結果 |
|---|---|
| ログインしていない | 101マス。最初は初期データで、25ms 後に見本の JSON（サンプル）に替わる。マスを押すと「編集するにはログインしてください」、モーダルは出ない |
| `me` でログイン | 「Supabase（手元）から読み込み」、完了2・進行中1 |
| Day 10 を `<img src=x onerror="window.__xss=1">"'&` で保存 | マスの `title` 属性に文字のまま入り、`<img>` の要素はできず、`onerror` も動かない（`escapeHtml` なし） |
| キャンセル・モーダルの外を押す | 保存されない。開き直すと前の入力は残らない（`EditorModal` に `key={day}` を付け、開くたびに state を作り直す） |
| 読み込み直す | Day 10 は DB に残っている |
| ログアウト → `other` でログイン | `me` のデータは見えない（完了0） |

**RLS をブラウザを通さずに**（`other` のトークンで REST を直接）: 条件なしで `days` を読むと `[]`、`me` の Day 10 を `PATCH` すると 200 で `[]`（0行。DB の値は変わらない）、ログインなしは 42501（表の権限がない）。画面で見えないのは、画面が絞ったのではなく DB が絞った結果（day13 と同じ）。
