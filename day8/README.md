# day8: E2Eテスト（Playwright）+ CI

day6のURL短縮サービス（React + Go API + PostgreSQL）には、Goのユニット/結合テストとフロントのlint・型チェックはあるが、**ブラウザで画面を操作して、フロント → nginx → API → DB まで通しで動くか**を確かめるテストがない。今回はPlaywrightでE2Eテストを書き、day7で作ったCIに組み込む。

## ステータス

完了（2026-09-29）: Playwrightの導入・テストの独立性・flakyの再現・失敗時の証拠集め・CI（day8-e2e）・Cypressとの比較・まとめまで実施。PR #14・#16・#17 をマージ。Dependabotの #15（`@types/node` 24 → 26）は設定で除外して自動クローズ

## 進め方

1. **Playwrightの導入**: Composeで立てたday6（`http://localhost:8080`）に対して、主要な流れを通しで確認する（作成 → 一覧に出る、不正なURLでエラー、短縮URLを開くとリダイレクトされクリック数が増える、削除時の `confirm` ダイアログ、コピー時のクリップボード）
2. **テストの独立性**: DBを共有するため、テスト同士でデータが干渉する問題と対策（テストごとに一意なURLを使う・DBを初期化する）
3. **flakyなテストをわざと作る**: 固定の `waitForTimeout` と、要素が出るまで自動で待つアサーションを比べる。APIの応答をわざと遅らせて不安定さを再現する
4. **失敗時の証拠集め**: トレース・スクリーンショット・動画を残し、Trace Viewerで原因を追う
5. **CIへの組み込み**: `docker compose up --wait` → Playwright → 失敗時はレポートをartifactとして保存。day7のルール（SHA固定・`persist-credentials: false`・zizmor）に合わせる
6. **Cypressとの比較（軽く）**: 同じシナリオを1〜2本だけCypressで書き、書き方・待ち方・実行モデルの違いを比べる
7. **まとめ**: ユニット / 結合 / E2E の役割分担（テストピラミッド）

## 事前に決めたこと（2026-09-28）

| 項目 | 決定 | 理由 |
|---|---|---|
| ツール | Playwright（`@playwright/test`）。Cypressは最後に軽く比較 | 複数ブラウザ・並列実行・トレースが標準で揃っている。比較対象は1〜2本で十分 |
| 置き場所 | `day8/e2e/` | dayごとのフォルダの慣例どおり。day6のコードは触らず、`day6/compose.yaml` を外から起動してテストする |
| テスト対象 | Composeで起動した本番相当の構成（nginx経由の `:8080`） | Viteの開発サーバーではなく、実際に配る形（ビルド済みのJS + nginxの転送ルール）で確かめる |

## ステップ1: Playwrightの導入（2026-09-28）

`day8/e2e/` に `@playwright/test`（1.63.0）とChromiumを入れ、`cd day6 && docker compose up --build --wait` で起動したday6（`http://localhost:8080`）に対して5本のテストを書いた。

| テスト | 確かめること |
|---|---|
| URLを短縮すると一覧に出る | 作成 → 一覧に「0 クリック」で出る → 入力欄が空に戻る |
| http/https以外のURL | `ftp://` を送るとAPIのエラーメッセージが `role="alert"` で出る |
| リダイレクトとクリック数 | 短縮URLのリンクを押すと新しいタブ（popup）で元のURLに飛び、「更新」で「1 クリック」になる |
| コピー | クリップボードの権限を与え、コピー後に `navigator.clipboard.readText()` が短縮URLと一致する |
| 削除 | `confirm` をキャンセルすると残り、OKすると消える |

- 要素はCSSクラスではなく、役割（`getByRole('button', { name: '短縮する' })`）と文言で探す。見た目の変更でテストが壊れにくく、支援技術から見て正しい構造になっているかの確認も兼ねる
- リダイレクト先を `https://example.com/` にすると外部ネットワークに依存するので、アプリ自身のURL（`http://localhost:8080/?e2e=...`）にした
- `window.confirm` はPlaywrightでは既定で「キャンセル」扱いになる。`page.once('dialog', ...)` で応答を指定する

### 結果: 初回にコピーのテストが失敗した

エラー時のページのスナップショット（`test-results/.../error-context.md`）を見ると、先頭の行は今作った行だったが、コピーボタンを押したのは**前のテストで作った行**だった。

