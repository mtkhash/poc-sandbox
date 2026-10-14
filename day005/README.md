# day5: コンテナのクラウド実行（ECS Fargate / Cloud Run）+ Terraform

day4のQRコード生成API（Go版）のイメージを、AWS ECS Fargate と GCP Cloud Run にデプロイする。まず手動（CLI）で作って仕組みを理解し、一度消してから、同じものをTerraformで作り直す。

## ステータス

完了（2026-09-25）。両クラウドとも、手動で構築 → 確認 → 削除 → Terraformで再構築 → 変更・壊す実験 → `terraform destroy` まで行い、消し残しなし。

## 進め方と決めたこと

- **最初からTerraformを使わない**: 手動で作る時に、作ったリソースと設定値を記録し、それをTerraformの設計図にする。手動で何コマンドだったものが、コードで何行になるかも比べる
- **Cloud Run → Fargate の順**: Cloud Runはほぼサービス1つで動くので、先に完成形を見てから、Fargateで要る部品の多さと比べる
- **Fargateは arm64（Graviton）**: amd64より約20%安く、day4のマルチアーキテクチャのイメージを使える（Cloud Runは amd64 だけ）
- **イメージは手元からpush**（CIからのOIDC連携はやらなかった）。Terraformのstateはローカル（`.gitignore`）

| | AWS | GCP |
|---|---|---|
| レジストリ | ECR | Artifact Registry |
| 実行環境 | ECS on Fargate（+ ALB） | Cloud Run |
| IaC | Terraform（aws provider 6.66.0） | Terraform（google provider 8.4.0） |

## 手動で構築: GCP Cloud Run

```bash
gcloud artifacts repositories create qr-api --repository-format=docker --location=asia-northeast1
gcloud auth configure-docker asia-northeast1-docker.pkg.dev    # docker が gcloud で認証するようにする

cd day004/app-go
docker buildx build --platform linux/amd64 \
  -t asia-northeast1-docker.pkg.dev/<PROJECT_ID>/qr-api/qr-api:v1 --push .

gcloud run deploy qr-api --image asia-northeast1-docker.pkg.dev/<PROJECT_ID>/qr-api/qr-api:v1 \
  --region asia-northeast1 --allow-unauthenticated --max-instances 1   # 誰でも開ける・費用対策で最大1台

curl "<発行されたURL>/qr?text=hello" -o qr.png   # 300x300のPNGが返った
```

- **コマンド4つで、HTTPSのURLまで自動で付いた**。VPC・ロードバランサー・証明書を作らなくてよい
- **ポートはCloud Runが決める**: Cloud Runが `PORT=8080` を渡し、Dockerfileの `ENV PORT=3000` を上書きする（day4の「`-e` > `ENV`」と同じ）
- **レジストリの大きさは圧縮後**: 手元の6.55 MBに対して3.03 MB（レイヤーをgzipで保存する）
- **実行時のサービスアカウントを指定しないと**、Compute Engineのデフォルトのサービスアカウント（プロジェクトの編集者の強い権限）で動く。Terraformでは専用のものを作った

## 手動で構築: AWS ECS Fargate

JSONの設定は [aws-manual/](aws-manual/) に置いた（アカウントIDは `ACCOUNT_ID` と書いておき、実行時に `sed` で置き換える）。途中のIDをシェル変数で引き継ぐので、同じターミナルで順に実行する。

