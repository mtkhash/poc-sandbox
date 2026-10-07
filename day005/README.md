# day5: コンテナのクラウド実行（ECS Fargate / Cloud Run）+ Terraform

day4で作ったQRコード生成API（Go版）のコンテナイメージを、AWSとGCPの両方でサーバーレスなコンテナ実行環境にデプロイする。まずは手動（コンソール/CLI）で構築して仕組みを理解し、その後に同じ環境をTerraformでコード化する。

## ステータス

完了（2026-09-25）: GCP Cloud Run・AWS ECS Fargate（arm64）とも、手動（CLI）で構築 → 動作確認 → 削除 → Terraformで再構築 → 変更・壊す実験 → `terraform destroy` まで実施。両クラウドとも消し残しなし

## 進め方（重要: 最初からTerraformを使わない）

**必ず「手動で構築 → 動作確認 → 削除 → Terraformで再構築」の順で進める。** いきなりTerraformで書き始めない。

1. **手動で構築（コンソール / CLI）**: 各クラウドのコンソールやCLIで、レジストリ・実行環境・ネットワーク・権限を1つずつ作る。どんなリソースが何のために必要かを把握する
2. **動作確認**: 発行されたURLからQRコード生成が動くことを確認する
3. **手動で作ったリソースを削除する**: Terraformで作り直すため、一度きれいに片付ける（何を作ったかの記録がここで役立つ）
4. **Terraformでコード化**: 手動で作ったものと同じ構成をTerraformで書き、`terraform apply` で再現できること、`terraform destroy` で消せることを確認する

手動で作る時に**作ったリソースと設定値を記録しておく**こと。Terraformで書く時の設計図になり、「手動では何クリック/何コマンド必要だったものが、コードでは何行になるか」の対比もできる（day3のEC2手動運用と同じく、手動→コード化の対比学習が目的）。

## 構成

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
cd day004/app-go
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

## 手動構築の記録: AWS ECS Fargate（2026-09-25）

JSONで渡す設定は [aws-manual/](aws-manual/) に置いた。アカウントIDはリポジトリに入れないよう、ファイル内は `ACCOUNT_ID` と書いておき、実行時に `sed` で置き換える。

- [ecs-tasks-trust-policy.json](aws-manual/ecs-tasks-trust-policy.json): ECSのタスクがロールを引き受けるための信頼ポリシー（day2のLambda用と同じ形）
- [task-definition.json](aws-manual/task-definition.json): タスク定義（ARM64、0.25vCPU / 512MB、ポート3000、ログはCloudWatch Logsへ）

### 実行したコマンド

リポジトリ直下で、同じターミナルで順に実行する（途中のIDをシェル変数で引き継ぐため）。

```bash
# 変数の準備
export ACCOUNT_ID=$(aws sts get-caller-identity --query Account --output text)
export REGISTRY=$ACCOUNT_ID.dkr.ecr.ap-northeast-1.amazonaws.com
export VPC_ID=vpc-65b67d02
export SUBNETS=subnet-2ce18f65,subnet-ecf155b7,subnet-d70740ff

# ① ECRリポジトリ
aws ecr create-repository --repository-name qr-api

# ② ECRにログイン（12時間有効なトークンを発行してdocker loginする方式）
aws ecr get-login-password | docker login --username AWS --password-stdin $REGISTRY

# ③ arm64でビルドしてpush
(cd day004/app-go && docker buildx build --platform linux/arm64 -t $REGISTRY/qr-api:v1 --push .)

# ④ タスク実行ロール（ECRからのpull、CloudWatch Logsへの書き込み用）
aws iam create-role --role-name ecsTaskExecutionRole \
  --assume-role-policy-document file://day005/aws-manual/ecs-tasks-trust-policy.json
aws iam attach-role-policy --role-name ecsTaskExecutionRole \
  --policy-arn arn:aws:iam::aws:policy/service-role/AmazonECSTaskExecutionRolePolicy

# ⑤ ロググループ（保存期間7日）
aws logs create-log-group --log-group-name /ecs/qr-api
aws logs put-retention-policy --log-group-name /ecs/qr-api --retention-in-days 7

# ⑥ セキュリティグループ（ALB: 80番をインターネットから / タスク: 3000番をALBからだけ）
export ALB_SG=$(aws ec2 create-security-group --group-name qr-api-alb-sg \
  --description "qr-api ALB" --vpc-id $VPC_ID --query GroupId --output text)
aws ec2 authorize-security-group-ingress --group-id $ALB_SG --protocol tcp --port 80 --cidr 0.0.0.0/0
export TASK_SG=$(aws ec2 create-security-group --group-name qr-api-task-sg \
  --description "qr-api Fargate task" --vpc-id $VPC_ID --query GroupId --output text)
aws ec2 authorize-security-group-ingress --group-id $TASK_SG --protocol tcp --port 3000 --source-group $ALB_SG

# ⑦ ALB（ターゲットグループ → ロードバランサー → リスナー）
export TG_ARN=$(aws elbv2 create-target-group --name qr-api-tg --protocol HTTP --port 3000 \
  --vpc-id $VPC_ID --target-type ip --health-check-path / \
  --query 'TargetGroups[0].TargetGroupArn' --output text)
export ALB_ARN=$(aws elbv2 create-load-balancer --name qr-api-alb \
  --subnets subnet-2ce18f65 subnet-ecf155b7 subnet-d70740ff --security-groups $ALB_SG \
  --query 'LoadBalancers[0].LoadBalancerArn' --output text)
aws elbv2 create-listener --load-balancer-arn $ALB_ARN --protocol HTTP --port 80 \
  --default-actions Type=forward,TargetGroupArn=$TG_ARN

# ⑧ ECSクラスター
aws ecs create-cluster --cluster-name qr-api

# ⑨ タスク定義を登録（ACCOUNT_IDを置き換えて渡す）
aws ecs register-task-definition \
  --cli-input-json "$(sed "s/ACCOUNT_ID/$ACCOUNT_ID/g" day005/aws-manual/task-definition.json)"

# ⑩ ECSサービス（タスク1つ。ECRからpullするためにパブリックIPを付ける）
aws ecs create-service --cluster qr-api --service-name qr-api --task-definition qr-api \
  --desired-count 1 --launch-type FARGATE \
  --network-configuration "awsvpcConfiguration={subnets=[$SUBNETS],securityGroups=[$TASK_SG],assignPublicIp=ENABLED}" \
  --load-balancers "targetGroupArn=$TG_ARN,containerName=qr-api,containerPort=3000"

# ⑪ 安定するまで待って動作確認 → 300x300のPNGが返った
aws ecs wait services-stable --cluster qr-api --services qr-api
curl "http://qr-api-alb-1106001308.ap-northeast-1.elb.amazonaws.com/qr?text=hello" -o qr.png && file qr.png
```

