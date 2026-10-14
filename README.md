# 101projects

2026-09-21〜2026-12-30の期間、筋トレ的にアプリ開発を続けるプロジェクト集。

- 何を作るかは都度対話で決める（自動生成はしない）
- 1つの取り組みごとに `day{n}/` フォルダを作成する（n は3桁のゼロ埋め: `day001/`, `day013/` …。ファイル一覧で番号順に並ぶように）
- 各 `day{n}/` は独立したアプリ/実験として進める

## 進め方

1. `dayNNN/` フォルダを作成（例: day13 なら `day013/`）
2. そのフォルダでClaude Codeを起動して対話しながら進める
3. 完了・中断に関わらず記録を残す（詳細は各 `dayNNN/README.md` に書く）

## Log

| Day | 内容 | ステータス |
|-----|------|-----------|
| [day1](day001/README.md) | 101projects 進捗トラッカー | 完了 |
| [day2](day002/README.md) | 天気アプリ（外部API連携） | 完了 |
| [day3](day003/README.md) | ミニファイルアップローダー（EC2 + nginx + S3） | 完了 |
| [day4](day004/README.md) | QRコード生成API（Docker基礎 + Go版 + GitHub Actions） | 完了 |
| [day5](day005/README.md) | コンテナのクラウド実行（ECS Fargate / Cloud Run）+ Terraform | 完了 |
| [day6](day006/README.md) | URL短縮サービス（React + Go API + PostgreSQL / Docker Compose） | 完了 |
| [day7](day007/README.md) | セキュリティ・依存関係の管理 + day6のCI（govulncheck / Trivy / Dependabot / Actionsのハードニング） | 完了 |
| [day8](day008/README.md) | E2Eテスト（Playwright + CI） | 完了 |
| [day9](day009/README.md) | Linuxのログの基礎（journald・/var/log・logrotate → コンテナ → day6の構造化ログ） | 完了 |
| [day10](day010/README.md) | OpenTelemetry + LGTMスタック（day6のトレース・ログ・メトリクス、ダッシュボードとアラート、OTel Collector） | 完了 |
| [day11](day011/README.md) | cron / バッチ処理（day6の期限切れリンクを定期削除: cron・systemdタイマー・コンテナ・Cloud Run Jobs / ECSの比較、多重起動の防止・区切った削除、デッドマンスイッチ） | 完了 |
| [day12](day012/README.md) | Sentry（day6のReact・Goにエラー監視: ソースマップ・リリースと再発・fingerprintでのまとめ方・api停止をフロントから拾う・トレース、LGTM・Elasticとの比較） | 完了 |
| [day13](day013/README.md) | day1トラッカーのDB化（Supabase / Firebase + GitHubログイン: GRANTとRLS・Firestoreのルール、書き間違えた時に見えるもの、Claude用の最小限のDBロール） | 完了 |
| [day14](day014/README.md) | 掲示板API + OpenAPI（仕様が先: OpenAPI 3.1 → oapi-codegen・kin-openapiの検証・Postmanのモックとテスト・oasdiff、Go + PostgreSQL。仕様を変えた時にどこで気づけるか） | 完了 |
| [day15](day015/README.md) | CGI（Perl）の掲示板（Webスタックの変遷 1: Apache + mod_cgid、テキストファイル。リクエストを自分で読む・flock・削除キーのハッシュ・XSS・CSRF・1リクエスト1プロセスの遅さ・CGI.pm） | 完了 |
| [day16](day016/README.md) | LAMPの掲示板（Webスタックの変遷 2: Apache + mod_php + MySQL。day15のCGIと同じ掲示板を作り直し、SQLインジェクション・セッションとCSRFトークン・MySQLの文字コードと権限・mod_phpとOPcacheの速さ・.htaccessとレンタルサーバー・aptでLinuxに積み上げる） | 進行中 |

## 今後のアイデアメモ

実施済みの案は各dayに移したので、ここには未着手の案だけを残す。

