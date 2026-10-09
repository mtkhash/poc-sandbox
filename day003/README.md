# day3: ミニファイルアップローダー（EC2 + nginx + S3）

ファイルをアップロードするとS3に保存され、公開URLが返ってくる小さなWebアプリ。サーバー（EC2）とミドルウェア（nginx）を自分で管理する感覚を掴むのが目的。

day2のGCP/AWS比較と同じ発想で、GCP版（Compute Engine + nginx + Cloud Storage）も[day003/gcp/](gcp/)に用意している。詳細は本ファイル末尾の「GCP版（比較用）」を参照。

## ステータス

AWS版: 動作確認済み（ブラウザ→nginx→Node.js→S3→公開URLの一連の流れをEC2上で確認）
GCP版: 動作確認済み（ブラウザ→nginx→Node.js→Cloud Storage→公開URLの一連の流れをGCE上で確認）

## 構成

```
ブラウザ → nginx（リバースプロキシ, EC2上） → Node.jsアプリ（EC2上, 127.0.0.1:3000） → S3にアップロード → 公開URLを返す
```

- **EC2**: インスタンスを起動し、SSH接続。Node.jsアプリをsystemdサービスとして常駐させる
- **nginx**: リバースプロキシとして80番ポート→アプリのポート（127.0.0.1:3000）に転送。アプリは外部に直接晒さない
- **S3**: アップロードされたファイルの保存先。バケット作成、公開読み取りポリシーの設定
- **見える成果**: フォームでファイルを選んで送信すると、S3に保存されアクセス可能なURLが返ってくる

## ディレクトリ構成

```
day003/
├── app/                          # Node.js（Express）アプリ本体
│   ├── server.js                 # /upload でファイルを受け取りS3にPutObject
│   ├── public/                   # フォームの静的ファイル
│   ├── environment.example       # 環境変数テンプレート（実体はEC2上でのみ作成、.gitignore対象）
│   └── package.json
├── nginx/file-uploader.conf      # nginxリバースプロキシ設定
├── systemd/file-uploader.service # systemdユニット定義
└── iam/                          # IAMロール・S3バケットポリシーのJSON雛形
    ├── ec2-trust-policy.json
    ├── s3-upload-policy.json
    └── bucket-public-read-policy.json
```

## セキュリティ方針

day2（外部API連携）で学んだ「静的なアクセスキーは避ける」方針を踏襲する。EC2からS3へのアクセスは、**EC2インスタンスにIAMロールをアタッチする方式**を使い、アプリのコードやディスクにAWSの認証情報を一切保存しない（EC2のメタデータサービスが自動で一時credentialsを払い出す仕組み）。

アプリに付与するのは `s3:PutObject` のみ（[iam/s3-upload-policy.json](iam/s3-upload-policy.json)）。アップロードされたファイルの公開はオブジェクト単位のACLではなく**バケットポリシー**で行う（[iam/bucket-public-read-policy.json](iam/bucket-public-read-policy.json)）ので、アプリ自身に `s3:GetObject` は不要——ブラウザはアプリを介さず直接S3のURLを叩く。

## セットアップ

前提: day2で使った `aws login` の認証が有効なこと（切れていたら `aws login` で再認証）。

### 1. S3バケットを作成し、公開読み取りポリシーを設定

```
BUCKET_NAME=day3-file-uploader-<好きな接尾辞>  # 全世界でユニークな名前が必要
REGION=ap-northeast-1

aws s3api create-bucket \
  --bucket "$BUCKET_NAME" \
  --region "$REGION" \
  --create-bucket-configuration LocationConstraint="$REGION"

# バケットポリシーによる公開読み取りを許可するため、Block Public Accessのうち
# ポリシー関連の2項目のみ解除（ACL経由の公開は引き続きブロックしたまま）
aws s3api put-public-access-block \
  --bucket "$BUCKET_NAME" \
  --public-access-block-configuration \
  BlockPublicAcls=true,IgnorePublicAcls=true,BlockPublicPolicy=false,RestrictPublicBuckets=false

# iam/bucket-public-read-policy.json の BUCKET_NAME を実際の名前に置換してから適用
sed "s/BUCKET_NAME/$BUCKET_NAME/" iam/bucket-public-read-policy.json > /tmp/bucket-policy.json
aws s3api put-bucket-policy --bucket "$BUCKET_NAME" --policy file:///tmp/bucket-policy.json
```

