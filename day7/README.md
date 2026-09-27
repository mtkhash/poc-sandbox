# day7: セキュリティ・依存関係の管理 + day6のCI

day4でCI、day5でデプロイ、day6でnpm・pgxの依存を持つ複数コンテナのアプリまでそろったので、今回は**それらの依存やイメージに既知の脆弱性がないかを継続的に確認する仕組み**を作る。土台として、まだCIがないday6にCIを作り、そこにチェックを積み上げていく。

## ステータス

進行中（2026-09-27〜）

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

`.github/workflows/day6-url-shortener.yml` を追加。day4のワークフロー（`qr-api-go.yml`）と同じ形で、`day6/**` の変更時だけ動く。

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
cd day6/api && govulncheck ./...
cd day6/web && npm audit
```

| 対象 | ツール | 結果 |
|---|---|---|
| day6/api | `govulncheck` | **1件検出**（下記） |
| day4/app-go | `govulncheck` | 0件 |
| day6/web・day4/app・day3/app | `npm audit` | 0件 |

day6/apiの検出内容:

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
