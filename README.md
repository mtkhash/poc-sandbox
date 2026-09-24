# 101projects

2026-09-21〜2026-12-30の期間、筋トレ的にアプリ開発を続けるプロジェクト集。

- 何を作るかは都度対話で決める（自動生成はしない）
- 1つの取り組みごとに `day{n}/` フォルダを作成する
- 各 `day{n}/` は独立したアプリ/実験として進める

## 進め方

1. `dayN/` フォルダを作成
2. そのフォルダでClaude Codeを起動して対話しながら進める
3. 完了・中断に関わらず記録を残す

## Log

| Day | 内容 | ステータス |
|-----|------|-----------|
| day1 | 101projects 進捗トラッカー | 完了 |
| day2 | 天気アプリ（外部API連携） | 完了 |
| day3 | ミニファイルアップローダー（EC2 + nginx + S3） | 完了 |
| day4 | QRコード生成API（Docker基礎 + Go版 + GitHub Actions） | 完了 |
| day5 | コンテナのクラウド実行（ECS Fargate / Cloud Run）+ Terraform | 計画中 |

## day4メモ

QRコード生成API（Express）を**Dockerでコンテナ化**。Dockerfile・レイヤーキャッシュ・ポート公開（`-p`と`-e PORT`の関係）・環境変数の上書きを体験し、PID 1でCtrl+C/`docker stop`が効かない問題を終了処理（graceful shutdown）で解決（`docker stop` 10.2秒→0.2秒）。続けて同じアプリをGoで書き直し、マルチステージビルドでイメージサイズを比較（Node.js版173MB → Go版はscratchで6.55MB、Node.js版と同じAlpineにそろえても15.2MB）。さらにGo版に**GitHub ActionsのCI**（lint/test → amd64/arm64のマルチアーキテクチャビルド → GHCRへpush）を構築し、ブランチ→PR→マージの流れも体験。詳細は [day4/README.md](day4/README.md) 参照。

## day3メモ

ミニファイルアップローダーを**AWS（EC2+S3）とGCP（Compute Engine+Cloud Storage）の両方**に構築し、動作確認・後片付けまで完了。VMにロール/サービスアカウントを紐付けてアクセスキーを使わない設計、IAM/ファイアウォール周りのAWS-GCP比較、文字化け対応など、詳細は [day3/README.md](day3/README.md) 参照。

## day2メモ

OpenWeatherMap APIを叩く天気アプリ。APIキーをブラウザに持たせないよう、GCP Cloud FunctionsとAWS Lambdaの両方でプロキシを実装・比較。詳細は [day2/README.md](day2/README.md) 参照。

## 今後のロードマップ（day4〜day6予定）

day3までのアプリ単体の学習から、コンテナ・CI/CD・IaCといったインフラ寄りの技術に軸足を移す。day4で作るQRコード生成アプリを土台に、同じ成果物を一本のパイプラインで育てていく（day数が増えるほど「以前手動でやったことをコード化する」対比学習ができる設計）。

| Day | テーマ | 内容 |
|---|---|---|
| day4 | Docker / Linuxコンテナ基礎 + Go言語 + GitHub Actions | QRコード生成API（Node.js）をコンテナ化し、同日中にGoで書き直してマルチステージビルドでイメージサイズを比較。さらにGo版にCI（lint/test/build、GHCRへのpush）を構築 |
| day5 | コンテナのクラウド実行 + Terraform | day4のGo版イメージを各クラウドのレジストリ（AWS ECR / GCP Artifact Registry）にpushし、AWS ECS Fargate と GCP Cloud Run にデプロイ（day3のEC2/GCE手動運用との対比）。まず手動（コンソール/CLI）で構築・確認・削除してから、同じ環境をTerraformでコード化し`terraform apply`で再現する（最初からTerraformは使わない）。詳細は [day5/README.md](day5/README.md) |
| day6 | React（+ Docker Compose候補） | QRアプリ（またはday1のトラッカー）のフロントエンドをReactで構築。フロント+APIをDocker Composeでまとめて起動する案も |

当初day5に予定していたGo言語、day6に予定していたGitHub Actionsをday4で前倒し実施したため、day5以降は2日分前倒しにし、さらにFargateとTerraformを同じday5にまとめた（2026-09-24）。具体的な内容は各dayの着手時に対話で詰める。ここは大枠の予定であり、進めながら変更してよい。

## 今後のアイデアメモ

day6以降、上記のパイプラインが一段落した後に、また別の技術を試す時の題材として温存しているアプリ案。

