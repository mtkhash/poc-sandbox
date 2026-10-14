# day2: 天気アプリ（外部API連携）

プルダウンで都市を選ぶと、OpenWeatherMap APIから現在の天気を取得して表示するアプリ。APIキーをブラウザに持たせないために、サーバーレス関数のプロキシを挟む。プロキシは GCP Cloud Functions と AWS Lambda の両方で作って比べた（フロントは片方のURLを `config.js` に設定して使う）。

## 機能

- 日本の主要10都市から選び、気温・天気アイコン・説明・体感温度・湿度・風速を表示
- プロキシURL未設定・オフライン・都市が見つからない・APIエラーで、それぞれメッセージを出す

## 構成

```
ブラウザ（フロント） → プロキシ（cloud-function/ か lambda-function/。ここだけがAPIキーを持つ） → OpenWeatherMap
```

フロントだけの構成では、APIキーがブラウザに配られるJSに乗り、DevToolsで誰でも見られるため。

## セットアップ

### 1. OpenWeatherMap のAPIキーを取得

[OpenWeatherMap](https://openweathermap.org/api) で無料登録する。

### 2. Cloud Function をデプロイ

前提: gcloud CLI で `gcloud auth login` と `gcloud config set project <PROJECT_ID>` を済ませておく。

```
cd day002/cloud-function
cp env-vars.example.yaml env-vars.yaml   # OPENWEATHER_API_KEY にキーを貼る（env-vars.yaml は .gitignore 対象）

gcloud functions deploy weatherProxy \
  --gen2 --runtime=nodejs24 --region=asia-northeast1 \
  --source=. --entry-point=weatherProxy \
  --trigger-http --allow-unauthenticated \
  --env-vars-file=env-vars.yaml \
  --max-instances=5   # 公開URLなので、連打で費用が膨らまないよう同時実行数を絞る
```

表示される `httpsTrigger.url` を手順3で使う。

### 2'. （代わりに）AWS Lambda をデプロイ

前提: aws CLI で `aws login`（長期アクセスキーを作らずに済む）。ルートユーザーではなく、管理者権限のIAMユーザーで作業する。

```
cd day002/lambda-function
cp environment.example.json environment.json   # OPENWEATHER_API_KEY にキーを貼る（.gitignore 対象）

# 1. 実行ロール（初回のみ）
aws iam create-role --role-name weather-proxy-lambda-role \
  --assume-role-policy-document file://trust-policy.json
aws iam attach-role-policy --role-name weather-proxy-lambda-role \
  --policy-arn arn:aws:iam::aws:policy/service-role/AWSLambdaBasicExecutionRole
sleep 10   # ロールの反映を待つ（すぐ使うと NoSuchEntity で失敗することがある）

# 2. 関数をデプロイ
zip function.zip index.js
ROLE_ARN=$(aws iam get-role --role-name weather-proxy-lambda-role --query 'Role.Arn' --output text)
aws lambda create-function --function-name weatherProxy --runtime nodejs24.x \
  --role "$ROLE_ARN" --handler index.handler --zip-file fileb://function.zip \
  --environment file://environment.json --region ap-northeast-1

# 3. 公開URL（Function URL）とCORS
aws lambda create-function-url-config --function-name weatherProxy --auth-type NONE \
  --cors '{"AllowOrigins":["*"],"AllowMethods":["GET"]}' --region ap-northeast-1

# 4. 匿名の呼び出しを許可。2025年10月以降、NONE認証の公開URLには
#    InvokeFunctionUrl と InvokeFunction の両方が要る（片方だけだと403）
aws lambda add-permission --function-name weatherProxy \
  --statement-id FunctionURLAllowPublicAccess --action lambda:InvokeFunctionUrl \
  --principal "*" --function-url-auth-type NONE --region ap-northeast-1
aws lambda add-permission --function-name weatherProxy \
  --statement-id FunctionURLInvokeAllowPublicAccess --action lambda:InvokeFunction \
  --principal "*" --invoked-via-function-url --region ap-northeast-1

# 5. 同時実行数を絞る
aws lambda put-function-concurrency --function-name weatherProxy \
  --reserved-concurrent-executions 5 --region ap-northeast-1

# 6. URLを確認
aws lambda get-function-url-config --function-name weatherProxy --region ap-northeast-1 --query 'FunctionUrl' --output text
```

### 3. フロントにプロキシのURLを設定して開く

```
cd day002
cp config.example.js config.js   # WEATHER_PROXY_URL に手順2のURLを貼る
python3 -m http.server 8001 --bind 127.0.0.1
# http://localhost:8001/ を開く
```

## 費用

どちらも無料枠（Cloud Functions は月200万リクエスト、Lambda は月100万リクエスト + 40万GB秒。どちらも期限なし）に収まる。公開URLなので、同時実行数の制限に加えて、少額の予算アラートを設定しておく。

## 技術メモ

- フロント・プロキシとも依存ライブラリなし（Node組み込みの `fetch`）。APIキーはクラウドの環境変数にだけ置く
- CORS: Cloud Functions はコードで `Access-Control-Allow-Origin` を付ける。Lambda は Function URL のCORS設定に任せられる
- API: [Current Weather Data](https://openweathermap.org/current)（`units=metric&lang=ja`）
- エラー処理: `navigator.onLine` でオフラインを判定し、HTTPステータス（401/500 = プロキシのキー設定の不備、404 = 都市が見つからない）で出し分ける。`try/catch/finally` で、失敗しても検索ボタンを押せる状態に戻す

## 学び

- **APIキーはフロントだけでは隠せない**: クエリかヘッダーかは関係なく、ブラウザに配るJSに置いた時点で誰でも見られる。隠すには、ブラウザに送らないサーバー側のコードが要る。環境変数も、サーバー側のコードでしか意味がない
- **外部APIの非同期処理**: `fetch` + `async/await` + `try/catch/finally` で、HTTPステータスごとに分けて扱う
- **同じプロキシでも、クラウドごとに作りが違う**: CORSの置き場所（コードか、Function URLの設定か）など
- **クラウドの認証**: GCPはプロジェクトの権限で単純。AWSは root・IAMユーザー・IAM Identity Center があり、root を避ける、`aws login` で一時的な認証情報を使う
- **Lambda Function URL の403**: 上の手順4の2つの権限。公式ドキュメントで原因を特定した
- **UI**: 選択肢が決まっているなら、自由入力よりプルダウンの方が失敗しにくい
- **プロセスの基礎**: フォアグラウンド/バックグラウンドのジョブと SIGHUP、`kill`（PID）と `pkill`（名前）、SIGTERM（終了のお願い）と SIGKILL（強制）

## 後片付け（2026-09-22）

- GCP: `gcloud functions delete weatherProxy --region=asia-northeast1 --gen2`（URLは404になった）
- AWS: Function URL・Lambda関数・実行ロールを削除（URLは403、`get-role` は `NoSuchEntity`）
- コードは残しているので、上の手順で再デプロイできる（URLは新しくなる）
