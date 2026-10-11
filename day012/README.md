# day12: Sentry（エラー監視）

day6のURL短縮サービスのフロント（React）とAPI（Go）にSentryのSDKを組み込み、**「何が壊れたか」を、スタックトレース・発生環境・直前の操作つきで集めて通知させる**。day9（ログ）・day10（OTel + LGTM）が「中で何が起きているかを見る」道具なのに対し、Sentryは「エラーを1件ずつの問題（Issue）としてまとめ、誰かが対応するまで追う」道具という役割の違いを整理する。

## ステータス

完了（2026-10-11）

## 位置づけ

- day9・day10の深掘りは週末にやる予定で、day12は平日に先に進める可能性がある。そのため**day10が終わっていなくても進められる**形にし、day10が終わっていれば比べる
- 手元のSentryではなく、SaaS（sentry.io）の無料枠（Developerプラン）を使う。月あたりのエラー件数などの上限と、1人で使う範囲で足りるかを最初に確認する
- 無料枠（Developerプラン、2026-10-11時点）: ユーザー1人・プロジェクト数は無制限、月にエラー5,000件・スパン500万・リプレイ50件・Cronモニター1つ・アップタイムモニター1つ、添付ファイル1GB、データの保持は30日。通知はメールのみ（Slack・Discord・Microsoft Teamsへの通知は有料のTeamプランから）。クレジットカードの登録は不要。1人で試す範囲では足りる
- 組織を作ってから14日間は上限なしで使える（オンボーディングの画面ではSlackなどもつなげるが、試用期間中だけと思われるのでつながない）。day12は試用期間中に終わる見込みなので、無料枠の上限を超えた時の挙動は試せないかもしれない
- organization（組織）はスラッグ `mtkhash`、データの置き場所はUS（後から変えられない。EUはGDPRなどでデータの置き場所に決まりがある場合に選ぶもので、個人の学習では関係ない）
- DSN（送り先のキー）はブラウザに配るもので秘密ではないが、ソースマップのアップロードに使う認証トークンは秘密。GitHubのシークレットに置き、コミットしない

## 進め方（案）

1. **準備**: sentry.ioでプロジェクトを2つ作る（React用とGo用）。DSNは環境変数で渡す（Goは実行時、ReactはViteのビルド時に `VITE_` 付きの変数で埋め込む）
2. **フロント（React）**: `@sentry/react` を入れ、わざと例外を投げるボタン（開発時だけ表示）で送信を確認する。エラーバウンダリで画面が真っ白になるのを防ぐ。breadcrumbs（直前のクリック・画面遷移・`fetch`）が自動で付くことを見る
3. **ソースマップ**: ビルド後のminifyされたJSのままだと、スタックトレースが読めないことをまず確認する。次にソースマップをアップロードして元のTypeScriptの行に対応付ける。ソースマップ自体はnginxで公開しない（ビルド成果物から消す）。アップロードは当初GitHub Actionsでやる案だったが、実際に配るイメージをビルドするDockerのビルドの中でやることにした（ステップ3）
4. **API（Go）**: `sentry-go` とHTTPミドルウェアを入れ、panicと、`slog.ErrorContext` で出しているエラー（day9で整理したもの）をSentryに送る。day9のrequest_idをタグとして載せ、ログとSentryのIssueを行き来できるようにする
5. **リリースと環境**: コミットSHAをリリース名にして、「どのリリースから出始めたエラーか」「直したリリースで再発していないか」を追う。`environment`（`development` / `production`）で分ける
6. **通知とノイズ**: アラートのルールを作り、メール（か、Slackなど）に通知させる。同じエラーが1件のIssueにまとまること（グルーピング）、無視・解決済みにした後の再発時の挙動を見る。day9の「DB停止」を起こし、同じ原因が大量のIssueやメールにならないかを確認する
7. **パフォーマンス（トレース）**: `tracesSampleRate` を上げてフロント → APIのトレースを取り、day10のTempoで見たものとどう違うかを比べる（day10が終わっていれば）
8. **まとめ**: Sentry / LGTM / クラウド標準の監視の役割の重なりと違い、使い分けを表にする

## ステップ1: 準備（2026-10-11）

sentry.ioでorganization（`mtkhash`）と、プロジェクトを2つ（`React` と `Go`）作った。オンボーディングの画面で決めたこと:

- **organizationは必須**: Sentryは organization → project の2段で、1人でも先に組織を作る。スラッグはURL（`https://mtkhash.sentry.io/`）と、ステップ3のソースマップのアップロードの設定に使う
- **データの置き場所はUS**: リージョンはUSとEUしかない。クラウド（day3・day5）のリージョンはアプリを利用者の近くに置くため（レイテンシ）に多いが、Sentryはイベントを裏で非同期に送るので遠くても困らない。SaaSのリージョンは「データをどこに置くか」という法律上の求め（GDPRなど）に答えるもので、リージョンを1つ増やすとSentry一式（受付・Kafka・ClickHouse・PostgreSQLなど）をもう1つ運用することになる、というのが少ない理由と考えた（推測）
- **エージェント用のプラグイン（`npx @sentry/agent-plugin install ...`）は入れない**: エージェントがSDKの組み込みまで自動でやる仕組みで、SDKの入れ方を自分で確かめるという目的に合わない。外部のパッケージがClaude Codeの設定を書き換えるので、中身を見ずに入れない。Sentry MCPでIssueをエージェントから読む使い方は、最後に試してもよい
- **GitHubとの連携は後回し（ステップ5）**: スタックトレースからGitHubのコードへのリンク・原因と思われるコミット（Suspect Commits）・コミットメッセージでのIssueの解決は、どれもリリースを送っていることが前提。privateリポジトリのコードを読む権限をSentryに渡すことにもなる
- **追うものは Error monitoring と Tracing だけ選んだ**: この選択は次の画面のコード例が変わるだけで、後から `Sentry.init` で変えられる。Session replayはPII（入力したURL）とバンドルサイズの確認が要るので、エラーだけの状態を見てから。Logging・Application MetricsはLGTM（day10）と重なるので、比べるならステップ8で
- **Slackなどへの通知はつながない**: 上の「位置づけ」のとおり、無料プランではメールのみ
- **画面のSDKの組み込み手順（Configure React SDK）はそのまま実施しない**: コード例ではDSNが直書きで、`tracesSampleRate: 1.0`・`tracePropagationTargets: ["localhost", /^https:\/\/yourserver\.io\/api/]` も例のまま。DSNは環境変数で渡し、送る範囲は自分で決める（ステップ2）。コード例には `sendDefaultPii` がなく、IPアドレスは送らない既定だと思ったが、間違いだった（v11では既定で送る。ステップ2）

