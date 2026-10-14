# day12: Sentry（エラー監視）

day6のフロント（React）とAPI（Go）にSentryのSDKを入れ、**何が壊れたかを、スタックトレース・環境・直前の操作つきで集めて通知させる**。day9（ログ）・day10（LGTM）が「中で何が起きているかを見る」道具なのに対し、Sentryは「エラーを1件ずつの問題（Issue）にまとめ、対応するまで追う」道具という違いを整理する。

## ステータス

完了（2026-10-11）

## 準備

- SaaS（sentry.io）の無料枠（Developerプラン）を使う。2026-10-11時点で、ユーザー1人・プロジェクト無制限・月にエラー5,000件・スパン500万・データの保持30日・通知はメールだけ（Slackなどは有料）。組織を作ってから14日間は上限なし
- organization（`mtkhash`）→ project（`React`・`Go`）の2段。データの置き場所はUS（後から変えられない）
- オンボーディングで勧められるエージェント用のプラグイン（`npx @sentry/agent-plugin install`）は入れない。SDKの入れ方を自分で確かめるのが目的で、外部のパッケージがClaude Codeの設定を書き換える
- **DSN**（`https://<公開鍵>@o<組織ID>.ingest.us.sentry.io/<プロジェクトID>`）はイベントを送るだけの鍵で、ブラウザに配る。秘密ではないが、知っていれば誰でも送れて無料枠を使われるので、`day006/.env`（gitの対象外。見本は `.env.example`）に置く。ソースマップのアップロードに使う認証トークンは秘密

## ステップ2: フロント（React）

`@sentry/react` 11.6.0。

- **DSNの渡し方**: `.env` の `VITE_SENTRY_DSN` を、Composeはビルド引数（`build.args` → Dockerfileの `ARG`）で、Viteの開発サーバーは `envDir: '..'` で読む。Viteは `VITE_` で始まる変数だけをブラウザのコードに埋め込む。`ARG` は実行用のイメージに残らない。CIとE2Eには `.env` がないので空になり、空ならinitしない
- **2種類の例外**（[SentryTest.tsx](../day006/web/src/SentryTest.tsx)。開発サーバーか、`?sentry-test` を付けた時だけ表示）:
  - イベントハンドラの例外: Reactのエラーバウンダリでは捕まらず、画面はそのまま。Sentryは `window` の `error` イベントで拾う
  - 描画中の例外: `Sentry.ErrorBoundary` が受け止めて代わりの画面を出す。ないと画面全体が消える（真っ白）。React 19の `onUncaughtError` にも `Sentry.reactErrorHandler()` を付けた（`onCaughtError` に付けると、ErrorBoundaryが送る分と2重になる）
- **バンドルサイズ**: 223 kB（gzip 70 kB）→ 318 kB（gzip 102 kB）。`import` しているので、**DSNが空でもSDKはバンドルに入る**

届いたもの:

- **Breadcrumbs（直前の操作）**: `fetch` はメソッド・ステータス・パスだけ（`POST /api/links 201`）で、**本文（入力したURL）は載らない**。クリックはCSSセレクターだけ。`POST 400` は `warning` として残る（Issueにはならないが、別のエラーの時の経緯として見える）。`console.error` は中身ごと載る（アプリがログに個人情報を出すと、それも届く）
- **行番号が元のTypeScriptと合わない**: 開発サーバーが変換した後のコードの行だった。Sentryのサーバーは `localhost` のソースマップを取りに行けない（→ ステップ3）

### 個人情報（IPアドレスと地域）

- **v11では `sendDefaultPii` がなくなり、`dataCollection` になった**。各項目の既定は「集める」。オンボーディングのコード例のままだと、**IPアドレスと、そこから推定した地域（都市まで）が付いた**
- `dataCollection: { userInfo: false }` で、IPアドレスは消えた
- **地域（`user.geo`）は残った**。Sentryのサーバーが通信元のIPから付けるもので、SDKの設定でも、プロジェクトの設定の「IPを保存しない」でも消えなかった。1人の学習用なので許容した
- SDKの設定は「送らない」、サーバーの設定は「届いても保存しない」で、守る場所が違う

