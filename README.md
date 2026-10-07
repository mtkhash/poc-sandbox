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
| day4 | QRコード生成API（Docker基礎 + Go版 + GitHub Actions） | 完了 |
| day5 | コンテナのクラウド実行（ECS Fargate / Cloud Run）+ Terraform | 完了 |
| day6 | URL短縮サービス（React + Go API + PostgreSQL / Docker Compose） | 完了 |
| day7 | セキュリティ・依存関係の管理 + day6のCI（govulncheck / Trivy / Dependabot / Actionsのハードニング） | 完了 |
| day8 | E2Eテスト（Playwright + CI） | 完了 |
| day9 | Linuxのログの基礎（journald・/var/log・logrotate → コンテナ → day6の構造化ログ） | 完了 |
| day10 | OpenTelemetry + LGTMスタック（day6のトレース・ログ・メトリクス、ダッシュボードとアラート） | 完了（Collectorは別日） |

## day10メモ

day6に**OpenTelemetryを入れ、トレース・ログ・メトリクスを手元のLGTMスタック（`grafana/otel-lgtm`）で見た**。本体の `compose.yaml` は変えず、`compose.otel.yaml` を重ねる方式にして、CIはLGTMなしのまま動かした。1リクエストが web（nginx）→ api → DB の1本のトレースになり、ログにtrace_idを付けてTempoとLokiを行き来できるようにし、RED（件数・エラーの割合・時間）のダッシュボードと5xxの割合のアラートを作った。途中、ミドルウェアのせいでspan名が `GET` だけになる、nginxは送り先を書かないと起動しない、Hostヘッダーがメトリクスのラベルになっていて外から時系列を増やせる（カーディナリティ爆発）、といった落とし穴があった。day9と同じ3通りに壊して調べると、DBが固まった時に**どこで5秒待ったか（接続の取得）**までトレースで分かった一方、api停止時の502の原因はやはりnginxのエラーログにしかなかった。さらに、**apiが自分で送るメトリクスで作ったアラートは、api自体が落ちると何も届かず鳴らなかった**ので、nginxのトレースから作るspan-metricsで見張るルールを足した。`jq` より画面の方がずっと調べやすいが、依存は1つ → 12個、LGTMは約850MiBと、コストも小さくない。詳細は [day10/README.md](day10/README.md) 参照。

## day9メモ

監視ツールを入れる前に、**ログが元々どこにどう出ているか**を押さえた。systemd入りのUbuntuコンテナで `journalctl`・`/var/log`・logrotateを触ると、`-u` で0件なのにエラーがある（すぐ終了したプロセスはサービス名が付かない）、stderrに書いても `PRIORITY=6`（info）でstdoutとの区別も消える、`rm` したログはプロセスが開いている間ディスクを解放しない、といった落とし穴が見えた。logrotateは、Dockerのイメージの `policy-rc.d` のせいで `postrotate` が終了コード0のまま拒否され、出力も捨てられていたので**静かに壊れ**、`notifempty` との組み合わせで自然には直らなかった。コンテナでは、nginxの `access.log` が `/dev/stdout` へのリンクで、`docker logs` の実体はローテーションしないjson-fileだった（Composeに `max-size` を追加）。day6は、`slog.SetDefault` だけだと既存のエラーがすべてINFOになるので、1リクエスト1行のログと `slog.ErrorContext` に置き換え、nginxのJSONアクセスログと**リクエストIDでweb → apiをつないだ**。DBの停止・固まり・apiの停止を起こして `jq` で追うと、1つのIDでnginxの5秒とapiの `context deadline exceeded` が並んだ。途中、自分でも `docker compose start api >/dev/null 2>&1` で起動の失敗（DBが `unhealthy`）を見逃し、「出力を捨てると失敗も捨てる」を二度体験した。詳細は [day9/README.md](day9/README.md) 参照。

## day8メモ