### 全体像

```
                    インターネット
                         │  http://qr-api-alb-....elb.amazonaws.com
                         ▼
┌─ デフォルトVPC（172.31.0.0/16）──────────────────────────────┐
│                                                               │
│  [SG: qr-api-alb-sg] 80番を誰からでも許可                      │
│   ┌────────────────────────────┐                              │
│   │ ALB qr-api-alb             │ ⑦ 入口                       │
│   │  └ リスナー :80 ───────────┼─→ ターゲットグループ qr-api-tg │
│   └────────────────────────────┘      （転送先の一覧 +          │
│                                         ヘルスチェック GET /）  │
│                                              │ :3000           │
│  [SG: qr-api-task-sg] 3000番をALBからだけ許可  ▼                │
│   ┌─ ECSクラスター qr-api ⑧ ──────────────────────┐            │
│   │  ECSサービス qr-api ⑩                          │            │
│   │   「タスクを常に1台動かし、ターゲットグループに  │            │
│   │     登録しておく」という見張り役               │            │
│   │      └ タスク（コンテナ）172.31.24.146 ────────┼─ パブリックIP
│   │          ↑ 設計図: タスク定義 qr-api ⑨         │   経由でpull
│   └────────────────────────────────────────────────┘      │     │
└──────────────────────────────────────────────────────────┼─────┘
                                                           ▼
   ECR qr-api:v1 ①③ ←── pullする権限: タスク実行ロール ④
   CloudWatch Logs /ecs/qr-api ⑤ ←── ログを書く権限も ④
```

### 作成されたリソース

| リソース | 名前 / 値 | 主な設定 |
|---|---|---|
| ECRリポジトリ | `qr-api` | イメージ `qr-api:v1`（linux/arm64、レジストリ上のサイズ 2.75MB） |
| IAMロール | `ecsTaskExecutionRole` | 信頼: `ecs-tasks.amazonaws.com`、ポリシー: `AmazonECSTaskExecutionRolePolicy`（AWS管理） |
| CloudWatch Logsロググループ | `/ecs/qr-api` | 保存期間7日 |
| セキュリティグループ | `qr-api-alb-sg`（sg-0ee9b68b6dab3600b） | インバウンド: TCP 80 ← 0.0.0.0/0 |
| セキュリティグループ | `qr-api-task-sg`（sg-0be360d52991e518f） | インバウンド: TCP 3000 ← `qr-api-alb-sg` |
| ターゲットグループ | `qr-api-tg` | HTTP:3000、ターゲット種別 ip、ヘルスチェック `GET /`（30秒間隔）、登録解除の待ち時間 300秒（デフォルト） |
| ALB | `qr-api-alb` | インターネット向け、サブネット3つ（1a/1c/1d）、DNS名 `qr-api-alb-1106001308.ap-northeast-1.elb.amazonaws.com` |
| リスナー | `qr-api-alb` の HTTP:80 | `qr-api-tg` へ転送 |
| ECSクラスター | `qr-api` | |
| タスク定義 | `qr-api:1` | FARGATE、awsvpc、ARM64、CPU 256 / メモリ 512 |
| ECSサービス | `qr-api` | 起動タイプ FARGATE（プラットフォーム 1.4.0）、タスク1つ、サブネット3つ、`qr-api-task-sg`、パブリックIPあり |

