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