day6のURL短縮サービスに、**Playwrightでブラウザからフロント → nginx → API → DB まで通しで確かめるE2Eテスト**を書き、CIに組み込んだ。最初の実行で、待たずに値を読んだせいで前のテストの行のボタンを押す失敗が出て、並列にすると「先頭の行 = 自分の行」という前提が崩れて5本が落ちた（テストごとに一意なデータを使って解決）。APIの応答をわざと遅らせると、固定時間の待ちは半分失敗し、自動で再試行するアサーションは全部通った。リトライはflakyを緑にして隠すので、CIではリトライせず、失敗時のトレースで原因を追う方針にした（トレースだけで「確認した時点でリクエストがまだ送られていなかった」まで分かった）。CIは失敗時の注釈・Composeのログ・レポートのartifactまで、わざと壊して確認。flakyの原因はすべてテストの書き方で、細かい条件はユニット/結合で網羅し、E2Eはつなぎ目を主要な流れだけで確かめる、という分担を実感した。詳細は [day8/README.md](day8/README.md) 参照。

## day7メモ

まだCIのなかったday6に、PostgreSQLを `services` で起動するCIを作り、その上に**脆弱性の検知を重ねた**。`govulncheck` はpgx経由の間接依存 `x/text` の脆弱性を呼び出し経路つきで検出し、Trivyは `npm audit` には見えないベースイメージ同梱のnpm CLIやnginxのlibexpatを検出した。Dependabotを有効にすると、`npm audit` が「0件」と言っていたmulterに脆弱性が22件あった（`1.4.5-lts.2` がsemverのプレリリース扱いで範囲判定から漏れる見逃し）。初回のPR 7本は、CIの結果・手元での前後比較・EOL（Node 25）などを根拠に1本ずつマージ/クローズし、親の固定で直せないuuidのアラートは脆弱な関数が呼ばれていないことを確認して却下した。仕上げに、2026-03のtrivy-actionのタグ書き換え事件を踏まえてActionsをコミットSHAで固定し、zizmorでワークフロー自体も検査（未固定16件 → 0件）。「0件」は道具の見ている範囲での話にすぎず、範囲の違う道具を重ねることと、Dependabotの価値はCIで決まることを実感した。詳細は [day7/README.md](day7/README.md) 参照。

## day6メモ

アイデアメモに温存していた**URL短縮サービス**を、React（Vite + TypeScript）+ Go API + PostgreSQLで作り、**Docker Composeで3コンテナ（web / api / db）を一括起動**。これまで未経験だった永続化（DB・ボリューム）とReactを扱った。Go APIは保存先をインターフェースで抽象化し、メモリ版 → PostgreSQL版へ差し替え（同じテストを両方に流す）。開発中はViteのプロキシ、本番相当はnginxで同じ転送ルールにして、CORSなしで「フロントと同じオリジンの短縮URL」を実現。壊す実験では、nginxがapiのIPを起動時に固定して作り直し後に `502` になる問題（DockerのDNSで都度解決して修正）と、DBが固まるとAPIが待ち続ける問題（リクエストに5秒の期限を付けて修正）を見つけた。分量はday5並みだったが、手元で完結しフィードバックが速いぶん認知負荷はずっと低かった。詳細は [day6/README.md](day6/README.md) 参照。

## day5メモ

day4のGo版QRコードAPIを**GCP Cloud Run と AWS ECS Fargate（arm64）の両方**にデプロイ。まず手動（CLI）で構築・確認・削除し、同じ環境をTerraformでコード化して `apply` → 変更 → `destroy` まで実施。Cloud Runはコマンド4つ、Fargateは11ステップ（VPC・セキュリティグループ・ALB・ECS）という差から、各クラウドが「どこまで管理してくれるか」を比較。Terraform化では、ツールごとにデフォルト値が違う落とし穴（Cloud Runの `cpu_idle`、セキュリティグループの送信ルール）に遭遇。セキュリティグループをわざと壊して `504` とECSの自己修復の空回りも観察した。詳細は [day5/README.md](day5/README.md) 参照。

## day4メモ

QRコード生成API（Express）を**Dockerでコンテナ化**。Dockerfile・レイヤーキャッシュ・ポート公開（`-p`と`-e PORT`の関係）・環境変数の上書きを体験し、PID 1でCtrl+C/`docker stop`が効かない問題を終了処理（graceful shutdown）で解決（`docker stop` 10.2秒→0.2秒）。続けて同じアプリをGoで書き直し、マルチステージビルドでイメージサイズを比較（Node.js版173MB → Go版はscratchで6.55MB、Node.js版と同じAlpineにそろえても15.2MB）。さらにGo版に**GitHub ActionsのCI**（lint/test → amd64/arm64のマルチアーキテクチャビルド → GHCRへpush）を構築し、ブランチ→PR→マージの流れも体験。詳細は [day4/README.md](day4/README.md) 参照。