VPC・サブネットはデフォルトVPC（`vpc-65b67d02`）のものを使い、新しくは作っていない。

### Cloud Runとの比較

| 役割 | AWS（作ったもの） | Cloud Run |
|---|---|---|
| イメージ置き場 | ECRリポジトリ | Artifact Registry（同じく自分で作った） |
| 入口（URL・振り分け） | ALB + リスナー + ターゲットグループ | 自動（URLとHTTPSが付く） |
| 通信の許可 | セキュリティグループ2つ、VPC、パブリックIP | 自動（意識しない） |
| 実行（何をどう動かすか） | クラスター + タスク定義 + サービス | `gcloud run deploy` 1回 |
| 権限・ログ | タスク実行ロール、ロググループ | 自動（デフォルトのサービスアカウント、Cloud Loggingに自動で出る） |

- **ステップ数**: Cloud Runはコマンド4つ、Fargateは11ステップ（コマンド約17個）
- **設計思想の違い**: AWSはネットワーク・ロードバランサー・権限を部品として全部自分で組み立てる。面倒な代わりに細かく作り込める（ALBの裏に複数サービスを並べる、タスクをインターネットから隠す、ロールを最小権限にする等）。Cloud Runは同じ部品がGoogleの管理側に最初から組み込まれていて見えない。コンテナ1つを公開するだけなら圧倒的に楽だが、省略した設定はデフォルトのままになる（権限の強いデフォルトのサービスアカウントなど）。AWSでCloud Runに近いのはApp Runner
- **手動構築はIDの受け渡しがつらい**: 前のステップのID（`$ALB_SG` → `$TASK_SG` → `$TG_ARN` …）をシェル変数で引き継ぐ必要があり、1つ失敗すると後ろのステップが連鎖して失敗する。Terraformでは参照（`aws_lb.qr_api.arn` など）で書け、作る順番もTerraformが決めるので、AWSのほうがコード化の効果が大きいはず

### 学び

- **zshでは変数展開が単語分割されない**: ⑦で `--subnets ${SUBNETS//,/ }`（カンマをスペースに置換）と書いたところ、bashなら3つの引数に分かれるが、zshでは分割されず `'subnet-2ce18f65 subnet-ecf155b7 subnet-d70740ff'` という1つのIDとして渡り `InvalidSubnet` になった。ALBが作られず `$ALB_ARN` が空になったため、続くリスナー作成も `expected one argument` で失敗（連鎖）。サブネットを直接並べて再実行した。zshで分割するなら `${=SUBNETS//,/ }` と書く。⑩の `subnets=[$SUBNETS]` はカンマ区切りの1つの文字列として渡す書き方なのでzshでも問題ない
- **タスクにパブリックIPが必要**: デフォルトVPCにはNATゲートウェイもVPCエンドポイントも無いので、タスクがECRからイメージをpullするには `assignPublicIp=ENABLED` でインターネットに出られる必要がある。Cloud Runでは意識しなかった部分
- **ECRのログインは期限付きトークン**: GCPは `gcloud auth configure-docker` で認証ヘルパーを登録すれば以後自動だが、ECRは `aws ecr get-login-password` で12時間有効なトークンを取って `docker login` する（期限が切れたらやり直し）
- **arm64版の方が少し小さい**: 同じDockerfileでも、レジストリ上のサイズはamd64（Artifact Registry）3.03MB、arm64（ECR）2.75MB。アーキテクチャごとに別の実行ファイルがビルドされるため
- **ECSとFargateの役割分担**: ECSは「何を・どう・何台動かすか」を管理する係（オーケストレーター）で、クラスター・タスク定義・サービスがこれにあたる。Fargateは「どこで動かすか」の実行環境（⑩の `--launch-type FARGATE`）。もう一つの選択肢は `EC2`（自分で管理するインスタンス群）。コンテナの設定（イメージ、CPU・メモリ、ポート、ログ）はECSのタスク定義に書く。ただし完全に独立ではなく、Fargateで動かすならネットワークモードは `awsvpc` のみ、CPU/メモリは決まった組み合わせから選ぶ、という制約がタスク定義に入る（`requiresCompatibilities: ["FARGATE"]` はその宣言）。FargateはECS専用ではなく、EKS（Kubernetes）の実行場所としても使える。Cloud Runはこの2つが1つにまとまっていて区別が見えない
- **「ECSサービス」は特定のリソース名**: 「タスクを常にN台動かし続け、落ちたら入れ替え、ALBに登録する」見張り役。1回だけ動かして終わるバッチ処理なら、サービスを作らず `aws ecs run-task` を使う
- **day4（ローカルのDocker）との対応**:

  | day4（ローカル） | AWS |
  |---|---|
  | `docker build` | 同じ（手元のMac。あとでCI） |
  | GHCR / Docker Hub | ECR |
  | `docker run` のオプション（イメージ、`-p`、`-e`、CPU・メモリ制限） | タスク定義 |
  | `docker run` を実行し、落ちたら起動し直す（`--restart always`） | ECSサービス |
  | Docker Engine + それが動くマシン（Docker DesktopのLinux VM） | Fargate |

  Fargateは「コンテナを動かすエンジンと下のマシン一式をAWSが管理してくれるもの」と捉えられる。ただし中身はDocker Engineではなくcontainerd（Docker Engineも内部で使っている、コンテナを実際に起動する部品。プラットフォーム1.4.0から）で、同じOCI形式なので `docker build` したイメージがそのまま動く。タスクごとに専用の分離された実行環境が付き、タスク定義のCPU/メモリはその箱の大きさ。ホストにはSSHできず、コンテナに入るにはECS Execを使う（scratchイメージなのでシェルが無く、どのみち入れない）