### 2. EC2用IAMロールを作成し、S3アップロード権限を付与

```
aws iam create-role \
  --role-name file-uploader-ec2-role \
  --assume-role-policy-document file://iam/ec2-trust-policy.json

sed "s/BUCKET_NAME/$BUCKET_NAME/" iam/s3-upload-policy.json > /tmp/s3-upload-policy.json
aws iam put-role-policy \
  --role-name file-uploader-ec2-role \
  --policy-name s3-put-object \
  --policy-document file:///tmp/s3-upload-policy.json

aws iam create-instance-profile --instance-profile-name file-uploader-ec2-profile
aws iam add-role-to-instance-profile \
  --instance-profile-name file-uploader-ec2-profile \
  --role-name file-uploader-ec2-role

sleep 10  # ロール/プロファイル作成の反映待ち（day2の学びと同様）
```

### 3. EC2インスタンスを起動

コンソールまたはCLIで、Amazon Linux 2023 / `t3.micro`（無料利用枠対象）のインスタンスを起動する。

- セキュリティグループ: 22番（SSH、自分のIPのみ）と80番（HTTP、`0.0.0.0/0`）を開放
- IAMロール: 上で作った `file-uploader-ec2-profile` をアタッチ
- キーペア: SSH接続用に新規作成 or 既存のものを指定

### 4. SSH接続してNode.js/nginxをインストール

```
ssh -i <キーペア.pem> ec2-user@<EC2のパブリックIP>

# Amazon Linux 2023の場合
sudo dnf install -y nodejs20 nginx
```

初回接続時は「Are you sure you want to continue connecting (yes/no/[fingerprint])?」と聞かれる（EC2側のホスト鍵の指紋を初めて見たことによる確認）。`yes`と答えれば`~/.ssh/known_hosts`に記録され、以降は聞かれなくなる。

### 5. アプリ一式をEC2に転送

**ローカル側の別ターミナル**（SSH接続していない方）から、`day003/app/`・`day003/nginx/`・`day003/systemd/`の中身をまとめて`~/file-uploader/`直下に**フラットに**転送する（サブフォルダを作らない。以降のコマンドはこの配置を前提にしている）。

```
cd ~/Projects/101projects
ssh -i <キーペア.pem> ec2-user@<EC2のパブリックIP> "mkdir -p ~/file-uploader"
scp -r -i <キーペア.pem> day003/app/* \
  ec2-user@<EC2のパブリックIP>:~/file-uploader/
scp -i <キーペア.pem> day003/nginx/file-uploader.conf day003/systemd/file-uploader.service \
  ec2-user@<EC2のパブリックIP>:~/file-uploader/
```

`day003/app/node_modules`（ローカルで動作確認用に`npm install`した際に生成されたもの）が一緒に転送されても実害はないが、ファイル数が多く（数千ファイル）転送が体感で遅くなる。気になる場合は`rsync --exclude 'node_modules'`を使うか、転送後にEC2側で消してから入れ直す。

```
# EC2上で（転送済みの場合は消してから入れ直す）
rm -rf ~/file-uploader/node_modules
cd ~/file-uploader
npm install --omit=dev
```

### 6. 環境変数ファイルを作成

```
# EC2上で
cd ~/file-uploader
cp environment.example environment
nano environment
```