## day3メモ

ミニファイルアップローダーを**AWS（EC2+S3）とGCP（Compute Engine+Cloud Storage）の両方**に構築し、動作確認・後片付けまで完了。VMにロール/サービスアカウントを紐付けてアクセスキーを使わない設計、IAM/ファイアウォール周りのAWS-GCP比較、文字化け対応など、詳細は [day3/README.md](day3/README.md) 参照。

## day2メモ

OpenWeatherMap APIを叩く天気アプリ。APIキーをブラウザに持たせないよう、GCP Cloud FunctionsとAWS Lambdaの両方でプロキシを実装・比較。詳細は [day2/README.md](day2/README.md) 参照。

## 今後のロードマップ（day4〜day7予定）

day3までのアプリ単体の学習から、コンテナ・CI/CD・IaCといったインフラ寄りの技術に軸足を移す。day4で作るQRコード生成アプリを土台に、同じ成果物を一本のパイプラインで育てていく（day数が増えるほど「以前手動でやったことをコード化する」対比学習ができる設計）。

| Day | テーマ | 内容 |
|---|---|---|
| day4 | Docker / Linuxコンテナ基礎 + Go言語 + GitHub Actions | QRコード生成API（Node.js）をコンテナ化し、同日中にGoで書き直してマルチステージビルドでイメージサイズを比較。さらにGo版にCI（lint/test/build、GHCRへのpush）を構築 |
| day5 | コンテナのクラウド実行 + Terraform | day4のGo版イメージを各クラウドのレジストリ（AWS ECR / GCP Artifact Registry）にpushし、AWS ECS Fargate と GCP Cloud Run にデプロイ（day3のEC2/GCE手動運用との対比）。まず手動（コンソール/CLI）で構築・確認・削除してから、同じ環境をTerraformでコード化し`terraform apply`で再現する（最初からTerraformは使わない）。詳細は [day5/README.md](day5/README.md) |
| day6 | React（+ Docker Compose候補） | QRアプリ（またはday1のトラッカー）のフロントエンドをReactで構築。フロント+APIをDocker Composeでまとめて起動する案も → 実際は新規にURL短縮サービスを作り、React + Go API + PostgreSQLをComposeで起動 |
| day7 | セキュリティ・依存関係の管理 + day6のCI | 下の「今後のアイデアメモ」のセキュリティ系の案（Dependabot、Trivyによるイメージスキャン、`govulncheck` / `npm audit`、Actionsのハードニングなど）から着手時に範囲を決める。day6のCI（PostgreSQLをservicesで起動して `go test`、`npm run lint` / `build`）もあわせて作る → 1〜5（CI・`govulncheck` / `npm audit`・Trivy・Dependabot・Actionsのハードニング）を実施。SBOM・棚卸しは次回以降 |

当初day5に予定していたGo言語、day6に予定していたGitHub Actionsをday4で前倒し実施したため、day5以降は2日分前倒しにし、さらにFargateとTerraformを同じday5にまとめた（2026-09-24）。day7は、day6でnpm・pgxの依存が増え、CIとデプロイの流れもそろったので、セキュリティ系の案を実施することにした（2026-09-26）。具体的な内容は各dayの着手時に対話で詰める。ここは大枠の予定であり、進めながら変更してよい。

## 今後のアイデアメモ

day6以降、上記のパイプラインが一段落した後に、また別の技術を試す時の題材として温存しているアプリ案。

- ~~**URL短縮サービス**: 長いURLを渡すと短いコードを発行し、アクセスするとリダイレクトする。これまでのプロジェクトで未経験の「永続化（DB/KVストア）」を扱う題材として良さそう~~ → day6で実施
- **簡易メモ/掲示板API**: CRUD（作成・一覧・削除）の練習になる汎用的な構成。どのフレームワーク学習にも使い回しやすい