- **管理してくれる範囲の違い**:

  ```
  EC2（day3）   : なし（マシンから自分で）
  ECS + Fargate : マシン・OS・コンテナ実行      ← ネットワークと入口は自分で
  Cloud Run     : マシン・OS・コンテナ実行・入口（URL/HTTPS）・スケール
  ```
- **ALBのターゲットグループ＝転送先の名簿**: 「誰に（タスクのIP）・どう（HTTP:3000）転送するか」と「定期的な健康診断（`GET /`）」をまとめたもの。ALB＋リスナーが「受ける側」、ターゲットグループが「渡す先」。名簿への記入・削除はECSサービスが自動で行う（イベントの `registered 1 targets` がそれ）ので、タスクが入れ替わってIPが変わってもALBの設定は触らなくてよい。1つのALBに複数の名簿を持たせ、パスごとに振り分けることもできる。Fargateはタスクごとに専用のIPを持つので `--target-type ip`。nginxでいえば `upstream` ブロックにあたる（ALB＝AWSが運用してくれるnginxのリバースプロキシ）
- **削除が5分待たされる（deregistration delay）**: `delete-service --force` の後、`aws ecs wait services-inactive` が5分以上返ってこなかった。ALBはターゲットを外す時、処理中のリクエストが途中で切れないよう、既定で最大300秒待つ（ターゲットは `draining` 状態）。アクセスが無くても律儀に待つ。Terraformで作り直す時は `deregistration_delay` を30秒程度に短くするとデプロイ・削除が速くなる
- **削除直後は参照が残っていることがある（結果整合性）**: `wait load-balancers-deleted` が終わった直後にターゲットグループを消すと `ResourceInUse`（リスナーが使用中）で失敗した。ALB本体が消えても、一緒に消えるリスナーの情報は少し遅れて反映される。少し待って再実行すれば通る。セキュリティグループも、タスクやALBのENIが遅れて消えるまで `DependencyViolation` で消せなかった
- **gcloudの確認プロンプトに次の行が吸われる**: 削除コマンドを2行まとめて貼り付けたら、2行目のコマンドが1行目の `(Y/n)?` への回答として入力され、実行されなかった。削除系は1つずつ実行するか、`--quiet` で確認を省く

## Terraform化: GCP Cloud Run（2026-09-25）

コードは [terraform/gcp/](terraform/gcp/)。Terraform v1.16.4（`brew install hashicorp/tap/terraform`）、google provider 8.4.0。

| ファイル | 中身 |
|---|---|
| `versions.tf` | Terraform・providerのバージョン、providerの設定 |
| `variables.tf` | 入力値（プロジェクトID、リージョン、イメージのタグ） |
| `main.tf` | リソース本体（手動のコマンドとの対応をコメントに記載） |
| `outputs.tf` | 作成後に表示する値（pushするイメージ名、URL） |
| `terraform.tfvars` | プロジェクトIDの実際の値（コミットしない。`terraform.tfvars.example` をコピーして作る） |
| `.terraform.lock.hcl` | providerのバージョン固定（コミットする。npmの `package-lock.json` と同じ役割） |

stateファイル・`.terraform/`・`*.tfvars` は [terraform/.gitignore](terraform/.gitignore) で除外。

### 手動との対応