開発者向けのWebサービス・ツール（Postman・OpenAPI・ngrok など）は単独の題材にせず、各案の「合わせて使う」として、その案を進める時に一緒に試す。

### day1の進捗トラッカーの発展

節目の日にやると良さそう。

- **GitHub連携**: privateリポジトリのスクレイピングは厳しいので、GitHub APIをトークン認証で叩いて連携する
  - 合わせて使う: 実装の前に **Postman** でトークン認証のリクエストを試し、レスポンスの形とレート制限（ヘッダー）を確かめる。pushなどをWebhookで受けるなら、**webhook.site** で届く中身を見てから、**ngrok / Cloudflare Tunnel** で手元のサーバーに届けて試す
- **Reactへの書き換え**: 素のJS（`renderGrid`で`innerHTML`を毎回作り直し、イベントも貼り直す方式）をReactに置き換え、仮想DOMの恩恵を体感する。DB化やGitHub連携で複雑さが増した後にやると効果を実感しやすい

### コンテナ

- **Kubernetes（保留）**: day6の3コンテナをkindで手元のKubernetesに載せ替え、Composeと比較する案。ただし個人〜中規模のアプリならCloud Run / ECS Fargateで十分で、Kubernetesが必要になる規模（多数のサービスを複数チームで運用）のアプリを作る予定は当面ない。主要な考え方（宣言した状態への収束、ヘルスチェックと自己修復、サービス名での名前解決）はECS・Terraform・Composeで体験済み。仕事で既存のクラスターを触る必要が出た時などに再検討する。入口としては、Cloud Runの定義（`gcloud run services describe <サービス名> --format yaml`）がKubernetes（Knative）の形式になっているのを眺めるのが手軽（2026-09-26）

### セキュリティ・依存関係の管理（day7の続き）

- **SBOM / provenance（来歴証明）**: `docker/build-push-action`の`sbom`・`provenance`オプションで、イメージに「何が入っているか」「どこでどうビルドされたか」を添付する
- **GitHubのセキュリティ機能**: secret scanning（トークン等のコミット検知）、CodeQL（コードの静的解析）。privateリポジトリでは有料プランが必要な機能があるので利用条件を確認してから
- **依存の棚卸し**: 更新が止まっているライブラリ（例: QR生成の`skip2/go-qrcode`は2020年から更新なし）の見直し、GHCRに溜まる古いイメージの削除（保持ルール）、手元の認証情報の整理（`docker login ghcr.io`に使ったgh CLIトークンや、追加した`read:packages`スコープ）

### 計測・監視（day9・day10の続き）

組み込み（SDK・エージェント・構築）まで毎回やらなくても、各ツールのGUI（Grafana / Kibana / Sentry / CloudWatch / Cloud Loggingなど）でログを検索・絞り込み、ダッシュボードやアラートを作る「使い方」だけを1日で触ってみるのも十分学習になる。デモ環境やサンプルデータ（`grafana/otel-lgtm`・Kibanaのサンプルデータ・Sentryのデモプロジェクト・各クラウドに既にあるday2〜day5のログ）を使えば準備も軽い。

- **Google Analytics（GA4）導入**: 計測タグ（gtag.js）を埋め込み、ページビューやカスタムイベント（例: QR生成ボタンのクリック、短縮URLのアクセス）を計測してみる。実際にアクセスがある公開URLが必要なので、day6のReactフロントを公開した後に組み合わせると良さそう。SPAでのページ遷移計測やCookie同意まわりも合わせて学べる
- **Elastic Stack（比較対象）**: Elasticsearch + Kibana（+ Elastic APM / OTel経由の取り込み）で同じデータを可視化し、LGTMと比較する。Elasticは全文検索インデックスでログを自由に検索・集計できるのが強みでリソースを多く使い、Lokiはラベルだけをインデックスして軽く安くする設計、という思想の違いを整理する。ElasticsearchはメモリをGB単位で使うので、手元のマシンで動くか・無料で使える範囲（ライセンス）も確認してから
- **監視ツールの比較・整理**: Sentry（エラー監視・SaaS）、LGTM（OSSでセルフホスト、Grafana Cloudの無料枠もあり）、Elastic、クラウド標準（AWS CloudWatch / X-Ray、GCP Cloud Logging / Cloud Trace）の役割の重なりと違いを表にまとめる。day5でFargate / Cloud Runにデプロイしたアプリのログ・メトリクスがクラウド標準の監視にどう出ているかを最初に見ておくと、「何が足りないから入れるのか」を比較しやすい。いきなり全部を入れず、OTelで計測を1回書いて送り先を切り替えながら比べるのが効率的