day1の進捗トラッカー（localStorage版）を発展させる案。節目の日にやると良さそう。

- **DB化**: 自前サーバー+APIは大掛かりなので、Supabase/Firebaseなど無料枠のBaaSでサーバーレスにDB化する
- **GitHub連携**: privateリポジトリのスクレイピングは厳しいので、GitHub APIをトークン認証で叩いて連携する
- **Reactへの書き換え**: 素のJS（`renderGrid`で`innerHTML`を毎回作り直し、イベントも貼り直す方式）をReactに置き換え、仮想DOMの恩恵を体感する。DB化やGitHub連携で複雑さが増した後にやると効果を実感しやすい

複数コンテナを扱う時に試したい案。

- ~~**Docker Compose**: 複数のコンテナ（例: API + DB、フロント + API、nginx + API）を1つの`compose.yaml`で定義し、`docker compose up`でまとめて起動する。day4まではコンテナ1つだけなので出番がなかった。day6のReact（フロント+API）か、URL短縮サービス（API + PostgreSQL/Redis）で使うのが自然~~ → day6で実施（web + api + PostgreSQL）
- **Kubernetes（保留）**: day6の3コンテナをkindで手元のKubernetesに載せ替え、Composeと比較する案。ただし個人〜中規模のアプリならCloud Run / ECS Fargateで十分で、Kubernetesが必要になる規模（多数のサービスを複数チームで運用）のアプリを作る予定は当面ない。主要な考え方（宣言した状態への収束、ヘルスチェックと自己修復、サービス名での名前解決）はECS・Terraform・Composeで体験済み。仕事で既存のクラスターを触る必要が出た時などに再検討する。入口としては、Cloud Runの定義（`gcloud run services describe <サービス名> --format yaml`）がKubernetes（Knative）の形式になっているのを眺めるのが手軽（2026-09-26）

セキュリティ・依存関係の管理にまとめて時間を取ってやりたい案。day4でCI、day5でデプロイの流れができた後（パイプラインに組み込める状態）にやると効果を実感しやすい。

- ~~**Dependabot（バージョン更新）**: `.github/dependabot.yml` で、GitHub Actions（`actions/checkout@v7`など）、Goモジュール（`day4/app-go`）、npm（`day3/app`・`day4/app`）、Dockerfileのベースイメージ（`node:24-alpine`・`golang:1.27-alpine`・`alpine:3.24`）の更新PRを自動で作らせる。PRにCIが走るので、更新しても壊れないかを確認してからマージする流れも体験できる~~ → day7で実施
- ~~**Dependabotアラート / セキュリティアップデート**: 既知の脆弱性がある依存を検知してアラート・修正PRを出す仕組み。バージョン更新との違いを整理する~~ → day7で実施
- ~~**コンテナイメージの脆弱性スキャン**: Docker Scout（`docker build`の出力で案内されていた`docker scout quickview`）やTrivyをCIに組み込み、脆弱性があればCIを失敗させる。Node.js版（Alpine+Node.js）とGo版（scratch）で検出数を比較すると、day4のイメージサイズ比較と同じく「中身が少ないほど攻撃対象も少ない」ことを数字で確認できる~~ → day7で実施
- ~~**言語ごとの脆弱性チェック**: Goは`govulncheck`（実際に呼んでいるコードに脆弱性があるかまで判定する）、npmは`npm audit`~~ → day7で実施
- ~~**Actionsのハードニング**: Actionsをタグ（`@v7`）ではなくコミットSHAで固定する（タグの付け替えによるサプライチェーン攻撃対策。Dependabotで更新を追従できる）、`permissions`を最小にする（day4のワークフローではジョブごとに設定済み）、`runs-on`のバージョン固定（`ubuntu-latest`はUbuntu 26へ移行予定と予告が出ていた）~~ → day7で実施
- **SBOM / provenance（来歴証明）**: `docker/build-push-action`の`sbom`・`provenance`オプションで、イメージに「何が入っているか」「どこでどうビルドされたか」を添付する
- **GitHubのセキュリティ機能**: secret scanning（トークン等のコミット検知）、CodeQL（コードの静的解析）。privateリポジトリでは有料プランが必要な機能があるので利用条件を確認してから
- **依存の棚卸し**: 更新が止まっているライブラリ（例: QR生成の`skip2/go-qrcode`は2020年から更新なし）の見直し、GHCRに溜まる古いイメージの削除（保持ルール）、手元の認証情報の整理（`docker login ghcr.io`に使ったgh CLIトークンや、追加した`read:packages`スコープ）