| Terraformのリソース | 手動 |
|---|---|
| `google_artifact_registry_repository` | `gcloud artifacts repositories create` |
| `google_service_account` | （手動では作らず、デフォルトのサービスアカウントを使っていた） |
| `google_cloud_run_v2_service` | `gcloud run deploy` |
| `google_cloud_run_v2_service_iam_member` | `--allow-unauthenticated` |

手動からの変更点:

- **専用のサービスアカウント `qr-api-run` を作って指定**: ロールは何も付けない（アプリはGCPの他のサービスを呼ばないため）。手動ではプロジェクトの編集者権限を持つデフォルトのサービスアカウントで動いていた
- **デフォルト値もコードに明示**: CPU 1 / メモリ 512Mi / ポート 8080 / 起動時CPUブースト / `cpu_idle = true`（リクエストベース課金）。手動では省略していた値をコードに書いておくと、設定が一目でわかる
- **`deletion_protection = false`**: `google_cloud_run_v2_service` は既定で誤削除防止が有効で、そのままだと `terraform destroy` できないため無効にした（学習用）

### 実行手順

```bash
cd day005/terraform/gcp
cp terraform.tfvars.example terraform.tfvars   # project_id を書き換える

# Terraform用のGCP認証（gcloud CLIのログインとは別。Application Default Credentials）
gcloud auth application-default login

terraform init
terraform plan

# 1段目: レジストリだけ作る（Cloud Runを作るにはイメージがレジストリに必要なため）
terraform apply -target=google_artifact_registry_repository.qr_api

# イメージをpush（イメージ名はTerraformのoutputから取り出す）
(cd ../../../day004/app-go && docker buildx build --platform linux/amd64 \
  -t $(cd - >/dev/null && terraform output -raw image) --push .)

# 2段目: 残りを全部作る
terraform apply

# 動作確認 → 300x300のPNGが返った
curl "$(terraform output -raw url)/qr?text=hello" -o /tmp/qr.png && file /tmp/qr.png
```

- 作成後に再度 `terraform plan` すると「変更なし」（コードと実際の状態が一致。何度applyしても同じ結果になる＝冪等性）
- URLは手動の時と同じ `https://qr-api-uxolm6aoiq-an.a.run.app`。ハッシュ部分はプロジェクト・リージョン・サービス名で決まるため、作り直しても変わらない

### 学び

- **ADC（Application Default Credentials）は別のログイン**: `gcloud auth login` はgcloudコマンド用。Terraformなどのプログラムは `gcloud auth application-default login` で保存される別の資格情報を読む。ブラウザの同意画面で権限ごとのチェックボックスにチェックを入れないと `cloud-platform scope is required but not consented` で失敗する（「すべて選択」にチェックする）
- **レジストリとサービスの「卵が先か鶏が先か」**: Cloud Runを作るにはイメージがレジストリに必要だが、そのレジストリもTerraformで作る。今回は `-target` で2段階に分けてapplyした。`-target` は「例外的な状況のためのもの」と警告が出る。実務では、めったに変わらない土台（レジストリ等）を別のディレクトリ（別のstate）に分けて先に作り、イメージのpushとデプロイはCIに任せる形が一般的
- **承認は `yes` のみ**: `terraform apply` の確認は `yes` と打たないと中止になる（`y` は不可）。gcloudの `(Y/n)` より厳しく、打ち間違いで実行されないようにしている
- **planの記号**: `+` 作成、`~` 変更、`-` 削除、`-/+` 作り直し。`(known after apply)` は作ってみるまで決まらない値。providerが自動で `goog-terraform-provisioned = "true"` のラベルを付けるので、コンソールでTerraform製のリソースを見分けられる
- **ツールごとにデフォルト値が違う（`cpu_idle`）**: 変更の練習でメモリを512Mi→256Miにしたら、`Total memory < 512 Mi is not supported with cpu always allocated` で失敗した。調べると、Terraformで作ったサービスは `cpu_idle = false`（CPU常時割り当て＝インスタンスベース課金。インスタンスが起動している間ずっと課金され、メモリは512Mi以上必須）になっていた。`gcloud run deploy` の既定はリクエストベース課金（リクエスト処理中だけ課金、それ以外はCPUを絞る）なので、コードに書かなかった値が手動と食い違っていた。`cpu_idle = true` を明示して直した。IaCでは「書かなかった値」がツールのデフォルトになるので、手動と同じにしたい値は明示する
- **applyが途中で失敗しても壊れない**: 失敗直後のstateには適用されていない値（256Mi）が残っていたが、`plan` / `apply` のたびに実際のリソースを読み直す（`Refreshing state...`）ので、次のplanでは正しい差分が出た
- **変更はその場で（`~ update in-place`）**: メモリを変えると変わる行だけが `"512Mi" -> "256Mi"` と表示され、applyでCloud Runの新しいリビジョンができた。手動なら `gcloud run services update --memory` を打つところが、コードでは1行の差分として履歴に残る
- **`terraform destroy` で4リソースをまとめて削除**: 手動では依存の順番を考えながら消したが、Terraformは依存関係から逆順を自動で決める。レジストリ内のイメージも一緒に消える。push時に手元に残るイメージ（タグ付きのローカルコピー）は別途 `docker rmi` で消した