- **URL短縮サービス**: 長いURLを渡すと短いコードを発行し、アクセスするとリダイレクトする。これまでのプロジェクトで未経験の「永続化（DB/KVストア）」を扱う題材として良さそう
- **簡易メモ/掲示板API**: CRUD（作成・一覧・削除）の練習になる汎用的な構成。どのフレームワーク学習にも使い回しやすい

day1の進捗トラッカー（localStorage版）を発展させる案。節目の日にやると良さそう。

- **DB化**: 自前サーバー+APIは大掛かりなので、Supabase/Firebaseなど無料枠のBaaSでサーバーレスにDB化する
- **GitHub連携**: privateリポジトリのスクレイピングは厳しいので、GitHub APIをトークン認証で叩いて連携する
- **Reactへの書き換え**: 素のJS（`renderGrid`で`innerHTML`を毎回作り直し、イベントも貼り直す方式）をReactに置き換え、仮想DOMの恩恵を体感する。DB化やGitHub連携で複雑さが増した後にやると効果を実感しやすい

複数コンテナを扱う時に試したい案。

- **Docker Compose**: 複数のコンテナ（例: API + DB、フロント + API、nginx + API）を1つの`compose.yaml`で定義し、`docker compose up`でまとめて起動する。day4まではコンテナ1つだけなので出番がなかった。day6のReact（フロント+API）か、URL短縮サービス（API + PostgreSQL/Redis）で使うのが自然

セキュリティ・依存関係の管理にまとめて時間を取ってやりたい案。day4でCI、day5でデプロイの流れができた後（パイプラインに組み込める状態）にやると効果を実感しやすい。

- **Dependabot（バージョン更新）**: `.github/dependabot.yml` で、GitHub Actions（`actions/checkout@v7`など）、Goモジュール（`day4/app-go`）、npm（`day3/app`・`day4/app`）、Dockerfileのベースイメージ（`node:24-alpine`・`golang:1.27-alpine`・`alpine:3.24`）の更新PRを自動で作らせる。PRにCIが走るので、更新しても壊れないかを確認してからマージする流れも体験できる
- **Dependabotアラート / セキュリティアップデート**: 既知の脆弱性がある依存を検知してアラート・修正PRを出す仕組み。バージョン更新との違いを整理する
- **コンテナイメージの脆弱性スキャン**: Docker Scout（`docker build`の出力で案内されていた`docker scout quickview`）やTrivyをCIに組み込み、脆弱性があればCIを失敗させる。Node.js版（Alpine+Node.js）とGo版（scratch）で検出数を比較すると、day4のイメージサイズ比較と同じく「中身が少ないほど攻撃対象も少ない」ことを数字で確認できる
- **言語ごとの脆弱性チェック**: Goは`govulncheck`（実際に呼んでいるコードに脆弱性があるかまで判定する）、npmは`npm audit`
- **Actionsのハードニング**: Actionsをタグ（`@v7`）ではなくコミットSHAで固定する（タグの付け替えによるサプライチェーン攻撃対策。Dependabotで更新を追従できる）、`permissions`を最小にする（day4のワークフローではジョブごとに設定済み）、`runs-on`のバージョン固定（`ubuntu-latest`はUbuntu 26へ移行予定と予告が出ていた）
- **SBOM / provenance（来歴証明）**: `docker/build-push-action`の`sbom`・`provenance`オプションで、イメージに「何が入っているか」「どこでどうビルドされたか」を添付する
- **GitHubのセキュリティ機能**: secret scanning（トークン等のコミット検知）、CodeQL（コードの静的解析）。privateリポジトリでは有料プランが必要な機能があるので利用条件を確認してから
- **依存の棚卸し**: 更新が止まっているライブラリ（例: QR生成の`skip2/go-qrcode`は2020年から更新なし）の見直し、GHCRに溜まる古いイメージの削除（保持ルール）、手元の認証情報の整理（`docker login ghcr.io`に使ったgh CLIトークンや、追加した`read:packages`スコープ）

公開サイトができた後に試したい計測系の案。

- **Google Analytics（GA4）導入**: 計測タグ（gtag.js）を埋め込み、ページビューやカスタムイベント（例: QR生成ボタンのクリック、短縮URLのアクセス）を計測してみる。実際にアクセスがある公開URLが必要なので、day6のReactフロントを公開した後や、URL短縮サービスを作る時に組み合わせると良さそう。SPAでのページ遷移計測やCookie同意まわりも合わせて学べる