```bash
export ACCOUNT_ID=$(aws sts get-caller-identity --query Account --output text)
export REGISTRY=$ACCOUNT_ID.dkr.ecr.ap-northeast-1.amazonaws.com
export VPC_ID=<デフォルトVPCのID>
export SUBNETS=<サブネット1>,<サブネット2>,<サブネット3>

# ① ECR ② ログイン（12時間有効なトークンで docker login） ③ arm64でビルドしてpush
aws ecr create-repository --repository-name qr-api
aws ecr get-login-password | docker login --username AWS --password-stdin $REGISTRY
(cd day004/app-go && docker buildx build --platform linux/arm64 -t $REGISTRY/qr-api:v1 --push .)

# ④ タスク実行ロール（ECRからのpull、CloudWatch Logsへの書き込み）
aws iam create-role --role-name ecsTaskExecutionRole \
  --assume-role-policy-document file://day005/aws-manual/ecs-tasks-trust-policy.json
aws iam attach-role-policy --role-name ecsTaskExecutionRole \
  --policy-arn arn:aws:iam::aws:policy/service-role/AmazonECSTaskExecutionRolePolicy

# ⑤ ロググループ（7日で消す）
aws logs create-log-group --log-group-name /ecs/qr-api
aws logs put-retention-policy --log-group-name /ecs/qr-api --retention-in-days 7

# ⑥ セキュリティグループ（ALB: 80番を誰からでも / タスク: 3000番をALBからだけ）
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
  --subnets <サブネット1> <サブネット2> <サブネット3> --security-groups $ALB_SG \
  --query 'LoadBalancers[0].LoadBalancerArn' --output text)
aws elbv2 create-listener --load-balancer-arn $ALB_ARN --protocol HTTP --port 80 \
  --default-actions Type=forward,TargetGroupArn=$TG_ARN

# ⑧ クラスター ⑨ タスク定義（ARM64、0.25vCPU / 512MB、ポート3000、ログはCloudWatch Logs）
aws ecs create-cluster --cluster-name qr-api
aws ecs register-task-definition \
  --cli-input-json "$(sed "s/ACCOUNT_ID/$ACCOUNT_ID/g" day005/aws-manual/task-definition.json)"

# ⑩ サービス（タスク1つ。ECRからpullするためにパブリックIPを付ける）
aws ecs create-service --cluster qr-api --service-name qr-api --task-definition qr-api \
  --desired-count 1 --launch-type FARGATE \
  --network-configuration "awsvpcConfiguration={subnets=[$SUBNETS],securityGroups=[$TASK_SG],assignPublicIp=ENABLED}" \
  --load-balancers "targetGroupArn=$TG_ARN,containerName=qr-api,containerPort=3000"

# ⑪ 安定するまで待って確かめる
aws ecs wait services-stable --cluster qr-api --services qr-api
curl "http://<ALBのDNS名>/qr?text=hello" -o qr.png && file qr.png
```

```
                    インターネット
                         │ http://<ALBのDNS名>
┌─ デフォルトVPC ────────▼──────────────────────────────────────┐
│  [SG: qr-api-alb-sg] 80番を誰からでも                         │
│   ALB qr-api-alb ⑦ ── リスナー :80 ─→ ターゲットグループ qr-api-tg │
│                                      （転送先の一覧 + ヘルスチェック GET /）
│  [SG: qr-api-task-sg] 3000番をALBからだけ        │ :3000      │
│   ┌─ ECSクラスター qr-api ⑧ ──────────────────────▼──┐        │
│   │  ECSサービス ⑩「タスクを常に1台動かし、ターゲット  │        │
│   │   グループに登録しておく」見張り役                  │        │
│   │    └ タスク（設計図: タスク定義 ⑨） ───────────────┼─ パブリックIP経由でpull
│   └────────────────────────────────────────────────────┘        │
└────────────────────────────────────────────────────────────────┘
   ECR qr-api:v1 ①③ ←── pullする権限: タスク実行ロール ④
   CloudWatch Logs /ecs/qr-api ⑤ ←── 書く権限も ④
```

### Cloud Runとの比較

| 役目 | AWS（自分で作ったもの） | Cloud Run |
|---|---|---|
| イメージ置き場 | ECR | Artifact Registry（同じく自分で作る） |
| 入口（URL・振り分け） | ALB + リスナー + ターゲットグループ | 自動（URLとHTTPS） |
| 通信の許可 | セキュリティグループ2つ・VPC・パブリックIP | 自動 |
| 実行 | クラスター + タスク定義 + サービス | `gcloud run deploy` 1回 |
| 権限・ログ | タスク実行ロール・ロググループ | 自動 |

- 手順は、Cloud Runがコマンド4つ、Fargateが11ステップ（約17コマンド）
- AWSは部品を全部自分で組み立てる分、作り込める（1つのALBに複数のサービス、タスクを外から隠す、ロールを最小権限に）。Cloud Runは同じ部品を見えない所で用意していて、省いた設定はデフォルトになる。AWSでCloud Runに近いのは App Runner
- 管理してくれる範囲:

  ```
  EC2（day3）   : なし（マシンから自分で）
  ECS + Fargate : マシン・OS・コンテナの実行        ← ネットワークと入口は自分で
  Cloud Run     : マシン・OS・コンテナの実行・入口（URL/HTTPS）・スケール
  ```

### 学び