### データベース（day11の続き）

- **マルチDB・分散DB**: day11では、DBが1つである前提で、多重起動をPostgreSQLのadvisory lockで防ぎ、バッチの冪等性を考えた。DBが複数になると、その前提が崩れる。たとえば、advisory lockは1つのDBの中でしか効かない。読み取り用のレプリカは、書き込みから遅れて反映される（大量削除のWALの量がレプリカの遅れにつながる、という話もday11で出た）。複数のDB・サービスにまたがる処理は、1つのトランザクションにできない。題材の候補:
  - **レプリカ**: PostgreSQLのストリーミングレプリケーションで読み取り用のコピーを作り、レプリカの遅れ（書いた直後に読むと古い）を観察する
  - **複数のDBにまたがる冪等性**: ネットワーク越しのやり直しで同じ処理が2回届く前提（at-least-once）で、冪等キー・outboxパターン・Sagaを試し、2相コミット（2PC）と比べる
  - **分散DB**: CockroachDB・YugabyteDB・TiDB（手元でも動かせる）や、Spanner・Aurora DSQL（マネージド）で、複数のノードにデータを分けた時の一貫性・トランザクション・レイテンシを、PostgreSQL 1台と比べる
  - **分散ロック**: DBが複数ある時の多重起動の防止（etcd・Redisのロックと、その注意点）

### 認証・認可（day13・day14の続き）

day14の掲示板APIは認証を入れず、誰でも他人の投稿を編集・削除できる。day13では、ログイン（GitHub）をBaaSに任せ、権限をDB（RLS・Firestoreのルール）に書いた。自前のAPIに、「誰か」を確かめる仕組み（認証）と、「その人が何をできるか」を決める仕組み（認可）を自分で入れる。

- **認証の方式を比べる**: セッション（Cookie。CSRF対策が要る）と、トークン（`Authorization: Bearer` のJWT。保存場所とXSSが論点。day13ではSupabaseのセッションが localStorage にあった）。ログインは自前（パスワードのハッシュ化）にするか、外部のIdP（GitHubのOAuth・OIDC、Auth0 / Cognito / Supabase Auth・Firebase AuthのJWTをGoで検証する）に任せるか
- **認可**: 自分の投稿だけを編集・削除できる（持ち主の確認）、管理者は全部消せる（ロール）。チェックをGoのハンドラーに書くか、DBのRLSに書くか（day13との比較）。他人の投稿は403か404か（存在を隠すか）
- **アクセストークンとリフレッシュトークン**: 有効期限・更新・失効（ログアウトしたトークンを無効にする方法）。day13で見送ったGitHubのトークンの期限（Expire user access tokens）ともつながる
- 合わせて使う: **OpenAPI** の `securitySchemes` で認証を仕様に書き、生成したコードとドキュメントにどう出るかを見る。**Postman** の認証（Bearer・OAuth 2.0のフロー）。トークンは環境変数の「現在の値」（ローカルだけでクラウドに同期されない）か Postman Vault に置き、共有される「初期値」には入れない

### CI

