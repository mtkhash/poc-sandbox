# day7: セキュリティ・依存関係の管理 + day6のCI

day4でCI、day5でデプロイ、day6でnpm・pgxの依存を持つ複数コンテナのアプリまでそろったので、今回は**それらの依存やイメージに既知の脆弱性がないかを継続的に確認する仕組み**を作る。土台として、まだCIがないday6にCIを作り、そこにチェックを積み上げていく。

## ステータス

完了（2026-09-27）: day6のCI、`govulncheck` / `npm audit`、Trivyによるイメージスキャン、Dependabot（バージョン更新・アラート・セキュリティアップデート）、Actionsのハードニング（SHA固定・`runs-on` 固定・zizmor）まで実施。PR #3・#4・#12 と、Dependabotの PR #7〜#11 をマージ（#5・#6はクローズ）

## 進め方

day5と同じく「まず手元で試して結果を読む → CIに組み込む」の順で進める。

1. **day6のCI**: api（PostgreSQLを `services` で起動して `go test -race`、gofmt・vet・golangci-lint）と web（`npm ci` → lint → build）、イメージのビルド確認
2. **言語ごとの脆弱性チェック**: `govulncheck`（Go）と `npm audit`（npm）を手元で実行し、CIに追加
3. **コンテナイメージの脆弱性スキャン**: Trivyで day4 Node版 / day4 Go版 / day6 api / day6 web を比較し、CIでHIGH/CRITICALがあれば失敗させる
4. **Dependabot**: Actions・gomod・npm・Dockerfileのバージョン更新PRを作らせ、CIが通るのを確認してマージする。アラート/セキュリティアップデートとの違いを整理
5. **Actionsのハードニング**: Actionsをコミット単位で固定（SHA固定）、`runs-on` のバージョン固定。SHA固定でもDependabotで更新を追従できることを確認

## 事前に決めたこと（2026-09-27）

| 項目 | 決定 | 理由 |
|---|---|---|
| 範囲 | 上の1〜5。SBOM/provenance・依存の棚卸しは今回やらない | ロードマップのセキュリティ系の案のうち、CIに組み込めて効果を体感しやすいものに絞る |
| CodeQL / secret scanning | 利用条件の確認のみ | リポジトリがprivateのため、GitHub Advanced Security（有料）が必要。Dependabot・Trivy・`govulncheck`・`npm audit` は無料で使える |
| day6のイメージ | CIではビルドのみ（GHCRへpushしない） | day6はデプロイ先がないので、Dockerfileが壊れていないことと、スキャン対象を作ることが目的 |

## ステップ1: day6のCI（2026-09-27）

`.github/workflows/day6-url-shortener.yml` を追加。day4のワークフロー（`qr-api-go.yml`）と同じ形で、`day006/**` の変更時だけ動く。

| ジョブ | 内容 |
|---|---|
| `api` | `services` でPostgreSQL（compose.yamlと同じ `postgres:18-alpine`）を起動 → `init.sql` を流す → gofmt / vet / golangci-lint / `go test -race` |
| `web` | `npm ci` → `npm run lint`（oxlint）→ `npm run build`（`tsc -b` の型チェック込み） |
| `image` | api・webのイメージをmatrixでビルド（pushはしない） |

- day6のDBのテスト（`TestPostgresStore`）は `TEST_DATABASE_URL` がある時だけ動く作りにしていたので、CIでは環境変数を設定するだけでスキップされなくなる
- `services` のコンテナはリポジトリをチェックアウトする前に起動するため、Composeのように `init.sql` をマウントできない。ランナーに入っている `psql` でテーブルを作る

### 結果

PR（#3）上で4ジョブすべて緑。`api` ジョブのログで、手元ではスキップされていた `TestPostgresStore` の4サブテストがPostgreSQLに対して走り、PASSしたことを確認した。

## ステップ2: 言語ごとの脆弱性チェック（2026-09-27）

### 手元で実行

```bash
go install golang.org/x/vuln/cmd/govulncheck@latest
cd day006/api && govulncheck ./...
cd day006/web && npm audit
```