## ステップ3: ソースマップ

**ソースマップがないと**、スタックトレースは `at Wl (/assets/index-c_5bK1z_.js:23:52842)` のように、minify後の位置と短い名前（`SentryTest` → `Wl`）になる。開発サーバーの時と**別のIssueになった**（Sentryはアプリのコードの関数名とファイルでまとめるので、名前が変わると別の問題になる）。

`@sentry/vite-plugin` 5.4.1 を入れた。

- **Debug ID**: プラグインは、ビルド後のJSとソースマップに同じIDを埋め込み、ソースマップをSentryにアップロードする。SDKは例外にこのIDを付けて送り、Sentryはそれでソースマップを探す（リリースがなくても対応付く）
- **ソースマップを公開しない**: `build.sourcemap: 'hidden'`（JSの末尾に `sourceMappingURL` を書かない）と、アップロード後に `.map` を消す設定。消さないとnginxのイメージに入り、元のソースが誰でも読める。`/assets/*.js.map` が404になることを確かめた
- **トークンがない時は何もしない**（CIと手元の `npm run build` は、プラグインを入れる前と同じJS）。プラグイン自身の利用状況の送信（`telemetry`）と、gitからのリリース名の推測は止めた
- **トークン**: Organization Token（ソースマップのアップロードとリリースの作成しかできない。漏れた時の被害が小さい）を `.env` の `SENTRY_AUTH_TOKEN` に置く。渡し方は**ビルド用のシークレット**（`compose.yaml` の `secrets` → Dockerfileの `RUN --mount=type=secret`）。そのRUNの間だけファイルとして見え、ARG・ENVと違ってイメージに残らない（`docker image history` に出ないことを確かめた）
- **アップロードはDockerのビルドの中で行う**（GitHub Actionsではなく）: Debug IDで対応付くので、実際に配るものをビルドした場所でないと合わない（CIのビルドはDSNが空で、中身が違う）

入れた後は `at SentryTest (SentryTest.tsx:9:15)` のように元の行になり、イベントハンドラの例外は開発サーバーの時のIssueにまとまった（`environment` が違っても1つ。`environment` は絞り込みに使うもの）。**ソースマップがないうちに届いたイベントは、後からアップロードしても解析し直されない**ので、配る前にアップロードしておく。

## ステップ4: API（Go）

`sentry-go` v0.50.0（[api/sentry.go](../day006/api/sentry.go)）。わざとpanic・エラーを起こすルートを `SENTRY_TEST_ROUTES=true` の時だけ足した。

- DSNは実行時の環境変数 `SENTRY_DSN`。空ならinitしない
- **panic**: `sentryhttp`（`Repanic: true`）で拾って送り、panicし直してnet/httpの既定の動きに任せる
- **タグ**: day9の `request_id` と day10の `trace_id`。Sentryで見つけたエラーから、同じリクエストのログを探せる
- **ERRORのログは自前のslogのHandlerで送る**: 公式の `sentry-go/slog` は、v0.50.0ではSentryの「Logs」に送るもので、Issueにならない。ERROR以上で `"err"` 属性のあるログだけを `CaptureException` で送る
- **個人情報**: Goの `DataCollection` は、**指定しなければ**控えめ（IP・本文・Cookieを送らない）。**1項目でも指定すると、指定しなかった項目は「全部集める」になり**、リクエストの本文（短縮元のURL）まで送る。フロントと既定の向きが逆なので、Goでは指定しない
- `SENTRY_DEBUG=true` で、SDKが何を送ったか（送れなかったか）を出す

つまずいたこと:

- **Issueが1件もできなかった**: `SENTRY_DEBUG=true` にすると、`x509: certificate signed by unknown authority` で全部失敗していた。scratch のイメージにはルート証明書がない（day10まではTLSなしの通信しかなかった）。ビルド用のイメージから `ca-certificates.crt` をコピーした。**送れなくてもアプリは落ちないので、届いているかは送り先で確かめる**
- **5xxで、同じ失敗が2件のIssueになった**: 原因のエラーのログと、1リクエスト1行のログ（5xxはERROR）の両方が送られた。`"err"` のあるログだけを送るようにした
- **スタックトレースの一番上が、自前のHandlerとslogの中になった**（どのIssueも同じ場所に見える）。slogが記録した、ログを書いた場所（`Record.PC`）より上のフレームを捨てた
- **panicにスタックトレースがなかった**: エラー型でない値のpanicはメッセージとして送られ、既定でスタックが付かない。`AttachStacktrace: true` にした