- **GitHub Actions以外のCIツール**: GitLab CI/CD、CircleCI、クラウド標準（GCP Cloud Build、AWS CodeBuild/CodePipeline）、セルフホストの定番Jenkinsなどで、day4と同じパイプライン（lint/test → build → レジストリへpush）を組んで比較する。設定ファイルの書き方、実行環境（ホスト型ランナー/セルフホストランナー）、キャッシュ、シークレット管理、クラウドへの認証（GitHub ActionsのOIDC連携との比較）、料金・無料枠の違いを表にまとめる
  - 合わせて使う: **Postman** のコレクション（day14の掲示板APIのテスト11件。書き出していないので、その時にExportする）を、CLI（Newman / Postman CLI）でパイプラインに入れる（APIのテスト）。day8のE2E（ブラウザ越し）と、APIだけのテストの役割の違いも整理する

### ドキュメントサイト

- **Docusaurus**: Markdown（MDX）からドキュメントサイトを生成するReact製の静的サイトジェネレーター。各dayの `README.md` をまとめて閲覧できるサイトにする題材が手頃で、サイドバー・バージョン管理・全文検索・ブログ機能を試し、GitHub Actionsでビルドして GitHub Pages / Cloudflare Pages などに公開するところまでやる。比較対象として MkDocs（Material for MkDocs）・VitePress・Astro Starlight も候補
  - 合わせて使う: day6のAPIの **OpenAPI** の仕様から、APIのリファレンスのページを生成する（Redoc・Docusaurusのプラグイン）

### ポートフォリオサイト（101projectsとは別のリポジトリ）