| 対象 | ツール | 結果 |
|---|---|---|
| day006/api | `govulncheck` | **1件検出**（下記） |
| day004/app-go | `govulncheck` | 0件 |
| day006/web・day004/app・day003/app | `npm audit` | 0件 |

day006/apiの検出内容:

```
Vulnerability #1: GO-2026-5970
    Infinite loop on invalid input in golang.org/x/text
  Found in: golang.org/x/text@v0.29.0
  Fixed in: golang.org/x/text@v0.39.0
  Example traces found:
    #1: main.go:26:21: url.connectDB calls pgxpool.Pool.Ping, which eventually calls norm.Form.Properties
```

- 自分では `golang.org/x/text` を直接使っていないが、pgx（`pgconn` → `x/text/secure/precis`、`go mod why -m` で確認）経由の**間接依存**に脆弱性があった
- `govulncheck` は「依存に脆弱性があるか」だけでなく、**自分のコードからその脆弱な関数まで呼び出し経路があるか**まで調べ、経路（trace）を示してくれる。経路がなければ「importしているが呼んでいない」として別枠の表示になり、失敗にはならない。`npm audit` はこの判定をせず、依存ツリーにあれば報告する

### CIに追加 → 失敗を確認 → 修正

1. `govulncheck`（day4・day6のapi）と `npm audit --audit-level=high`（day6のweb）をCIに追加してpush → 想定どおり day6の `api` ジョブが `govulncheck` で失敗し、後続の `image` はスキップされた（day4は緑）
2. `go get golang.org/x/text@v0.39.0 && go mod tidy` で修正。`x/sync` も v0.17.0 → v0.21.0 に上がった（新しい `x/text` が要求するため。Goは要求される中で最小のバージョンを選ぶ＝MVS）

- `govulncheck` のバージョンは `go run ...@v1.8.0` で固定した（`@latest` だとツールの更新でCIの結果が変わりうる）。ただし脆弱性DBは実行時に取得するので、**コードを変えていなくても、新しい脆弱性が公開された日からCIが赤くなる**ことがある
- `npm audit` はhigh以上で失敗にした。lowやmoderateまで失敗にすると、影響の小さい指摘でも開発が止まるため

## ステップ3: コンテナイメージの脆弱性スキャン（Trivy）（2026-09-27）

### 手元で4つのイメージを比較

```bash
brew install trivy   # v0.74.0
docker build -t scan/qr-node day004/app   # ほか3つも同様
trivy image scan/qr-node
```

| イメージ | ベース | サイズ | 検出（全重大度） |
|---|---|---|---|
| day4 Node版（qr-node） | `node:24-alpine` | 173MB | **9件**（HIGH 4 / MEDIUM 5）。OSパッケージは0件 |
| day4 Go版（qr-go） | `scratch` | 6.55MB | 0件 |
| day6 api | `scratch` | 10.4MB | 0件 |
| day6 web | `nginx:1.30-alpine` | 62MB | **1件**（HIGH: libexpat CVE-2026-93990） |

- Go版（scratch）はイメージ内にGoバイナリ1つしかないので、Trivyが調べる対象は「バイナリに埋め込まれたGoモジュールの一覧」だけ。day4のイメージサイズの比較と同じく、**中身が少ないほど攻撃対象（と対応の手間）も少ない**
- day6 apiの `x/text` の脆弱性はステップ2で修正済みなので0件。修正前なら、Trivyもバイナリに埋め込まれたモジュールのバージョンから検出していたはず（ただし `govulncheck` と違い、呼び出し経路までは見ない）

### `npm audit` は0件なのに、Trivyで9件出た理由

9件すべてが `usr/local/lib/node_modules/npm/node_modules/...`（brace-expansion・ip-address・tar・undici）だった。**アプリの依存ではなく、ベースイメージ `node:24-alpine` に同梱されている npm CLI 自体の依存**。

| | 見ている範囲 |
|---|---|
| `npm audit` | アプリの `package-lock.json` に書かれた依存だけ |
| Trivy（イメージ） | イメージに入っている全ファイル（OSパッケージ、ベースイメージ同梱のnpm、Goバイナリ内のモジュール情報など） |

