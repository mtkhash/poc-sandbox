# day8: E2Eテスト（Playwright）+ CI

day6のURL短縮サービスには、Goのテストとフロントのlint・型チェックはあるが、**ブラウザで画面を操作して、フロント → nginx → API → DB まで通しで動くか**を確かめるテストがない。Playwrightで書き、day7のCIに入れる。

## ステータス

完了（2026-09-29）。PR #14・#16・#17 をマージ。

## 決めたこと

- `day008/e2e/` に `@playwright/test`（1.63.0）。day6のコードは触らず、`day006/compose.yaml` を外から起動してテストする
- 対象は、Viteの開発サーバーではなく、Composeで起動した本番相当の構成（nginx経由の `:8080`）。実際に配る形（ビルド済みのJS + nginxの転送ルール）で確かめる

## ステップ1: 5本のテスト

| テスト | 確かめること |
|---|---|
| 短縮すると一覧に出る | 作成 → 一覧に「0 クリック」で出る → 入力欄が空に戻る |
| http/https以外のURL | `ftp://` を送ると、APIのエラーが `role="alert"` で出る |
| リダイレクトとクリック数 | リンクを押すと新しいタブで元のURLに飛び、「更新」で「1 クリック」になる |
| コピー | クリップボードの権限を与え、コピー後に `navigator.clipboard.readText()` が短縮URLと一致する |
| 削除 | `confirm` をキャンセルすると残り、OKすると消える |

- 要素はCSSのクラスではなく、役割と文言（`getByRole('button', { name: '短縮する' })`）で探す。見た目の変更で壊れにくく、支援技術から見て正しい構造かも確かめられる
- リダイレクト先はアプリ自身のURLにした（外のネットワークに頼らない）
- `window.confirm` は既定で「キャンセル」になる。`page.once('dialog', ...)` で答えを決める

**最初にコピーのテストが失敗した**: 失敗した時のページのスナップショット（`error-context.md`）を見ると、押したのは前のテストで作った行だった。`click()` や `textContent()` は、その瞬間に当てはまる要素を相手にするので、新しい行が出る前の先頭の行を押していた。`expect(locator)` は条件を満たすまで再試行する（既定5秒）が、`textContent()` の値に対する `expect(値)` は再試行しない。**待つのは `expect(locator)` の方**。

## ステップ2: テストの独立性

`--repeat-each=5`（25本を4ワーカーで並列）にすると、5本が失敗した。どれも、ほかのワーカーが同じDBに作った行を「一覧の先頭 = 自分の行」と見ていたため（1回目は1ワーカーで順番に動いたので、たまたま通った）。

| 直し方 | 長所 | 短所 |
|---|---|---|
| テストごとにDBを空にし（`TRUNCATE`）、1ワーカーで順番に | 「先頭の行」「空の状態」を前提にできる | 並列にできない。テストからDBに触る |
| **テストごとに一意なデータを作り、そのデータで行を探す**（採用） | 並列のまま動く。既存のデータがあっても動く | 一覧の件数のような全体の状態は確かめにくい |

`https://example.com/?e2e=<UUID>` で作り、`getByRole('listitem').filter({ hasText: url })` で自分の行を探す。「先頭に出る」は並列では保証できないので「一覧に出る」にした（並び順はGoの結合テストで確かめている）。直した後は50本を8ワーカーで流しても全部通った。

## ステップ3: flakyなテストをわざと作る

同じコードで、成功したり失敗したりするテストを**flaky**と呼ぶ。原因の多くは待ち方。`page.route()` で作成のAPIに割り込み、応答をランダムに遅らせて再現した（`tests/flaky-demo.spec.ts`。`FLAKY_DEMO=1` の時だけ動く）。20回ずつの結果:

| 書き方 | 応答の遅れ | 成功 / 失敗 |
|---|---|---|
| `waitForTimeout(500)` の後に `expect(await row.isVisible()).toBe(true)` | 0〜1秒 | 10 / 10 |
| `await expect(row).toBeVisible()` | 0〜1秒 | 20 / 0 |
| 同上 | 0〜8秒 | 12 / 8（既定の5秒を超えた分） |

- 固定時間の待ちは、遅い時は間に合わず、速い時は無駄に待つ。延ばしても失敗が減るだけで、テストが遅くなる
- 自動で待つのにも期限がある。本当に遅い時は、期限を延ばすより遅さそのものを疑う

**リトライはflakyを隠す**: `--retries=2` では、失敗してからやり直して通ったテストは「flaky」と出るだけで、終了コードは0（CIは緑）。`--fail-on-flaky-tests` で赤にできる。失敗率50%でも、3回とも失敗する確率は12.5%に下がるだけで、**不安定さは直らず見えにくくなる**。

## ステップ4: 失敗した時の証拠を残す

```ts
trace: 'retain-on-failure',     // 操作ごとのDOM・ネットワーク・コンソール
screenshot: 'only-on-failure',
video: 'retain-on-failure',
```

