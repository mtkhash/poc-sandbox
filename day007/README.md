# day7: セキュリティ・依存関係の管理 + day6のCI

依存やイメージに既知の脆弱性がないかを、継続的に確かめる仕組みを作る。土台として、まだCIのないday6にCIを作り、そこにチェックを積む。

## ステータス

完了（2026-09-27）。PR #3・#4・#12 と、Dependabotの #7〜#11 をマージ（#5・#6 はクローズ）。

## 決めたこと

- 進め方は day5 と同じく「手元で試して結果を読む → CIに入れる」
- CodeQL・secret scanning は、privateリポジトリでは GitHub Advanced Security（有料）が要るので、利用条件の確認だけ。Dependabot・Trivy・`govulncheck`・`npm audit` は無料
- day6のイメージは、CIでビルドだけする（デプロイ先がないのでpushしない）

## ステップ1: day6のCI

`.github/workflows/day6-url-shortener.yml`。`day006/**` が変わった時だけ動く。

| ジョブ | 中身 |
|---|---|
| `api` | `services` で PostgreSQL を起動 → `init.sql` を流す → gofmt / vet / golangci-lint / `go test -race` |
| `web` | `npm ci` → `npm run lint`（oxlint）→ `npm run build`（`tsc -b` の型チェック込み） |
| `image` | api・web のイメージを matrix でビルド（pushしない） |

- DBのテストは `TEST_DATABASE_URL` がある時だけ動く作りなので、CIで環境変数を渡すと、手元では飛ばしていたテストが動いた
- `services` のコンテナはチェックアウトの前に起動するので、`init.sql` をマウントできない。ランナーの `psql` でテーブルを作る

## ステップ2: 言語ごとの脆弱性チェック（`govulncheck`・`npm audit`）

day006/api で1件見つかった（ほかの Go・npm は0件）。

```
GO-2026-5970: Infinite loop on invalid input in golang.org/x/text
  Found in: golang.org/x/text@v0.29.0 / Fixed in: v0.39.0
  #1: main.go:26:21: url.connectDB calls pgxpool.Pool.Ping, which eventually calls norm.Form.Properties
```

- 自分では `x/text` を使っていないが、pgx 経由の**間接依存**だった
- **`govulncheck` は、自分のコードから脆弱な関数まで呼び出しの経路があるか**まで調べ、経路を示す。経路がなければ失敗にしない。`npm audit` は、依存ツリーにあれば報告する
- CIに入れてpushすると、想定どおり `api` ジョブが失敗し、`image` は飛ばされた。`go get golang.org/x/text@v0.39.0` で直した。`x/sync` も上がった（新しい `x/text` が要求するため。Goは要求される中で最小のバージョンを選ぶ = MVS）
- `govulncheck` 自体のバージョンは固定した（`go run ...@v1.8.0`）。ただし脆弱性のDBは実行時に取るので、**コードを変えていなくても、新しい脆弱性が公開された日からCIが赤くなる**
- `npm audit` は high 以上で失敗にした（low・moderate で止まると開発が進まない）

## ステップ3: イメージの脆弱性スキャン（Trivy）

| イメージ | ベース | 大きさ | 検出 |
|---|---|---|---|
| day4 Node版 | `node:24-alpine` | 173 MB | **9件**（HIGH 4 / MEDIUM 5） |
| day4 Go版 | `scratch` | 6.55 MB | 0件 |
| day6 api | `scratch` | 10.4 MB | 0件 |
| day6 web | `nginx:1.30-alpine` | 62 MB | **1件**（HIGH: libexpat） |