- **ECSとFargateの分担**: ECSは「何を・どう・何台動かすか」を管理する係（クラスター・タスク定義・サービス）。Fargateは「どこで動かすか」（`--launch-type FARGATE`。もう1つは自分で管理するEC2）。Fargateで動かすなら、ネットワークは `awsvpc` だけ、CPU/メモリは決まった組み合わせ、という制約がタスク定義に入る。Fargateは EKS の実行場所にもなる
- **ECSサービス**は「タスクを常にN台動かし、落ちたら入れ替え、ALBに登録する」見張り役。1回だけのバッチなら `aws ecs run-task`
- **day4（ローカルのDocker）との対応**: `docker run` のオプション（イメージ・`-p`・`-e`・CPU/メモリ）→ タスク定義、`--restart always` → ECSサービス、Docker Engine とそのマシン → Fargate。Fargateの中身は containerd で、同じOCIの形式なので `docker build` したイメージがそのまま動く
- **ターゲットグループ = 転送先の名簿**: 誰に（タスクのIP）・どう（HTTP:3000）転送するかと、ヘルスチェック。名簿への登録・削除はECSサービスが自動で行うので、タスクが入れ替わってIPが変わってもALBは触らない。nginxの `upstream` に当たる
- **タスクにパブリックIPが要る**: デフォルトVPCにはNATゲートウェイもVPCエンドポイントもないので、ECRからpullするにはインターネットに出られる必要がある
- **ECRのログインは期限付き**: GCPは認証ヘルパーを登録すれば自動。ECRは12時間有効なトークンで `docker login` し直す
- **arm64の方が少し小さい**: レジストリ上で amd64 3.03 MB、arm64 2.75 MB
- **zshでは変数が単語に分かれない**: `--subnets ${SUBNETS//,/ }` は、bashなら3つの引数になるが、zshでは1つの文字列のまま渡って `InvalidSubnet`。ALBが作られず `$ALB_ARN` が空になり、リスナーの作成も連鎖して失敗した。zshで分けるなら `${=SUBNETS//,/ }`
- **IDの受け渡しがつらい**: 前のステップのIDをシェル変数で引き継ぐので、1つ失敗すると後ろが連鎖して失敗する
- **削除で5分待たされる（deregistration delay）**: ALBはターゲットを外す時、処理中のリクエストが切れないよう、既定で最大300秒待つ（アクセスがなくても待つ）
- **削除の直後は参照が残る（結果整合性）**: ALBを消した直後にターゲットグループを消すと `ResourceInUse`、セキュリティグループはENIが遅れて消えるまで `DependencyViolation`。少し待つと通る
- **gcloudの確認に次の行が吸われる**: 削除のコマンドを2行まとめて貼ると、2行目が1行目の `(Y/n)?` の答えとして読まれた。1つずつ実行するか `--quiet`

## Terraformで作り直す: GCP Cloud Run

コードは [terraform/gcp/](terraform/gcp/)（Terraform v1.16.4）。`versions.tf`・`variables.tf`・`main.tf`（手動のコマンドとの対応をコメントに書いた）・`outputs.tf`。`terraform.tfvars`（プロジェクトID）はコミットせず、`.terraform.lock.hcl`（providerのバージョンの固定）はコミットする。

| Terraformのリソース | 手動 |
|---|---|
| `google_artifact_registry_repository` | `gcloud artifacts repositories create` |
| `google_service_account` | （手動ではデフォルトを使っていた） |
| `google_cloud_run_v2_service` | `gcloud run deploy` |
| `google_cloud_run_v2_service_iam_member` | `--allow-unauthenticated` |

- 専用のサービスアカウント `qr-api-run` を作って指定（ロールは何も付けない。アプリはGCPのほかのサービスを呼ばない）
- デフォルトの値（CPU 1 / メモリ 512Mi / ポート 8080 / `cpu_idle = true`）もコードに書いた
- `deletion_protection = false`（既定は誤削除の防止が有効で、`terraform destroy` できない）

```bash
cd day005/terraform/gcp
cp terraform.tfvars.example terraform.tfvars        # project_id を書く
gcloud auth application-default login               # Terraform用の認証（gcloud のログインとは別）
terraform init
terraform apply -target=google_artifact_registry_repository.qr_api   # 1段目: レジストリだけ
(cd ../../../day004/app-go && docker buildx build --platform linux/amd64 \
  -t $(cd - >/dev/null && terraform output -raw image) --push .)
terraform apply                                     # 2段目: 残り全部
curl "$(terraform output -raw url)/qr?text=hello" -o /tmp/qr.png
```

### 学び