DSNの形は `https://<公開鍵>@o<organizationのID>.ingest.us.sentry.io/<プロジェクトのID>`。公開鍵はイベントを送るだけの鍵で、Issueを読んだり設定を変えたりはできない。DSNは `day006/.env`（`VITE_SENTRY_DSN`・`SENTRY_DSN`、gitの対象外。見本は `day006/.env.example`）に置いた。秘密ではないが、知っていれば誰でもイベントを送れて無料枠を使われるので、リポジトリには置かない。Composeは同じフォルダの `.env` を自動で読む

## ステップ2: フロント（React）（2026-10-11）

`@sentry/react` 11.6.0 を入れ、わざと例外を起こすボタンで、何がSentryに届くかを見た。

### 組み込み方

- **DSNの渡し方**: `day006/.env` の `VITE_SENTRY_DSN` を、Composeはビルド引数（`compose.yaml` の `build.args` → `web/Dockerfile` の `ARG`）で、Viteの開発サーバーは `envDir: '..'`（`vite.config.ts`）で読む。Viteは `VITE_` で始まる変数だけをブラウザ側のコードに埋め込む。`ARG` はビルドの途中だけの環境変数で、実行用のイメージには残らない（`docker image history` にもDSNは出ない）。CIとE2Eには `.env` がないので、DSNは空になる
- **DSNが空ならinitしない**（`web/src/sentry.ts`）: `enabled: false` でも計装（fetchやクリックの監視）は動く、と型定義のコメントにあるので、呼ばないことにした。`environment` はViteのモード（`npm run dev` なら `development`、ビルドなら `production`）
- **2種類の例外**（`web/src/SentryTest.tsx`。開発サーバーか、URLに `?sentry-test` を付けた時だけ表示。ステップ3でビルド後も試すため）:
  - **イベントハンドラの例外**: Reactのエラーバウンダリでは捕まらず、画面はそのまま。Sentryは `window` の `error` イベントで拾う（`mechanism: auto.browser.global_handlers.onerror`、`handled: no`）
  - **描画中の例外**: `Sentry.ErrorBoundary`（`web/src/main.tsx`）が受け止めて代わりの画面（`ErrorFallback.tsx`）を出す。ないと画面全体が消える（真っ白）。React 19の `createRoot` の `onUncaughtError`（エラーバウンダリの外の例外）にも `Sentry.reactErrorHandler()` を付けた。`onCaughtError` は、`Sentry.ErrorBoundary` が自分で送るので付けない（付けると二重になる）
- **バンドルサイズ**（`vite build` のJS）: 223.01 kB（gzip 70.00 kB）→ 317.67 kB（gzip 101.97 kB）。約1.4倍で、このアプリではReact本体と同じくらいの大きさが増えた。`import` しているので、**DSNが空でもSDKはバンドルに入る**（送らないだけ）

### 届いたもの

- **Issueは2件**（重複なし）。ほかに、プロジェクトを作った時にSentryが入れるサンプル（`TypeError: Object [object Object] has no method 'updateFrom'`。古いChromeのメッセージの形）があった
- **行番号は元のTypeScriptではない**: イベントハンドラの例外は `SentryTest.tsx:26:12` と出たが、元のファイルでは20行目。Viteの開発サーバーが変換した後のコード（Fast Refreshの `_s()` や `_jsxDEV(...)` が足されている）の行だった。変換後のコードにはソースマップが付いているが、イベントのJSONには `scraping_attempts: "Can't connect to restricted host localhost"`・`errors: js_no_source` とあり、Sentryのサーバーは `localhost` のソースマップを取りに行けない。開発サーバーでも元の行は出ない → ステップ3
- **描画中の例外の先頭は「React ErrorBoundary Error」**: Sentryのエラーバウンダリは、元の例外に、Reactのコンポーネントスタック（`in SentryTest`。`throw` した行ではなく、コンポーネントの場所）を付けて送る
- **Breadcrumbs**:
  - `fetch` はメソッド・ステータス・パスだけ（`POST /api/links 201`）。**本文（入力したURL）は載らない**。`?token=abc123&name=taro` を付けたURLを短縮しても、どこにも出なかった
  - クリックはCSSセレクター（`form.shorten-form > button[type="submit"]`）だけで、入力欄の値は載らない
  - APIが入力を受け付けなかった `POST 400` は、`warning` の記録として残る。「押したのに何も起きない」はIssueにはならないが、別のエラーが起きた時の直前の経緯としては見える
  - `console.error` は中身ごと載る（描画中の例外では、Reactの警告とスタックトレースが丸ごと入っていた）。アプリがログに個人情報を出すと、それもSentryに届く
- **ヘッダー・コンテキスト**: ヘッダーは `User-Agent` だけ。ほかにブラウザ・OS・Reactのバージョン、`culture`（タイムゾーン `Asia/Tokyo`・言語 `ja`）。`release` はまだ `null`（ステップ5）

### 個人情報（IPアドレスと地域）

