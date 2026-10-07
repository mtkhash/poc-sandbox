# day2: 天気アプリ（外部API連携）

プルダウンで都市を選ぶと、OpenWeatherMap APIから現在の天気を取得して表示するアプリ。

APIキーはブラウザに持たせず、サーバーレス関数で動かすプロキシ経由でOpenWeatherMapを叩く構成。プロキシはGCP Cloud FunctionsとAWS Lambdaの両方を用意しており、比較しながら学べるようにしている（フロントエンドはどちらか一方のURLを`config.js`に設定して使う）。

## 機能

- 日本の主要都市（東京・大阪・名古屋・札幌・福岡・仙台・横浜・京都・広島・那覇）をプルダウンから選んで検索、気温・天気アイコン・説明・体感温度・湿度・風速を表示
- プロキシURL未設定・オフライン・都市が見つからない・APIエラーなど、各種エラー時のメッセージ表示

## 構成

```
ブラウザ（day2フロントエンド）
  → プロキシ（cloud-function/ または lambda-function/）※ここだけがAPIキーを保持
    → OpenWeatherMap
```

フロントエンドはプロキシのURLだけを知っていて、OpenWeatherMapのAPIキーには一切触れない。理由は [day002/app.js](app.js) 実装当時の会話メモ参照：素のフロントエンドだけの構成だとAPIキーがブラウザのJSにそのまま乗ってしまい、DevToolsで誰でも見えてしまうため。

## セットアップ

### 1. OpenWeatherMap APIキーを取得