公開サイトができた後に試したい計測・監視系の案。組み込み（SDK・エージェント・構築）まで毎回やらなくても、各ツールのGUI（Grafana / Kibana / Sentry / CloudWatch / Cloud Loggingなど）でログを検索・絞り込み、ダッシュボードやアラートを作る「使い方」だけを1日で触ってみるのも十分学習になる。デモ環境やサンプルデータ（`grafana/otel-lgtm`・Kibanaのサンプルデータ・Sentryのデモプロジェクト・各クラウドに既にあるday2〜day5のログ）を使えば準備も軽い。

- **Google Analytics（GA4）導入**: 計測タグ（gtag.js）を埋め込み、ページビューやカスタムイベント（例: QR生成ボタンのクリック、短縮URLのアクセス）を計測してみる。実際にアクセスがある公開URLが必要なので、day6のReactフロントを公開した後や、URL短縮サービスを作る時に組み合わせると良さそう。SPAでのページ遷移計測やCookie同意まわりも合わせて学べる
- **Sentry導入（エラー監視）**: フロント（React）とAPI（Go/Node.js）にSentry SDKを組み込み、本番で起きた例外をスタックトレース・発生環境・直前の操作（breadcrumbs）付きで収集・通知させる。GAが「ユーザーが何をしたか」の計測なのに対し、Sentryは「何が壊れたか」の検知という役割の違いを整理する。ソースマップのアップロード（ビルド後のminifyされたJSを元のコードに対応付ける）をGitHub Actionsに組み込む、リリース（コミット）ごとのエラー追跡、パフォーマンス監視（トレース）も合わせて試す。無料枠（Developerプラン）で足りるかも確認。day5でクラウドにデプロイした後、day6のReactフロントと組み合わせると良さそう
- ~~**OpenTelemetry + LGTMスタック（オブザーバビリティ）**: アプリにOpenTelemetry（OTel）のSDKを組み込み、ログ・メトリクス・トレースをベンダー非依存の形式で出力する。受け側はGrafanaのLGTMスタック（Loki=ログ、Grafana=可視化、Tempo=トレース、Mimir/Prometheus=メトリクス）で、`grafana/otel-lgtm`イメージを使えばDocker Compose一発で手元に立てられる。フロント→API→DBのように複数サービスをまたぐリクエストを1本のトレースで追えることを体験し、ログにtrace IDを載せてトレースからログへ飛ぶ流れも試す。OTel Collectorを間に挟めば、アプリ側のコードを変えずに送り先（LGTM・Elastic・Sentry・各クラウドの監視サービスなど）を差し替えられる点も確認する~~ → day10で実施（トレース・ログ・メトリクス・アラート。OTel Collectorは別日）
- **Elastic Stack（比較対象）**: Elasticsearch + Kibana（+ Elastic APM / OTel経由の取り込み）で同じデータを可視化し、LGTMと比較する。Elasticは全文検索インデックスでログを自由に検索・集計できるのが強みでリソースを多く使い、Lokiはラベルだけをインデックスして軽く安くする設計、という思想の違いを整理する。ElasticsearchはメモリをGB単位で使うので、手元のマシンで動くか・無料で使える範囲（ライセンス）も確認してから
- **監視ツールの比較・整理**: Sentry（エラー監視・SaaS）、LGTM（OSSでセルフホスト、Grafana Cloudの無料枠もあり）、Elastic、クラウド標準（AWS CloudWatch / X-Ray、GCP Cloud Logging / Cloud Trace）の役割の重なりと違いを表にまとめる。day5でFargate / Cloud Runにデプロイしたアプリのログ・メトリクスがクラウド標準の監視にどう出ているかを最初に見ておくと、「何が足りないから入れるのか」を比較しやすい。いきなり全部を入れず、OTelで計測を1回書いて送り先を切り替えながら比べるのが効率的
- ~~**Linuxのログの基礎**: 監視ツールに送る前の「ログが元々どこにどう出ているか」を押さえる。`/var/log`配下（`syslog`/`messages`、`auth.log`、nginxの`access.log`/`error.log`）、systemdの`journalctl`（`-u <サービス>`・`-f`・`--since`・`-p err`での絞り込み）、カーネルの`dmesg`、`tail -f`・`less`・`grep`・`awk`での調査、`logrotate`によるローテーションと保持期間。アプリ側では標準出力/標準エラー（stdout/stderr）の使い分け、ログレベル、構造化ログ（JSON）にする理由（LokiやElasticで検索・集計しやすくなる）。コンテナでは「ファイルではなくstdoutに出す」のが基本で、`docker logs`がそれを拾う仕組み（ロギングドライバ）、Fargate/Cloud Runでは同じstdoutがCloudWatch Logs/Cloud Loggingに流れることをつなげて理解する。day3のEC2/GCE（nginx）、day4のコンテナ（graceful shutdownのログ）が題材に使える。上記の監視ツールより先にやると、ツールが裏で何を集めているかが分かりやすい~~ → day9で実施（logrotate・`dmesg`・journald・stdout/stderr・構造化ログ。day3のEC2/GCEの代わりにsystemd入りのコンテナ、題材はday6）