- `locator.textContent()` や `click()` は、その瞬間に条件に合う要素を相手にする。新しい行が一覧に追加される前（APIの応答前）に、その時点の先頭の行を押していた
- 他のテストは先に `await expect(first).toContainText(...)` を書いていたので、新しい行が出るまで自動で待っていた。コピーのテストだけ抜けていた
- `expect(locator)` は条件を満たすまで再試行する（既定5秒）が、`textContent()` の戻り値に対する `expect(値)` は再試行しない。**待つのは `expect(locator)` の方**

## ステップ2: テストの独立性（2026-09-28）

ステップ1の修正後、1回目は全部通ったが、`--repeat-each=5`（25本を4ワーカーで並列）にすると5本が失敗した。

| 失敗 | 原因 |
|---|---|
| リダイレクト: 「1 クリック」にならない | 他のワーカーも同じURL（`?from=e2e`）で行を作っていて、自分がクリックしたのと別の行を見ていた |
| 削除: ダイアログの文言が違う | 他のワーカーが直前に作った行を「先頭の行 = 自分の行」として削除しようとしていた |

1ファイル内のテストは既定では1ワーカーで順番に動くので、1回目は偶然通っていた。全テストがDBを共有しているのに「一覧の先頭の行 = 自分が作った行」という前提で書いていたのが原因。

| 対策 | 長所 | 短所 |
|---|---|---|
| テストごとにDBを初期化（`TRUNCATE`）し、1ワーカーで直列実行 | 「先頭の行」「空の状態」を前提にできる | 並列にできず、テストが増えるほど遅くなる。テストからDBに直接触る必要がある |
| **テストごとに一意なデータを作り、そのデータで行を探す**（採用） | 並列のまま動く。DBに既存のデータがあっても動く | 「一覧の件数」「空の時の表示」のような全体の状態は確かめにくい |

- `https://example.com/?e2e=<UUID>` のように一意なURLで作り、`page.getByRole('listitem').filter({ hasText: url })` で自分の行を探す。作成と行の出現待ちは `shorten()` にまとめた
- 「一覧の**先頭**に出る」は並列では保証できないので、「一覧に出る」に変えた（並び順はGoの結合テスト `TestPostgresStore` 側で確認済み）
- 修正後は `--repeat-each=10 --fully-parallel --workers=8`（50本）でも全部通ったので、設定で `fullyParallel: true` にした

## ステップ3: flakyなテストをわざと作る（2026-09-28）

同じコードなのに、実行ごとに成功したり失敗したりするテストを**flaky（不安定）なテスト**と呼ぶ。原因の多くは「待ち方」。day6には手を入れず、Playwrightの `page.route()` でブラウザからの作成API（`POST /api/links`）に割り込み、応答をランダムに遅らせて再現した（`tests/flaky-demo.spec.ts`。`FLAKY_DEMO=1` の時だけ動く）。

### 固定時間の待ち vs 自動で再試行するアサーション

`FLAKY_DEMO=1 npx playwright test flaky-demo --repeat-each=20` の結果:

| テスト | 応答の遅れ | 成功 | 失敗 |
|---|---|---|---|
| NG: `waitForTimeout(500)` の後に `expect(await row.isVisible()).toBe(true)` | 0〜1秒 | 10 | 10 |
| OK: `await expect(row).toBeVisible()` | 0〜1秒 | 20 | 0 |
| OKでも期限を超える場合 | 0〜8秒 | 12 | 8 |

- NGは「遅れが0.5秒未満なら成功」なので、ほぼ半々になった。固定時間の待ちは、遅い時は間に合わず、速い時は無駄に待つ。待ち時間を延ばしても失敗の確率が下がるだけで、テストは遅くなる
- `isVisible()` や `textContent()`（`first()` などで既に要素がある場合）は**その瞬間の状態**を返す。`expect(locator)` は条件を満たすまで再試行し、満たした瞬間に次へ進む
- 自動で待つにも期限（既定5秒）がある。3本目は5秒を超えた分（理論上3/8）だけ失敗した。本当に遅い時は期限を延ばすより、遅さそのもの（アプリやテスト環境）を疑う

### リトライはflakyを隠す

`--retries=2` を付けると、失敗したテストを最大2回やり直す。

| 実行 | 結果 | 終了コード |
|---|---|---|
| `--repeat-each=3 --retries=2` | 2 flaky / 1 passed | **0**（CIは緑） |
| 同上 + `--fail-on-flaky-tests` | 3 flaky | 1（CIは赤） |
| `--repeat-each=10 --retries=2`（3回実行） | 毎回1〜3本が3回とも失敗 | 1 |

