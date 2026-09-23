# day3: ミニファイルアップローダー（EC2 + nginx + S3）

ファイルをアップロードするとS3に保存され、公開URLが返ってくる小さなWebアプリ。サーバー（EC2）とミドルウェア（nginx）を自分で管理する感覚を掴むのが目的。

## ステータス

動作確認済み（ブラウザ→nginx→Node.js→S3→公開URLの一連の流れをEC2上で確認）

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
day3/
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

**ローカル側の別ターミナル**（SSH接続していない方）から、`day3/app/`・`day3/nginx/`・`day3/systemd/`の中身をまとめて`~/file-uploader/`直下に**フラットに**転送する（サブフォルダを作らない。以降のコマンドはこの配置を前提にしている）。

```
cd ~/Projects/101projects
ssh -i <キーペア.pem> ec2-user@<EC2のパブリックIP> "mkdir -p ~/file-uploader"
scp -r -i <キーペア.pem> day3/app/* \
  ec2-user@<EC2のパブリックIP>:~/file-uploader/
scp -i <キーペア.pem> day3/nginx/file-uploader.conf day3/systemd/file-uploader.service \
  ec2-user@<EC2のパブリックIP>:~/file-uploader/
```

`day3/app/node_modules`（ローカルで動作確認用に`npm install`した際に生成されたもの）が一緒に転送されても実害はないが、ファイル数が多く（数千ファイル）転送が体感で遅くなる。気になる場合は`rsync --exclude 'node_modules'`を使うか、転送後にEC2側で消してから入れ直す。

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
- リポジトリのコード（`day3/app`、`day3/nginx`、`day3/systemd`、`day3/iam`）はそのまま残しており、本READMEのセットアップ手順で再デプロイすれば再現可能（バケット名・EC2のパブリックIP・キーペアは作り直しになる）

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
