# day2: 天気アプリ（外部API連携）

プルダウンで都市を選ぶと、OpenWeatherMap APIから現在の天気を取得して表示するアプリ。

## 機能

- 日本の主要都市（東京・大阪・名古屋・札幌・福岡・仙台・横浜・京都・広島・那覇）をプルダウンから選んで検索、気温・天気アイコン・説明・体感温度・湿度・風速を表示
- APIキー未設定・オフライン・都市が見つからない・APIエラーなど、各種エラー時のメッセージ表示

## セットアップ

1. [OpenWeatherMap](https://openweathermap.org/api) で無料登録し、APIキーを取得する
2. `config.example.js` を `config.js` にコピーし、取得したAPIキーを貼り付ける
   ```
   cp config.example.js config.js
   ```
3. ローカルサーバーで開く（`file://` だと動作しないブラウザがあるため）
   ```
   cd day2
   python3 -m http.server 8001 --bind 127.0.0.1
   # ブラウザで http://localhost:8001/ を開く
   ```

`config.js` は `.gitignore` 対象なので、APIキーがリポジトリにコミットされることはない。`config.example.js` の方はキー未設定のテンプレートとしてコミットしてよい。

## 技術メモ

- 依存ライブラリなし（素の HTML/CSS/JS）
- 使用API: [OpenWeatherMap Current Weather Data](https://openweathermap.org/current)（`units=metric&lang=ja` で摂氏・日本語表示）
- エラーハンドリング: `navigator.onLine` でオフライン判定、HTTPステータス（401=キー不正、404=都市不明、その他=一般エラー）ごとにメッセージを出し分け、`try/catch/finally` で通信失敗時も検索ボタンを再度押せる状態に戻す