- 1回目で失敗し、やり直しで成功したテストは「flaky」と表示されるだけで、既定では成功扱いになる
- 失敗率50%のテストでも、2回リトライすると3回とも失敗する確率は12.5%まで下がる。つまり**リトライは不安定さを直さず、見えにくくするだけ**
- 一方で、リトライには「失敗した時の証拠（トレース）を取り直せる」という使い道がある（`trace: 'on-first-retry'`）。CIでどう扱うかはステップ4〜5で決める

## ステップ4: 失敗時の証拠集め（2026-09-28）

`playwright.config.ts` に、失敗したテストだけ証拠を残す設定を追加した。

```ts
trace: 'retain-on-failure',     // 操作ごとのDOMのスナップショット・ネットワーク・コンソール
screenshot: 'only-on-failure',
video: 'retain-on-failure',
```

ステップ3のNGのテストを4回流すと（3本失敗）、失敗したテストごとに `test-results/<テスト名>/` に以下が残った（3本で計2.6MB）。

| ファイル | 内容 |
|---|---|
| `trace.zip` | トレース。`npx playwright show-trace <パス>` でTrace Viewerが開き、操作ごとの前後のDOM・ネットワーク・コンソールを行き来できる |
| `test-failed-1.png` | 失敗した瞬間のスクリーンショット |
| `video.webm` | テスト全体の動画 |
| `error-context.md` | 失敗時のページのアクセシビリティツリー（ステップ1の原因調査に使ったもの） |

### トレースから原因を読む

トレースの中身（`test.trace` の各ステップの開始時刻）を並べると、失敗の理由がそのまま読めた。

| 時刻 | 操作 |
|---|---|
| 970ms | 「短縮する」をクリック（`POST /api/links` が `page.route()` で止められる） |
| 1114ms | `waitForTimeout(500)` 開始 |
| 1629ms | `isVisible()` → false → 失敗 |
| 1659ms | 後処理開始（テスト終了） |
| **1948ms** | 止めていたPOSTがようやく送信される（`Continue request`） |

確認した時点ではリクエストがまだ送られてもいなかったことが、再実行せずに分かる。CIで失敗した時に手元で再現できなくても、トレースがあれば原因を追える。

### 記録のコストとCIでの方針

5本 × 10回（`--repeat-each=10`）を3回ずつ測った。

| 設定 | 所要時間 |
|---|---|
| トレース・スクリーンショット・動画を記録（失敗時だけ残す） | 15.0s / 15.7s / 16.2s |
| 記録しない | 12.5s / 12.5s / 13.7s |

約20%遅くなるが、今の規模なら許容範囲。CIでは**リトライなし + 全テストで記録し、失敗時だけ残す**（今の設定のまま）にした。

- Playwrightの雛形（`npm init playwright`）は「CIでは `retries: 2` + `trace: 'on-first-retry'`」。これは記録のコストを失敗時だけに抑えられるが、ステップ3のとおりflakyを緑にしてしまう。しかもトレースを取るのはリトライの時なので、リトライが成功すると**成功した時の記録**しか残らない
- テストが増えて記録のコストが問題になったら、`trace: 'retain-on-first-failure'`（1回目を記録し、失敗した時だけ残す）+ `retries` + `failOnFlakyTests` の組み合わせを検討する

## ステップ5: CIへの組み込み（2026-09-28）

`.github/workflows/day8-e2e.yml` を追加（PR #14）。`day6/**`（テスト対象）か `day8/e2e/**`（テスト自体）の変更時に動く。

1. `npm ci` → `npx playwright install --with-deps chromium`（ブラウザとUbuntuに足りない共有ライブラリ）
2. `docker compose up --build --wait` でday6を起動
3. `/api/links` が200を返すまで `curl --retry` で待つ
4. `npx playwright test`
5. 失敗時だけ: `docker compose logs` を出力し、HTMLレポート（トレース・スクリーンショット・動画を含む）をartifactとして保存（7日間）