`nano`で`BUCKET_NAME=your-bucket-name`の行を、実際のバケット名（例: `BUCKET_NAME=day3-file-uploader`）に書き換える。`AWS_REGION`は`ap-northeast-1`のままでよい。保存は`Ctrl+O`→Enter、終了は`Ctrl+X`。

### 7. systemdサービスとして常駐化

```
sudo cp ~/file-uploader/file-uploader.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now file-uploader
sudo systemctl status file-uploader   # 終了は q キー
```

`Active: active (running)`になっていればOK。

### 8. nginxをリバースプロキシとして設定

```
sudo cp ~/file-uploader/file-uploader.conf /etc/nginx/conf.d/
sudo nginx -t   # 設定ファイルの文法チェック
sudo systemctl enable --now nginx
sudo systemctl reload nginx
```

### 9. 動作確認

ブラウザで `http://<EC2のパブリックIP>/` を開き、ファイルを選択してアップロード。返ってきたS3の公開URLにアクセスしてファイルが表示されればOK。

**日本語テキストファイルが文字化けする場合**: アップロード時にブラウザが渡す`Content-Type`（例: `text/plain`）には文字コード情報が含まれず、ブラウザがUTF-8を正しく解釈できないことがある。[server.js](app/server.js)では`text/*`のMIMEタイプに`; charset=utf-8`を付与してS3に保存することで解決している。

## 学び

### IAM/AWS周りで実際に何をしていたか

コマンドを打つだけで終わらせないよう、各ステップが何をしていたかを整理する。

1. **信頼ポリシー（trust policy）＝誰がロールを"借りられる"か**
   [iam/ec2-trust-policy.json](iam/ec2-trust-policy.json)は「EC2サービスだけがこのロールをAssumeRole（一時的に借用）してよい」という許可。これがないと、EC2以外の誰かがロールを乗っ取れてしまう。

2. **権限ポリシー（permission policy）＝借りたロールで何ができるか**
   [iam/s3-upload-policy.json](iam/s3-upload-policy.json)は「`day3-file-uploader`バケットへの`PutObject`だけ」を許可。信頼ポリシーと権限ポリシーはセットで、「誰が」×「何を」の2軸で最小権限を組み立てている。

3. **インスタンスプロファイル＝ロールをEC2に"装着"する入れ物**
   IAMロールはEC2に直接アタッチできず、インスタンスプロファイルというラッパーを経由する（`create-instance-profile`でプロファイルを作り、`add-role-to-instance-profile`でロールを詰める）。EC2起動時に選んだのはこのプロファイル。装着されると、EC2内部のメタデータサービスが自動で一時credentialsを配布し、SDK（`@aws-sdk/client-s3`）が裏側で自動的に拾う——これがアクセスキーを書かずに済む仕組みの正体。

4. **セキュリティグループ＝ネットワークレベルの門番（IAMとは別レイヤー）**
   IAMが「誰が何をできるか」を制御するのに対し、セキュリティグループは「どこからどのポートに接続できるか」を制御する別のレイヤー。22番は自分のIPのみ、80番は全世界、という設定はIAMの権限とは無関係に、ネットワークの入口で弾いている。

5. **バケットポリシー とBlock Public Access＝S3公開の二重ロック**
   バケットポリシーで「誰でもGetObjectしてよい」と書いても、それだけでは公開されない。S3には別途「Block Public Access」という安全装置があり、該当項目（`BlockPublicPolicy`/`RestrictPublicBuckets`）を明示的に`false`にしない限りポリシーが無効化される。誤って全世界に公開してしまう事故を防ぐための二重ロックになっている。

### どこまで理解すれば十分か

個人の学習プロジェクトの段階では、以下を押さえていれば「コマンドを写経しただけ」から一歩進んだ理解として十分と考える。

- IAMは「信頼＝誰が」と「権限＝何を」の2つのポリシーがセットで動く構造であること
- ロールと（EC2用の）インスタンスプロファイルは別物で、間にラッパーが必要なこと
- IAM（権限）とセキュリティグループ（ネットワーク）は別レイヤーの制御であること
- S3の公開設定は「バケットポリシー」と「Block Public Access」の両方を見る必要があること