- **v11では `sendDefaultPii` がなくなり、`dataCollection` になった**。各項目（`userInfo`・`cookies`・`httpHeaders`・`urlQueryParams` など）の既定は `true`（集める）。オンボーディングのコード例のままだと、**IPアドレスと、そこから推定した地域（都市まで）がイベントに付いた**（SDKがSentryに `infer_ip: "auto"` と伝え、Sentryのサーバーが通信元のIPを入れる）
- `dataCollection: { userInfo: false }` にすると、SDKは `infer_ip: "never"` と伝え、**IPアドレスは消えた**
- **地域（`user.geo`。国・都市）は残った**。Sentryのサーバーが通信元のIPから推定して付けるもので、SDKの設定でも、プロジェクトの設定の「Prevent Storing of IP Addresses」（IPを保存しない。オンのままにした）でも消えなかった。サーバー側で付くので、SDKの `beforeSend` でも消せない。1人で使う学習用なので許容する。本番で消すなら、プロジェクトの設定の Advanced Data Scrubbing のルールで消せるかを試す（未確認）
- SDKの設定は「送らない」、サーバーの設定は「届いても保存しない」で、守る場所が違う。SDKの設定を外し忘れた古いバージョンが送ってきても、サーバーの設定があれば保存されない

## ステップ3: ソースマップ（2026-10-11）

### ソースマップがない時

Composeで本番ビルド（nginx）を立ち上げ、`http://localhost:8080/?sentry-test` でボタンを押した。

- スタックトレースは `at Wl (/assets/index-c_5bK1z_.js:23:52842)` のように、minify後のファイルの位置と短い関数名（`SentryTest` → `Wl`、`App` → `Kl`）になった。`onClick` だけは、JSXの属性名（オブジェクトのプロパティ名）なのでminifyされずに残る。Vite 8のminifyは改行を少し残す（22行目・23行目）が、1行が数万文字あるので読めない
- 開発サーバーの時と**別のIssueになった**。Sentryはアプリのコードのフレームの関数名とファイルでIssueをまとめるので、minifyで名前が変わると別の問題になる（`environment` が違うからではない）

### ソースマップを入れる

`@sentry/vite-plugin` 5.4.1（devDependencies）を入れた（`web/vite.config.ts`）。

- **仕組み（Debug ID）**: プラグインは、ビルド後のJSとソースマップに同じDebug IDを埋め込み、ソースマップをSentryにアップロードする。JSには `_sentryDebugIds[...] = "<ID>"` というコードが入り、SDKは例外のイベントにこのIDを付けて送る。Sentryは、そのIDでアップロード済みのソースマップを探す。リリース名でソースマップを探す古い方式と違い、リリースがなくても対応付けられる
- **ソースマップを公開しない**: `build.sourcemap: 'hidden'`（`.map` は作るが、JSの末尾に `//# sourceMappingURL=...` を書かない）と、`sourcemaps.filesToDeleteAfterUpload: ['./dist/**/*.map']`（アップロードしたら消す）。消さないと `dist/` ごとnginxのイメージに入り、元のソースが誰でも読める。イメージに `.map` がなく、`/assets/index-*.js.map` が404になることを確かめた
- **認証トークンがない時は何もしない**: `disable: !SENTRY_AUTH_TOKEN`、`sourcemap` も `false`。CIと手元の `npm run build` は、プラグインを入れる前と同じJS（ファイル名のハッシュも同じ）になった
- **既定で止めたもの**: `telemetry: false`（既定では、プラグイン自身のエラーや所要時間をSentry社に送る）、`release: { create: false, inject: false }`（既定ではgitからリリース名を推測して作る。リリースはステップ5）
- **トークン**: Organization Token（Settings → Developer Settings → Organization Tokens）を作り、`day006/.env` の `SENTRY_AUTH_TOKEN` に置いた。Personal Tokenと違い、ソースマップのアップロードとリリースの作成しかできないので、漏れた時の被害が小さい
- **トークンの渡し方は、ビルド用のシークレット**: `compose.yaml` の `secrets`（`environment: SENTRY_AUTH_TOKEN`）→ `web/Dockerfile` の `RUN --mount=type=secret,id=sentry_auth_token`。シークレットはそのRUNの間だけ `/run/secrets/sentry_auth_token` に見え、ARG・ENVと違ってイメージのレイヤーや履歴に残らない（`docker image history` にトークンが出ないことを確かめた）。`--mount=type=secret,env=SENTRY_AUTH_TOKEN` で直接環境変数にする書き方は、Dockerに最初から入っているDockerfileの構文では `unexpected key 'env'` で失敗した（新しい構文を `# syntax=...` で指定すれば使えるが、イメージを1つ余計に取ってくることになる）ので、ファイルを `cat` で読む
- **アップロードはDockerのビルドの中でやる**（当初の案のGitHub Actionsではなく）: ソースマップはDebug IDでJSと対応付くので、実際に配るものをビルドした場所でアップロードしないと合わない。CIのビルドはDSNが空で、手元のイメージとJSの中身が違う。`sentry-cli`（プラグインの中で使う）はLinuxのコンテナでも動いた（Linux用のバイナリは `package-lock.json` の optionalDependencies に入っている）

### ソースマップを入れた後

- スタックトレースが `at SentryTest (SentryTest.tsx:9:15)`・`at <object>.children.onClick (SentryTest.tsx:20:21)` になった。行は元のファイルと合う（開発サーバーの時の、Viteが変換した後の行よりも正確）。`react-dom-client.production.js` やSentry自身の `errorboundary.js` も元のファイルに戻る。最後の `sentryWrapped` は、SDKがイベントリスナーを包んで例外を拾っている部分
- **イベントハンドラの例外は、開発サーバーの時のIssueにまとまった**。Sentryはフレームの関数名とファイル（モジュール）でまとめ、行番号は使わないようだ（コードを少し直すだけで変わるため）。`environment` が違っても1つのIssueになる（`environment` は絞り込みに使うもの）
- **描画中の例外は新しいIssueになった**。先頭の「React ErrorBoundary Error」（コンポーネントスタック）に、開発の時にはなかった `App`・`ErrorBoundary` のフレームが入っていたためと思われる（推測）
- **ソースマップがないうちに届いたイベントは、後からアップロードしても解析し直されない**。minifyされたままのIssueは取り残される。ソースマップは、配る前（ビルドの時）にアップロードしておく