panicすると、apiのログには `http: panic serving ...` がINFOで出る（net/httpが標準の `log` で出し、slog経由でINFOになる）。**「ERRORのログを数える」アラート（day10）ではpanicが見えないが、Sentryには届く**。

## ステップ5: リリースと環境

コミットのSHAをリリース名にし、ビルド時にイメージへ焼き込む（`SENTRY_RELEASE=$(git rev-parse HEAD) docker compose up -d --build`）。実行時に渡すと、コードと違うリリース名で動かせてしまう。フロントは `@sentry/vite-plugin` の `release.name`（Dockerのビルドには `.git` がないので明示）、apiは Dockerfile の `ARG` → `ENV`。

- `SENTRY_RELEASE` を渡さないと、ソースマップのアップロードが `Invalid release version` で失敗した。Dockerfileの `ARG SENTRY_RELEASE=""` は「空の環境変数」として存在し、`sentry-cli` が `--release ''` で上げようとしたため。リリース名がない時は空の変数も消すようにした

**解決済みのIssueは、どのリリースで起きたら再発になるか**: リリースAで例外を起こし、Issueを **Resolve → In the next release** にしてから、リリースBで立ち上げ直した。

| どこで起きたか | Issueの状態 |
|---|---|
| 開いたままの古いタブ（リリースAのJSが残っている） | Resolved のまま（直す前のコードが動いているだけ） |
| 新しいタブ（リリースB） | **再発（Regressed）** |

リリースがあると、古い画面からのエラーでは開き直さず、本当に直っていない時だけ再発として知らせる。

GitHub連携（リリースに含まれるコミット、原因と思われるコミット、コードへのリンク、コミットメッセージでの解決）は、privateリポジトリを読む権限を渡すことになるので見送った。

## ステップ6: 通知とノイズ

新しいIssueのたびにメールが来た（再発も）。

### DB停止で、同じ原因が何件のIssueになるか

DBを止めて、一覧・作成・削除・リダイレクトを呼んだ。予想はハンドラーごとの4件だったが、**2件**（一覧・作成・削除が1件、リダイレクトが別の1件）になった。Sentryは、アプリのフレーム（関数名とモジュール。行番号は使わない）と内側のエラーの型・メッセージ（変わりやすい値を置き換えたもの）でまとめるが、同じ障害で何件になるかは決まらなかった。

**fingerprintで、まとめ方を自分で決める**: エラーの中に `*pgconn.ConnectError` があれば（`%w` で包まれていても `errors.As` で見つける）、fingerprintを `database-unavailable` に固定した（`fingerprintFor`）。DBを止めて6回エラーを起こすと、**1件のIssue・メール1通**になった。Opsgenieの `alias` を送る側で決めるのと同じ考え方。

### api停止: Sentryのどこにも出ない → フロントから送る

apiを止めると、画面には「APIエラー（502）」が出るが、**ReactにもGoにも何も届かなかった**（apiは止まっていて送れない。フロントはエラーを受け止めて画面に出すだけで、例外にならない）。[api.ts](../day006/web/src/api.ts) で、apiが応答できない失敗だけを `Sentry.captureException` で送るようにした。

| 失敗 | 送るか | 理由 |
|---|---|---|
| 通信の失敗、502・503・504 | 送る | nginxがapiにつなげない。apiのSentryには届かない |
| 500 | 送らない | apiが自分で送っている（送ると2件になる） |
| 4xx | 送らない | 利用者側の誤り |

fingerprintは `['api-unavailable', <種類>]` で、一覧と作成の失敗が1件にまとまった。nginxの `X-Request-ID` をレスポンスにも付け（`add_header ... always`。`always` がないとnginx自身が返す502には付かない）、Sentryのタグの `request_id` からnginxのアクセスログの502の行を探せることを確かめた。