逆に、IAMポリシーの評価ロジックの細部（明示的Deny優先、複数ポリシーのマージ規則など）やSTSの一時credentialsの内部実装まで踏み込むのは、実務で複雑な権限設計をする段階で必要になるレベルで、今の学習段階では過剰。気になった時に都度深掘りすれば十分。

## コストについて

- **EC2**: day2までのサーバーレス構成と違い、`t3.micro`は起動している間ずっと課金対象（新規アカウントの無料利用枠なら月750時間まで無料、それ以外は1時間あたり数円程度）。動作確認が終わったらday2同様にインスタンスを停止/終了する
- **S3**: 保存容量・リクエスト課金だが、学習用途の数ファイルなら誤差レベル
- 公開アップロードエンドポイントなので、悪意ある連打でストレージやEC2負荷が想定外に増える可能性はゼロではない。長期運用する場合は予算アラートの設定を推奨

## お片付け（2026-09-23）

動作確認が終わり、課金対象・公開状態のリソースはもう使わないため削除済み。

- EC2インスタンス（`i-0d0b650c471a70eb7`）: `terminate-instances`で終了、`instance-terminated`を確認
- キーペア（`day3-file-uploader-key`）: `delete-key-pair`でAWS側の登録を削除（ローカルの`.pem`ファイルは各自削除）
- セキュリティグループ（`launch-wizard-1`）: `delete-security-group`で削除
- IAMロール（`file-uploader-ec2-role`）: インラインポリシー削除→インスタンスプロファイルから解除→ロール削除、の順に実施
- インスタンスプロファイル（`file-uploader-ec2-profile`）: 削除
- S3バケット（`day3-file-uploader`）: 中のテストオブジェクトを`s3 rm --recursive`で削除後、`delete-bucket`でバケット自体も削除
- リポジトリのコード（`day003/app`、`day003/nginx`、`day003/systemd`、`day003/iam`）はそのまま残しており、本READMEのセットアップ手順で再デプロイすれば再現可能（バケット名・EC2のパブリックIP・キーペアは作り直しになる）

## スコープ外（今回はやらないこと）

- 独自ドメイン・TLS証明書（EC2のパブリックIPで動作確認するだけ）
- ログイン機能・アップロード認証（誰でもアップロードできる簡易版。本番用途ではない前提）
- ファイルサイズ上限程度は入れるが、それ以上の作り込みはしない

## 将来の拡張案（必要になったらやる）

今回は学習目的の最小構成に留めるが、もし実際に人に使ってもらう/継続的に使うツールにしたくなったら、以下が有用になるはず。

- **独自ドメイン + TLS**: Route 53でドメイン取得 + ACM証明書 + nginxでHTTPS化。IPアドレス直打ちは共有しづらく、ブラウザからも「保護されていない通信」扱いになるため
- **アップロード認証**: 誰でもアップロードできる現状は、悪意ある利用者にストレージを埋められるリスクがある。簡易的なトークン認証やBasic認証を追加すると安全
- **アップロードするファイルの検証強化**: ファイルサイズ上限に加えて、拡張子/MIMEタイプの許可リストなど

## 前提

- day2で作成したAWS IAMユーザー（`mtkhash-admin`）と`aws login`による認証をそのまま利用
- リージョンはday2と揃えて `ap-northeast-1`（東京）を想定

## GCP版（比較用）

day2（GCP Cloud Functions / AWS Lambdaの比較）と同じ発想で、同じアプリをGCPでも構築し、AWSとの違いを体感する。アプリのロジックはほぼ共通で、[app/server.js](app/server.js)のS3呼び出し部分を[gcp/app/server.js](gcp/app/server.js)でCloud Storage呼び出しに差し替えただけ。

