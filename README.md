# 101projects

2026-09-21〜2026-12-30の期間、筋トレ的にアプリ開発を続けるプロジェクト集。

- 何を作るかは都度対話で決める（自動生成はしない）
- 1つの取り組みごとに `day{n}/` フォルダを作成する
- 各 `day{n}/` は独立したアプリ/実験として進める

## 進め方

1. `dayN/` フォルダを作成
2. そのフォルダでClaude Codeを起動して対話しながら進める
3. 完了・中断に関わらず記録を残す

## Log

| Day | 内容 | ステータス |
|-----|------|-----------|
| day1 | 101projects 進捗トラッカー | 完了 |
| day2 | 天気アプリ（外部API連携） | 完了 |
| day3 | ミニファイルアップローダー（EC2 + nginx + S3） | 完了 |

## day3メモ

ミニファイルアップローダーを**AWS（EC2+S3）とGCP（Compute Engine+Cloud Storage）の両方**に構築し、動作確認・後片付けまで完了。VMにロール/サービスアカウントを紐付けてアクセスキーを使わない設計、IAM/ファイアウォール周りのAWS-GCP比較、文字化け対応など、詳細は [day3/README.md](day3/README.md) 参照。

## day2メモ

OpenWeatherMap APIを叩く天気アプリ。APIキーをブラウザに持たせないよう、GCP Cloud FunctionsとAWS Lambdaの両方でプロキシを実装・比較。詳細は [day2/README.md](day2/README.md) 参照。

## 今後のアイデアメモ

day1の進捗トラッカー（localStorage版）を発展させる案。節目の日にやると良さそう。

- **DB化**: 自前サーバー+APIは大掛かりなので、Supabase/Firebaseなど無料枠のBaaSでサーバーレスにDB化する
- **GitHub連携**: privateリポジトリのスクレイピングは厳しいので、GitHub APIをトークン認証で叩いて連携する
- **Reactへの書き換え**: 素のJS（`renderGrid`で`innerHTML`を毎回作り直し、イベントも貼り直す方式）をReactに置き換え、仮想DOMの恩恵を体感する。DB化やGitHub連携で複雑さが増した後にやると効果を実感しやすい