## ステップ4: API（Go）（2026-10-11）

`sentry-go` v0.50.0 を入れ、panicとERRORのログをSentry（Goのプロジェクト）に送る（`api/sentry.go`）。わざとpanic・エラーを起こすルート（`/api/sentry-test/panic`・`/api/sentry-test/error`）を、環境変数 `SENTRY_TEST_ROUTES=true` の時だけ足した。

### 組み込み方

- **DSNは実行時の環境変数**: `sentry.Init` は `Dsn` を空にすると `SENTRY_DSN` を、`Environment` を空にすると `SENTRY_ENVIRONMENT` を読む。Composeで `.env` の `SENTRY_DSN` と `SENTRY_ENVIRONMENT: production` を渡す。`SENTRY_DSN` が空ならinitしない（テスト・CI）
- **panic**: `sentryhttp`（`Repanic: true`）で拾って送り、panicし直してnet/httpの既定の動き（スタックをログに出して接続を切る）に任せる。`withRequestLog` の内側に置き、request_id の入ったcontextでHubを作る
- **タグ**: day9の `request_id` と、day10の `trace_id`。Sentryのタグの request_id が、apiのログの request_id と一致することを確かめた（Sentryで見つけたエラーから、同じリクエストのログを探せる）
- **ERRORのログは自前のslogのHandlerで送る**: 公式の `sentry-go/slog` は、v0.50.0ではログをSentryの「Logs」に送るもので、Issueにはならない（以前あった「ERROR以上をIssueにする」オプションはなくなっていた）。Loggingはステップ1で選んでいないので、`sentryErrorHandler` を書いた。ERROR以上で `"err"` 属性があるログだけを `CaptureException` で送り、ログのメッセージと属性はイベントの「log」コンテキストに入れる
- **個人情報**: Go版の `DataCollection` は、**指定しなければ**以前の `SendDefaultPII=false` と同じ控えめな既定（IPアドレス・リクエストの本文・Cookieを送らない）。**1項目でも指定すると、指定しなかった項目は「すべて集める」になり**、受け取ったリクエストの本文（短縮元のURL）まで送る（`data_collection.go` の `snapshotDataCollection` と `resolveDataCollection`）。フロント（v11は指定しないと全部集める）と既定の向きが逆なので、Goでは指定しない
- **`SENTRY_DEBUG=true`**: SDKが何を送ったか（送れなかったか）を標準エラーに出す（`ClientOptions.Debug`）。`SENTRY_DEBUG=true docker compose up -d api` のように、調べる時だけ付ける

### つまずいたこと

- **Issueが1件もできなかった**: apiは何も言わずに動き続けていた。`SENTRY_DEBUG=true` にすると、`x509: certificate signed by unknown authority` で送信がすべて失敗していた。apiのイメージは `scratch`（空のイメージ）で、HTTPSの相手の証明書を確かめるためのルート証明書が入っていない。day10まではTLSなしの通信（DB・OTel Collector）しかなかったので表に出なかった。ビルド用のイメージ（`golang:alpine`）から `/etc/ssl/certs/ca-certificates.crt` をコピーした（`api/Dockerfile`）。**送れなくてもアプリは落ちないので、届いているかは送り先で確かめる**
- **5xxの時に、同じ失敗が2件のIssueになった**: 原因のエラーのログ（`"err"` あり）と、1リクエスト1行のログ（5xxはERROR。`"err"` なし）の両方が送られた。`"err"` のあるログだけを送るようにした。`"err"` のないERRORは「短縮コードの衝突が続いた」だけだったので、`errCodeExhausted` を付けた
- **スタックトレースの一番上が、自前のHandlerとslogの中になった**: `CaptureException` はHandlerの中で呼ぶので、呼んだ時点のスタックの上に `sentryErrorHandler.Handle`・`MultiHandler.Handle`・`Logger.log` などが積まれ、どのIssueも「`sentry.go` で起きた」ように見えた。slogが記録した、ログを書いた場所（`Record.PC`）より上のフレームを、イベントプロセッサーで捨てた。テスト（`api/sentry_test.go`。sentry-go付属の `MockTransport` で送ったイベントを見る）も足した
- **panicにスタックトレースがなかった**: `panic("文字列")` のようにエラー型でない値のpanicは、メッセージとして送られ、メッセージには既定でスタックトレースが付かない。`AttachStacktrace: true` にした。panicを拾った時点（`sentryhttp` のdefer）のスタックには、panicしたフレームがまだ残っているので、一番上が `handleSentryTestPanic` になる

### 届いたもの

- **エラー**: `*fmt.wrapError: Sentryテスト: APIのエラー: テスト用の元のエラー` と、その下に `*errors.errorString: テスト用の元のエラー`。`%w` で包んだエラーは段になって出る（Goのエラーにはスタックトレースがないので、一番外側のエラーにだけ、呼んだ時点のスタックが付く）。このメッセージは後で、CIのgolangci-lint（staticcheckのST1005: エラーの文字列を大文字で始めない）に引っかかり、`わざと起こしたAPIのエラー（Sentryテスト）: ...` に変えた（手元にgolangci-lintを入れていなかったので、PRで気づいた）
- **panic**: nginxは502を返す（apiが接続を切る）。apiのログには `http: panic serving ...` が出るが、これはnet/httpが標準の `log` パッケージで出すもので、slogの `SetDefault` 経由で**INFO**になる。panicすると1リクエスト1行のログ（`request`）も出ない。**「ERRORのログを数える」アラート（day10のLGTM）ではpanicが見えない**が、Sentryには届く
- **依存**: モジュールが102 → 106個（`go list -m all`）。`govulncheck` は「No vulnerabilities found」
- `api cleanup`（day11のバッチ）にはまだ入れていない（ステップ6〜8で、SentryのCronモニターと合わせて考える）