定期実行・バッチ処理の案。

- **cron / バッチ処理**: まずLinuxの`cron`（`crontab -e`、`* * * * *`の書式、実行ユーザー・環境変数・PATHが対話シェルと違う落とし穴、出力の行き先）と、その後継のsystemdタイマー（`.timer`ユニット、`journalctl`でログ確認、取りこぼした実行の`Persistent=`）を比較する。次にクラウドのマネージドな定期実行（GCP Cloud Scheduler + Cloud Run Jobs、AWS EventBridge Scheduler + ECSスケジュールタスク/Lambda）、GitHub Actionsの`schedule`トリガーも試す。バッチ特有の設計として、冪等性（2回走っても壊れない）、失敗時のリトライ、前回の実行が終わる前に次が始まる多重起動の防止、タイムゾーン（cronやクラウドはUTC基準が多い）、失敗の検知（上記の監視・アラートと組み合わせる）を押さえる。題材は、URL短縮サービスの期限切れリンク削除、GHCRの古いイメージ削除、day1トラッカーの日次集計など

テスト・CIを広げる案。

- ~~**E2Eテスト**: Playwright（比較対象としてCypress）で、ブラウザを実際に動かしてフロント→API→DBまで通しで確認する。Docker Composeで環境をまるごと立ててテストし、GitHub ActionsのCIにも組み込む。失敗時のスクリーンショット・動画・トレースをCIの成果物（artifact）として残す、不安定なテスト（flaky test）の原因と対策（固定の`sleep`ではなく要素の出現を待つ）、ユニット/結合/E2Eのテストピラミッドでの役割分担も整理する。day6のReactフロントができた後が題材として自然~~ → day8で実施（Playwright + CI）
- **GitHub Actions以外のCIツール**: GitLab CI/CD、CircleCI、クラウド標準（GCP Cloud Build、AWS CodeBuild/CodePipeline）、セルフホストの定番Jenkinsなどで、day4と同じパイプライン（lint/test → build → レジストリへpush）を組んで比較する。設定ファイルの書き方、実行環境（ホスト型ランナー/セルフホストランナー）、キャッシュ、シークレット管理、クラウドへの認証（GitHub ActionsのOIDC連携との比較）、料金・無料枠の違いを表にまとめる

ドキュメントサイトの案。

- **Docusaurus**: Markdown（MDX）からドキュメントサイトを生成するReact製の静的サイトジェネレーター。各dayの `README.md` をまとめて閲覧できるサイトにする題材が手頃で、サイドバー・バージョン管理・全文検索・ブログ機能を試し、GitHub Actionsでビルドして GitHub Pages / Cloudflare Pages などに公開するところまでやる。比較対象として MkDocs（Material for MkDocs）・VitePress・Astro Starlight も候補
