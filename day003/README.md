# day3: ミニファイルアップローダー（EC2 + nginx + S3）

ファイルをアップロードするとS3に保存され、公開URLが返ってくる小さなWebアプリ。サーバー（EC2）とミドルウェア（nginx）を自分で管理する感覚を掴むのが目的。day2と同じく、GCP版（Compute Engine + nginx + Cloud Storage）も [gcp/](gcp/) で作って比べた。

## ステータス

完了（2026-09-23）。AWS版・GCP版とも、ブラウザ → nginx → Node.js → ストレージ → 公開URL を確かめた。クラウドのリソースは削除済み。

## 構成

```
ブラウザ → nginx（80番。EC2上） → Node.js（Express。127.0.0.1:3000） → S3 → 公開URLを返す
```

- **EC2**: Node.jsアプリを systemd のサービスとして常駐させる
- **nginx**: リバースプロキシ。アプリは外に直接さらさない
- **S3**: 保存先。バケットポリシーで公開読み取りにする

```
day003/
├── app/                          # Expressアプリ（/upload で受け取って S3 に PutObject）
├── nginx/file-uploader.conf      # リバースプロキシの設定
├── systemd/file-uploader.service # systemdのユニット
├── iam/                          # IAMロール・バケットポリシーのJSONのひな形
└── gcp/                          # GCP版（server.js の保存先を Cloud Storage に差し替えただけ）
```

## セキュリティの方針

- EC2からS3へは、**EC2にIAMロールを付ける**。アプリのコードにもディスクにも認証情報を置かない（EC2のメタデータサービスが一時的な認証情報を配り、SDKが自動で拾う）
- アプリに渡す権限は `s3:PutObject` だけ（[iam/s3-upload-policy.json](iam/s3-upload-policy.json)）。公開はバケットポリシーで行い（[iam/bucket-public-read-policy.json](iam/bucket-public-read-policy.json)）、ブラウザはS3のURLを直接開くので、アプリに `s3:GetObject` は要らない

## セットアップ（AWS版）

前提: `aws login` 済み（day2の管理者のIAMユーザー）。リージョンは `ap-northeast-1`。

### 1. S3バケットと公開読み取り

```
BUCKET_NAME=day3-file-uploader-<接尾辞>   # 全世界で重ならない名前
REGION=ap-northeast-1
aws s3api create-bucket --bucket "$BUCKET_NAME" --region "$REGION" \
  --create-bucket-configuration LocationConstraint="$REGION"

# Block Public Access のうち、ポリシーに関わる2つだけ外す（ACLでの公開はブロックしたまま）
aws s3api put-public-access-block --bucket "$BUCKET_NAME" --public-access-block-configuration \
  BlockPublicAcls=true,IgnorePublicAcls=true,BlockPublicPolicy=false,RestrictPublicBuckets=false

sed "s/BUCKET_NAME/$BUCKET_NAME/" iam/bucket-public-read-policy.json > /tmp/bucket-policy.json
aws s3api put-bucket-policy --bucket "$BUCKET_NAME" --policy file:///tmp/bucket-policy.json
```

### 2. EC2用のIAMロール

```
aws iam create-role --role-name file-uploader-ec2-role \
  --assume-role-policy-document file://iam/ec2-trust-policy.json
sed "s/BUCKET_NAME/$BUCKET_NAME/" iam/s3-upload-policy.json > /tmp/s3-upload-policy.json
aws iam put-role-policy --role-name file-uploader-ec2-role \
  --policy-name s3-put-object --policy-document file:///tmp/s3-upload-policy.json
aws iam create-instance-profile --instance-profile-name file-uploader-ec2-profile
aws iam add-role-to-instance-profile --instance-profile-name file-uploader-ec2-profile \
  --role-name file-uploader-ec2-role
sleep 10   # 反映を待つ
```

### 3. EC2を起動

Amazon Linux 2023 / `t3.micro`。セキュリティグループは22番（自分のIPだけ）と80番（`0.0.0.0/0`）。IAMロールに `file-uploader-ec2-profile` を付け、SSH用のキーペアを指定する。

### 4. Node.jsとnginxを入れ、アプリを転送

```
ssh -i <キーペア.pem> ec2-user@<パブリックIP>
sudo dnf install -y nodejs20 nginx
```

手元の別のターミナルで、リポジトリのルートから `app/`・`nginx/`・`systemd/` の中身を `~/file-uploader/` 直下に**フラットに**送る（以降のコマンドはこの配置が前提）。

