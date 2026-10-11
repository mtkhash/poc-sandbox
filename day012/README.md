# day12: Sentry（エラー監視）

day6のURL短縮サービスのフロント（React）とAPI（Go）にSentryのSDKを組み込み、**「何が壊れたか」を、スタックトレース・発生環境・直前の操作つきで集めて通知させる**。day9（ログ）・day10（OTel + LGTM）が「中で何が起きているかを見る」道具なのに対し、Sentryは「エラーを1件ずつの問題（Issue）としてまとめ、誰かが対応するまで追う」道具という役割の違いを整理する。

## ステータス

進行中（2026-10-11〜）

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
3. **ソースマップ**: ビルド後のminifyされたJSのままだと、スタックトレースが読めないことをまず確認する。次にソースマップをアップロードして元のTypeScriptの行に対応付ける。アップロードはGitHub Actions（day6のCI）に組み込み、ソースマップ自体はnginxで公開しない（ビルド成果物から消す）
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
- **画面のSDKの組み込み手順（Configure React SDK）はそのまま実施しない**: コード例ではDSNが直書きで、`tracesSampleRate: 1.0`・`tracePropagationTargets: ["localhost", /^https:\/\/yourserver\.io\/api/]` も例のまま。DSNは環境変数で渡し、送る範囲は自分で決める（ステップ2）。コード例には `sendDefaultPii` は入っていなかった

DSNの形は `https://<公開鍵>@o<organizationのID>.ingest.us.sentry.io/<プロジェクトのID>`。公開鍵はイベントを送るだけの鍵で、Issueを読んだり設定を変えたりはできない。DSNは `day006/.env`（`SENTRY_DSN_WEB`・`SENTRY_DSN_API`、gitの対象外。見本は `day006/.env.example`）に置いた。秘密ではないが、知っていれば誰でもイベントを送れて無料枠を使われるので、リポジトリには置かない。Composeは同じフォルダの `.env` を自動で読む

## 確かめたいこと

- day9の3パターン（DB停止・DBが固まる・api停止）が、Sentryにどう出るか。特にapi停止（nginxが502を返し、apiには届かない）は、フロントのSentryでしか拾えないはず
- ユーザー操作の失敗（ボタンを押して何も起きない）は、ログにもSentryにも出ないことがある。どこまで拾えるか
- 送る情報に個人情報（入力したURL、IPアドレス）が含まれないか。`sendDefaultPii` や `beforeSend` で削る
- SDKを入れた後のバンドルサイズの増え方（Viteのビルド出力で比べる）と、day7のDependabot・`govulncheck` の対象が増えること
- day8のE2EテストやCIで、Sentryに不要なイベントを送らないようにする（DSNを空にする・`environment` で分ける）
- SentryはOTelのデータを受け取れるか（day10の計装を使い回せるか）

## メモ

- 題材はday6（web: nginx + React / api: Go + pgx / db: PostgreSQL 18）。day9のslogのJSONログとrequest_idが前提
- アイデアメモの「Google Analytics（GA4）」は「ユーザーが何をしたか」、Sentryは「何が壊れたか」。GA4は公開URLが必要なので今回は範囲外