- ハードニングはday7と同じ（ActionsのSHA固定、`runs-on: ubuntu-24.04`、`permissions: {}` + ジョブで `contents: read`、`persist-credentials: false`）。手元のzizmor 1.30.1で指摘なし。`actions/upload-artifact` は新しく使うので、v7.0.1のコミットSHAを調べて固定した
- `--wait` が健全性まで確認できるのはhealthcheckのあるdbだけで、api・webは「起動した」までしか待たない。nginx経由の `/healthz` はSPAのフォールバック（`location /`）に落ちて常に200を返すので、nginx → API → DB を通る `/api/links` で待つ
- CIでは `github` レポーターを追加し、失敗がPRの該当行に注釈として出るようにした（GitHub Actionsは `CI=true` を自動で設定する）
- Dependabotのnpmの対象に `/day8/e2e` を追加し、Playwrightの更新PRにもこのCIが走るようにした

### 結果

| ステップ | 所要時間 |
|---|---|
| Chromiumのインストール | 27s |
| day6のビルドと起動 | 52s |
| Playwright（5本） | 6s |
| ジョブ全体 | 1m34s |

- テスト自体は数秒で、時間の大半はイメージのビルド（キャッシュなし）とブラウザのインストール。気になるようになったら、day7の `image` ジョブと同じくビルドにGitHub Actionsのキャッシュ（`type=gha`）を使う
- CIは1ワーカーで動いた。privateリポジトリの標準ランナーは2コアで、Playwrightの既定のワーカー数はコア数の半分のため

### 失敗時の経路の確認

テストを1本わざと壊したコミット（「0 クリック」→「99 クリック」）をpushし、失敗時の経路を確かめてからrevertした。

- PRの差分の該当行（`shortener.spec.ts:25`）に、エラーの内容つきで注釈が付いた
- `Compose logs` と `upload-artifact` は `if: failure()` で失敗時だけ動いた。artifact（835KB）には、失敗した1本のスクリーンショット・トレース・動画・ページのスナップショットが入っていて、`gh run download <run-id> -n playwright-report` → `npx playwright show-report <展開先>` で手元と同じように見られる
- Composeのログにはnginxのアクセスログ（APIへのリクエスト）も出ていた。アプリ側のエラー（500など）で落ちた時の手がかりになる

## ステップ6: Cypressとの比較（2026-09-28）

`day8/cypress/` に Cypress 16.1.0 を入れ、Playwrightと同じシナリオのうち、違いが出やすい3本（作成・削除・リダイレクト）を書いた（`cypress/e2e/shortener.cy.ts`）。比較が目的なので、CIやDependabotには入れていない。

### 導入でつまずいたこと

- **npm 11.19では、依存パッケージのinstallスクリプトが既定でブロックされる**。Cypressは `postinstall` で本体（Electron入りのバイナリ、約640MB）をダウンロードする作りだが、`npm install` の時点では実行されず、`npm install-scripts ls` に「未承認」として出た。本体は直後の `npx cypress verify` の時にダウンロードされた。day7のサプライチェーン対策（依存のインストール時に任意のコードが走るのを防ぐ）と同じ流れの変更。承認はせず、CIで使う場合は `npx cypress install` を明示的に呼ぶ（Playwrightの `npx playwright install` と同じ形になる）
- **VS Code拡張から起動したシェルでは `ELECTRON_RUN_AS_NODE=1` が設定されていて、Cypressが起動しなかった**（`bad option: --smoke-test`）。Electronでできたアプリが「Node.jsとして」起動してしまうための変数で、`unset ELECTRON_RUN_AS_NODE` で動いた。普通のターミナルでは設定されていない
- TypeScript 7（day6と同じ）のままで設定ファイル・テストとも動いた。設定ファイル（`cypress.config.ts`）はNode.jsで動くので、`process` の型に `@types/node`（24系）が必要

### 書いてみて失敗したこと

| 失敗 | 原因 | 対策 |
|---|---|---|
| 削除: 2回目の `confirm` でもキャンセルされる | `cy.on('window:confirm', ...)` のリスナーは上書きされず積み重なり、どれか1つでも `false` を返すとキャンセルになる。1回目に付けた「キャンセル」が残っていた | `cy.stub()` で「1回目は `false`、2回目は `true`」と呼び出し回数ごとに戻り値を決める。呼ばれ方（引数）も記録されるので、ダイアログの文言も確かめられる |
| 削除: 短縮URLのテキストを後で取り出すと失敗 | Cypress 12以降、`.as()` のエイリアスは既定で値ではなく「探し方」を保存し、取り出すたびに探し直す。削除後に取り出したので、もうない行を探しに行った | `.as('short', { type: 'static' })` で、その時の値を保存する |

