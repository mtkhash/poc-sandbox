# day5: コンテナのクラウド実行（ECS Fargate / Cloud Run）+ Terraform

day4で作ったQRコード生成API（Go版）のコンテナイメージを、AWSとGCPの両方でサーバーレスなコンテナ実行環境にデプロイする。まずは手動（コンソール/CLI）で構築して仕組みを理解し、その後に同じ環境をTerraformでコード化する。

## ステータス

進行中（2026-09-25 着手）: 事前に決める事項を確定。GCP Cloud Runを手動で構築し、動作確認まで完了。次はAWS ECS Fargateの手動構築

## 進め方（重要: 最初からTerraformを使わない）

**必ず「手動で構築 → 動作確認 → 削除 → Terraformで再構築」の順で進める。** いきなりTerraformで書き始めない。

1. **手動で構築（コンソール / CLI）**: 各クラウドのコンソールやCLIで、レジストリ・実行環境・ネットワーク・権限を1つずつ作る。どんなリソースが何のために必要かを把握する
2. **動作確認**: 発行されたURLからQRコード生成が動くことを確認する
3. **手動で作ったリソースを削除する**: Terraformで作り直すため、一度きれいに片付ける（何を作ったかの記録がここで役立つ）
4. **Terraformでコード化**: 手動で作ったものと同じ構成をTerraformで書き、`terraform apply` で再現できること、`terraform destroy` で消せることを確認する

手動で作る時に**作ったリソースと設定値を記録しておく**こと。Terraformで書く時の設計図になり、「手動では何クリック/何コマンド必要だったものが、コードでは何行になるか」の対比もできる（day3のEC2手動運用と同じく、手動→コード化の対比学習が目的）。

## 構成（予定）

| | AWS | GCP |
|---|---|---|
| コンテナレジストリ | ECR | Artifact Registry |
| コンテナ実行環境 | ECS on Fargate（+ ALB） | Cloud Run |
| GitHub Actionsからの認証 | OIDC → IAMロール | Workload Identity連携 |
| IaC | Terraform（AWS provider） | Terraform（Google provider） |

```
GitHub Actions（day4のCI）
  ├─ OIDC認証 → ECR にpush               → ECS Fargate で実行 → ALB経由で公開
  └─ OIDC認証 → Artifact Registry にpush → Cloud Run で実行（HTTPSのURLが自動発行）
```

- day2（Lambda vs Cloud Functions）、day3（EC2 vs GCE）と同じく、AWSとGCPを並べて比較する
- 比較の観点: 構築に必要なリソースの数（Fargateはクラスター/タスク定義/サービス/ALB/VPC/セキュリティグループ、Cloud Runはサービス1つ）、スケールと課金（Cloud Runは0台まで縮む）、レジストリの権限管理（GHCRのような汎用レジストリ vs クラウド専用レジストリ）
- day3と同じく、静的なアクセスキーは使わない（GitHub ActionsからはOIDC、実行環境にはロール/サービスアカウント）

## 事前に決めたこと（2026-09-25）

| 項目 | 決定 | 理由 |
|---|---|---|
| 始めるクラウド | GCP Cloud Run → AWS ECS Fargate の順 | Cloud Runはほぼサービス1つで動くので先に完成形を掴み、その後Fargateで必要なリソースの多さを対比する |
| FargateのCPUアーキテクチャ | arm64（Graviton） | amd64より約20%安く、day4のマルチアーキテクチャ対応を活かせる（Cloud Runはamd64のみ） |
| レジストリへのpush | 最初は手元から（CIからのOIDC連携はTerraform化の段階で追加） | 「まず手動で」の方針に合わせる |
| Terraformのstate | ローカル（`.gitignore`で除外） | 一人での学習なので十分。余裕があれば最後にS3/GCSのリモートstateへ移行する |

## 手動構築の記録: GCP Cloud Run（2026-09-25）

Terraform化の設計図として、手動で作ったリソースと設定値を残す。

### 実行したコマンド