自分のポートフォリオサイトを作る。101projectsには入れず、既存の [mtkhash/www](https://github.com/mtkhash/www)（privateの、素のHTML/CSS/JSのスタートページ。最後の更新は2025-11）を作り直すか、新しいリポジトリを作る。作業はそちらのリポジトリで行い、ここには記録（dayのREADME）だけを残す。

101projectsは最終的に公開し、転職時のエビデンスにする。ポートフォリオは入口（要約・スクリーンショット・成果の一覧）で、詳しい経緯や試行錯誤は101projectsの各dayのREADMEとPRにリンクする役割分担にする。

- **決めること**:
  - リポジトリ: `www` を作り直すか、新しく作るか。ポートフォリオはコード自体も見せるものなので、publicにするかどうか
  - 何を載せるか: 各dayの要約・スクリーンショット・学んだこと・技術の一覧。101projectsを公開するまではリンクできないので、公開の時期と合わせる。業務の内容は載せない
  - 技術: 下の「Webスタックの変遷」のどれかで作る（Jamstack: Astro・Docusaurus など / Next.js）。最初は静的サイトで十分
  - 置き場所: GitHub Pages・Cloudflare Pages・Vercel。独自ドメインを使うか
- **101projectsの公開の準備**（公開する前に1回やる）:
  - 履歴全体の秘密の検査（gitleaks・trufflehog）。DSN・トークン・クラウドのアカウントID・個人のメールアドレスなどが、過去のコミットに残っていないか。見つかったら、履歴を書き換えるか、その値を無効にする
  - 業務や勤務先が分かる記述がないかの見直し（README・PR・コミットメッセージ）
  - 外から読む人向けの入口（ルートのREADMEに、何のリポジトリか・どこから読めばよいか）と、LICENSE
  - 公開すると変わる設定: secret scanning・CodeQLが無料で使える（「GitHubのセキュリティ機能」の案）、Actionsの分数の上限がなくなる、外部からのPRやforkの扱い
- **合わせて使う**: GA4（計測・監視の案）、オウンドメディア（ブログ・メディア運営の案。ポートフォリオにブログを持たせる）、OpenAPI・Postman（APIを見せるなら）

### Webスタックの変遷（レガシー → モダン）

同じ小さなアプリ（day14の掲示板APIなど）を、時代ごとの定番のスタックで作り直し、何が楽になり、何が新しく難しくなったかを追う。**day15のCGIから、表の上から順に1つのスタックを1日にして進める**（間に別の題材の日を挟んでもよい。サーバーレス + BaaSはday13で一部を体験済み）。

| 時代 | スタック | 見どころ |
|---|---|---|
| 1990年代後半〜 | CGI（Perl） | リクエストのたびにプロセスを起動する。HTTPとHTMLを手で組み立てる原点 |
| 2000年代 | **LAMP**（Linux + Apache + MySQL + PHP） | 共有のレンタルサーバーで動く。WordPressの土台（下の「ブログ・メディア運営」と合わせて使う） |
| 2000年代後半〜 | **LEMP**（Apacheの代わりに nginx + PHP-FPM） | 同時接続に強いnginxへの置き換え。day3・day6のnginxとつながる |
| 2000年代後半〜 | MVCフレームワーク（Ruby on Rails・Django・Laravel） | 規約で書く量を減らす。仕事のC# MVC（ASP.NET）と同じ考え方なので、違いだけを見る |
| 2010年代 | **MEAN / MERN**（MongoDB + Express + Angular/React + Node.js） | フロントからDBまでJavaScriptで書く。SPAとJSON API、スキーマのないDB |
| 2010年代後半〜 | **Jamstack**（JavaScript + API + 事前に生成したHTML） | サーバーを持たず、静的ファイルをCDNから配る。ドキュメントサイト（Docusaurus）の案と合わせて使う |
| 2020年代 | サーバーレス・エッジ + BaaS（Next.js / Remix on Vercel・Cloudflare + Supabase/Firebase） | サーバーの運用をサービスに任せる。day13（day1トラッカーのDB化）とつながる |
| 2020年代 | フルスタックTypeScript（T3 Stack: Next.js + tRPC + Prisma + Tailwind など） | フロントとサーバーで型を共有し、APIの定義を書かずに呼ぶ |

- 比べる観点: 1リクエストの流れ（プロセス・スレッド・イベントループ）、どこで描画するか（サーバー / ブラウザ / ビルド時）、デプロイの単位と置き場所、状態（セッション・DB）の持ち方、今も残っている理由（LAMPはレンタルサーバーとWordPressで今も多い）

### アプリの中の構造（内部アーキテクチャ）

上の「Webスタックの変遷」が「どの道具で、どこで動かすか」なのに対し、こちらは「1つのアプリの中のコードを、どう分けて、どちら向きに依存させるか」。day14の掲示板API（今はハンドラーがSQLを直接呼び、生成した型をDBの読み書きにもそのまま使う、いわばトランザクションスクリプト）を題材に、同じAPIをいくつかの構造で書き直して比べる。1日で全部ではなく、2〜3日に分けてもよい。

| 構造 | 考え方 |
|---|---|
| レイヤード（3層） | プレゼンテーション → ビジネスロジック → データアクセスの上から下へ依存する。業務システムで一番多い形 |
| ヘキサゴナル（ポートとアダプター） | アプリの中心はインターフェース（ポート）だけを知り、HTTP・DB・外部APIはアダプターとして外側から差し込む。テストでDBを差し替えやすい |
| オニオン | ドメインを中心に同心円で層を重ね、依存は必ず内側へ向く |
| クリーンアーキテクチャ | エンティティ・ユースケース・インターフェースアダプター・フレームワークの4つの輪と、依存の向きの規則。上の2つをまとめ直したもの |
| DDDの戦術パターン | エンティティ・値オブジェクト・集約・リポジトリ・ドメインサービス。「投稿とコメント」のどこまでを1つの集約にするか |
| CQRS | 書き込み（コマンド）と読み取り（クエリ）のモデルを分ける。一覧の `commentCount` のような読み取り専用の形を、書き込みの都合から切り離す |
| Vertical Slice | 層で横に切らず、機能（「投稿を作る」など）ごとに縦に切る |

- 比べる観点: 同じ変更（day14のステップ7の「項目を足す」、認証・認可を入れる）を、それぞれの構造で何ファイル直すか。DBを差し替えたテストの書きやすさ。ファイル・パッケージの数と、小さなAPIには重すぎないか
- Goの慣習（パッケージで分け、インターフェースは使う側で定義する）と、仕事のC#（ASP.NET）での典型的な構成との違いも見る

### システムの分け方（モノリス・モジュラーモノリス・マイクロサービス）

後半の日に回す。上の「アプリの中の構造」が1つのアプリの中の話なのに対し、こちらはアプリ（デプロイの単位）をいくつに分けるかの話。

- **モノリス → モジュラーモノリス**: 1つのアプリのまま、モジュールの境界を作る（Goの `internal` パッケージ、C#のプロジェクトの分割で、モジュールをまたぐ依存を強制的に止める）
- **マイクロサービス**: 掲示板を、投稿・コメント・通知などのサービスに分け、別々にデプロイする。題材はday14の掲示板APIか、day6のURL短縮
- 論点: 境界の決め方（DDDの境界づけられたコンテキスト）、通信（同期のREST・gRPCと、非同期のメッセージング: NATS・RabbitMQ・Kafka）、サービスごとのDB（サービスをまたぐJOINができない）、分散トランザクション（上の「データベース」の案のSaga・outboxとつながる）、観測（day10の分散トレースで、サービスをまたぐリクエストを追う）、デプロイ（Compose → 「コンテナ」の案のKubernetes）、チームの形とシステムの形（コンウェイの法則）
- **分けない判断**も扱う: 1人・小さなアプリでマイクロサービスにすると何が重くなるか。モジュラーモノリスで止めておく理由

### ブログ・メディア運営

- **WordPress（LAMPスタック）**: WordPressを、アプリ単体ではなく **LAMP（Linux + Apache + MySQL/MariaDB + PHP）** のスタックとして組む。Docker Composeで各層を別コンテナにする形と、1台のLinux（day9のUbuntuコンテナやVM）に `apt` で積み上げる形の両方を試し、Apacheの設定（VirtualHost・`.htaccess`・mod_rewrite）、PHPの実行方式（mod_php / PHP-FPM。nginx + PHP-FPMのLEMPとの比較）、MySQLのユーザーと権限を押さえる。運用の論点（本体・プラグインの更新、管理画面への総当たり攻撃、バックアップ、キャッシュ）を、day6のGo + React + PostgreSQLの構成と比べる。公開するなら、レンタルサーバーやマネージドWordPressとの違い（費用・更新の手間）も見る
- **はてなブログ**: SaaS型のブログ。サーバーの運用がない代わりに、できること（独自ドメイン・広告の非表示はProプラン、デザインの自由度）が決まっている。はてなブログAPI（AtomPub）で、Markdownの記事をリポジトリから投稿する仕組みを作ると、エンジニア向けの題材になる。WordPress・静的サイト（Docusaurusなど）との比較表を作る
- **アフィリエイト**: ASP（A8.net・もしもアフィリエイト・Amazonアソシエイトなど）の仕組み（クリック → 成果 → 報酬の計測。リンクに付くパラメーターやCookie）を、自分のサイトで計測して確かめる。2023年10月からのステマ規制（景品表示法。広告であることの表示が必要）など、規約と法律の決まりも整理する
- **オウンドメディア**: 自社（自分）で持つメディアを、集客の仕組みとして設計する。記事の設計（キーワード・検索の意図）、SEO（Google Search Console）、計測（GA4。計測・監視のアイデアとつながる）、更新を続ける仕組みを、上のどれか（WordPress・はてなブログ・静的サイト）の上で試す。実際にアクセスがある公開URLが必要なので、GA4の題材とまとめてやると良さそう

### AIエージェント／Claude Codeのカスタマイズ

このプロジェクトはClaude Codeで進めているので、その道具立て自体を題材にする。公式ドキュメントを読むだけでなく、実際に設定して、効き方・落とし穴（権限・無限ループ・コンテキストの消費）を確かめる。

- **フック（hooks）**: `settings.json` の `PreToolUse`・`PostToolUse`・`Stop` などで、ツールの実行の前後に自分のスクリプトを挟む。題材の候補: コミットの前に `go test` / lint を必ず流す、`.env` など秘密のファイルへの書き込みをブロックする（このプロジェクトで `day013/.env` の編集が止められたのと同じ仕組み）、危ないコマンド（`rm -rf`・`docker compose down -v`）に確認を挟む。終了コードでツールを止められること、どの入力がJSONで渡るかを見る
- **スキル（skills）**: 繰り返す手順を `SKILL.md` にまとめ、必要な時だけ読み込ませる（このプロジェクトでPostman・docsなどが読み込まれているのと同じ）。題材の候補: 「新しい day を始める」手順（フォルダ作成・README の雛形・ブランチ）をスキルにする、各dayのREADMEの書き方（確かめた結果だけ・曖昧な推測は書かない、という今回のルール）をスキルにする。スキルの説明文（description）の書き方で、いつ読み込まれるかが変わることを見る
- **サブエージェント（subagents）**: 別のコンテキストで動く小さなエージェントに、調べ物やコードリーディングを任せる。親のコンテキストを汚さずに、大きなコードベースを探せる。題材の候補: day6〜14のコードを調べる read-only のエージェント、コードレビュー専門のエージェント。`.claude/agents/*.md` の定義（使えるツール・モデルを絞る）と、いつ本体でやる方が速いかの線引きを見る
- **スラッシュコマンド・MCP**: 自分用のスラッシュコマンド（`.claude/commands/`）、MCPサーバーを自分で立ててClaude Codeから使う（Postmanのプラグインが入っているのと同じ仕組みを、自分のツールで）
- **合わせて使う**: day7のCI（フックで回すことと、CIで回すことの役割分担）、「ドキュメントサイト」（各dayのREADMEをエージェントに読ませて目次を作る）

### 組み込み・IoT（優先度低）

Webから離れて、物理的な入出力を扱う。普段のWeb開発と、制約（メモリ・電源・リアルタイム性）や言語がどう違うかを見る。

- **Arduino**: マイコン単体。C/C++で、OSなしで動く（1つのループが回り続ける）。LEDやセンサーの読み書きから始める。メモリがKB単位、`println` でシリアル通信、割り込み、という普段と違う世界
- **Raspberry Pi**: Linuxが動く小さなマシン。day5・day9で触ったLinux・systemd・Docker がそのまま使える。センサーの値を読んで、day6のようなAPIで公開する／day10のように計測する、とこれまでの題材とつなげられる。ArduinoとPiの境目（OSがあるか・リアルタイム性・消費電力）を整理する
- 合わせて使う: MQTT（day15のアイデアで出た、IoT向けの軽いメッセージング）、センサーの値を時系列DB（day10のPrometheus／InfluxDB）に溜めてGrafanaで見る

### スマホアプリ（iOS優先、優先度低）

ブラウザではなく、ネイティブ／クロスプラットフォームのアプリ。day6〜14で作ったAPIを、スマホのクライアントから叩く題材にできる。

- **iOS（優先）**: Swift + SwiftUI。実機で動かすにはApple Developer Program（年額）が要るかを最初に確認する（シミュレーターや無料枠でどこまでできるか）。Macが要るのはiOS開発に有利な点
- **クロスプラットフォーム**: React Native（day6で使ったReactの知識が活きる）、Flutter（Dart）。1つのコードでiOS・Androidの両方、というWebにない論点
- 論点: 画面の作り方（宣言的UIはReactと同じ考え方）、APIの叩き方（day14のOpenAPIから型を生成できるか）、状態の保存（端末の中）、ストアへの申請、プッシュ通知
- 合わせて使う: day13のBaaS（Supabase／Firebaseはモバイル向けのSDKが手厚い）、day14の掲示板APIのクライアントをスマホで作る