- scratch のイメージには Goのバイナリ1つしかないので、Trivyが調べるのは「バイナリに埋め込まれたモジュールの一覧」だけ。**中身が少ないほど、攻撃の対象も対応の手間も少ない**
- **`npm audit` は0件なのに、Trivyで9件出た**: 9件とも `usr/local/lib/node_modules/npm/...`、つまり**ベースイメージに入っている npm CLI 自体の依存**だった。`npm audit` はアプリの `package-lock.json` だけを見て、Trivy はイメージの中の全部のファイルを見る。アプリの実行にnpmは要らないので、実行用のステージでnpmを消せばよい（day4のNode版はCIの対象外なので記録だけ）
- **ベースイメージの作り直しには時間差がある**: 最新の `nginx:1.30-alpine` にも libexpat の脆弱性が残っていたが、Alpineのリポジトリには修正版が出ていた。web の Dockerfile に `RUN apk upgrade --no-cache` を足して直した。代わりに、ビルドした日によって中身が変わる（再現性が下がる）
- CIでは、修正版がある（`ignore-unfixed: true`）HIGH/CRITICAL で失敗にした。修正版がないものまで失敗にすると、自分では直せない理由でCIが止まり続ける
- **`trivy-action` はコミットのSHAで固定した**: 2026-03-19に、盗まれた認証情報で `trivy-action` の77タグ中76タグが書き換えられ、CIのシークレットを盗むコードに差し替えられた（[GHSA-69fq-xp46-6x23](https://github.com/aquasecurity/trivy/security/advisories/GHSA-69fq-xp46-6x23)）。タグで指定していた人は、ワークフローを変えていないのに悪意あるコードを動かされた。**セキュリティの道具そのものが、サプライチェーン攻撃の入口になった**
- matrix は既定で `fail-fast: true` なので、web が失敗した時に、検出0件の api まで巻き添えでキャンセルされた。`fail-fast: false` にした

## ステップ4: Dependabot

| 仕組み | きっかけ | すること | 設定 |
|---|---|---|---|
| アラート | 使っている依存に脆弱性が公開された | Securityタブに警告 | リポジトリの設定 |
| セキュリティアップデート | アラートが出た | 直せる最小のバージョンに上げるPR | リポジトリの設定 |
| バージョン更新 | 定期（週1など） | 新しいバージョンに上げるPR | `.github/dependabot.yml` |

- `govulncheck`・Trivy は**CIが動いた時にしか調べない**。アラートは、コードを触っていなくても、脆弱性のDBが更新されると届く
- `dependabot.yml`: github-actions・gomod・npm・docker・docker-compose。毎週月曜9時（`timezone: Asia/Tokyo`。書かないとUTC）
- **groups**: minor/patch はエコシステムごとに1つのPRにまとめ、メジャーだけ個別に
- **cooldown（7日）**: 公開から7日たったバージョンだけを提案する。乗っ取られて公開された悪意あるバージョンは、数日で見つかって取り下げられることが多いため。セキュリティアップデートには効かない（修正は急ぐ）

### 有効にした後に来たPRと判断

| PR | 中身 | 判断 |
|---|---|---|
| #5・#6 | Node 24 → 25 | `@dependabot ignore this major version` でクローズ。奇数版はLTSにならず、25は2026-06-01にサポート終了済み。24は2028-04まで使える |
| #10 | TypeScript 6 → 7（day6） | CI（型チェック・ビルド・Trivy）が緑なのでマージ |
| #8・#11 | multer 1.4.5-lts.2 → 2.x（day3。HIGHの修正） | CIがないので、更新の前後でアプリを起動して同じリクエストを送り、結果が同じことを確かめてマージ（S3の接続先はつながらないポートにして、クラウドには送らない） |
| #9 | Express 4 → 5（day4） | 同じく前後で比べてマージ。完了済みのアプリも追従しておくと、次に脆弱性が出た時の差分が小さい |
| #7 | Express 4 → 5（day3） | #8 とコンフリクトしたので `@dependabot rebase` させてからマージ |

- `day003/gcp/app` にも `package.json` があることを見落とし、`dependabot.yml` にも `npm audit` にも入れていなかった。**セキュリティアップデートは、設定に関係なく、依存グラフが見つけた全部のマニフェストが対象**なので、拾われた
- **DependabotのPRが安全かは、CIがどれだけ確かめているかで決まる**。CIのない day3・day4 Node版は、手で起動して確かめるしかなかった

### `npm audit` は0件なのに、multer に脆弱性が23件あった

`1.4.5-lts.2` のように `-` が付くバージョンは、semverでは**プレリリース版**になる。npmのsemverは、`<2.0.0` のような範囲にプレリリース版を含めない。multerはLTS版にこの名前を使っていたので、`npm audit` は**見逃し**、GitHub（Dependabot）は見つけた（npmの監査APIでも、1.4.4 は11件、1.4.5-lts.2 は0件）。**ツールが0件と言っても安全とは限らない**。

### 直せなかった1件（uuid）は却下した

day003/gcp/app の uuid 9.0.1（MEDIUM）は、`@google-cloud/storage` → `gaxios@6` の間接依存で、親が `^9` に固定していて上げられない。脆弱性は「`v3()`/`v5()`/`v6()` に出力バッファを渡した時」の話で、`node_modules` を調べると `v4()` をバッファなしで呼んでいるだけだった。`overrides` で強制するより、理由（`not_used`）と根拠をコメントに書いて却下した。`govulncheck` が自動でやる「呼び出しの経路があるか」を、npmでは手で調べた形。

day003/app は `dependabot.yml` の対象から外した（完了済みでCIがなく、更新を確かめる手段が手作業しかない）。

### CIが通っていても、確かめたことにならない例（2026-10-11）

`grafana/otel-lgtm` の 0.34 → 0.35（#45）は、CIが全部緑だったが、**CIは `compose.otel.yaml` を一度も使っていない**。手元でLGTMを起動し、アラートのルールとダッシュボードが読み込まれることを確かめてからマージした。途中で2回つまずいた:

1. **PRのブランチが古かった**: Dependabotは作った時点のmainから分かれる。その後にmainに入った変更（アラートのルール）が入っていなかった。`@dependabot rebase` させた
2. **ファイル1つのマウントは、gitで書き換えても、コンテナからは古いまま見える**: ファイル1つのマウントは、マウントした時のファイルの実体（inode）に結び付く。gitはファイルを書き換える時に新しいファイルを作って置き換える。`up -d --force-recreate` でコンテナを作り直して直った

DependabotのPRをマージする前に見ること: **変わったものをCIが実際に使っているか**、**ブランチが今のmainより古くないか**、手元で確かめるなら**設定を変えたらコンテナを作り直す**。

## ステップ5: Actionsのハードニング

- **SHAで固定**: `actions/checkout@v7` を `actions/checkout@3d3c42e...  # v7.0.1` にした（16か所）。タグは後から付け替えられるが、SHAは中身から計算される値なので付け替えられない。Dependabotは、SHAと末尾のコメントの両方を書き換えるPRを作れる
- **`runs-on: ubuntu-24.04`**: `ubuntu-latest` の指す先が変わった日に、ワークフローを変えていないのにCIが壊れるのを避ける
- **zizmor**（GitHub Actionsの静的解析）: 固定前は `unpinned-uses` 16件・`artipacked` 5件 → 対応後0件
  - `artipacked`: `actions/checkout` は既定で GITHUB_TOKEN を `.git/config` に書いたままにする。後のステップの第三者のActionや成果物から漏れうる。どのジョブもgit pushしないので `persist-credentials: false`
  - `excessive-permissions`: ワークフロー全体に `permissions: {}` を置き、各ジョブに要る権限だけを書く。ジョブを足して書き忘れても、権限なしで動く
  - 見送った: `services` の `postgres:18-alpine` のダイジェストでの固定（Dependabotが `services` のイメージを更新しないので、手で追うことになる）
- `actions-security.yml` で、`.github/**` を変えた時にCIでzizmorを動かす（退行を防ぐ）

## まとめ

| 道具 | 見ている範囲 | いつ | 見つけたもの |
|---|---|---|---|
| `govulncheck` | Goの依存 + **呼び出しの経路** | CI | pgx経由の `x/text` |
| `npm audit` | `package-lock.json` | CI | 0件（multerを**見逃した**） |
| Trivy | イメージの中の全部（OS・ベースイメージに入っているもの・バイナリ） | CI | ベースイメージの npm CLI の依存、nginxイメージの libexpat |
| Dependabotアラート | リポジトリの全部のマニフェスト | **脆弱性のDBが更新された時** | `npm audit` が見逃したmulter、対象から漏らしていた `day003/gcp/app` |
| zizmor | ワークフローの書き方 | CI | 固定していないActions、checkoutのトークンの残し |

「0件」は「その道具が見ている範囲で、その道具の判定で見つからなかった」という意味でしかない。**範囲の違う道具を重ねて、隙間を減らす**。

検知しても、直し方は1つではなかった。上げる（multer）、間接依存を上げる（`x/text`）、ベースイメージを待たずに `apk upgrade`（libexpat）、記録だけ（npm CLI）、呼ばれていないことを確かめて却下（uuid）、サポートの切れた版は無視（Node 25）。**全部をゼロにするのではなく、1件ずつ影響と壊れうるものを判断し、根拠を残す**のが実際の作業だった。

守る道具そのものが攻撃の入口になりうる（trivy-action）。SHAの固定（付け替えられても動かない）、cooldown（取り下げられる時間を取る）、`persist-credentials: false`・`permissions: {}`（動いてしまっても盗めるものを減らす）は、どれもこの種の攻撃に効く。

やらなかったこと: SBOM / provenance、依存の棚卸し（更新の止まった `skip2/go-qrcode`、GHCRの古いイメージ、手元のトークン）、CodeQL・secret scanning（有料）、ブランチ保護（CIの成功を必須に）、Node 26への移行（2026-10-28にLTS）。

## 後片付け（2026-09-27）

スキャン用に作ったイメージとベースイメージを `docker rmi` で消した。`trivy`・`zizmor`・`govulncheck` と、Dependabotのアラート・セキュリティアップデートの設定は残している。