```bash
# ① Artifact Registryにリポジトリを作る
gcloud artifacts repositories create qr-api \
  --repository-format=docker --location=asia-northeast1

# ② docker pushの認証設定（~/.docker/config.jsonにgcloudを認証ヘルパーとして登録）
gcloud auth configure-docker asia-northeast1-docker.pkg.dev

# ③ amd64でビルドしてpush（MacはarmなのでCloud Run用に--platformの指定が必須）
cd day4/app-go
docker buildx build --platform linux/amd64 \
  -t asia-northeast1-docker.pkg.dev/<project>/qr-api/qr-api:v1 --push .

# ④ Cloud Runにデプロイ（未認証アクセスを許可、課金対策で最大1台）
gcloud run deploy qr-api \
  --image asia-northeast1-docker.pkg.dev/<project>/qr-api/qr-api:v1 \
  --region asia-northeast1 --allow-unauthenticated --max-instances 1

# ⑤ 動作確認 → 300x300のPNGが返った
curl "https://qr-api-<number>.asia-northeast1.run.app/qr?text=hello" -o qr.png
```

### 作成されたリソース

| リソース | 名前 / 値 | 主な設定 |
|---|---|---|
| Artifact Registryリポジトリ | `qr-api`（asia-northeast1） | 形式: DOCKER、暗号化: Google管理の鍵 |
| イメージ | `asia-northeast1-docker.pkg.dev/<project>/qr-api/qr-api:v1` | linux/amd64、レジストリ上のサイズ 3.03MB |
| Cloud Runサービス | `qr-api`（asia-northeast1） | リビジョン `qr-api-00001-lg5`、CPU 1 / メモリ 512Mi（デフォルト）、コンテナポート 8080、最大インスタンス 1、起動時CPUブースト有効（デフォルト） |
| IAMバインディング（サービス単位） | `allUsers` → `roles/run.invoker` | `--allow-unauthenticated` で付与。誰でもURLを叩ける |

- **手順はコマンド4つ**: リポジトリ作成 → push → デプロイの3つ（＋認証設定1つ）で、HTTPSのURLまで自動で発行された。VPC・ロードバランサー・証明書を自分で作る必要がない
- **URLは2種類**: `https://qr-api-<number>.asia-northeast1.run.app`（プロジェクト番号入りの新形式）と `https://qr-api-uxolm6aoiq-an.a.run.app`（ランダムなハッシュの旧形式）。どちらも同じサービスにつながる
- **ポートはCloud Runが決める**: コンテナポートは8080で、Cloud Runが `PORT=8080` を渡す。Dockerfileの `ENV PORT=3000` はこれで上書きされる（day4で見た「`-e` > `ENV`」の優先順位と同じ）。アプリが `PORT` 環境変数を読む作りなので、コードの変更は不要だった
- **レジストリ上のサイズは圧縮後の値**: day4でローカルに表示された6.55MBに対して、Artifact Registryでは3.03MB。レジストリにはレイヤーがgzip圧縮された状態で保存される
- **実行時のサービスアカウントは未指定**: Compute Engineのデフォルトサービスアカウント（プロジェクトの編集者ロールを持つ強い権限）で動いている。Terraform化の時は、権限を持たない専用のサービスアカウントを作って指定することを検討する

## スコープ外（今回はやらないこと）

- 独自ドメイン・HTTPS証明書の設定（ALBのDNS名 / Cloud Runの発行URLで確認する）
- 本番運用レベルの監視・オートスケール設定の作り込み

## 後片付け

Fargate + ALBは起動しているだけで課金されるため、確認が終わったら必ず削除する（手動構築分・Terraform構築分の両方）。削除したリソースは day3 と同じくこのREADMEに記録する。

## 前提

- day4のGo版イメージ（`day4/app-go`、`ghcr.io/mtkhash/qr-api`）
- AWS CLI / gcloud CLI（day2・day3で使用済み）
- Terraform（未インストールなら着手時にインストール）