## ステップ5: リリースと環境（2026-10-11）

コミットSHA（`git rev-parse HEAD`）をリリース名にして、フロントとapiの両方に付けた。`SENTRY_RELEASE=$(git rev-parse HEAD) docker compose up -d --build` で起動する。

### 組み込み方

- **リリース名はビルド時にイメージへ焼き込む**: 実行時の環境変数にすると、イメージの中のコードと違うリリース名で動かせてしまう。Sentryのリリースは組織全体で共有されるので、フロントとapiに同じ名前を付ける
  - web: `@sentry/vite-plugin` の `release.name`（`web/vite.config.ts`）。ビルドの時にSentryにリリースを作り、JSにも埋め込む（JSに `SENTRY_RELEASE={id:"<SHA>"}` が入る。SDKはそれを読んでイベントに付ける）。既定ではgitからリリース名を推測するが、Dockerのビルド（コンテキストは `web/`）には `.git` がないので明示する
  - api: `api/Dockerfile` の `ARG SENTRY_RELEASE` → `ENV SENTRY_RELEASE`。sentry-goはこの環境変数を自動で読む。SHAは秘密ではないのでENVでよい
- **`SENTRY_RELEASE` を渡さなかった時に、ソースマップのアップロードが失敗した**: Dockerfileの `ARG SENTRY_RELEASE=""` は、渡されなくても「空の環境変数」として存在する。プラグインが呼ぶ `sentry-cli` はこの環境変数を自分でも読み、`--release ''` でアップロードしようとして `Invalid release version` で失敗した。リリース名がない時は、プラグインのリリースを止め（`create: false, inject: false`）、空の環境変数も消す（`delete process.env.SENTRY_RELEASE`）ようにした
- コミットしていない変更があっても、リリース名は直前のコミットのSHAになる。リリース名とコードを一致させるには、コミットしてからビルドする

### 実験: 解決済みのIssueが、どのリリースで起きたら再発になるか

1. リリースA（`98dc3df8ae8a`）で、フロントの「イベントハンドラで例外」を起こす。このタブは開いたままにする
2. そのIssueを **Resolve → In the next release**（次のリリースで直した）にする
3. リリースB（`e8aa9698cff4`）を作って立ち上げ直す（コードは同じで、READMEだけ変えたコミット）

| どこで起きたか | Issueの状態 | 理由 |
|---|---|---|
| 開いたままの古いタブ（リリースAのJSがメモリに残っている） | Resolved のまま。イベントは同じIssueに追加される | 直す前のコードが、まだ動いているだけ |
| 新しいタブ（リリースB。直したはずのリリース） | 未解決に戻る（Regressed） | 直したはずのリリースで起きた |

- 「In the next release」で解決しておけば、デプロイ後に古い画面（開きっぱなしのタブ・キャッシュされたJS）から届いたエラーでは開き直されず、本当に直っていない時だけ再発として知らせる。リリース名がなければこの区別はできず、どのイベントでも開き直される
- 解決済みのIssueは、一覧の既定の絞り込み（`is:unresolved`）では見えない。`is:resolved` で探す

### GitHub連携（見送り）

試さず、何ができるかだけ整理した。気になったら試す。

| | リリースだけ（今回） | GitHub連携を足すと |
|---|---|---|
| どのリリースから出始めたか・再発の判定 | できる | 同じ |
| リリースに含まれるコミットの一覧 | できない | できる（`setCommits`。Dockerのビルドには `.git` がないので、リポジトリ名とSHAを明示して渡す） |
| 原因と思われるコミットと作者（Suspect Commits） | できない | できる（エラーが出た行を最後に変えたコミット） |
| スタックトレースからGitHubのコードへのリンク | できない（ソースマップで元のコードはSentryの画面に出る） | できる（コードマッピングの設定が要る） |
| コミットメッセージでIssueを解決（`Fixes <Issue ID>`） | できない | できる |

- 連携すると、SentryのGitHub Appに、このprivateリポジトリのコードとコミットを読む権限を渡すことになる。許可するリポジトリは絞れる

## ステップ6: 通知とノイズ（2026-10-11）

### 通知

- 新しいIssueができるたびにメールが来た（Issue 2件で2通、1件で1通）。アラートのルールの画面は見当たらなかった（プロジェクトを作った時の既定の通知が効いている。画面の場所は確かめていない）
- 再発（Regressed）も通知の対象（ステップ5）

### DB停止（day9）で、同じ原因が何件のIssueになるか

`docker compose stop db` で止め、一覧（GET）を10回と、作成・削除・リダイレクトを1回ずつ呼んだ（エラーは `lookup db on 127.0.0.11:53: no such host`。DBのコンテナが止まると、Composeのネットワークで名前を引けなくなる）。

- **予想は4件（ハンドラーごと）、実際は2件**: 一覧・作成・削除が1件（13イベント。開いていたブラウザのタブからの一覧1回を含む）、リダイレクトだけが別の1件。メールは2通
- **Event Grouping Information**: 作成のイベントのハッシュは、スタックトレースの `handleCreate` を含めて計算されていて、一覧とは別のハッシュだった。それでも一覧のIssueに入ったので、ハッシュとは別に、似た既存のIssueにまとめる仕組み（スタックトレースの似ている度合いを見るもの）が働いたと考えられる（画面には書かれていないので推測）。リダイレクトがまとめられなかった理由は、外からは分からない
- まとめ方の材料: アプリのコードのフレーム（関数名とモジュール。行番号は使わない）と、スタックトレースを持たない内側のエラー（`*net.DNSError` など）の型とメッセージ。メッセージは `lookup db on <ip>:<int>: no such host` のように、変わりやすい値を置き換えてから使う
- `request_id` のタグで検索すると、どのリクエストのエラーがどのIssueに入ったかを追える（Issuesの検索欄に `request_id:<ID>`。解決済みも探すなら `is:unresolved` を消す）