## Terraform化: AWS ECS Fargate（2026-09-25）

コードは [terraform/aws/](terraform/aws/)。aws provider 6.66.0。`aws login` の資格情報をTerraformがそのまま読める。アカウントIDはコードに書かずに済むので、tfvarsは不要。

| ファイル | 中身 | 手動のステップ |
|---|---|---|
| `network.tf` | デフォルトVPC・サブネットの読み取り（`data`）、セキュリティグループ2つ + ルール4つ | ⑥ |
| `alb.tf` | ALB、ターゲットグループ、リスナー | ⑦ |
| `ecs.tf` | ECR、IAMロール、ロググループ、クラスター、タスク定義、サービス | ①④⑤⑧⑨⑩⑪ |
| `versions.tf` / `variables.tf` / `outputs.tf` | provider設定（`default_tags`）、入力値、出力値 | |

リソースは16個（GCPは4個）。

### 手動からの変更点

- **VPCは `data`（読むだけ）**: `resource` は「Terraformが作って管理するもの」、`data` は「既存のものを読むだけ」。`destroy` してもデフォルトVPCは消えない
- **送信（アウトバウンド）ルールを明示**: CLI/コンソールで作ったセキュリティグループには「全送信を許可」が自動で付くが、Terraformで作ると付かない。書き忘れるとタスクがECRからpullできない（GCPの `cpu_idle` と同じ「ツールごとにデフォルトが違う」問題）
- **`depends_on` で順番を1か所だけ指定**: ECSサービスはALBに紐づいたターゲットグループでないと作れないが、サービスのコードはリスナーを直接参照しないので、Terraformが順番を判断できない。他は参照から順番が自動で決まる
- **`deregistration_delay = 30`**: 手動の時は既定の300秒で、削除のたびに5分待たされた
- **`wait_for_steady_state = true`**: 手動の⑪ `aws ecs wait services-stable` にあたる。タスクが安定するまで `apply` が終わらないので、終わった時点ですぐ `curl` できる
- **IAMロール名を `qr-api-task-execution` に**: 手動では汎用の `ecsTaskExecutionRole` だった。このアプリ専用だとわかる名前にした
- **`default_tags`**: 全リソースに `Project` / `Day` / `ManagedBy = terraform` のタグが自動で付く
- **IDの受け渡しが参照に**: 手動の `$ALB_SG` → `$TASK_SG` → `$TG_ARN` のシェル変数や、タスク定義の `ACCOUNT_ID` の `sed` 置き換えが不要になった

### 実行手順

```bash
cd day005/terraform/aws
terraform init

# 1段目: ECRだけ作る
terraform apply -target=aws_ecr_repository.qr_api

# ECRにログインして、arm64でビルドしてpush
aws ecr get-login-password | docker login --username AWS --password-stdin $(terraform output -raw registry)
(cd ../../../day004/app-go && docker buildx build --platform linux/arm64 \
  -t $(cd - >/dev/null && terraform output -raw image) --push .)

# 2段目: 残りを全部作る（タスクが安定するまで待つので数分かかる）
terraform apply

# 動作確認 → 300x300のPNGが返った
curl "$(terraform output -raw url)/qr?text=hello" -o /tmp/qr.png && file /tmp/qr.png
```

- 作成後の `plan` は「変更なし」、ターゲットグループの登録解除の待ち時間は30秒、送信ルールも入っていることを確認

### 学び

- **Terraformの単位はディレクトリ**: ディレクトリ内の `*.tf` を全部つなげて1つの設定として読む。ファイルの分け方も書く順番もTerraformにとっては意味がなく、人間が読みやすくするためだけのもの（全部 `main.tf` 1つでも同じ結果）。docker composeやGitHub Actionsのワークフローが「ファイル」単位なのとの違い。stateもディレクトリごとに1つなので、`gcp/` と `aws/` を分けた
- **`-target` はファイルではなくアドレスで指定**: `aws_ecr_repository.qr_api`（リソースの種類.名前）。ファイルに意味がないため。一覧は `terraform state list` で見られる
- **ブラックボックス感**: 「何ができるか」は `.tf`（最終的な状態を書く＝宣言的）と `plan` の出力でむしろ透明。「どうやって作るか」（APIを呼ぶ順番、再試行）は見えなくなる。手動で先に作ったので `depends_on` や送信ルールがなぜ要るかがわかる。ただし手動もCLIだったので、結果がIDとJSONで返るだけで「つながり」は見ていなかった。**作るのはコード、見るのはコンソール**と分けるとよい（ALBとVPCの「リソースマップ」がこのREADMEの全体図とほぼ同じ図になっている）
- **コードの外の手順はドキュメントが要る**: 認証（ADC / `aws login`）、`-target` の2段階apply、tfvarsの作り方、stateの置き場所はコードからは伝わらない。README → Makefile/スクリプト → CI（PRで `plan`、マージで `apply`）と進めると、手順そのものが自動で実行される形になる