[OpenWeatherMap](https://openweathermap.org/api) で無料登録し、APIキーを取得する。

### 2. Cloud Functionをデプロイ

前提: GCPアカウント作成・課金設定・[gcloud CLI](https://cloud.google.com/sdk/docs/install)のインストールと `gcloud auth login` / `gcloud config set project <PROJECT_ID>` が完了していること。

```
cd day002/cloud-function
cp env-vars.example.yaml env-vars.yaml
# env-vars.yaml の OPENWEATHER_API_KEY に取得したキーを貼る

gcloud functions deploy weatherProxy \
  --gen2 \
  --runtime=nodejs24 \
  --region=asia-northeast1 \
  --source=. \
  --entry-point=weatherProxy \
  --trigger-http \
  --allow-unauthenticated \
  --env-vars-file=env-vars.yaml \
  --max-instances=5
```

- `--max-instances=5`: 公開URLになるため、悪意ある連打で想定外にコストが膨らまないよう同時実行数を制限（学習用途では十分すぎる余裕がある値）
- デプロイ完了後に表示される `httpsTrigger.url`（例: `https://asia-northeast1-<project-id>.cloudfunctions.net/weatherProxy`）を次の手順で使う

`env-vars.yaml` は `.gitignore` 対象なので、APIキーがリポジトリにコミットされることはない。`env-vars.example.yaml` はキー未設定のテンプレートとしてコミットしてよい。

### 2'. （代わりに）AWS Lambdaをデプロイする場合

前提: AWSアカウント作成・[aws CLI](https://docs.aws.amazon.com/cli/latest/userguide/getting-started-install.html)（Homebrew版推奨: `brew install awscli`）のインストールと認証（`aws login` 推奨。長期アクセスキーを作らずに済む）が完了していること。ルートユーザーではなく、管理者権限を持つIAMユーザーで作業すること。

```
cd day002/lambda-function
cp environment.example.json environment.json
# environment.json の OPENWEATHER_API_KEY に取得したキーを貼る

# 1. Lambda実行ロールを作成（初回のみ）
aws iam create-role \
  --role-name weather-proxy-lambda-role \
  --assume-role-policy-document file://trust-policy.json

aws iam attach-role-policy \
  --role-name weather-proxy-lambda-role \
  --policy-arn arn:aws:iam::aws:policy/service-role/AWSLambdaBasicExecutionRole

# ロール作成の反映を少し待つ（すぐ使うとNoSuchEntityで失敗することがある）
sleep 10

# 2. 関数をzip化してデプロイ
zip function.zip index.js

ROLE_ARN=$(aws iam get-role --role-name weather-proxy-lambda-role --query 'Role.Arn' --output text)

aws lambda create-function \
  --function-name weatherProxy \
  --runtime nodejs24.x \
  --role "$ROLE_ARN" \
  --handler index.handler \
  --zip-file fileb://function.zip \
  --environment file://environment.json \
  --region ap-northeast-1

# 3. 公開URL（Function URL）を作成し、CORSを許可
aws lambda create-function-url-config \
  --function-name weatherProxy \
  --auth-type NONE \
  --cors '{"AllowOrigins":["*"],"AllowMethods":["GET"]}' \
  --region ap-northeast-1

# 4. Function URL経由の匿名呼び出しを許可
# 2025年10月以降、NONE認証の公開アクセスには lambda:InvokeFunctionUrl と
# lambda:InvokeFunction の両方の権限が必要（片方だけだと403 Forbiddenになる）
aws lambda add-permission \
  --function-name weatherProxy \
  --statement-id FunctionURLAllowPublicAccess \
  --action lambda:InvokeFunctionUrl \
  --principal "*" \
  --function-url-auth-type NONE \
  --region ap-northeast-1

aws lambda add-permission \
  --function-name weatherProxy \
  --statement-id FunctionURLInvokeAllowPublicAccess \
  --action lambda:InvokeFunction \
  --principal "*" \
  --invoked-via-function-url \
  --region ap-northeast-1

# 5. 悪意ある連打で想定外にコストが膨らまないよう同時実行数を制限
aws lambda put-function-concurrency \
  --function-name weatherProxy \
  --reserved-concurrent-executions 5 \
  --region ap-northeast-1

# 6. Function URLを確認
aws lambda get-function-url-config --function-name weatherProxy --region ap-northeast-1 --query 'FunctionUrl' --output text
```

最後に表示されるURL（例: `https://<url-id>.lambda-url.ap-northeast-1.on.aws/`）を、次の手順で`config.js`に設定する。

`environment.json` は `.gitignore` 対象なので、APIキーがリポジトリにコミットされることはない。`environment.example.json` はキー未設定のテンプレートとしてコミットしてよい。

### 3. フロントエンドにプロキシURLを設定

```
cd day002
cp config.example.js config.js
# config.js の WEATHER_PROXY_URL に、手順2で発行されたURLを貼る
```

### 4. ローカルサーバーで開く

```
cd day002
python3 -m http.server 8001 --bind 127.0.0.1
# ブラウザで http://localhost:8001/ を開く
```

## コストについて

- **GCP Cloud Functions**: 無料枠は月200万リクエスト・期限なしなので、個人の学習用途（せいぜい月数百〜数千リクエスト）では基本的に無料
- **AWS Lambda**: 無料枠は月100万リクエスト+40万GB秒・期限なしなので、同様にほぼ無料

どちらも公開URLである以上、悪意ある第三者に連打される可能性はゼロではないため、GCPは`--max-instances`、AWSは`put-function-concurrency`での同時実行数制限に加えて、それぞれのクラウド側で少額の予算アラートを設定しておくと安心。

## 技術メモ

- フロントエンド: 依存ライブラリなし（素の HTML/CSS/JS）
- プロキシ（GCP版）: Cloud Functions（Node.js 24, 2nd gen）、CORSはコード側で `Access-Control-Allow-Origin` ヘッダーを設定
- プロキシ（AWS版）: Lambda（Node.js 24.x）+ Function URL、CORSはFunction URLのCORS設定で処理（コード側での明示的なOPTIONSハンドリング不要）
- どちらも依存ライブラリなし（Node組み込みの `fetch` を使用）、APIキーはクラウド側の環境変数にのみ保持
- 使用API: [OpenWeatherMap Current Weather Data](https://openweathermap.org/current)（`units=metric&lang=ja` で摂氏・日本語表示）
- エラーハンドリング: `navigator.onLine` でオフライン判定、HTTPステータス（401/500=サーバー側キー設定不備、404=都市不明、その他=一般エラー）ごとにメッセージを出し分け、`try/catch/finally` で通信失敗時も検索ボタンを再度押せる状態に戻す

## 学び

- **外部APIとの非同期処理**: day1は同一オリジンのJSONを読むだけだったが、day2は外部サーバーへの `fetch` + `async/await` + `try/catch/finally` で、レスポンスのHTTPステータスごとに分岐するエラーハンドリングを実践
- **APIキーはクライアントだけの構成では隠せない**: クエリパラメータかヘッダーかは本質ではなく、フロントエンドのJSはブラウザにそのまま配布されるので、鍵をブラウザ側に置く時点で誰でも見られる。秘密を隠すには「ブラウザに送らないサーバー側コード」（プロキシ/バックエンド）が必須と体感
- **プロキシ/サーバーレス関数（GCP/AWS比較）**: 「代理でAPIを呼ぶだけの最小バックエンド」を両クラウドで実装。GCP Cloud FunctionsはCORSをコード側で書く一方、AWS LambdaはFunction URLのCORS設定に任せられる違いなど、同じ目的でもクラウドごとに設計が異なることを体験。環境変数はサーバー側コードでのみ効果があり、クライアントに配布されるコードに埋め込んでも意味がないことも理解
- **クラウドのID管理の違い**: GCPはプロジェクト単位でシンプルにOwner権限がもらえる一方、AWSはroot/IAMユーザー/IAM Identity Centerと複数の認証方式があり、rootを避けてIAMユーザーで作業する必要性や、`aws login`による一時認証情報（長期アクセスキーを作らない）の使い方を学んだ
- **Lambda Function URLの落とし穴**: 2025年10月以降、`NONE`認証の公開URLには`lambda:InvokeFunctionUrl`に加え`lambda:InvokeFunction`権限も別途必要になっており、片方だけだと403 Forbiddenになる。公式ドキュメントを確認して原因を特定し解決
- **UI設計判断**: 自由入力は選択肢が見えず失敗しやすいので、選択肢が限定できる場面はプルダウンの方がUXが良いと判明。実装後にフィードバックを受けて直すサイクルも経験
- **ターミナル/プロセスの基礎**: フォアグラウンド/バックグラウンドジョブとSIGHUPの関係、`kill`（PID指定）と`pkill`（名前パターン指定）の違い、SIGTERM（お願い）とSIGKILL（強制）の違いを整理

## お片付け（2026-09-22）

動作確認が終わり、GCP/AWSのクラウドリソースはもう使わないため削除済み。

- GCP: `gcloud functions delete weatherProxy --region=asia-northeast1 --gen2` で関数削除（関数一覧0件、URLアクセスで404を確認）
- AWS: Function URL・Lambda関数（`weatherProxy`）・実行用IAMロール（`weather-proxy-lambda-role`）を削除（URLアクセスで403、`get-role`で`NoSuchEntity`を確認）
- リポジトリのコード（`day002/cloud-function/`、`day002/lambda-function/`）はそのまま残しており、`day002/README.md`のデプロイ手順で再デプロイすれば再現可能（URLは新しく発行し直しになる）
