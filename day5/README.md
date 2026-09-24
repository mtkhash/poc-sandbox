# day5: コンテナのクラウド実行（ECS Fargate / Cloud Run）+ Terraform

day4で作ったQRコード生成API（Go版）のコンテナイメージを、AWSとGCPの両方でサーバーレスなコンテナ実行環境にデプロイする。まずは手動（コンソール/CLI）で構築して仕組みを理解し、その後に同じ環境をTerraformでコード化する。

## ステータス

計画中（着手はこれから）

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

## 事前に決めること（着手時に対話で詰める）

- AWSとGCPのどちらから始めるか
- Fargateのアーキテクチャ（amd64 / arm64(Graviton)）。day4でマルチアーキテクチャ対応済みなのでどちらでも可
- レジストリへのpushをCI（GitHub Actions）から行うか、最初は手元の`docker push`で行うか
- Terraformのstate（状態ファイル）の置き場所（ローカル / S3 / GCS）

## スコープ外（今回はやらないこと）

- 独自ドメイン・HTTPS証明書の設定（ALBのDNS名 / Cloud Runの発行URLで確認する）
- 本番運用レベルの監視・オートスケール設定の作り込み

## 後片付け

Fargate + ALBは起動しているだけで課金されるため、確認が終わったら必ず削除する（手動構築分・Terraform構築分の両方）。削除したリソースは day3 と同じくこのREADMEに記録する。

## 前提

- day4のGo版イメージ（`day4/app-go`、`ghcr.io/mtkhash/qr-api`）
- AWS CLI / gcloud CLI（day2・day3で使用済み）
- Terraform（未インストールなら着手時にインストール）