**ステータス**: 動作確認済み（ブラウザ→nginx→Node.js→Cloud Storage→公開URLの一連の流れをGCE上で確認）

### 構成

```
ブラウザ → nginx（リバースプロキシ, GCE上） → Node.jsアプリ（GCE上, 127.0.0.1:3000） → Cloud Storageにアップロード → 公開URLを返す
```

### ディレクトリ構成

```
day003/gcp/
├── app/                          # Node.js（Express）アプリ本体（GCP版）
│   ├── server.js                 # /upload でファイルを受け取りCloud Storageに保存
│   ├── public/                   # フォームの静的ファイル（AWS版と共通）
│   ├── environment.example       # 環境変数テンプレート
│   └── package.json
├── nginx/file-uploader.conf      # nginx設定（AWS版と内容は同じ、クラウド非依存）
└── systemd/file-uploader.service # systemdユニット（GCEはユーザー名が固定でないため要置換）
```

### AWS版との対応

| AWS | GCP | 役割 |
|---|---|---|
| EC2 | Compute Engine（GCE） | 仮想マシン本体 |
| IAMロール＋インスタンスプロファイル | サービスアカウント | VMに紐付ける権限（GCPは1つの概念で完結し、AWSのような2段構えのラッパーが不要） |
| セキュリティグループ | ファイアウォールルール | ネットワーク到達性の制御 |
| S3バケットポリシー＋Block Public Access | Cloud StorageのIAMバインディング（`allUsers`に`objectViewer`） | オブジェクトの公開設定 |
| キーペア（`.pem`）を事前作成し手動SSH | `gcloud compute ssh`（鍵の生成・登録を自動管理） | SSH接続 |

### セットアップ手順

前提: `gcloud auth login`済み、プロジェクトが設定済み（`gcloud config get-value project`で確認）。

#### 1. Cloud Storageバケットを作成し、公開読み取りを設定

```
BUCKET_NAME=day3-file-uploader-gcp-<好きな接尾辞>
REGION=asia-northeast1

gcloud storage buckets create "gs://$BUCKET_NAME" \
  --location="$REGION" \
  --uniform-bucket-level-access

# バケットレベルのIAMバインディングで公開読み取りを許可（オブジェクト単位のACLは使わない）
gcloud storage buckets add-iam-policy-binding "gs://$BUCKET_NAME" \
  --member=allUsers --role=roles/storage.objectViewer
```

#### 2. サービスアカウントを作成し、アップロード権限だけ付与

```
gcloud iam service-accounts create file-uploader-gce-sa \
  --display-name="day3 file uploader"

SA_EMAIL="file-uploader-gce-sa@$(gcloud config get-value project).iam.gserviceaccount.com"

# プロジェクト全体ではなく、このバケットにだけ objectCreator を付与（最小権限）
gcloud storage buckets add-iam-policy-binding "gs://$BUCKET_NAME" \
  --member="serviceAccount:$SA_EMAIL" --role=roles/storage.objectCreator
```

#### 3. ファイアウォールルールを作成

```
gcloud compute firewall-rules create allow-file-uploader-http \
  --allow=tcp:80 --source-ranges=0.0.0.0/0 --target-tags=file-uploader

# デフォルトネットワークに"default-allow-ssh"が無い場合のみ、自分のIP限定で作成
gcloud compute firewall-rules list --filter="name~ssh"
gcloud compute firewall-rules create allow-file-uploader-ssh \
  --allow=tcp:22 --source-ranges=<自分のグローバルIP>/32 --target-tags=file-uploader
```

#### 4. Compute Engineインスタンスを起動

```
gcloud compute instances create day3-file-uploader-gcp \
  --zone=asia-northeast1-a \
  --machine-type=e2-micro \
  --image-family=debian-12 --image-project=debian-cloud \
  --tags=file-uploader \
  --service-account="$SA_EMAIL" \
  --scopes=cloud-platform
```