失敗したテストごとに `test-results/` に `trace.zip`（`npx playwright show-trace` で開く）・スクリーンショット・動画・`error-context.md` が残る。ステップ3の失敗をトレースで追うと、確かめた時点（1629ms）ではPOSTがまだ送られてもいなかった（送られたのは1948ms）ことが、再実行せずに分かった。CIで失敗して手元で再現できなくても、トレースで追える。

記録すると約20%遅くなった（50本で 12.5〜13.7秒 → 15.0〜16.2秒）。CIでは、**リトライなし + 全部のテストで記録し、失敗した時だけ残す**にした。Playwrightのひな形は「CIでは `retries: 2` + `trace: 'on-first-retry'`」だが、flakyを緑にするうえ、リトライが成功すると成功した時の記録しか残らない。

## ステップ5: CIに入れる

`.github/workflows/day8-e2e.yml`。`day006/**` か `day008/e2e/**` が変わった時に動く。

1. `npm ci` → `npx playwright install --with-deps chromium`
2. `docker compose up --build --wait` でday6を起動し、`/api/links` が200を返すまで `curl --retry` で待つ
3. `npx playwright test`（`github` レポーターで、失敗がPRの該当行に注釈として出る）
4. 失敗した時だけ: `docker compose logs` を出し、HTMLレポートをartifactに保存（7日）

- `--wait` が健全性まで確かめるのは、ヘルスチェックのある db だけ。nginx経由の `/healthz` は、SPAのフォールバック（`location /`）に落ちて常に200を返すので、nginx → API → DB を通る `/api/links` で待つ
- ハードニングはday7と同じ（SHAの固定・`ubuntu-24.04`・`permissions: {}`・`persist-credentials: false`）
- ジョブ全体は1分34秒。Chromiumのインストール27秒、day6のビルドと起動52秒、テスト5本は6秒。privateリポジトリの標準ランナーは2コアなので、1ワーカーで動いた
- テストを1本わざと壊してpushし、PRの該当行の注釈・Composeのログ・artifact（`gh run download` → `npx playwright show-report`）を確かめてから戻した

## まとめ

### テストピラミッド

| 層 | day6での中身 | 本数 | 時間 | 何が本物か |
|---|---|---|---|---|
| ユニット | `main_test.go`（`httptest` とメモリ版のストア） | 9 | 1本 0〜0.05秒 | Goのコードだけ |
| 結合 | `store_test.go`（同じテストをメモリ版とPostgreSQL版に） | 2（各4） | 0.08秒 | 本物のPostgreSQL |
| E2E | Playwright | 5 | 約2.7秒（CIではビルド込みで1分半） | ブラウザ・ビルド済みのReact・nginx・API・PostgreSQL |

上の層ほど本物に近く、遅く、準備が重く、不安定になりやすい。

| 確かめたいこと | 見える層 |
|---|---|
| 不正なURLの細かいパターン | ユニット（表で網羅）。E2Eは「エラーが画面に出る」の1本だけ |
| 新しい順に並ぶ、コードが重なったら作り直す | 結合（本物のSQLでしか確かめられない） |
| nginxの転送ルール | E2Eだけ（`/healthz` が常に200になることは、Goのテストからは見えない） |
| `confirm`・クリップボード・新しいタブ | E2Eだけ（ブラウザの機能） |

**細かい条件は下の層で網羅し、E2Eは部品が正しくつながっているかを主要な流れだけで確かめる**。

### DBの扱いは、層ごとに逆だった

結合テストは `TRUNCATE` して空から順番に（DB全体の状態を確かめたい）、E2Eは一意なデータで並列に（遅いので並列にしたい、既存のデータがあっても動かしたい）。ただし、**同じDBに両方を流すと、`TRUNCATE` がE2Eのデータを消す**。CIではジョブごとに別のDBなので問題ないが、手元のComposeのDBに `go test` を流すと消える（実際に消えた）。

### flakyの原因は、今回は全部テストの書き方だった

待たずに値を読んだ（ステップ1）、ほかのテストがいると崩れる前提（ステップ2）、固定時間の待ち（ステップ3）。どれも1回目は通るか、たまに通るものだった。**1回通っただけで信用せず、`--repeat-each` と並列で何度も流してから入れる**。

やらなかったこと: Firefox・WebKit、Composeのビルドのキャッシュ（`type=gha`）、ブランチ保護（PR #14 を、最後のCIが終わる前にマージしてしまった）、`page.route()` での失敗系の画面、`toHaveScreenshot()` での見た目の差分。

## 後片付け（2026-09-29）

`docker compose down`、`test-results/`・`playwright-report/` を削除。Playwrightのブラウザ（`~/Library/Caches/ms-playwright`、557 MB）は残している（`npx playwright uninstall --all` で消せる）。Dependabotで `@types/node` のメジャー更新を対象から外した（Node.js本体を上げる時に見直す）。

`day008/cypress/` に比較用のCypressのテストがあるが、動かして確かめていない。
