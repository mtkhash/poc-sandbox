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

## day2メモ

- OpenWeatherMap APIを叩いて、都市選択→現在の天気を表示するアプリ
- 当初はブラウザから直接OpenWeatherMapを呼び、APIキーは `config.js`（.gitignore対象）に分離していたが、フロントエンドだけの構成だとAPIキーがブラウザのJSにそのまま乗りDevToolsで誰でも見えることに気づき、プロキシ（サーバーレス関数）を挟む構成に変更
- プロキシはGCP Cloud Functions（`day2/cloud-function/`）とAWS Lambda（`day2/lambda-function/`）の両方を実装し、比較しながら学習。どちらもAPIキーはクラウド側の環境変数のみに置き、ブラウザは知らない
- エラーハンドリング: オフライン判定、サーバー側キー不備(401/500)、都市不明(404)、その他エラーをそれぞれメッセージ表示
- 自由入力の都市名だと有効な値が分かりづらかったため、途中でプルダウン選択（日本の主要10都市）に変更。UXの手戻りも実体験できた
- GCP/AWSともに無料枠が個人の学習用途では十分すぎる規模（GCP: 月200万リクエスト、AWS: 月100万リクエスト+40万GB秒、いずれも期限なし）。ただし公開URLなので同時実行数を制限（GCP: `--max-instances`、AWS: `put-function-concurrency`）

### 学び

- **外部APIとの非同期処理**: day1は同一オリジンのJSONを読むだけだったが、day2は外部サーバーへの `fetch` + `async/await` + `try/catch/finally` で、レスポンスのHTTPステータスごとに分岐するエラーハンドリングを実践
- **APIキーはクライアントだけの構成では隠せない**: クエリパラメータかヘッダーかは本質ではなく、フロントエンドのJSはブラウザにそのまま配布されるので、鍵をブラウザ側に置く時点で誰でも見られる。秘密を隠すには「ブラウザに送らないサーバー側コード」（プロキシ/バックエンド）が必須と体感
- **プロキシ/サーバーレス関数（GCP/AWS比較）**: 「代理でAPIを呼ぶだけの最小バックエンド」を両クラウドで実装。GCP Cloud FunctionsはCORSをコード側で書く一方、AWS LambdaはFunction URLのCORS設定に任せられる違いなど、同じ目的でもクラウドごとに設計が異なることを体験。環境変数はサーバー側コードでのみ効果があり、クライアントに配布されるコードに埋め込んでも意味がないことも理解
- **クラウドのID管理の違い**: GCPはプロジェクト単位でシンプルにOwner権限がもらえる一方、AWSはroot/IAMユーザー/IAM Identity Centerと複数の認証方式があり、rootを避けてIAMユーザーで作業する必要性や、`aws login`による一時認証情報（長期アクセスキーを作らない）の使い方を学んだ
- **Lambda Function URLの落とし穴**: 2025年10月以降、`NONE`認証の公開URLには`lambda:InvokeFunctionUrl`に加え`lambda:InvokeFunction`権限も別途必要になっており、片方だけだと403 Forbiddenになる。公式ドキュメントを確認して原因を特定し解決
- **UI設計判断**: 自由入力は選択肢が見えず失敗しやすいので、選択肢が限定できる場面はプルダウンの方がUXが良いと判明。実装後にフィードバックを受けて直すサイクルも経験
- **ターミナル/プロセスの基礎**: フォアグラウンド/バックグラウンドジョブとSIGHUPの関係、`kill`（PID指定）と`pkill`（名前パターン指定）の違い、SIGTERM（お願い）とSIGKILL（強制）の違いを整理

### お片付け（2026-09-22）

動作確認が終わり、GCP/AWSのクラウドリソースはもう使わないため削除済み。

- GCP: `gcloud functions delete weatherProxy --region=asia-northeast1 --gen2` で関数削除（関数一覧0件、URLアクセスで404を確認）
- AWS: Function URL・Lambda関数（`weatherProxy`）・実行用IAMロール（`weather-proxy-lambda-role`）を削除（URLアクセスで403、`get-role`で`NoSuchEntity`を確認）
- リポジトリのコード（`day2/cloud-function/`、`day2/lambda-function/`）はそのまま残しており、`day2/README.md`のデプロイ手順で再デプロイすれば再現可能（URLは新しく発行し直しになる）

## 今後のアイデアメモ

day1の進捗トラッカー（localStorage版）を発展させる案。節目の日にやると良さそう。

- **DB化**: 自前サーバー+APIは大掛かりなので、Supabase/Firebaseなど無料枠のBaaSでサーバーレスにDB化する
- **GitHub連携**: privateリポジトリのスクレイピングは厳しいので、GitHub APIをトークン認証で叩いて連携する
- **Reactへの書き換え**: 素のJS（`renderGrid`で`innerHTML`を毎回作り直し、イベントも貼り直す方式）をReactに置き換え、仮想DOMの恩恵を体感する。DB化やGitHub連携で複雑さが増した後にやると効果を実感しやすい