`e2-micro`の無料枠は`us-west1`/`us-central1`/`us-east1`限定なので、東京（`asia-northeast1`）は課金対象（AWSのEC2と同様、日常使いの数時間なら数円〜十数円程度の想定）。

#### 5. SSH接続してNode.js/nginxをインストール

```
gcloud compute ssh day3-file-uploader-gcp --zone=asia-northeast1-a

# Debian 12の場合
sudo apt-get update
curl -fsSL https://deb.nodesource.com/setup_24.x | sudo -E bash -
sudo apt-get install -y nodejs nginx
```

Node.jsは22以上が必要（`@google-cloud/storage` 8系の要件）。動作確認した時（2026-09）は20だったが、2026-10に脆弱性の修正でstorageを7系から8系に上げたため、当時のLTSの24にした。

`gcloud compute ssh`は初回実行時にSSH鍵を自動生成してメタデータに登録してくれるため、AWSのようにキーペアを事前に手動作成する必要はない。ユーザー名も自動決定されるので、接続後に`whoami`で確認しておく（後述のsystemdユニットで使う）。

#### 6. アプリ一式を転送

```
gcloud compute scp --recurse \
  day003/gcp/app/* day003/gcp/nginx/file-uploader.conf day003/gcp/systemd/file-uploader.service \
  day3-file-uploader-gcp:~/file-uploader --zone=asia-northeast1-a
```

#### 7. 環境変数ファイルを作成

```
# GCE上で
cd ~/file-uploader
rm -rf node_modules && npm install --omit=dev
cp environment.example environment
nano environment   # BUCKET_NAME を実際のバケット名に書き換え
```

#### 8. systemd常駐化・nginx設定

```
# file-uploader.service の YOUR_USERNAME を whoami の結果に置換してから
sudo cp ~/file-uploader/file-uploader.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now file-uploader
sudo systemctl status file-uploader

sudo cp ~/file-uploader/file-uploader.conf /etc/nginx/conf.d/
sudo nginx -t
sudo systemctl enable --now nginx
sudo systemctl reload nginx
```

#### 9. 動作確認

```
gcloud compute instances describe day3-file-uploader-gcp --zone=asia-northeast1-a \
  --format='get(networkInterfaces[0].accessConfigs[0].natIP)'
```

表示されたIPにブラウザでアクセスし、AWS版と同様にアップロード→公開URL確認を行う。

### 学び（AWSとの違い）

実際に手を動かして、想定外だった点も含めてAWSとの違いを記録する。

1. **GCPのデフォルトネットワークは、最初からSSHを全世界に公開している**
   `default-allow-ssh`という名前のファイアウォールルールが、何もしなくても`0.0.0.0/0`に対してtcp:22を許可した状態で存在していた。AWSはセキュリティグループを都度自分で作る必要があった（何もしなければ何も空いていない）のに対し、GCPは「作ってある前提」からスタートする設計思想の違いを体感した。今回は削除して自分のIP限定のルールに置き換えた
2. **GCPのファイアウォールルールは"許可の合算"方式**
   タグ限定で厳しめのルールを追加しても、タグ指定なしの緩いルールが別に存在していれば、緩い方が生きたまま合算されて適用される（AWS的な「明示的Denyが常に勝つ」ような優先順位の概念とは異なる）。緩いルールは個別に消さない限り効き続ける
3. **サービスアカウントは「役割＋装着」がロール1つで完結する**
   AWSは「信頼ポリシー」「権限ポリシー」「インスタンスプロファイル」の3点セットだったが、GCPは「サービスアカウントを作る」→「そのアカウントに直接ロールを付与する」→「VM作成時に指定する」の1本道。概念数が少ない分シンプルだが、裏側でやっていること（VMに紐付いた実行主体に、必要な権限だけ与える）は同じ
