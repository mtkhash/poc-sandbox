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
| day4 | QRコード生成API（Docker基礎） | 完了 |

## day4メモ

QRコード生成API（Express）を**Dockerでコンテナ化**。Dockerfile・レイヤーキャッシュ・ポート公開（`-p`と`-e PORT`の関係）・環境変数の上書きを体験し、PID 1でCtrl+C/`docker stop`が効かない問題を終了処理（graceful shutdown）で解決（`docker stop` 10.2秒→0.2秒）。イメージサイズ173MB（day5のGo版と比較予定）。詳細は [day4/README.md](day4/README.md) 参照。

## day3メモ

ミニファイルアップローダーを**AWS（EC2+S3）とGCP（Compute Engine+Cloud Storage）の両方**に構築し、動作確認・後片付けまで完了。VMにロール/サービスアカウントを紐付けてアクセスキーを使わない設計、IAM/ファイアウォール周りのAWS-GCP比較、文字化け対応など、詳細は [day3/README.md](day3/README.md) 参照。

## day2メモ

OpenWeatherMap APIを叩く天気アプリ。APIキーをブラウザに持たせないよう、GCP Cloud FunctionsとAWS Lambdaの両方でプロキシを実装・比較。詳細は [day2/README.md](day2/README.md) 参照。

## 今後のロードマップ（day4〜day9予定）

day3までのアプリ単体の学習から、コンテナ・CI/CD・IaCといったインフラ寄りの技術に軸足を移す。day4で作るQRコード生成アプリを土台に、同じ成果物を一本のパイプラインで育てていく（day数が増えるほど「以前手動でやったことをコード化する」対比学習ができる設計）。

| Day | テーマ | 内容 |
|---|---|---|
| day4 | Docker / Linuxコンテナ基礎 | QRコード生成API（Node.js）をコンテナ化 |
| day5 | Go言語 | day4のアプリをGoで書き直し、マルチステージビルドでイメージサイズをNode.js版と比較 |
| day6 | GitHub Actions | day5のGo版アプリにCI（lint/test/build、レジストリへのpush）を構築 |
| day7 | Fargate | day6でビルドしたイメージをECS Fargateにデプロイ（day3のEC2手動運用との対比） |
| day8 | Terraform | day7のFargate環境をコード化し、`terraform apply`で再現できるようにする（手動構築 vs IaCの対比） |
| day9 | React | QRアプリ（またはday1のトラッカー）のフロントエンドをReactで構築 |

具体的な内容は各dayの着手時に対話で詰める。ここは大枠の予定であり、進めながら変更してよい。

## 今後のアイデアメモ

day9以降、上記のパイプラインが一段落した後に、また別の技術を試す時の題材として温存しているアプリ案。

- **URL短縮サービス**: 長いURLを渡すと短いコードを発行し、アクセスするとリダイレクトする。これまでのプロジェクトで未経験の「永続化（DB/KVストア）」を扱う題材として良さそう
- **簡易メモ/掲示板API**: CRUD（作成・一覧・削除）の練習になる汎用的な構成。どのフレームワーク学習にも使い回しやすい

day1の進捗トラッカー（localStorage版）を発展させる案。節目の日にやると良さそう。

- **DB化**: 自前サーバー+APIは大掛かりなので、Supabase/Firebaseなど無料枠のBaaSでサーバーレスにDB化する
- **GitHub連携**: privateリポジトリのスクレイピングは厳しいので、GitHub APIをトークン認証で叩いて連携する
- **Reactへの書き換え**: 素のJS（`renderGrid`で`innerHTML`を毎回作り直し、イベントも貼り直す方式）をReactに置き換え、仮想DOMの恩恵を体感する。DB化やGitHub連携で複雑さが増した後にやると効果を実感しやすい

公開サイトができた後に試したい計測系の案。

- **Google Analytics（GA4）導入**: 計測タグ（gtag.js）を埋め込み、ページビューやカスタムイベント（例: QR生成ボタンのクリック、短縮URLのアクセス）を計測してみる。実際にアクセスがある公開URLが必要なので、day9のReactフロントを公開した後や、URL短縮サービスを作る時に組み合わせると良さそう。SPAでのページ遷移計測やCookie同意まわりも合わせて学べる