### わざと壊す実験: タスクのセキュリティグループからALBの受信ルールを消す

`network.tf` の `task_from_alb` をコメントアウトして `apply`（コードから記述を消す＝Terraformにとっては「削除して」の意味。planは `- destroy` 1つ）。

```
18:24頃   apply → curl が10.08秒待って 504 Gateway Timeout
18:24:45  ターゲットが unhealthy（理由: Target.Timeout）
18:25:06  ECS "has started 1 tasks ... Amazon ECS replaced 1 tasks due to an unhealthy status."
18:25:26  新しいタスクを名簿（ターゲットグループ）に登録
          （ここでコメントアウトを戻して apply → + create 1つ）
18:26:03  古いタスク "is unhealthy in target-group" → 停止
18:26:12  古いタスクを名簿から外す → draining（30秒）
18:26:21  steady state → curl が 200（0.07秒）
```

- **`504` になる理由**: セキュリティグループは許可していない通信を黙って捨てる（拒否の返事もしない）。ALBは返事を待ち続け、接続待ちの上限（10秒）で諦めて `504` を返す。アプリが落ちていて「誰もいない」時の `503` とは違い、「届いているはずなのに返事がない」症状
- **ヘルスチェックの判定には時間差がある**: 30秒間隔で2回連続失敗して初めて `unhealthy`。その間は「ヘルスチェック上は元気なのに実際のリクエストは失敗している」。監視が緑でも利用者は困っていることがある
- **ヘルスチェックの失敗も `Target.Timeout`**: アプリがエラーを返したのではなく、返事が無い判定
- **ECSの自己修復**: `unhealthy` から約20秒でECSが新しいタスクを起動し、名簿に載せてから古いタスクを止めた。ただし原因がネットワーク側だと、新しいタスクも届かずに入れ替えが繰り返される（空回り）。アプリのログ（CloudWatch Logs）にはエラーが何も出ない。「ログがきれいなのに障害」「`replaced ... due to an unhealthy status` が並び続ける」時はネットワークを疑う
- **ALBは全ターゲットが unhealthy でも転送をやめない（fail open）**: 誰にも回さないよりはましという判断で、全員に回し続ける。そのため `504` が続く

## まとめ

### 手動 vs Terraform

| | 手動（CLI） | Terraform |
|---|---|---|
| GCP Cloud Run | コマンド4つ | 4リソース（専用サービスアカウントを追加） |
| AWS ECS Fargate | 11ステップ（コマンド約17個） | 16リソース（送信ルールを明示したので手動より多い） |
| IDの受け渡し | シェル変数（1つ失敗すると後ろが連鎖して失敗） | 参照で書き、作る順番もTerraformが決める |
| 削除 | 依存の逆順を考えて1つずつ。`ResourceInUse` / `DependencyViolation` は手で再実行 | `terraform destroy` 1回。待ちと再試行も自動（タスク定義は `INACTIVE` で残るので別途削除した） |
| 省略した設定 | ツールのデフォルトになる | 同じくデフォルトになるが、**ツールごとにデフォルトが違う**（Cloud Runの `cpu_idle`、セキュリティグループの送信ルール） |
| 見えるもの | 結果がIDとJSONで返るだけ | `.tf` と `plan` で「何ができるか」は透明、「どう作るか」は見えない |

「作るのはコード、見るのはコンソール」。先に手動で作ったことで、`depends_on` や送信ルールがなぜ要るかを理解したうえでコードを書けた。

### AWS vs GCP

| | AWS（ECS Fargate） | GCP（Cloud Run） |
|---|---|---|
| 自分で組み立てるもの | VPC（既存）、セキュリティグループ、ALB・リスナー・ターゲットグループ、クラスター・タスク定義・サービス、実行ロール、ロググループ | サービス1つ（+ 公開設定） |
| 管理してくれる範囲 | マシン・OS・コンテナ実行（ネットワークと入口は自分で） | マシン・OS・コンテナ実行・入口（URL/HTTPS）・スケール |
| URL | ALBのDNS名（HTTP。HTTPSには証明書が別途必要） | HTTPSのURLが自動で発行 |
| 待機中の課金 | ALBとタスクが常時課金（1時間あたり約$0.05） | 0台まで縮むのでほぼ無料 |
| レジストリの認証 | 12時間有効なトークンで `docker login` | 認証ヘルパーを登録すれば自動 |
| CPU | arm64（Graviton）を選べる | amd64のみ |