- **ADC（Application Default Credentials）は別のログイン**: `gcloud auth login` は gcloud 用。Terraformなどのプログラムは `gcloud auth application-default login` の資格情報を読む。同意画面で全部の権限にチェックしないと `cloud-platform scope is required but not consented`
- **レジストリとサービスの順番**: Cloud Runを作るにはイメージが要るが、レジストリもTerraformで作るので、`-target` で2段階に分けた（`-target` は例外用と警告が出る）。実務では、めったに変わらない土台（レジストリ）を別のディレクトリ（別のstate）で先に作り、pushとデプロイはCIに任せる
- **planの記号**: `+` 作成、`~` 変更、`-` 削除、`-/+` 作り直し。`(known after apply)` は作るまで決まらない値。`apply` の確認は `yes` だけ（`y` は不可）
- **ツールごとにデフォルトが違う（`cpu_idle`）**: メモリを256Miにしようとしたら `Total memory < 512 Mi is not supported with cpu always allocated`。Terraformで作ると `cpu_idle = false`（CPUを常に割り当て、起動している間ずっと課金、メモリは512Mi以上）になっていた。`gcloud run deploy` の既定はリクエストの間だけ課金。**IaCで書かなかった値はツールのデフォルトになる**ので、手動と同じにしたい値は書く
- **途中で失敗しても壊れない**: `plan`・`apply` のたびに実際のリソースを読み直す（`Refreshing state...`）ので、失敗した後も正しい差分が出た
- **作った後の `plan` は「変更なし」**（何度applyしても同じ = 冪等）。変更は変わる行だけが `"512Mi" -> "256Mi"` と出て、その場で変わる（`~ update in-place`）
- **`terraform destroy` は依存の逆順を自動で決める**

## Terraformで作り直す: AWS ECS Fargate

コードは [terraform/aws/](terraform/aws/)。`aws login` の資格情報をそのまま読める。リソースは16個（GCPは4個）。

| ファイル | 中身 | 手動のステップ |
|---|---|---|
| `network.tf` | デフォルトVPC・サブネットの読み取り（`data`）、セキュリティグループ2つ + ルール4つ | ⑥ |
| `alb.tf` | ALB・ターゲットグループ・リスナー | ⑦ |
| `ecs.tf` | ECR・IAMロール・ロググループ・クラスター・タスク定義・サービス | ①④⑤⑧〜⑪ |

手動からの変更点:

- **VPCは `data`（読むだけ）**: `resource` はTerraformが作って管理するもの、`data` は既存のものを読むだけ。`destroy` してもデフォルトVPCは消えない
- **送信（アウトバウンド）のルールを書いた**: CLIで作るとセキュリティグループに「全送信を許可」が自動で付くが、Terraformでは付かない。書き忘れるとECRからpullできない（`cpu_idle` と同じ、ツールごとのデフォルトの違い）
- **`depends_on` を1か所だけ**: ECSサービスはALBに付いたターゲットグループでないと作れないが、サービスのコードはリスナーを参照しないので、Terraformが順番を判断できない
- `deregistration_delay = 30`（既定300秒）、`wait_for_steady_state = true`（手動の⑪に当たる）、ロール名をアプリ専用の `qr-api-task-execution` に、`default_tags` で全部のリソースにタグ
- シェル変数でのIDの受け渡しと、`ACCOUNT_ID` の `sed` が、参照に置き換わった

```bash
cd day005/terraform/aws
terraform init
terraform apply -target=aws_ecr_repository.qr_api
aws ecr get-login-password | docker login --username AWS --password-stdin $(terraform output -raw registry)
(cd ../../../day004/app-go && docker buildx build --platform linux/arm64 \
  -t $(cd - >/dev/null && terraform output -raw image) --push .)
terraform apply                                     # タスクが安定するまで待つので数分
curl "$(terraform output -raw url)/qr?text=hello" -o /tmp/qr.png
```

### 学び

- **Terraformの単位はディレクトリ**: ディレクトリの中の `*.tf` を全部つないで1つの設定として読む。ファイルの分け方や順番は、人が読むためだけのもの。stateもディレクトリごとに1つなので、`gcp/` と `aws/` を分けた。`-target` もファイルではなくアドレス（`aws_ecr_repository.qr_api`）で指す
- **何ができるかは見え、どう作るかは見えなくなる**: `.tf` と `plan` で、できあがる状態はむしろよく分かる。APIを呼ぶ順番や再試行は見えない。**作るのはコード、見るのはコンソール**（ALBとVPCのリソースマップが、上の全体図とほぼ同じ図になっている）
- **コードの外の手順はドキュメントが要る**: 認証・2段階のapply・tfvars・stateの置き場所はコードから伝わらない。README → スクリプト → CI（PRで `plan`、マージで `apply`）と進めると、手順が自動で実行される形になる