### 違いのまとめ

| 観点 | Playwright | Cypress |
|---|---|---|
| 書き方 | `async/await`。各行がその場で実行され、値はそのまま変数に入る | `cy.xxx()` はキューに積まれ、後でまとめて実行される。値は `.then()` やエイリアスで受け取る |
| 自動で待つ | `expect(locator)` が再試行（既定5秒）。`textContent()` などの値の取得は待たない | クエリ（`cy.get`・`cy.contains`）と直後の `should` をまとめて再試行（既定4秒） |
| `window.confirm` | 既定で**キャンセル**。`page.once('dialog')` で応答する | 既定で**OK**。`cy.on('window:confirm')` のリスナーで応答（積み重なる点に注意） |
| 複数タブ | `target="_blank"` の新しいタブを `popup` イベントで扱える | 1タブのみ。リダイレクトは `cy.request({ followRedirect: false })` でHTTPとして確かめた（ブラウザでリンクを開く確認にはならない） |
| 要素の探し方 | `getByRole` が標準 | 標準はCSSセレクターと `cy.contains`。役割で探すにはTesting Libraryのプラグインを足す |
| 並列実行 | 標準（ワーカー）。無料 | 1プロセスでspecを順番に実行。並列にはCypress Cloud（有料）かCIのマシンを分ける |
| ブラウザ | Chromium・Firefox・WebKit | Chrome系・Firefox・Electron（WebKitは実験的） |
| 実行の仕組み | ブラウザの外からDevTools Protocol等で操作する | テストコードをブラウザの中（アプリと同じページ）で動かす。`cypress open` で操作を1つずつ見返せるGUIが強み |
| 導入サイズ | `node_modules` 21MB + Chromium等 557MB | `node_modules` 53MB + 本体 641MB |

同じマシンでの実行時間（3回）:

| 実行 | 所要時間 |
|---|---|
| Playwright 5本（既定のワーカー数） | 2.6s / 2.7s / 3.1s |
| Playwright 5本（1ワーカー） | 3.7s / 3.6s / 3.8s |
| Cypress 3本 | 5.1s / 4.8s / 5.4s |

Cypressは起動（Electronの立ち上げ）が重く、本数が少なくてもPlaywrightより遅かった。今回の題材（新しいタブ・並列実行・DevToolsのような外からの操作）ではPlaywrightが合っている。CypressはGUIで操作を見返しながら書く体験が良く、1タブで完結するSPAを手元で開発しながらテストするような使い方に向く。

## ステップ7: まとめ（2026-09-29）

### テストピラミッド: day6のテストを層ごとに並べる

day6には、day6の時点で書いたGoのテストと、今回のE2Eテストがある。`TEST_DATABASE_URL` を付けて手元のPostgreSQLに対して流し、層ごとに並べた。

| 層 | day6での実体 | 本数 | 実行時間 | 何を本物にしているか |
|---|---|---|---|---|
| ユニット | `main_test.go`（ハンドラーを `httptest` とメモリ版のストアで呼ぶ、コード生成の偏り、DBが固まった時のタイムアウト） | 9 | 1本あたり0〜0.05s | Goのコードだけ。HTTPサーバーもDBも立てない |
| 結合 | `store_test.go`（同じテストをメモリ版とPostgreSQL版に流す） | 2（サブテスト各4） | PostgreSQL版0.08s | 本物のPostgreSQL（SQL・一意制約・並び順） |
| E2E | `day8/e2e`（Playwright） | 5 | 5本で約2.7s（CIではビルド込みで1分半） | ブラウザ・ビルド済みのReact・nginx・API・PostgreSQL のすべて |

上の層ほど本物に近く、代わりに遅く、準備（Compose・ブラウザ）が重く、不安定になりやすい。

### 層ごとに「見えるもの」が違う

day7の「道具ごとに見ている範囲が違う」と同じ構図になった。

| 確かめたいこと | どの層で見えるか |
|---|---|
| 不正なURLの細かいパターン（空・長すぎる・`javascript:` など） | ユニット（`TestCreateRejectsInvalidInput` が表で網羅）。E2Eでは「エラーが画面に出る」の1本だけにした |
| 新しい順に並ぶ、コードの重複時に作り直す | 結合（本物のSQLでしか確かめられない） |
| nginxの転送ルール（`/api/`・6文字のコード・それ以外はSPA） | E2Eだけ。ステップ5で見つけた「nginx経由の `/healthz` はSPAのフォールバックで常に200」は、Goのテストからは見えない |
| `confirm` ダイアログ、クリップボードの権限、`target="_blank"` の新しいタブ | E2Eだけ（ブラウザの機能） |
| 短縮URLのクリック → リダイレクト → 一覧のクリック数の更新 | E2E（ユニットでも「リダイレクトでクリック数が増える」は確かめているが、画面の「更新」ボタンまでつながっていることはE2Eでしか分からない） |

