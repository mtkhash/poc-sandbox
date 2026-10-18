# day24: day1 トラッカーの React 化（Vite + React + TypeScript）

day13 のトラッカー（素の JS。`renderGrid` が `innerHTML` で101マスを毎回作り直し、`addEventListener` を貼り直す）を React に書き換え、仮想 DOM で何が変わるかを確かめる。データは day13 と同じ Supabase の `days` の表と RLS を、**手元の Supabase** に流して使う（本物の進捗のデータには触れない）。

## ステータス

完了（2026-10-18）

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

**接続先の設定**: 最初は `.env.development` に書いたが、これは開発サーバーでしか読まれず、`vite build` の JS には入っていなかった（そのまま配ると、起動の時に Supabase の URL がなくて壊れる）。手元の既定値しか書いていないので、どちらでも読まれる `app/.env` にした（ステップ3）。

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

## ステップ3: 素の JS と比べる

day13 の写し（ログインだけをメールとパスワードに差し替え。リポジトリの day013 は変えていない）と、React のビルド（`vite build`）を、Playwright のコンテナの中の `python3 -m http.server` で配り、同じ手元の Supabase につないで比べた（[e2e/compare-save.mjs](e2e/compare-save.mjs)・[e2e/compare-import.mjs](e2e/compare-import.mjs)）。

| | day13（素の JS） | day24（React） |
|---|---|---|
| Day 5 を保存した時の `#grid`・`#stats` の変化 | **要素を107個捨てて107個作り直す**（101マス＋統計のカード6枚） | **属性2つ・文字2つ**（Day 5 の `class`・`title`、統計の数字2つ） |
| 隣の Day 7 の要素 | 別の要素に替わる | 同じ要素のまま |
| Day 7 にフォーカスを当てて JSON を読み込む（モーダルを通らない描き直し） | フォーカスが外れる（`BODY` に戻る）。101マスを作り直す | **フォーカスが残る**。変わったのは属性2つ |
| マスのイベント | 101マスそれぞれに `click`。描き直すたびに貼り直す | 101マスそれぞれに `click` が見えるが中身は空の関数（Safari でクリックを拾うための React の決まり）。実際の処理は、ルートの1か所に全部の種類のイベントをまとめて受ける（イベントの委譲） |
| 最初の101マスが出るまで | 970ms（supabase-js をインターネットの CDN から12本に分けて読む） | 124ms（1本にまとめて、手元から配る）。条件が違うので参考 |
| JS | 12本・203KB（圧縮前） | 1本・431KB（圧縮前。gzip 127KB） |

モーダルを開いて保存する時は、入力欄を触るので、両方ともフォーカスが `BODY` に戻った。フォーカスの違いは、モーダルを通らない描き直し（JSON の読み込み）で出た。

**`memo` と `useCallback` が効いているか**: `DayCell` が描かれた回数を数える1行を一時的に入れて3通りにビルドし（[e2e/count-renders.mjs](e2e/count-renders.mjs)。数えた後はソースを戻した）、操作ごとに数えた。開発サーバーは StrictMode で描画を2回ずつ行うので、ビルドで数えた。

| | モーダルを開く | 保存して閉じる | トーストが出る |
|---|---|---|---|
| `memo` あり・`onOpen` は `useCallback`（今の形） | **0** | **1**（Day 5 だけ） | **0** |
| `memo` なし | 101 | 101 | 101 |
| `memo` あり・`onOpen` を毎回新しい関数に（`onOpen={(d) => openEditor(d)}`） | 101 | 101 | 101 |

`memo` は「props が前と同じ（`===`）なら描画を飛ばす」なので、関数を毎回作り直すと、中身が同じでも「違う」と判断されて効かない。ただし、**`memo` なしで101マスを描き直しても、`#grid` の DOM の変化は2回だった**。DOM に反映するのは前の描画との差だけ（仮想 DOM）で、`memo` が減らすのは差を比べる手間（101マスの関数を呼んで比べる）。101マスでは体感の差はない。

## ステップ4: まとめ

### day1 → day13 → day24

| | day1 | day13 | day24 |
|---|---|---|---|
| 画面 | 素の JS（`innerHTML` で全部作り直す） | 同じ | React（差だけを DOM に反映） |
| データ | localStorage と JSON | Supabase（RLS で自分の行だけ） | 同じ（手元の Supabase で作った） |
| 描き直す時 | `render()` を自分で呼ぶ | 同じ | state を変えると描き直される |
| エスケープ | — | `escapeHtml` を自分で（書き忘れると XSS） | `{}` が自動で |
| 1マスの保存 | — | 要素を107個作り直す。フォーカスが外れる | 属性と文字の4か所。フォーカスが残る |
| 守り | — | DB（RLS） | **同じ**（画面を替えても守りの場所は変わらない） |
| 配る物 | ファイル3つ | ファイル5つ＋CDN の supabase-js | ビルドした JS 1本（431KB）。ビルドの道具 97MB |

コードは、day13 の `app.js`＋`backend-supabase.js`（338行）に対し、day24 は 400行（`App.tsx`・部品3つ・`lib/` 2つ。型とコメントの分だけ増えた）。

| | 楽になった | 追いにくくなった・新しい落とし穴 |
|---|---|---|
| 描画 | 「データならこう見える」を書くだけで、DOM は差だけ変わる。`render()` の呼び忘れ・`escapeHtml` の書き忘れがない | DOM を最小にするのは仮想 DOM で、`memo` は描画の回数を減らすだけ。`memo` は関数を毎回作り直すと効かなくなり、効いているかは数えないと分からない |
| 状態 | フォーカス・要素が残る。入力欄は `key` で作り直せる | state・`useEffect`（見張りの後片付け）・`useCallback` など、覚える約束が増える |
| 道具 | TypeScript で、データの形とステータスの値が型になる | ビルドが要る。`VITE_` の値は開発とビルドで読まれるファイルが違う（`.env.development` はビルドに入らなかった）。Vite の開発サーバーは知らない Host を 403 |

**ここまでの流れ**: day1 の「データを書き換えて全部描き直す」書き方はそのままに、全部描き直しても DOM は差だけになる、というのが React の仕事だった。今回の101マスでは、速さの差より、フォーカスや要素が残ること（使う人から見える違い）の方が大きかった。

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| 仮想 DOM で、DOM の変わり方はどう変わるか | 1マスの保存で、day13 は107個作り直し、React は4か所（3） |
| フォーカスやスクロールが保たれるか | モーダルを通らない描き直しで、React はフォーカスが残り、day13 は外れた（3） |
| `memo` の効き目 | 崩すと101マス描き直すが、DOM の変化はどちらも2回。`memo` が減らすのは比べる手間（3） |
| React にしても、ログイン・RLS・XSS の守りが保てるか | RLS は DB の守りなので同じ。XSS は `escapeHtml` なしで防げた（2） |

## 後片付け

- 手元: `npx supabase stop --no-backup`（手元の DB のデータも消える）・`docker compose down`。`app/node_modules`（97MB）・`app/dist`・Playwright のイメージを消した。Supabase と `node:24-alpine` のイメージは残す
- **本番の進捗（クラウドの Supabase）**: day13〜24 のうち、データが入っていない日（内容が空で未着手）だけを埋める [scripts/fill-progress.sql](scripts/fill-progress.sql) を作った。Claude は本番の接続の情報（`day013/.env`）を読めない設定なので、ユーザーが day13 の `tracker_editor` か SQL Editor で流す。使い捨ての PostgreSQL で、空の11行だけが埋まり、書いてある日・別の利用者の行は変わらないことを確かめた
