# day2: 天気アプリ（外部API連携）

プルダウンで都市を選ぶと、OpenWeatherMap APIから現在の天気を取得して表示するアプリ。

APIキーはブラウザに持たせず、GCP Cloud Functionsで動かすプロキシ経由でOpenWeatherMapを叩く構成。

## 機能

- 日本の主要都市（東京・大阪・名古屋・札幌・福岡・仙台・横浜・京都・広島・那覇）をプルダウンから選んで検索、気温・天気アイコン・説明・体感温度・湿度・風速を表示
- プロキシURL未設定・オフライン・都市が見つからない・APIエラーなど、各種エラー時のメッセージ表示

## 構成

```
ブラウザ（day2フロントエンド）
  → Cloud Function（cloud-function/）※ここだけがAPIキーを保持
    → OpenWeatherMap
```

フロントエンドはCloud FunctionのURLだけを知っていて、OpenWeatherMapのAPIキーには一切触れない。理由は [day2/app.js](app.js) 実装当時の会話メモ参照：素のフロントエンドだけの構成だとAPIキーがブラウザのJSにそのまま乗ってしまい、DevToolsで誰でも見えてしまうため。

## セットアップ

### 1. OpenWeatherMap APIキーを取得

[OpenWeatherMap](https://openweathermap.org/api) で無料登録し、APIキーを取得する。

### 2. Cloud Functionをデプロイ

前提: GCPアカウント作成・課金設定・[gcloud CLI](https://cloud.google.com/sdk/docs/install)のインストールと `gcloud auth login` / `gcloud config set project <PROJECT_ID>` が完了していること。

```
cd day2/cloud-function
cp env-vars.example.yaml env-vars.yaml
# env-vars.yaml の OPENWEATHER_API_KEY に取得したキーを貼る

gcloud functions deploy weatherProxy \
  --gen2 \
  --runtime=nodejs20 \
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

### 3. フロントエンドにプロキシURLを設定

```
cd day2
cp config.example.js config.js
# config.js の WEATHER_PROXY_URL に、手順2で発行されたURLを貼る
```

### 4. ローカルサーバーで開く

```
cd day2
python3 -m http.server 8001 --bind 127.0.0.1
# ブラウザで http://localhost:8001/ を開く
```

## コストについて

Cloud Functionsの無料枠は月200万リクエスト・期限なしなので、個人の学習用途（せいぜい月数百〜数千リクエスト）では基本的に無料。ただし公開URLである以上、悪意ある第三者に連打される可能性はゼロではないため、`--max-instances` での同時実行数制限に加えて、GCP側で少額の予算アラートを設定しておくと安心。

## 技術メモ

- フロントエンド: 依存ライブラリなし（素の HTML/CSS/JS）
- プロキシ: GCP Cloud Functions（Node.js, 2nd gen）、依存ライブラリなし（Node 20の組み込み `fetch` を使用）
- 使用API: [OpenWeatherMap Current Weather Data](https://openweathermap.org/current)（`units=metric&lang=ja` で摂氏・日本語表示）
- エラーハンドリング: `navigator.onLine` でオフライン判定、HTTPステータス（401/500=サーバー側キー設定不備、404=都市不明、その他=一般エラー）ごとにメッセージを出し分け、`try/catch/finally` で通信失敗時も検索ボタンを再度押せる状態に戻す