E2Eは「細かい条件の網羅」には向かない（遅く、失敗の原因が遠い）。**細かい条件は下の層で網羅し、E2Eは「部品が正しくつながっているか」を主要な流れだけで確かめる**、という分担になる。今回のE2Eでday6のアプリのバグは見つからなかったが、これから day6 のnginxの設定やReactを変えた時に、つなぎ目が壊れたことを知らせてくれるのがE2Eの役割。

### DBの扱い方は、層ごとに逆の選択をしていた

| 層 | 方式 | 理由 |
|---|---|---|
| 結合（`TestPostgresStore`） | テストの最初に `TRUNCATE links` して、空の状態から直列で確かめる | 「空の時は空の配列」「新しい順」のようにDB全体の状態を確かめたい。本数が少なく直列でも速い |
| E2E（Playwright） | 一意なURLで自分のデータだけを触り、並列で動かす（ステップ2） | E2Eは遅いので並列にしたい。既存のデータがある環境（手元・デモ環境）でも動かしたい |

どちらが正しいというより、何を確かめたいかで選ぶ。ただし、**同じDBに対して両方を同時に流すと、`TRUNCATE` がE2Eのデータを消して壊す**。CIではジョブごとに別のPostgreSQLなので問題ないが、手元でComposeのDBに `go test` を流すとE2Eのデータも消える（まとめを書くために実際に流したら消えた）。

### flakyの原因は、今回はすべて「テストの書き方」だった

| どこで | 原因 |
|---|---|
| ステップ1（コピー） | 待たずに値を読んだ（`textContent()`） |
| ステップ2（並列） | 「先頭の行 = 自分の行」という、他のテストがいると崩れる前提 |
| ステップ3（実験） | 固定時間の待ち（`waitForTimeout`） |
| ステップ6（Cypress） | リスナーの積み重なり、エイリアスの再評価（ツールの仕組みの誤解） |

どれもアプリ側ではなくテストの問題で、どれも「1回目は通る」か「たまに通る」ものだった。**1回通っただけで信用せず、`--repeat-each` と並列で何度も流してから入れる**のが有効だった。リトライは不安定さを隠すだけなので、CIでは使わず、失敗時の証拠（トレース）を残す方を選んだ。

### 今回やらなかったこと（次の発展候補）

- **複数ブラウザ**: Firefox・WebKitのprojectを足す（CIの時間とのトレードオフ）
- **CIの高速化**: Composeのビルドにキャッシュ（`type=gha`）を使う。今は52秒のうち大半がビルド
- **ブランチ保護（必須チェック）**: day7からの持ち越し。今回、PR #14 を最後のコミットのCIが終わる前にマージしてしまった（後で成功を確認）。mainへのマージにCIの成功を必須にすれば防げる
- **APIのモック**: `page.route()` で失敗系（500・タイムアウト）の画面表示を確かめる。ステップ3の遅延と同じ仕組みで書ける
- **ビジュアルリグレッション**: `toHaveScreenshot()` で見た目の差分を検出する
- **Node 26への移行**: 2026-10-28にLTSになった後。`@types/node` はDependabotの対象外にしたので、その時に手動で合わせる

## 後片付け（2026-09-29）

```bash
cd day6 && docker compose down   # コンテナとネットワークを削除（ボリュームは残す）
rm -rf day8/e2e/test-results day8/e2e/playwright-report   # .gitignore済みの実行結果
```

- 残したもの:
  - day6のDBのボリューム（`day6_db-data`）。中身はテストで作ったデータだけなので、不要なら `docker compose down -v` で消せる
  - ブラウザと本体のキャッシュ: Playwright（`~/Library/Caches/ms-playwright`、557MB）、Cypress（`~/Library/Caches/Cypress`、641MB）。不要になったら `npx playwright uninstall --all`・`npx cypress cache clear` で消せる
  - Dependabotの `@types/node` のメジャー更新の除外（Node.js本体を上げる時に見直す）