アプリの実行にnpmは不要なので、対策としては実行用のステージでnpmを消す（`rm -rf /usr/local/lib/node_modules/npm /usr/local/bin/npm /usr/local/bin/npx`）か、distroless等のnpmが入っていないイメージを使う方法がある。day4のNode版は現在CIの対象外なので、今回は記録のみ。

### ベースイメージがまだ修正されていない

最新の `node:24-alpine`・`nginx:1.30-alpine` をpullし直しても同じ脆弱性が残っていた。一方、`apk list -u` で見るとAlpineのリポジトリにはlibexpatの修正版（2.8.5-r0）がすでに出ていた。**Alpineのパッケージ更新 → 公式イメージの作り直し**の間には時間差がある。

day6 webのDockerfileの実行用ステージに `RUN apk upgrade --no-cache` を追加して解消（手元のTrivyで0件を確認）。

- トレードオフ: ビルドするたびにその時点の最新パッケージが入るので、同じDockerfileでもビルド日によって中身が変わる（再現性が下がる）。その代わり公式イメージを待たずに修正が入る。Dependabotでベースイメージのダイジェストを追う（ステップ4）方法と組み合わせる

### CIに追加

`image` ジョブでビルド（`load: true`）した後、`aquasecurity/trivy-action` でスキャンする。修正版がある（`ignore-unfixed: true`）HIGH/CRITICALがあれば失敗にする。