### fingerprintで、まとめ方を自分で決める

Sentry任せだと、同じ障害でIssueが何件（メールが何通）になるかが決まらない。`api/sentry.go` の `fingerprintFor` で、エラーの中に `*pgconn.ConnectError`（DBにつなげない。`%w` で包まれていても `errors.As` で見つける）があれば、fingerprintを `database-unavailable` に固定した。

- DBを止めて4つのハンドラーで6回エラーを起こすと、**1件のIssue（6イベント）、メール1通**になった。Event Grouping Informationは「Grouped by: custom client fingerprint」
- fingerprintが変わると、既存のIssueには入らず新しいIssueになる（前の2件は増えない）
- Opsgenieの `alias`（文字列が完全に一致したら1件にまとめる）を、送る側で決めるのと同じ考え方。Sentryは既定で構造（スタックトレース・例外の型）でまとめ、合わない時だけfingerprintで上書きする
- テスト（`TestSentryFingerprint`）は、つながらない宛先に `pgconn.Connect` して本物の `*pgconn.ConnectError` を作り、fingerprintが固定されること・ほかのエラーは既定のまま（nil）であることを見る

### api停止（day9）: 今の作りではSentryのどこにも出ない → フロントから送る

`docker compose stop api` で止めると、nginxが502を返す。画面には「APIエラー（502）」が出るが、**javascript-react にもGoにも何も届かなかった**（apiは止まっていて送れない。フロントはエラーを受け止めて画面に出すだけで、例外にならない）。「押したのに失敗した」は、捕まえて自分で送らない限りSentryには残らない。

`web/src/api.ts` で、apiが応答できない失敗だけを `Sentry.captureException` で送るようにした。

| 失敗 | 送るか | 理由 |
|---|---|---|
| 通信自体の失敗（`fetch` が例外を投げる）、502・503・504 | 送る | nginxがapiにつなげない・待ちきれない。apiのSentryには届かない |
| 500 | 送らない | apiが自分でSentryに送っている。送ると同じ失敗が2件になる |
| 4xx | 送らない | 利用者側の誤り |

- fingerprintは `['api-unavailable', <種類>]`（`network`・`502` など）。一覧（GET）と作成（POST）の失敗が、**1件のIssue・メール1通**にまとまった。タグは `api.method`・`api.path`（短縮コードは `{code}` に置き換え、タグの値が増えすぎないようにする）・`request_id`
- **nginxの `X-Request-ID` をレスポンスにも付けた**（`web/nginx.conf` の `add_header ... always`。`always` がないとnginx自身が返す502には付かない。apiも同じ値を返すので `proxy_hide_header` で二重にならないようにした）。Sentryのタグの `request_id` で、nginxのアクセスログ（`"status":502` の行）が見つかることを確かめた
- `handled: yes`（自分で `captureException` したもの。捕まえていない例外は `no`）

## ステップ7: トレース（2026-10-11）

day10のLGTMは動かさず、Sentryのトレースだけを取って、day10で見たものとの違いを整理した。

### 組み込み方

- **web**: `Sentry.browserTracingIntegration()` と `tracesSampleRate: 1.0`（学習用に全部送る）。同じオリジンへの `fetch`（`/api/...`）に `sentry-trace`・`baggage` ヘッダーが付く（v11の既定の `tracePropagationTargets` が相対URLを含むので、オンボーディングのコード例の `yourserver.io` を書き換える必要はなかった）。nginxはリクエストのヘッダーをそのままapiに渡す
- **api**: `EnableTracing: true`・`TracesSampleRate: 1.0`。`sentryhttp` がリクエストごとにトランザクションを作り、`sentry-trace` があればその続きにする
- **トランザクション名をルートにする**: `sentryhttp` も `r.Pattern` を見て名前を付け直すが、間の `withRequestLog`・`withTimeout` がリクエストをコピーするので見えず、URLのまま（短縮コードごとに別の名前）になる。day10のotelhttpと同じ問題で、同じ場所（muxの内側の `withRoute`）で付け直した（`nameSentryTransaction`）
- **バンドルサイズ**: 317.67 kB（gzip 101.97 kB）→ 385.97 kB（gzip 125.20 kB）。SDKを入れる前（223.01 kB・gzip 70.00 kB）の約1.7倍

### 見えたもの

- ページの読み込み（pageload）のトレースに、ブラウザの `fetch GET /api/links` と、その下にapiの `GET /api/links` が、javascript-react とGoの2つのプロジェクトにまたがって1本につながった。apiのトランザクション名は `GET /api/links`・`POST /api/links`
- **DBの問い合わせのspanは入らない**: DBの計装はday10のOTel（otelpgx）でしていて、Sentryのトレースには入らない。apiの部分は「何ミリ秒かかったか」だけになる。day10のTempoでは、HTTPの下にDBのspanまで見えた
- **ブラウザの中が見える**: pageloadの下に、HTMLを取ってくるまで（`browser`）、JS・CSSの読み込み（`resource.script`・`resource.css`）などのspanが並ぶ。day10の範囲（nginxから後ろ）では見えなかった部分
- **Web Vitals**: このpageloadのパフォーマンススコアの重みは、FCP 0.6・TTFB 0.4・LCP 0・CLS 0だった。ブラウザ向けの既定の重み（LCP 30%・INP 30%・FCP 15%・CLS 15%・TTFB 10%。記憶の範囲）のうち、測れたFCPとTTFBに配り直すと 15/25 = 0.6・10/25 = 0.4 で一致する。つまり、このpageloadのイベントにはFCPとTTFBしか入っていなかった。LCP・CLSはページを表示している間ずっと更新されるので、最近のSDKはタブを離れた時などに別のspanとして送る、INPは操作ごとに記録される、と考えた（確かめていない）

### day10（OTel + Tempo）との違い