4. **GCE内のgcloudは、VMにアタッチしたサービスアカウントとして動く**
   VM上で`gcloud compute instances describe`を実行したところ`compute.instances.get`権限がなく失敗した。これはバグではなく、サービスアカウントに`storage.objectCreator`しか与えていなかったため。ローカルのMacで実行した同じコマンドは自分のGoogleアカウント（Owner権限）で動くため成功した。「今どの主体（identity）で実行されているか」を意識する必要がある、という点はAWSのIAMロールにも共通する
5. **Debianのnginxパッケージには、競合するデフォルトサイトが最初から有効化されている**
   `/etc/nginx/sites-enabled/default`が`listen 80 default_server;`を持っており、`conf.d/`に自分の設定を置いただけでは上書きされず、「Welcome to nginx!」が表示され続けた。`sites-enabled/default`のシンボリックリンクを削除して初めて自分の設定が有効になった。Amazon Linuxのnginxにはこの機構がなく、`conf.d/`に置くだけで良かったので、同じnginxでもディストリビューション・パッケージングの流儀の違いに気づけた
6. **SSH鍵の運用はGCPの方が手間が少ない**
   AWSはコンソールでキーペアを事前作成し`.pem`ファイルを自分で管理する必要があったが、GCPは`gcloud compute ssh`が初回接続時に鍵を自動生成・登録してくれるため、キーペアの作成・ダウンロード・権限設定（`chmod 400`）といった手順が丸ごと不要だった

### 片付け（2026-09-23）

動作確認が終わり、課金対象・公開状態のリソースはもう使わないため削除済み（AWS版と同じ「確認後は消す」方針）。

```
gcloud compute instances delete day3-file-uploader-gcp --zone=asia-northeast1-a --quiet
gcloud compute firewall-rules delete allow-file-uploader-http allow-file-uploader-ssh --quiet
gcloud iam service-accounts delete file-uploader-gce-sa@<project>.iam.gserviceaccount.com --quiet
gcloud storage rm --recursive gs://day3-file-uploader-gcp
```

- GCEインスタンス・ファイアウォールルール2件・サービスアカウント・バケット（中のテストオブジェクト含む）をすべて削除し、`list`系コマンドで0件になったことを確認済み
- なお、動作確認中に見つけて削除した`default-allow-ssh`（デフォルトネットワークの全世界SSH許可ルール）は今回の後片付けとは別に恒久的に削除済みで、復元していない
- リポジトリのコード（`day003/gcp/`）はそのまま残しており、本READMEのGCPセットアップ手順で再デプロイすれば再現可能（バケット名・GCEのパブリックIPは作り直しになる）

## 番外: AWSアカウント全体の棚卸し（2026-09-23）

day3の作業中に「せっかくなのでAWSアカウント全体をクリーンにしたい」となり、day3以外の古いリソースも点検・削除した（day3のスコープを超えるが、同じセッションで実施したためここに記録）。

- 全17リージョンでEC2/EBS/Elastic IP/Lambda/RDS/Lightsail/Cloud9/S3を確認し、day3以外に残っていたものはゼロ件と確認
- 2023年に作られ用途不明だったIAMロール2件（`getModalContent-role`、`AWSCloud9SSMAccessRole`とそのインスタンスプロファイル）を削除
- 使わなくなったIAM Identity Center（AWS SSO）の管理者/閲覧者アクセス割り当て・許可セット・グループ・ユーザーを削除し、通常のIAMユーザー（`mtkhash-admin`）だけを使う運用に整理
- AWSマネージド型KMSキー（`aws/cloud9`, `aws/lambda`, `aws/lightsail`）は仕様上削除不可と判明（無料なので実害なし）。サービスリンクロール（Organizations/SSO/Support/Trusted Advisorなど）はAWS標準機能に必須なため現状維持
- GCP側でも同じセッションでCloud Storageの古いバケット（day2のCloud Functionsデプロイ時の残骸）を点検・削除。ただし現役の予算超過対策関数`stop-billing-func`（前日に個人で構築）とそのソースバケットは触らず維持