```
ssh -i <キーペア.pem> ec2-user@<パブリックIP> "mkdir -p ~/file-uploader"
scp -r -i <キーペア.pem> day003/app/* ec2-user@<パブリックIP>:~/file-uploader/
scp -i <キーペア.pem> day003/nginx/file-uploader.conf day003/systemd/file-uploader.service \
  ec2-user@<パブリックIP>:~/file-uploader/
```

手元の `node_modules` も一緒に送られて遅くなるので、EC2で入れ直す（`rsync --exclude node_modules` でもよい）。

```
cd ~/file-uploader && rm -rf node_modules && npm install --omit=dev
cp environment.example environment   # BUCKET_NAME を実際のバケット名にする
```

### 5. systemd と nginx

```
sudo cp ~/file-uploader/file-uploader.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now file-uploader
sudo systemctl status file-uploader   # active (running) ならよい

sudo cp ~/file-uploader/file-uploader.conf /etc/nginx/conf.d/
sudo nginx -t                         # 設定の文法を確かめる
sudo systemctl enable --now nginx
```

`http://<パブリックIP>/` でアップロードし、返ってきたURLでファイルが見えればよい。

日本語のテキストが文字化けした: ブラウザが送る `Content-Type: text/plain` に文字コードが入っていないため。[server.js](app/server.js) で `text/*` に `; charset=utf-8` を付けて保存して直した。

## 学び: IAMで何をしていたか

| もの | 役目 |
|---|---|
| 信頼ポリシー（[ec2-trust-policy.json](iam/ec2-trust-policy.json)） | **誰が**ロールを借りられるか。ここでは「EC2だけ」 |
| 権限ポリシー（[s3-upload-policy.json](iam/s3-upload-policy.json)） | 借りたロールで**何が**できるか。ここでは「このバケットへの PutObject だけ」 |
| インスタンスプロファイル | ロールをEC2に付けるための入れ物。ロールはEC2に直接付けられない |
| セキュリティグループ | どこからどのポートにつなげるか。IAM（権限）とは別の、ネットワークの層 |
| バケットポリシー + Block Public Access | S3の公開の二重ロック。ポリシーで公開と書いても、Block Public Access の該当項目を外さないと効かない（誤って公開する事故を防ぐ） |

IAMのポリシーの評価の細かい決まり（明示的なDenyが優先、など）は、複雑な権限を設計する時に調べればよい。

## 費用

- EC2（`t3.micro`）は、起動している間ずっと課金される（新規アカウントの無料枠なら月750時間まで）。確かめたら消す
- S3は数ファイルなら誤差
- 誰でもアップロードできるので、長く動かすなら予算アラートを設定する

## やらなかったこと

独自ドメインとTLS、アップロードの認証、ファイルの種類の制限。人に使ってもらうなら、Route 53 + ACM でHTTPS化し、トークン認証と拡張子・MIMEタイプの許可リストを足す。

## 後片付け（2026-09-23）

EC2インスタンス・キーペア・セキュリティグループ・IAMロール（インラインポリシー → インスタンスプロファイルから外す → ロール、の順）・インスタンスプロファイル・S3バケット（中身を消してから）を削除した。コードは残しているので、上の手順で作り直せる。

## GCP版

アプリは [gcp/app/server.js](gcp/app/server.js) で保存先を Cloud Storage に差し替えただけ。nginxの設定はAWS版と同じ。

| AWS | GCP | 役目 |
|---|---|---|
| EC2 | Compute Engine（GCE） | 仮想マシン |
| IAMロール + インスタンスプロファイル | サービスアカウント | VMに付ける権限。GCPは1つで済む |
| セキュリティグループ | ファイアウォールルール | ネットワークの到達性 |
| バケットポリシー + Block Public Access | バケットのIAM（`allUsers` に `objectViewer`） | 公開の設定 |
| キーペア（`.pem`）を作って手でSSH | `gcloud compute ssh`（鍵を自動で作って登録） | SSH |

### セットアップ

前提: `gcloud auth login` 済み、プロジェクトを設定済み。