| | day10（OTel + Tempo） | Sentry |
|---|---|---|
| 範囲 | nginx → api → DB | ブラウザ → api（DBは入らない） |
| つなぎ方 | W3C Trace Context（`traceparent`） | Sentry独自の `sentry-trace`・`baggage`（`traceparent` も出せるが既定ではない） |
| 計装 | OTelの標準（otelhttp・otelpgx・nginxのotelモジュール）。送り先を選ばない | SentryのSDK。Sentryにしか送れない |
| ブラウザの中・Web Vitals | 見えない | 見える |
| エラーとの行き来 | ログの trace_id でつなぐ | Issueのイベントから同じトレースへ移れる（トレースの中にエラーが出る） |

SentryにOTelのspanを渡す仕組み（`sentry-go` のOTel連携や、SentryのOTLPの受け口）もあるようだが、確かめていない。day10の計装を使い回せるかは未確認のまま。

## ステップ8: まとめ（2026-10-11）

### 監視の道具の比較

| | Sentry（day12） | LGTM（day10） | Elastic（Kibana） | クラウド標準（CloudWatch・Cloud Logging など） |
|---|---|---|---|---|
| 扱う単位 | 例外を1件のIssueにまとめる（グルーピング） | 時系列のログ・メトリクス・トレース | ログ（全文検索のインデックス） | ログ・メトリクス（・トレース） |
| 得意なこと | 何が壊れたか・コードのどこか・どのリリースからか・直ったか | 全体の様子（件数・レイテンシ・止まっていないか） | 何でも検索・集計できる | 載せているクラウドのサービスを、設定なしで見られる |
| 状態の管理 | 新規・解決済み・再発・無視。リリースに結び付く | なし（アラートの発火と解消だけ） | なし | なし |
| ブラウザの中 | 拾える | 拾えない（範囲はnginxから後ろ） | 拾えない | 拾えない |
| アラートの単位 | 新しいIssue・再発（同じ原因は1通） | しきい値（件数・割合・データなし） | しきい値 | しきい値 |
| 置き場所 | SaaS（セルフホストもできる） | セルフホスト（Grafana Cloudもある） | セルフホスト・SaaS | クラウドの中 |
| 無料の範囲 | 1人・エラー5,000件/月・30日 | 自分のマシンの分だけ | 自分のマシンの分だけ（メモリをGB単位で使う） | クラウドごとの無料枠 |

使い分け: **LGTM（かクラウド標準）で「止まっていないか・遅くないか」を見張り、Sentryで「何が壊れたか」を1件ずつ直す**。day12では、panicがLGTMの「ERRORのログを数える」アラートでは見えない（ステップ4）一方で、api停止はSentryに自分で送らない限り見えなかった（ステップ6）。どちらか一方では足りない。

### day12で決めたこと

| 決めたこと | 理由 | ステップ |
|---|---|---|
| DSNは `day006/.env`（gitの対象外）。空ならinitしない | 秘密ではないが、知っていれば誰でも送れて無料枠を使われる。CI・E2Eでは送らない | 1・2 |
| フロントは `dataCollection.userInfo: false`、Goは `DataCollection` を指定しない | フロントのv11は既定でIPを送る。Goは1項目でも指定すると本文まで送る（既定の向きが逆） | 2・4 |
| ソースマップはDockerのビルドの中でアップロードし、配布物から消す。トークンはビルド用のシークレット | Debug IDで対応付くので、配るものをビルドした場所でないと合わない。イメージにトークンを残さない | 3 |
| `"err"` 付きのERRORのログだけをIssueにし、ログを書いた行より上のフレームを捨てる | 5xxの1行のログまで送ると同じ失敗が2件になる。スタックの一番上がslogの中だと、どれも同じ場所に見える | 4 |
| リリース名はコミットSHAで、イメージに焼き込む | 実行時に渡すと、コードとリリース名が食い違える。In the next releaseの判定に使う | 5 |
| DBにつなげないエラーと、apiが応答できない失敗はfingerprintを固定する | Sentry任せだと同じ障害で何件のIssue・メールになるかが決まらない | 6 |
| フロントは502/503/504・通信の失敗だけを送り、500は送らない | api停止はそうしないとどこにも出ない。500はapiが送っている | 6 |

### day12で分かったこと

- **Sentryが減らすのは「どこで起きたか」を突き止める手間**: スタックトレース（ソースマップで元の行）・直前の操作（Breadcrumbs）・リリース・request_idが、エラーが起きた瞬間に揃う。「なぜ起きたか」と、例外にならない失敗は、引き続き自分で調べる・自分で送る
- **捕まえたエラーは、自分で送らない限り残らない**: 画面にエラーを出して受け止めた失敗（api停止の502）は、Sentryにもログにも残らなかった。何を送るか（500は送らない、4xxは送らない）を決めるのはアプリの側
- **送れなくても、アプリは何も言わない**: `scratch` のイメージにCA証明書がなく、送信がすべて失敗していたが、apiは動き続けた。`SENTRY_DEBUG` で初めて分かった。届いているかは送り先で確かめる
- **既定値はSDKごと・バージョンごとに違う**: フロントのv11は `sendDefaultPii` がなくなり、既定でIPを送る。Goは逆に、指定しなければ控えめ。オンボーディングのコード例には `sendDefaultPii` がなく、IPは送らないと思い込んだが、間違いだった。地域（`user.geo`）はサーバー側で付き、SDKでは消せなかった
- **まとめ方（グルーピング）は、Sentryに任せきれない**: 既定は構造（関数名とモジュール、例外の型）でまとめ、さらに似たIssueに自動でまとめることもある。同じ障害で何件になるかが決まらないものは、fingerprintで自分で決める（Opsgenieの `alias` と同じ考え方）
- **ソースマップは、配る前にアップロードしておく**: 後からアップロードしても、すでに届いたイベントは解析し直されない
- **リリースがあると「再発」を正しく判定できる**: 古いリリースのまま開いている画面からのエラーでは開き直さず、直したはずのリリースで起きた時だけ再発にする
- **バンドルサイズ**: エラーだけで約1.4倍、トレースも入れると約1.7倍（223 kB → 386 kB）。DSNが空でもSDKはバンドルに入る