AWSは部品を全部自分で組み立てる分、細かく作り込める（1つのALBで複数サービスを振り分ける、タスクを外部から隠す等）。Cloud Runは同じ部品を見えないところで肩代わりしてくれる。コンテナ1つを公開するだけならCloud Runが圧倒的に楽。

### 今回やらなかったこと（次の発展候補）

- **GitHub ActionsからのOIDC認証**: 当初の構成案にあったが、pushは手元から行った。CIからECR / Artifact Registryへのpushとデプロイを自動化すると、`-target` の2段階applyも不要になる（レジストリはTerraform、イメージのpushとデプロイはCI、と役割を分ける）
- **Terraformの運用をCIに載せる**: PRで `plan` の結果をコメント、マージで `apply`。コードの外の手順（認証・2段階apply）もワークフローに残る
- **リモートstate（S3 / GCS）**: 今回はローカルのまま
- **残りの壊す実験**: ヘルスチェックのパスを存在しないものにする（`503`）、`assign_public_ip = false`（`CannotPullContainerError`）、タスク定義を `X86_64` にする（`exec format error`）

## スコープ外（今回はやらないこと）

- 独自ドメイン・HTTPS証明書の設定（ALBのDNS名 / Cloud Runの発行URLで確認する）
- 本番運用レベルの監視・オートスケール設定の作り込み

## 後片付け

Fargate + ALBは起動しているだけで課金されるため、確認が終わったら必ず削除する（手動構築分・Terraform構築分の両方）。削除したリソースは day3 と同じくこのREADMEに記録する。

### 手動構築分の削除（2026-09-25）

依存関係の逆順に削除した。

- **AWS**: ECSサービス（`--force`）→ クラスター → タスク定義（登録解除 → 削除。`DELETE_IN_PROGRESS` のままAWS側で順次消える）→ ALB（リスナーも一緒に消える）→ ターゲットグループ → セキュリティグループ（タスク用が先。タスク用のルールがALB用を参照しているため）→ ロググループ → IAMロール（ポリシーを外してから）→ ECR（`--force` でイメージごと）
- **GCP**: Cloud Runサービス（`allUsers` の公開設定も一緒に消える）→ Artifact Registryリポジトリ `qr-api`（イメージごと）
- **ローカル**: push用にタグを付けたイメージ2つ（ECR用・Artifact Registry用）と動作確認の `qr.png`
- **ついでに削除**: day5以前からあった未使用のセキュリティグループ `LinuxTest_SG_apnortheast1`（SSHを特定IPから許可するだけで、どのENIからも使われていなかった）
- **不要な設定の棚卸し**: AWSは全リージョン、GCPはプロジェクト全体を確認し、課金対象（インスタンス・ディスク・固定IP・NAT・ロードバランサー）が残っていないことを確認。あわせて以下を削除した
  - AWS us-east-2: 2018年のEC2起動時に自動で作られた残骸（セキュリティグループ `launch-wizard-1`、キーペア `CtoUmgmt_test`）
  - GCP: Compute Engine APIの有効化時（day3）に `default` ネットワークと一緒に自動で作られたファイアウォールルールのうち、`default-allow-rdp`（3389番を全世界に開放。Windows用で不要）と `default-allow-icmp`（pingを全世界から許可）。ネットワーク内部同士の通信を許可する `default-allow-internal` は残した
- **残したもの**: `AWSServiceRoleForECS`（ECSの初回利用時にAWSが自動で作るサービスリンクロール。無料で、Terraformで作り直す時にも使われる）、デフォルトVPC・サブネット・`default` セキュリティグループ（デフォルトVPCの `default` は単体では削除できない）、GCPのday2の資産（`stop-billing-func`、`cloud-run-source-deploy`、`gcf-artifacts`）

### Terraform構築分の削除（2026-09-25）

- **GCP**: `terraform destroy`（4リソース）。push時に手元に残ったイメージを `docker rmi`
- **AWS**: `terraform destroy`（16リソース）。ALBのENIが遅れて消えるまで `qr-api-alb-sg` の削除をTerraformが自動で再試行して待った。`destroy` はタスク定義を登録解除（`INACTIVE`）するだけなので、`qr-api:2` は `aws ecs delete-task-definitions` で別途削除。手元のイメージも `docker rmi`
- 両方のstateが空、両クラウドに day5 のリソースが残っていないことを確認

## 前提

- day4のGo版イメージ（`day004/app-go`、`ghcr.io/mtkhash/qr-api`）
- AWS CLI / gcloud CLI（day2・day3で使用済み）
- Terraform（未インストールなら着手時にインストール）