### わざと壊す: タスクのセキュリティグループから、ALBからの受信のルールを消す

`network.tf` の `task_from_alb` をコメントアウトして `apply` した（コードから消す = Terraformには「削除して」の意味）。

```
18:24頃   apply → curl が10.08秒待って 504 Gateway Timeout
18:24:45  ターゲットが unhealthy（Target.Timeout）
18:25:06  ECS「unhealthy なので1タスクを入れ替えた」
18:25:26  新しいタスクを名簿に登録（ここでコメントアウトを戻して apply）
18:26:03  古いタスクが unhealthy → 停止 → 名簿から外す（30秒の draining）
18:26:21  steady state → curl が 200（0.07秒）
```

- **504になる理由**: セキュリティグループは、許可していない通信を黙って捨てる（拒否の返事もしない）。ALBは10秒待って諦める。アプリが落ちていて誰もいない時の503とは違い、「届いているはずなのに返事がない」
- **ヘルスチェックには時間差がある**: 30秒間隔で2回続けて失敗して初めて unhealthy。その間、監視は緑なのに利用者は失敗している
- **原因がネットワークだと、入れ替えが空回りする**: 新しいタスクも届かないので、入れ替えが繰り返される。アプリのログには何も出ない。「ログがきれいなのに障害」「入れ替えのイベントが並び続ける」時はネットワークを疑う
- **ALBは、全部のターゲットが unhealthy でも転送をやめない**（fail open。誰にも回さないよりまし）。そのため504が続く

## まとめ

| | 手動（CLI） | Terraform |
|---|---|---|
| GCP Cloud Run | コマンド4つ | 4リソース（専用のサービスアカウントを足した） |
| AWS ECS Fargate | 11ステップ（約17コマンド） | 16リソース（送信のルールを書いたので手動より多い） |
| IDの受け渡し | シェル変数（1つ失敗すると連鎖） | 参照。作る順番もTerraformが決める |
| 削除 | 依存の逆順を考えて1つずつ。`ResourceInUse` などは手で再実行 | `terraform destroy` 1回。待ちと再試行も自動 |
| 書かなかった設定 | ツールのデフォルト | 同じだが、**ツールごとにデフォルトが違う**（`cpu_idle`、送信のルール） |

| | AWS（ECS Fargate） | GCP（Cloud Run） |
|---|---|---|
| URL | ALBのDNS名（HTTP。HTTPSには証明書が別に要る） | HTTPSのURLが自動で付く |
| 待機中の費用 | ALBとタスクが常に課金（1時間あたり約$0.05） | 0台まで縮むので、ほぼ無料 |
| CPU | arm64を選べる | amd64だけ |

コンテナ1つを公開するだけなら、Cloud Runが圧倒的に楽。先に手動で作ったので、`depends_on` や送信のルールがなぜ要るかを分かった上でコードを書けた。

やらなかったこと: GitHub ActionsからのOIDCでのpushとデプロイ（これがあれば2段階のapplyも要らない）、Terraformの `plan`/`apply` をCIで動かす、リモートのstate（S3/GCS）、ほかの壊す実験（ヘルスチェックのパスを変える → 503、パブリックIPを外す → `CannotPullContainerError`、`X86_64` にする → `exec format error`）。

## 後片付け（2026-09-25）

- **手動の分**: 依存の逆順に削除した。AWSは ECSサービス（`--force`）→ クラスター → タスク定義 → ALB（リスナーも消える）→ ターゲットグループ → セキュリティグループ（タスク用が先。ALB用を参照しているため）→ ロググループ → IAMロール → ECR（`--force` でイメージごと）。GCPは Cloud Run → Artifact Registry
- **Terraformの分**: 両方 `terraform destroy`。AWSは、ALBのENIが遅れて消えるのを、Terraformが自動で再試行して待った。`destroy` はタスク定義を `INACTIVE` にするだけなので、`aws ecs delete-task-definitions` で別に消した。手元のイメージは `docker rmi`
- **ついでに棚卸し**: AWSは全リージョン、GCPはプロジェクト全体で、課金されるものが残っていないことを確かめた。昔の使っていないセキュリティグループ・キーペアと、GCPの `default` ネットワークの `default-allow-rdp`（3389番を全世界に開放）・`default-allow-icmp` を削除した
- 残したもの: `AWSServiceRoleForECS`（ECSを初めて使った時にAWSが作るサービスリンクロール。無料）、デフォルトVPC、GCPのday2の資産