## ステップ7: トレース

- フロントは `browserTracingIntegration()` と `tracesSampleRate: 1.0`。同じオリジンへの `fetch` に `sentry-trace`・`baggage` ヘッダーが付く。apiは `EnableTracing: true`
- トランザクション名をルートにする: 間のミドルウェアがリクエストをコピーするので、`sentryhttp` から `r.Pattern` が見えず、URLのまま（短縮コードごとに別の名前）になった。day10と同じ場所（`withRoute`）で付け直した
- バンドルサイズは 386 kB（gzip 125 kB）。SDKを入れる前の約1.7倍

| | day10（OTel + Tempo） | Sentry |
|---|---|---|
| 範囲 | nginx → api → DB | ブラウザ → api（**DBは入らない**。DBの計装はOTelでしているため） |
| つなぎ方 | W3C の `traceparent` | Sentry独自の `sentry-trace`・`baggage` |
| 計装 | OTelの標準。送り先を選ばない | SentryのSDK。Sentryにしか送れない |
| ブラウザの中（読み込み・Web Vitals） | 見えない | 見える |
| エラーとの行き来 | ログの trace_id | Issueのイベントから同じトレースへ |

## まとめ

| | Sentry | LGTM（day10） | Elastic（Kibana） | クラウド標準 |
|---|---|---|---|---|
| 扱う単位 | 例外を1件のIssueにまとめる | 時系列のログ・メトリクス・トレース | ログ（全文検索） | ログ・メトリクス |
| 得意なこと | 何が壊れたか・コードのどこか・どのリリースからか・直ったか | 全体の様子（件数・遅さ・止まっていないか） | 何でも検索・集計 | 載せたサービスを設定なしで見られる |
| 状態の管理 | 新規・解決済み・再発・無視 | なし（アラートの発火と解消だけ） | なし | なし |
| ブラウザの中 | 拾える | 拾えない | 拾えない | 拾えない |
| アラート | 新しいIssue・再発（同じ原因は1通） | しきい値 | しきい値 | しきい値 |

**LGTM（かクラウド標準）で「止まっていないか・遅くないか」を見張り、Sentryで「何が壊れたか」を1件ずつ直す**。panicはLGTMのERRORのアラートでは見えず、api停止はSentryに自分で送らない限り見えなかった。どちらか一方では足りない。Elasticは、LGTMの「ログ + 画面」に当たる（Elasticsearchは中身を全文検索できるようにし、Lokiはラベルだけをインデックスする）。

- **Sentryが減らすのは「どこで起きたか」を突き止める手間**: スタックトレース・直前の操作・リリース・request_idが、エラーの瞬間に揃う。「なぜ起きたか」と、例外にならない失敗は、自分で調べる・自分で送る
- **捕まえたエラーは、自分で送らない限り残らない**（api停止の502）。何を送るかを決めるのはアプリ
- **送れなくても、アプリは何も言わない**（CA証明書がなかった）
- **既定値はSDKごと・バージョンごとに違う**（フロントのv11は既定でIPを送り、Goは指定しなければ控えめ）
- **まとめ方はSentryに任せきれない**。同じ障害で何件になるかが決まらないものは、fingerprintで決める
- バンドルサイズ: エラーだけで約1.4倍、トレースも入れると約1.7倍

手元にgolangci-lintを入れていなかったので、エラーの文字列のlint（ST1005）にCIで初めて気づいた（`go run .../golangci-lint@v2.14.0` で手元でも確かめられる）。

やらなかったこと: DBが固まる場合、`.env` がある状態でE2Eを動かした時に送らないようにすること、SentryにOTelのデータを渡せるか、GitHub連携。

## 後片付け（2026-10-11）

sentry.ioの組織とプロジェクトは残す（無料プラン）。`day006/.env` に `SENTRY_AUTH_TOKEN` と `SENTRY_TEST_ROUTES=true` が残っている（使わなければ、トークンはSentryの画面で無効にする）。day006のコンテナは止めた。