- 修正版がない脆弱性まで失敗の対象にすると、自分では対処できない理由でCIが止まり続けるので除外した（表示はされる）
- **`trivy-action` はタグではなくコミットSHAで固定**した。2026-03-19に、盗まれた認証情報で `trivy-action` の77タグ中76タグが強制pushで書き換えられ、CIのシークレットを盗むコードに差し替えられる事件があった（[GHSA-69fq-xp46-6x23](https://github.com/aquasecurity/trivy/security/advisories/GHSA-69fq-xp46-6x23)）。`@v0.35.0` のようにタグを指定していた利用者は、ワークフローを変えていないのに悪意あるコードを実行させられた。**セキュリティツールそのものがサプライチェーン攻撃の入口になった例**で、ステップ5のSHA固定の動機そのもの。Trivy本体のバージョン（`version: v0.74.0`）も固定した
- 実害を減らす意味では、ジョブの `permissions` を `contents: read` に絞り、シークレットを渡していないことも効く（盗まれるものが少ない）

### CIで起きたこと

1. Trivyを追加してpush → 想定どおり `image (web)` がlibexpatで失敗。ところが**検出0件の `image (api)` も `cancelled` になった**。matrixはデフォルトで `fail-fast: true` のため、webが失敗した時点で実行中のapiが巻き添えでキャンセルされていた（`gh pr checks` では `fail` と表示されるので紛らわしい）。イメージごとの結果を独立して見たいので `fail-fast: false` にした
2. webのDockerfileに `apk upgrade` を追加してpush → 緑

## ステップ4: Dependabot（2026-09-27）

### 3つの仕組みの違い

| 仕組み | きっかけ | 何をする | 設定場所 |
|---|---|---|---|
| **Dependabotアラート** | 使っている依存に脆弱性が公開された | Securityタブに警告を出す（PRは作らない） | リポジトリ設定（Code security） |
| **セキュリティアップデート** | アラートが出た | 脆弱性を直せる最小のバージョンに上げるPRを作る | リポジトリ設定（アラートが前提） |
| **バージョン更新** | 定期実行（週1など） | 脆弱性に関係なく、新しいバージョンへ上げるPRを作る | `.github/dependabot.yml` |

- アラートとセキュリティアップデートは「脆弱性が出た時の対応」、バージョン更新は「普段から最新に近づけておく」もの。普段から追従していれば、脆弱性が出た時の差分が小さく済む
- ステップ2・3の `govulncheck` / Trivy も脆弱性の検知だが、**CIが動いた時（pushやPR）にしか調べない**。Dependabotアラートは、コードを触っていなくても脆弱性DBの更新をきっかけに通知が来る点が違う

### `.github/dependabot.yml`

| エコシステム | 対象 |
|---|---|
| `github-actions` | `.github/workflows/` のActions |
| `gomod` | day004/app-go、day006/api |
| `npm` | day006/web、day004/app、day003/app |
| `docker` | 4つのDockerfileの `FROM` |
| `docker-compose` | day006/compose.yaml の `postgres:18-alpine` |

- **スケジュール**: 毎週月曜9時（`timezone: Asia/Tokyo`。指定しないとUTC）
- **groups**: minor/patchはエコシステムごとに1つのPRにまとめ、メジャーだけ個別のPRにする。更新ごとにPRが出ると数が多くなりすぎるため
- **cooldown（7日）**: 公開から7日たったバージョンだけを提案する。trivy-actionの件のように、乗っ取られて公開された悪意あるバージョンは数日以内に見つかって取り下げられることが多いので、すぐに取り込まない。セキュリティアップデートには適用されない（脆弱性の修正は急ぐため）
- 共通設定をYAMLのアンカー（`&common` / `<<: *common`）で1か所にまとめようとしたが、`dependabot.yml` が未定義のトップレベルキーやマージキーを受け付けるか確証がなかったので、各エントリに同じ設定を書いた

### マージ後に起きたこと

`dependabot.yml` をmainにマージし、Dependabotアラートとセキュリティアップデートを `gh api` で有効にした（`PUT /repos/{owner}/{repo}/vulnerability-alerts`・`automated-security-fixes`）。数分で次のPRとアラートが出た。

| PR | 内容 | 種類 | CI |
|---|---|---|---|
| #5 | node 24-alpine → 25-alpine（day004/app） | バージョン更新 | なし |
| #6 | node 24-alpine → 25-alpine（day006/web） | バージョン更新 | 緑 |
| #7 | express 4.22.3 → 5.2.1（day003/app） | バージョン更新 | なし |
| #8 | multer 1.4.5-lts.2 → 2.4.0（day003/app） | バージョン更新（脆弱性の修正も兼ねる） | なし |
| #9 | express 4.22.3 → 5.2.1（day004/app） | バージョン更新 | なし |
| #10 | typescript 6.0.3 → 7.0.2（day006/web） | バージョン更新 | 緑 |
| #11 | multer 1.4.5-lts.2 → 2.3.0（day003/gcp/app） | セキュリティアップデート | なし |

アラートは23件: multerが day003/app と day003/gcp/app に11件ずつ（ほぼHIGH）、uuidが day003/gcp/app に1件（MEDIUM・間接依存）。

- minor/patchのグループPRは0本。cooldown（7日）の間にあるものを除くと、minor/patchの更新はなかった
- `day003/gcp/app`（と day2 の関数）にも `package.json` があることを見落としていて、`dependabot.yml` にも、ステップ2の `npm audit` の対象にも入れていなかった。**セキュリティアップデートは `dependabot.yml` の対象に関係なく、依存グラフが見つけた全マニフェストが対象**なので、そちらで拾われた
- CIがあるのはday6の2本だけ。**Dependabotが出したPRが安全かどうかは、結局CIがどれだけ確認しているかで決まる**

### `npm audit` は0件だったのに、multerに脆弱性が23件あった理由

ステップ2で day003/app の `npm audit` は「0件」だった。npmレジストリの監査APIにバージョンを渡して確かめると、次のようになった。

| multerのバージョン | npm監査APIのアドバイザリ数 |
|---|---|
| 1.4.4 | 11件 |
| **1.4.5-lts.2** | **0件** |
| 2.0.0 | 10件 |

`1.4.5-lts.2` のように `-` が付いたバージョンは、semverでは**プレリリース版**扱いになる。npmのsemverは、`<2.0.0` のような範囲にプレリリース版を含めない（`semver.satisfies("1.4.5-lts.2", "<2.0.0")` は `false`。`includePrerelease: true` なら `true`）。multerはLTS版にこの命名を使っていたため、`npm audit` では**見逃し（偽陰性）**になり、GitHub（Dependabot）では検出された。**ツールが「0件」と言っても安全とは限らず、複数のツールを重ねる意味がある**例。

### PRごとの判断

| PR | 判断 | 理由 |
|---|---|---|
| #5・#6（Node 25） | `@dependabot ignore this major version` でクローズ | Node.jsは奇数版がLTSにならず、25は**2026-06-01にEOL済み**。サポートの切れた版に上げるのは逆効果。24はLTSで2028-04-30まで使える。このコメントで「25は今後提案しない」とDependabotに覚えさせる（26は提案される）。26は2026-10-28にLTSになるので、その後に移行を検討する |
| #10（TypeScript 7） | マージ | CI（`tsc -b` の型チェック → `vite build`、イメージビルド、Trivy）が緑。TypeScript 7はGoで書き直された新しいコンパイラだが、`tsc` コマンドとしての使い方は同じで、day6のコードでは型エラーも出なかった |
| #8・#11（multer 2.x） | 手元で動作確認してマージ | HIGHの脆弱性の修正。CIがないので、更新前と更新後のアプリを起動して同じリクエストを送り、結果を比べた（下記） |
| #9（Express 5・day4） | 手元で動作確認してマージ | 脆弱性の修正ではないが、完了済みのアプリも最新に追従させておく方が、次に脆弱性が出た時の差分が小さい。Express 5の主な破壊的変更（ルートのワイルドカード構文、`req.param()` の削除など）は使っていなかった |
| #7（Express 5・day3） | 動作確認後、`@dependabot rebase` してマージ | #8と同じ `day003/app/package-lock.json` を変えるので、#8のマージ後にコンフリクトした。コメントでDependabotにrebaseさせ、multer 2.4.0を保ったままexpressだけ上がっていることを確認してマージ |

手元の動作確認は、作業ツリーを汚さないようスクラッチ領域にアプリをコピーし、`npm install` で更新後のバージョンにして起動した。S3 / Cloud Storageの接続先は `127.0.0.1:9`（つながらないポート）に向けて、実際のクラウドにはリクエストを送らない。

| リクエスト | 更新前（express 4 / multer 1.4.5-lts.2） | 更新後（express 5 / multer 2.x） |
|---|---|---|
| day3 `GET /` | 200 | 200 |
| day3 `POST /upload`（ファイルなし） | 400 ファイルが選択されていません | 同じ |
| day3 `POST /upload`（1.2MB、上限1MB） | 413 ファイルサイズが上限を超えています | 同じ |
| day3 `POST /upload`（2KB・日本語テキスト） | 500（`ECONNREFUSED 127.0.0.1:9`＝ファイルを受け取り、保存処理まで進んだ） | 同じ |
| day4 `GET /qr?text=hi` | 200 image/png | 同じ |
| day4 `GET /qr` | 400 | 同じ |
| day4 `SIGTERM` | 終了コード0（graceful shutdown） | 同じ |

結果、multerのアラート22件はすべて `fixed` になった。

### 残った1件（uuid）は却下した

day003/gcp/app の uuid 9.0.1（CVE-2026-41907、MEDIUM）は、セキュリティアップデートが3回とも失敗していた。

- uuidは `@google-cloud/storage@7` → `gaxios@6` / `teeny-request@9` 経由の間接依存で、親が `^9` で固定している。修正版は11.1.1（メジャーが2つ上）なので、親の範囲内では上げられずDependabotが失敗していた。`@google-cloud/storage` を最新の8.2.0にしても、`gaxios@^6` のままなので解消しない
- 脆弱性の内容は「`v3()` / `v5()` / `v6()` に呼び出し側が出力バッファを渡した時、範囲外への書き込みを拒否しない」というもの。`node_modules` を調べると、gaxios・teeny-requestは `uuid.v4()` をバッファなしで呼んでいるだけで、**脆弱な関数は使われていない**
- `overrides` でuuid 11を強制することもできるが、親パッケージが想定していない組み合わせになるリスクの方が大きい

そこで、アラートを却下（dismiss）した。理由は `not_used`（GUIの表示は「Vulnerable code is not actually used」）で、コメントに根拠を残した。再オープンもできる。`govulncheck` が自動でやってくれていた「呼び出し経路があるか」の判定を、npmでは手で行った形になる。

### 設定の見直し

`dependabot.yml` のnpmの対象から day003/app を外した。day2・day3は完了済みでCIもなく、バージョン更新PRを受けても安全を確認する手段が手作業しかないため。脆弱性が見つかった時のセキュリティアップデートは、設定に関係なく来る。

### その後のPR: CIが通っていても確かめたことにならない例（2026-10-11）

day011の作業中に来た2本を、次のように判断した。

| PR | 判断 | 理由 |
|---|---|---|
| #46（npmのマイナー・パッチ: `@types/node` 24.19.0 → 24.19.1、`oxlint` 1.85.0 → 1.86.0、`vite` 8.3.1 → 8.3.2） | マージ | どれも開発用の依存で、CIの `web`（lint・ビルド）・`e2e`・`image (web)` が、まさに変わった道具を使っている |
| #45（`grafana/otel-lgtm` 0.34.0 → 0.35.0、`day006/compose.otel.yaml`） | 手元で確かめてからマージ | CIは全部緑だったが、**CIは `compose.otel.yaml` を一度も使っていない**（`compose.yaml` だけで起動する）。0.x のマイナー更新は互換性のない変更がありうるうえ、ダッシュボードとアラートの設定をイメージの中のパスにマウントしている |

#45は、手元でLGTMを起動し、アラートのルール4つが `health: ok` で読み込まれること、ダッシュボードが読み込まれること、`api cleanup` のメトリクスが届くことを確かめてからマージした。その途中で2回つまずいた:

1. **PRのブランチが古かった**: Dependabotは作った時点のmainから分かれる。#45は、その後にmainに入ったday011のステップ7（cleanupのメトリクスとアラート）を含んでおらず、`gh pr checkout 45` で取り出すとアラートが2つしかなかった。`gh pr comment 45 --body "@dependabot rebase"` でmainの上に作り直させてから確かめた
2. **ファイル1つのマウントは、gitで書き換えてもコンテナからは古いまま見える**: rebase後に `gh pr checkout 45 --force` で手元のファイルを新しくし、`up -d --build` しても、アラートは2つのままだった。手元の `alerting.yaml` には新しい設定があるのに、コンテナの中のマウント先は古い中身だった。ファイル1つのマウントは、マウントした時点のファイルの実体（inode）に結び付き、gitはファイルを書き換える時に新しいファイルを作って置き換えるため。LGTMは設定が変わっていないので作り直されず、Grafanaもアラートのルールを起動時にしか読まない。`up -d --force-recreate lgtm` でコンテナを作り直すと、4つとも読み込まれた

DependabotのPRを「CIが通ったから」でマージする前に見ること:

- **そのPRで変わったものを、CIが実際に使っているか**（手元でだけ使うファイル・設定は、CIが緑でも確かめていない）
- **PRのブランチが、今のmainより古くないか**（古ければ `@dependabot rebase`）
- 手元で確かめる時は、**設定を差し替えたらコンテナを作り直す**

## ステップ5: Actionsのハードニング（2026-09-27）

### Actionsをコミット単位で固定（SHA固定）

`uses: actions/checkout@v7` のようなタグ指定を、`uses: actions/checkout@3d3c42e...  # v7.0.1` のようにコミットSHAで指定する形に書き換えた（9種類、16か所）。

- タグは後から別のコミットに付け替えられる（ステップ3のtrivy-actionの事件）。SHAは中身から計算される値なので、同じSHAで別の中身を指すことはできない
- 末尾のコメント（`# v7.0.1`）は人間用。DependabotはSHAで固定された `uses:` も更新でき、その時はSHAとこのコメントの両方を書き換えたPRを作る
- メジャータグ（`v7`）が今どのコミットを指しているかは `gh api repos/actions/checkout/commits/v7 --jq .sha` で調べ、同じSHAのタグから正確なバージョン（v7.0.1）を特定した

### `runs-on` のバージョン固定

`ubuntu-latest` を `ubuntu-24.04` にした（CIのログの `Image: ubuntu-24.04` で、今のlatestが24.04であることを確認）。latestの指す先が26.04に変わった日に、ワークフローを変えていないのに環境（入っているツールのバージョンなど）が変わってCIが壊れる、という事態を避ける。26.04への移行は自分のタイミングで行う。

### zizmor（GitHub Actionsの静的解析）で確認

```bash
brew install zizmor   # 1.30.1
zizmor --offline .github/workflows/
zizmor --offline --persona pedantic .github/workflows/   # より厳しいモード
```

| 時点 | 結果 |
|---|---|
| 固定前（main） | `unpinned-uses` 16件（high）、`artipacked` 5件 |
| SHA固定後 | `artipacked` 5件（medium） |
| 下記の対応後 | 0件（通常モード） |

対応したもの:

- **`artipacked`**: `actions/checkout` は、デフォルトでGITHUB_TOKENを `.git/config` に書き込んだままジョブを続ける。後続のステップで動く第三者のActionや、アップロードした成果物からトークンが漏れる経路になる（trivy-actionの事件で盗まれたのもこの種の認証情報）。どのジョブもgit pushしないので、`persist-credentials: false` を付けた
- **`excessive-permissions`**（pedanticモード）: ワークフロー全体に `permissions: {}` を置いた。各ジョブには必要な権限（`contents: read`、GHCRへのpushには `packages: write`）を書いてあるので、既定をゼロにしておけば、将来ジョブを追加して `permissions` を書き忘れても権限なしで動く（リポジトリ設定の既定権限に依存しない）

見送ったもの:

- **`unpinned-images`**（pedanticモード）: `services` の `postgres:18-alpine` をダイジェスト（`@sha256:...`）で固定していない。固定すると、Dependabotはワークフロー内の `services` のイメージを更新しないので、手作業で追い続けることになる。テスト用のDBで本番に出るものではないため、タグのままにした
- 名前やコメントがない（`anonymous-definition` など）という指摘はスタイルの問題なので対応していない

さらに、`.github/workflows/actions-security.yml` を追加し、`.github/**` を変更した時にCIでzizmorを実行するようにした（バージョンは `pipx run zizmor==1.30.1` で固定）。今後ワークフローを追加した時に、SHA固定を忘れるなどの退行を防ぐ。

## まとめ

### 道具ごとに「見ている範囲」が違い、どれも他が見逃したものを見つけた

| 道具 | 見ている範囲 | いつ | 今回見つけたもの |
|---|---|---|---|
| `govulncheck` | Goの依存 + **呼び出し経路** | CI（push/PR） | pgx経由の `x/text`（GO-2026-5970）。呼び出し経路つき |
| `npm audit` | `package-lock.json` の依存 | CI（push/PR） | 0件。ただしmulterのプレリリース版の表記（`-lts`）で**見逃し**があった |
| Trivy | イメージ内の全ファイル（OS・ベースイメージ同梱物・バイナリ） | CI（push/PR） | `node:24-alpine` 同梱のnpm CLIの依存9件、`nginx:1.30-alpine` のlibexpat。言語ごとのツールには見えない |
| Dependabotアラート | リポジトリ内の全マニフェスト（GitHubのアドバイザリDB） | **脆弱性DBの更新時**（コードを触らなくても） | `npm audit` が見逃したmulter 22件。自分が対象から漏らしていた `day003/gcp/app` も |
| zizmor | ワークフローの書き方 | CI（`.github/**` の変更時） | 固定されていないActions 16件、checkoutのトークン残し5件 |

「0件」は「その道具が見ている範囲に、その道具の判定方法で見つからなかった」という意味でしかない。day006/apiは `npm audit` の対象ではなく、day006/webのnginxは `govulncheck` の対象ではない。**範囲の違う道具を重ねて、隙間を減らす**という考え方になる。

### 検知しても、直し方は1つではなかった

| ケース | 対応 |
|---|---|
| 直接の依存に修正版がある（multer） | 上げる。CIがないので手元で前後比較 |
| 間接依存で、親の範囲内に修正版がある（`x/text`） | `go get` で上げる（MVSで `x/sync` もついてくる） |
| ベースイメージがまだ作り直されていない（libexpat） | Dockerfileで `apk upgrade`。再現性とのトレードオフ |
| ベースイメージ同梱物で、アプリは使っていない（npm CLI） | 記録のみ（対策案: 実行用ステージでnpmを消す） |
| 間接依存で、親が古いメジャーに固定している（uuid） | 脆弱な関数が呼ばれていないことを確認し、理由を書いて却下 |
| 更新先がEOL（Node 25） | `@dependabot ignore this major version` |

アラートを「全部ゼロにする」ことが目的ではなく、**1件ずつ「自分のアプリに影響があるか」「上げると何が壊れうるか」を判断して、判断の根拠を残す**のが実際の作業だった。

### Dependabotの価値はCIで決まる

Dependabotは「PRを作る」ところまでしかやらない。day6のPR（#6・#10）はCIが緑かどうかで判断できたが、CIのないday3・day004/app（5本）は手でアプリを起動して確かめるしかなかった。TypeScript 7のようなメジャー更新を気軽にマージできたのは、ステップ1で型チェックとビルドをCIに入れておいたから。ただし、CIが緑でも、そのPRで変わったものをCIが使っていなければ、何も確かめていない（2026-10-11の #45。ステップ4の最後）。

### 守る道具そのものが攻撃の入口になりうる

trivy-actionの事件（2026-03）では、脆弱性スキャナーのActionのタグが書き換えられ、CIの認証情報が盗まれた。今回入れた対策は、どれもこの種の攻撃に効く。

- **SHA固定**: タグを付け替えられても、固定したコミットのまま動く
- **Dependabotのcooldown（7日）**: 公開直後の悪意あるバージョンを取り込む前に、見つかって取り下げられる時間を取る
- **`persist-credentials: false`・`permissions: {}`**: それでも悪意あるコードが動いた時に、盗めるものを減らす

### 今回やらなかったこと（次の発展候補）

- **SBOM / provenance**: `docker/build-push-action` の `sbom`・`provenance` でイメージに添付する（day4のGHCRへのpushに足せる）
- **依存の棚卸し**: 更新が止まっている `skip2/go-qrcode`、GHCRに溜まった古いイメージ、手元のトークンやスコープの整理
- **CodeQL / secret scanning**: privateリポジトリではGitHub Advanced Security（有料）が必要。利用条件の確認のみで未実施
- **ブランチ保護（必須チェック）**: 今はCIが赤でもマージできる。mainへのマージにCIの成功を必須にする（privateリポジトリでの利用条件は要確認）
- **day4 Node版のイメージからnpmを消す**、day3・day004/appのCI（今はDependabotのPRを手で確認するしかない）
- **Node 26への移行**: 2026-10-28にLTSになった後
- **`services` のイメージのダイジェスト固定**: Dependabotが追わないので見送った

## 後片付け（2026-09-27）

```bash
# スキャン用にビルドしたイメージと、今回のビルドで取得したベースイメージを削除
docker rmi scan/qr-node scan/qr-go scan/shortener-api scan/shortener-web 416b661c5bee node:24-alpine nginx:1.30-alpine
```

- 残したもの:
  - 手元のツール: `trivy`・`zizmor`（Homebrew）、`govulncheck`（`go install`）
  - リポジトリ設定: Dependabotアラートとセキュリティアップデートは有効のまま（継続的に使う）
  - day003/gcp/appのuuidアラートは却下済み（理由とコメントつき。再オープン可能）
- クラウドのリソースは作っていない。day4のワークフローがmainへのマージのたびにGHCRへイメージをpushしている（day4から続く動き）ので、古いイメージの削除は「依存の棚卸し」でまとめて行う