```
BUCKET_NAME=day3-file-uploader-gcp-<接尾辞>
gcloud storage buckets create "gs://$BUCKET_NAME" --location=asia-northeast1 --uniform-bucket-level-access
gcloud storage buckets add-iam-policy-binding "gs://$BUCKET_NAME" \
  --member=allUsers --role=roles/storage.objectViewer

# サービスアカウントに、このバケットへの objectCreator だけを渡す
gcloud iam service-accounts create file-uploader-gce-sa --display-name="day3 file uploader"
SA_EMAIL="file-uploader-gce-sa@$(gcloud config get-value project).iam.gserviceaccount.com"
gcloud storage buckets add-iam-policy-binding "gs://$BUCKET_NAME" \
  --member="serviceAccount:$SA_EMAIL" --role=roles/storage.objectCreator

# ファイアウォール（SSHは自分のIPだけ）
gcloud compute firewall-rules create allow-file-uploader-http \
  --allow=tcp:80 --source-ranges=0.0.0.0/0 --target-tags=file-uploader
gcloud compute firewall-rules create allow-file-uploader-ssh \
  --allow=tcp:22 --source-ranges=<自分のIP>/32 --target-tags=file-uploader

# VM（e2-micro の無料枠は米国の3リージョンだけなので、東京は課金される）
gcloud compute instances create day3-file-uploader-gcp --zone=asia-northeast1-a \
  --machine-type=e2-micro --image-family=debian-12 --image-project=debian-cloud \
  --tags=file-uploader --service-account="$SA_EMAIL" --scopes=cloud-platform

gcloud compute ssh day3-file-uploader-gcp --zone=asia-northeast1-a
sudo apt-get update
curl -fsSL https://deb.nodesource.com/setup_24.x | sudo -E bash -
sudo apt-get install -y nodejs nginx
```

Node.jsは22以上が要る（`@google-cloud/storage` 8系）。確かめた時は20だったが、2026-10に脆弱性の修正でstorageを8系に上げたので、24にした。

```
# 手元から転送
gcloud compute scp --recurse \
  day003/gcp/app/* day003/gcp/nginx/file-uploader.conf day003/gcp/systemd/file-uploader.service \
  day3-file-uploader-gcp:~/file-uploader --zone=asia-northeast1-a
```

VMの中で、AWS版の手順4の後半（`npm install`・`environment`）と手順5を行う。違いは、`file-uploader.service` の `YOUR_USERNAME` を `whoami` の結果に書き換えること（GCEはユーザー名が決まっていない）。

### 学び（AWSとの違い）

1. **GCPのデフォルトのネットワークは、最初からSSHを全世界に開けている**（`default-allow-ssh`。`0.0.0.0/0` に tcp:22）。AWSは何もしなければ何も開いていない。削除して、自分のIPだけのルールにした
2. **ファイアウォールのルールは、許可を足し合わせる**。厳しいルールを足しても、緩いルールが残っていれば、そちらも効く。緩いルールは個別に消す
3. **サービスアカウントは1つで済む**。AWSの「信頼ポリシー・権限ポリシー・インスタンスプロファイル」の3つに当たるものが、「作る → ロールを渡す → VMに指定する」の1本道。やっていることは同じ
4. **VMの中の `gcloud` は、VMのサービスアカウントとして動く**。VMの中で `gcloud compute instances describe` をすると、`objectCreator` しか渡していないので権限エラーになった（手元のMacでは自分のアカウントで動くので通る）。今どの主体で動いているかを意識する
5. **Debianのnginxには、最初から有効なデフォルトサイトがある**。`sites-enabled/default` が `listen 80 default_server` を持っていて、`conf.d/` に置いた設定が使われず「Welcome to nginx!」が出続けた。シンボリックリンクを消して直した。Amazon Linuxにはこの仕組みがない
6. **SSHの鍵の管理は、GCPの方が手間が少ない**（キーペアの作成・ダウンロード・`chmod 400` が要らない）

### 後片付け（2026-09-23）

```
gcloud compute instances delete day3-file-uploader-gcp --zone=asia-northeast1-a --quiet
gcloud compute firewall-rules delete allow-file-uploader-http allow-file-uploader-ssh --quiet
gcloud iam service-accounts delete file-uploader-gce-sa@<プロジェクトID>.iam.gserviceaccount.com --quiet
gcloud storage rm --recursive gs://<バケット名>
```

`default-allow-ssh` は、消したまま戻していない。

## 番外: AWSアカウント全体の棚卸し（2026-09-23）

day3の途中で、アカウント全体も片付けた。

- 全17リージョンで EC2・EBS・Elastic IP・Lambda・RDS・Lightsail・Cloud9・S3 を確かめ、day3以外の残りは0件
- 2023年に作った用途不明のIAMロール2件と、使わなくなった IAM Identity Center の設定を削除し、IAMユーザー1つで作業する形に整理
- AWSが管理するKMSのキー（`aws/lambda` など）は消せない（無料なので問題ない）。サービスリンクロールは標準の機能に要るので残した
- GCPでも、day2の Cloud Functions のデプロイで残ったバケットを削除した（予算超過の対策の関数とそのバケットは残した）