### 振り返り

ステップ1〜7を1日（2026-10-11）で進めた。day11の反省どおり、手順を先に渡して、Sentryの画面で1つずつ一緒に確かめる形にした。予想と違う結果（IPが既定で送られる・CA証明書がなくて届かない・同じ障害が2件に分かれる・api停止がどこにも出ない）が、どれも学びになった。手元にgolangci-lintを入れていなかったので、CIで初めてlintのエラーに気づいた（`go run .../golangci-lint@v2.14.0` で手元でも確かめられる）。

### 後片付け（2026-10-11）

- sentry.ioの組織（`mtkhash`）とプロジェクトは残す（無料プラン。14日間の試用が終わると無料枠になる）
- `day006/.env` に `SENTRY_AUTH_TOKEN`（Organization Token）と `SENTRY_TEST_ROUTES=true` が残っている。使わなければ、トークンはSentryの画面で無効にし、`.env` から消す
- 手元のday006のコンテナは `docker compose stop` で止めた

## 確かめたいこと（着手前に書いたもの）と結果

- day9の3パターン（DB停止・DBが固まる・api停止）が、Sentryにどう出るか。特にapi停止（nginxが502を返し、apiには届かない）は、フロントのSentryでしか拾えないはず
  - → DB停止は、既定ではハンドラーごとに分かれかけ、Sentryが一部を自動でまとめて2件になった。fingerprintで1件にした（ステップ6）。api停止は、フロントがエラーを受け止めて画面に出すだけなので、**フロントのSentryにも出なかった**。自分で送るようにして拾えた（ステップ6）。DBが固まる（`docker compose pause db`）は試していない
- ユーザー操作の失敗（ボタンを押して何も起きない）は、ログにもSentryにも出ないことがある。どこまで拾えるか
  - → 捕まえた失敗は、自分で送らない限り残らない。4xx（`POST 400`）はIssueにはならないが、Breadcrumbsに `warning` として残り、別のエラーが起きた時の経緯として見える（ステップ2・6）
- 送る情報に個人情報（入力したURL、IPアドレス）が含まれないか。`sendDefaultPii` や `beforeSend` で削る
  - → 入力したURL（POSTの本文）は、フロントのBreadcrumbsにもGoのイベントにも載らなかった。IPアドレスは、フロントのv11の既定では送られた。`sendDefaultPii` はv11でなくなり、`dataCollection.userInfo: false` で消えた。地域（`user.geo`）はサーバー側で付き、消せなかった（ステップ2）。Goは既定で控えめ（ステップ4）
- SDKを入れた後のバンドルサイズの増え方（Viteのビルド出力で比べる）と、day7のDependabot・`govulncheck` の対象が増えること
  - → 223 kB → 318 kB（エラーのみ）→ 386 kB（トレースも）。Goのモジュールは102 → 106個、`govulncheck` は問題なし（ステップ2・4・7）。npmには `@sentry/react` と `@sentry/vite-plugin`（`sentry-cli` のバイナリを含む）が増え、Dependabotの対象になる
- day8のE2EテストやCIで、Sentryに不要なイベントを送らないようにする（DSNを空にする・`environment` で分ける）
  - → CIには `.env` がないので、DSNが空になり送らない（ソースマップも作らない）。手元で `.env` がある状態でE2Eを動かすと `production` として送ってしまう（対策はしていない）
- SentryはOTelのデータを受け取れるか（day10の計装を使い回せるか）
  - → 確かめていない。apiのトレースにDBのspanが入らないのは、DBの計装がOTelだから（ステップ7）

## メモ

- 題材はday6（web: nginx + React / api: Go + pgx / db: PostgreSQL 18）。day9のslogのJSONログとrequest_idが前提
- **LGTM・Elastic・Sentryの違い（ステップ8の比較表の下書き。2026-10-11）**:
  - LGTM（day10）は、ログ・メトリクス・トレースを時系列のデータとしてためて、数や傾向（エラーの件数・p95のレイテンシ・最後に成功した時刻）を集計し、しきい値でアラートにする。100件のエラーのログは100行のままで、1件ずつ「対応済み」にする仕組みはない
  - Sentryは、同じ原因の例外を1件のIssueにまとめ（グルーピング）、新規・解決済み・再発・無視の状態と、リリースを付けて、直るまで追う。1件ごとに、直すための情報（コードの行・直前の操作・ブラウザやOS）が付く。ブラウザの中のエラーも拾える（day10のLGTMはnginxとapiまで）
  - 境界は重なってきている（SentryにもLogging・Tracing・Metricsがあり、LGTMでもエラーのログを数えればアラートにできる）
  - Elastic（KibanaでIISのログを見る、のような使い方）は、LGTMの「L（ログ）＋G（画面）」に当たる（Elasticsearch ≒ Loki、Kibana ≒ Grafana）。Elasticsearchは中身を全文検索できるようにインデックスし、Lokiはラベルだけをインデックスする。IISのアクセスログにはステータス・URL・処理時間（`time-taken`）があるので、Kibanaで集計すればメトリクスに近いものも作れる。ただし残るのは「500を返した」という結果までで、例外のスタックトレース（アプリが別に書いていなければ）と、ブラウザの中のエラーは残らない
  - Sentryで減るのは「どこで起きたか」を突き止める手間（ログを時刻で探す → 再現 → デバッガー）で、本番でしか起きない・報告されないエラーに効く。「なぜ起きたか」（値がなぜ `null` だったか）・変数の値（ブラウザのSDKは送らない）・例外にならないバグ（計算の間違い・押しても何も起きない）は、引き続き自分で調べる
- アイデアメモの「Google Analytics（GA4）」は「ユーザーが何をしたか」、Sentryは「何が壊れたか」。GA4は公開URLが必要なので今回は範囲外
