# 101projects

2026-09-21〜2026-12-30 の間、筋トレのようにアプリ開発と検証を続けるプロジェクト集。1つの取り組みごとに `dayNNN/`（3桁のゼロ埋め）を作り、何をして何が分かったかを各 `dayNNN/README.md` に残す。題材は都度対話で決める。

## 読み方

- **各 day**: 下の Log から `dayNNN/README.md` を開く。測った数値・比較の表・再現の要点だけを書いている
- **育てるアプリ**: 主軸の構成の SNS（[products/sns/](products/sns/README.md)。Next.js の BFF ＋ Go の API ＋ PostgreSQL）は day25 から同じコードを育てている。その day の時点のコードはタグ `dayNN` で見る（`git diff day25..day26 -- products/sns/`）
- **これからの案**: [IDEAS.md](IDEAS.md)（予定と、未着手のアイデア）。SNS に足す案は [products/sns/README.md の「改善案」](products/sns/README.md#改善案未着手)
- **進め方のルール**: [AGENTS.md](../AGENTS.md)

## 主軸の構成

**SPA ＋ Go の API** を基本にする。Go がブラウザとの Cookie のセッションを持ち、SPA と Go を同じサイトに置く（`SameSite` が効き、CORS が要らない。day19 は別オリジンにして CORS と CSRF で苦労した）。

```
ブラウザ（SPA）──Cookie・JSON──▶ Go の API ──▶ PostgreSQL
```

day25 で Next.js の BFF を挟んだ（ブラウザ → Next.js → Go）が、BFF が認証の状態を持つと、つなぎ目の仕事（セッションの表・暗号化・401 の後の更新・作り置きの消し方）が増えて重かった。BFF は、外部の IdP のトークンで別の API も呼ぶ時、裏の API が複数ある時、SSR・SEO が大事な時、API を複数の画面のプロジェクトが共有する時だけ使う。SNS（`products/sns/`）は BFF のまま育てる（理由は [ADR-0001](products/sns/docs/adr/0001-bff.md)）。

どちらの形でも、API（Go）がデータ・業務の決まり・権限・約束（OpenAPI）を持ち、画面の側は画面・言葉・画面のための組み立てを持つ。画面の側に業務の決まりや権限の判断が入り始めたら、線を越えた合図。

## Log

| Day | 内容 |
|-----|------|
| [day1](day001/README.md) | 進捗トラッカー |
| [day2](day002/README.md) | 天気アプリ（外部 API） |
| [day3](day003/README.md) | ファイルアップローダー（EC2 + nginx + S3 / GCE + GCS） |
| [day4](day004/README.md) | QR コード生成 API（Docker・Go・GitHub Actions） |
| [day5](day005/README.md) | コンテナのクラウド実行（ECS Fargate / Cloud Run）と Terraform |
| [day6](day006/README.md) | URL 短縮（React + Go + PostgreSQL / Compose） |
| [day7](day007/README.md) | 依存関係とセキュリティ（govulncheck・Trivy・Dependabot・Actions のハードニング） |
| [day8](day008/README.md) | E2E テスト（Playwright + CI） |
| [day9](day009/README.md) | Linux のログ（journald・logrotate → コンテナ → 構造化ログ） |
| [day10](day010/README.md) | OpenTelemetry + LGTM（トレース・ログ・メトリクス・アラート） |
| [day11](day011/README.md) | cron とバッチ（多重起動の防止・区切った削除・デッドマンスイッチ） |
| [day12](day012/README.md) | Sentry（ソースマップ・リリース・fingerprint） |
| [day13](day013/README.md) | day1 の DB 化（Supabase の RLS / Firebase のルール） |
| [day14](day014/README.md) | 掲示板 API と OpenAPI（仕様が先・生成・Postman・oasdiff） |
| [day15](day015/README.md) | Web スタック 1: CGI（Perl） |
| [day16](day016/README.md) | Web スタック 2: LAMP |
| [day17](day017/README.md) | Web スタック 3: LEMP（nginx + PHP-FPM） |
| [day18](day018/README.md) | Web スタック 4: MVC（Laravel・Rails・Django） |
| [day19](day019/README.md) | Web スタック 5: MEAN / MERN |
| [day20](day020/README.md) | Web スタック 6: Jamstack（Astro） |
| [day21](day021/README.md) | Web スタック 7: サーバーレス＋BaaS（Next.js + Supabase） |
| [day22](day022/README.md) | Web スタック 8: フルスタック TypeScript（T3） |
| [day23](day023/README.md) | 認証・認可（セッション・JWT・GitHub OAuth・securitySchemes） |
| [day24](day024/README.md) | day1 の React 化 |
| [day25](day025/README.md) | SNS: Go の API ＋ Next.js の BFF |
| [day26](day026/README.md) | SNS: トレースでつなぐ（OpenTelemetry） |
| [day27](day027/README.md) | SNS: 外向けの API（API キー・回数の制限・版の管理） |
| [day28](day028/README.md) | SNS: Claude API（荒らしの判定・要約） |
| [day29](day029/README.md) | SNS: Google でログイン（OIDC） |
| [day30](day030/README.md) | SNS: CI のセキュリティ（gitleaks・Semgrep・SBOM・provenance） |
| [day31](day031/README.md) | SNS: パスワードのアカウントを守る（回数の制限・漏えい済み・リセット） |
| [day32](day032/README.md) | SNS: メールの確認と、止めたらすぐ効くトークン |
| [day33](day033/README.md) | SNS: 開発者向けドキュメント（Docusaurus と Starlight） |
| [day34](day034/README.md) | SNS: Go を複数台に（Redis の回数の制限・台が落ちた時） |
| [day35](day035/README.md) | SNS: 内部アーキテクチャ（core と adapter） |
| [day36](day036/README.md) | SNS: モジュラーモノリス |
| [day37](day037/README.md) | SNS: MCP サーバー |
| [day38](day038/README.md) | SNS: 2段階認証（TOTP・パスキー） |
| [day39](day039/README.md) | 共同編集（段落ごとの後勝ち・Yjs） |
| [day40](day040/README.md) | Rust の CLI（ログの集計を Go と比べる） |
| [day41](day041/README.md) | WebAssembly（画像の加工を JS・Rust・Go とサーバーで比べる） |
| [day42](day042/README.md) | メッセージング（NATS JetStream・ACK と再送・冪等・DLQ・outbox） |
| [day43](day043/README.md) | レプリケーションと冗長化（同期と非同期・昇格・Patroni） |
| [day44](day044/README.md) | 分散 DB（CockroachDB・区間と窓口・1台／2台が落ちた時） |
| [day45](day045/README.md) | システムコールを覗く（strace・fd・epoll・Close 忘れの漏れ） |
| [day46](day046/README.md) | Claude Code のカスタマイズ（フック・スキル・サブエージェント） |
| [day47](day047/README.md) | 2相コミットと分散ロック（PREPARE TRANSACTION・outbox と Saga・フェンシングトークン） |
| [day48](day048/README.md) | ジェネラティブアート（p5.js・noise・パーティクルとフレームレート・止め方） |
| [day49](day049/README.md) | ゲームの基本（固定のタイムステップ・すり抜けと掃引・入力のバッファ・リプレイ） |
| [day50](day050/README.md) | ブランドサイト（CSS の scroll-driven animations と GSAP・メインスレッドを止めた時・View Transitions） |
| [day51](day051/README.md) | ベクトル検索（pgvector・文字列の検索との比較とハイブリッド・HNSW・RAG） |
| [day52](day052/README.md) | 全文検索（Solr・Elasticsearch・Kibana・BM25・PostgreSQL の索引・ファセット・更新の反映） |
| [day53](day053/README.md) | ログの集約（Elasticsearch + Kibana と Loki・索引とラベル・欠け方・画面・保持） |
| [day54](day054/README.md) | コーポレートサイト（WordPress・Astro + Strapi・Next.js の ISR・ヘッドレス WordPress。公開・予約・IR・集中・問い合わせ） |
| [day55](day055/README.md) | SNS: 画像の添付（presigned PUT・隔離と書き直し・デコード爆弾・EXIF と向き・使われていない画像を消す・鍵アカウントと署名した GET） |
| [day56](day056/README.md) | SNS: リアルタイムの知らせ（SSE と WebSocket・切れた時の出し直し・Redis の pub/sub で Go を2台に・cacheHandlers で Next.js を2台に・画面の代表のタブ） |
| [day57](day057/README.md) | SNS: 負荷をかけて遅い所を探す（k6・p95/p99・開いたモデル・pprof・索引・argon2id への移行・同時のハッシュの絞り） |
| [day58](day058/README.md) | SNS: PostgreSQL のレプリカ（書いた直後に見えない・sticky と LSN と remote_apply・読み取りを逃がす・replica が落ちた時） |
| [day59](day059/README.md) | SNS: 止めずに出す（graceful shutdown・Node と keep-alive・expand/contract と lock_timeout・CSP の nonce と殻・層ごとの上限と Cookie） |
| [day60](day060/README.md) | SNS: 退会とセッションの終わり（モジュールをまたぐ削除・戻したら消し直す台帳と暗号シュレッディング・派生データの保持期間・nonce の使用済みと Back-Channel Logout・2段目でほかのセッションを止める） |
| [day61](day061/README.md) | DB への接続のしかた（Unix ソケットと TCP・通り道で変わる認証・sslmode と偽のサーバー・DSN の各項目・Cloud SQL の Auth Proxy と IAM 認証） |
| [day62](day062/README.md) | 送っている中身を覗く（tcpdump・tshark、PostgreSQL の接続と SCRAM、TLS の開始と HelloRetryRequest・direct、PREPARE と手元での埋め込み、MySQL の caching_sha2_password） |
| [day63](day063/README.md) | 接続プールとキャンセル（database/sql の既定・足りない時の待ちと max_connections・PHP-FPM と Puma・PgBouncer の transaction モード・context で止まるか） |
| [day64](day064/README.md) | SNS: SPOF と冗長化（部品を1つずつ落とす・LB のつなぐ待ち・HAProxy の能動的なヘルスチェック・トークンの世代の覚え置きと読むだけの縮退・往復の遅れ・ポストモーテム） |
| [day65](day065/README.md) | 社内検索のチャットボット（PDF の抽出と康熙部首の字・ES の BM25＋kNN＋RRF と num_candidates・閲覧権限の filter・search_result で出典つきの答え・ハッシュでの差分の更新・Haiku と Opus・問いのログからの評価） |
| [day66](day066/README.md) | eval（SNS の要約を 20 場面で流す・コードの規則・Opus と Haiku の審判の点と二択・位置と長さの偏り・プロンプトの A/B と A/A の揺れ・モデルを呼ばない CI と promptfoo） |
| [day67](day067/README.md) | SNS: AI の API の残り（プロンプトキャッシュ・要約のストリーミングとスキーマの順番・unchecked の判定し直し・サーキットブレーカー・人の確認の画面） |
| [day68](day068/README.md) | SNS: MCP の認可（SNS を OAuth の認可サーバーに・PRM・CIMD と DCR・トークンの交換）・リソース・プロンプト・MCP Apps・OpenAPI から道具を自動で作る |
| [day69](day069/README.md) | プロンプトインジェクション（罠が効く条件・区切りとエスケープ・datamark と base64 の refusal・表示名の経由・道具の結果と二段目・ignoredPostIds の欄・判定に足す1行の副作用） |
| [day70](day070/README.md) | GraphQL（day14 の掲示板を gqlgen で・スキーマで守れる決まり・N+1 と DataLoader の wait・REST との往復とバイト・重いクエリと複雑さの点数） |
| [day71](day071/README.md) | gRPC / Connect（day14 の掲示板を connect-go v2 で・protovalidate で守れる決まり・3つの話し方のバイトと状態コード・ストリームと HTTP/1.1・ブラウザのプリフライト・番号と名前の互換性と buf breaking） |
| [day72](day072/README.md) | 決済（Stripe の sandbox・success_url と webhook の順・SDK と API の版のずれ・署名とリプレイ・受け手の冪等と状態の条件・Idempotency-Key・送り直しの間隔と打ち切り・突き合わせ） |
| [day73](day073/README.md) | エッジ（Cloudflare Workers ＋ D1/KV と Cloud Run・デプロイの時間・冷えた起動・置き場所と targeted・D1 の往復と KV の古い値・CPU 10ms の上限） |
| [day74](day074/README.md) | SNS: フィーチャーフラグとカナリア（OpenFeature＋flagd・環境変数との効くまで・ハッシュの割り振りと並べ方・lb の重みと Authorization での固定・絞って気づく・戻す速さ・猶予と既定値・片付けの順） |
| [day75](day075/README.md) | GitHub Actions 以外の CI（GitLab・CircleCI・Cloud Build で同じパイプライン・手元の再現の道具・機械の大きさとキャッシュ・OIDC と既定のサービスアカウント・Postman CLI で見つかる壊れ・Dev Containers） |
| [day76](day076/README.md) | 守りの残り（gitleaks を git と Claude Code のフックで・依存の棚卸しと GHCR の保持・distroless・cosign の署名と付け替え・BFF からだと証明するトークンと mTLS と中継） |
| [day77](day077/README.md) | 監視ツールの比較表（OTel の計装を1回書いて LGTM・Elastic・Sentry・GCP に配る・計装なしの Cloud Run・送り先が止まった時の欠け方・OTLP では動かない Issue と APM と Error Reporting・アラートの発火まで） |
| [day78](day078/README.md) | GA4（送った側と数えた側を並べる・page_view の印と離れる時の1回・ヘッドレスはボットで 0 件・5 秒溜めるまとめ送り・UTM とセッション・SPA の履歴の変化と二重・同意モードの ping は画面に出ない） |
| [day79](day079/README.md) | マイクロサービス（EC の注文を3サービスと DB 3つに・ホップと DB の往復・トレースの切れ方とスパンの重さ・落ちた時と遅い時・タイムアウトは「分からない」・取り消しの追い越しと突き合わせ・outbox・REST と gRPC のバイト・黙って壊れる互換と buf breaking） |
| [day80](day080/README.md) | ブランドサイト: 3D とシェーダー（Three.js と R3F・GLSL・文字の演出・Lenis と Motion） |
| [day81](day081/README.md) | 悪条件でも使える UI（遅い回線と hydration・JS の前に押す・瞬断の投稿と Idempotency-Key・送り直しと下書き・useOptimistic） |
| [day82](day082/README.md) | オウンドメディアの SEO（Astro と SPA を JS なし・ありで読む・OGP と OG 画像・JSON-LD の `</script>`・重複 URL と soft 404・サイトマップの lastmod・Lighthouse の simulate と devtools） |
| [day83](day083/README.md) | アフィリエイト（3 役を別のサイトで立てる・ASP の cookie と JS の cookie とサーバーの cookie＋S2S・Playwright の Firefox と WebKit の追跡防止・ブロッカー・再読み込みの二重とクッキースタッフィングと Sec-Fetch-Dest・Referer と rel=sponsored） |
| [day84](day084/README.md) | はてなブログと WordPress の運用（AtomPub で下書き・WP の REST とアプリパスワード・Markdown の扱いと `<b>` の漏れ・イメージを替えても本体が替わらない・更新中の 503 と .maintenance・xmlrpc の multicall と limit_req・別 URL への復元と search-replace・fastcgi_cache で約14倍） |
| [day85](day085/README.md) | アクセシビリティ（axe・キーボードだけ・アクセシビリティツリー・知らせ・狭い幅） |
| [day86](day086/README.md) | データ分析（DuckDB・Parquet と PostgreSQL・列の形の大きさと ID・集計の速さとメモリ・並び順と min/max と BRIN・1 行と 1 人分の削除・ATTACH と書き出し・同じ CPU の取り合い） |
| [day87](day087/README.md) | デスクトップアプリと PWA（SNS を PWA に・Tauri と Electron の shell の大きさとメモリ・preload と capability の境界と CSP・quarantine と Gatekeeper・asar の改ざん・Squirrel.Mac と updater の鍵・cask の zap と pkg） |
| [day88](day088/README.md) | スマホアプリ（SNS のクライアントを SwiftUI と React Native で・.app の大きさと OpenAPI の生成・システムのブラウザと PKCE と Safari の Cookie の共有・AsyncStorage と URLCache の平文・起動とメモリ・@SceneStorage の書く時機・JS の改ざんと OTA・simctl push と aps-environment） |
| [day89](day089/README.md) | SNS: Go の API の構造の残り（domain・集約・CQRS・薄い機能・middleware の順番） |
| [day90](day090/README.md) | SNS: 非機能要件を後から書く（画面の上限・error budget・WAL の保管と RPO・復元訓練と鍵の取り違え・データの分類と再識別） |
| [day91](day091/README.md) | SNS: テスト計画と線引き（見える範囲のデシジョンテーブルと全組合せ・わざと入れたバグ・ペアワイズと masking・gremlins・直した不具合の層） |
| [day92](day092/README.md) | Four Keys と ADR（PR・Actions から計算・数え方で動く頻度・CI の外の失敗・待ちと中断・判断の記録の残り方・完了の定義の検査） |
| [day93](day093/README.md) | 公開の前の検査（gitleaks と trufflehog の重なり 0・コミットの作者のメール・filter-repo で全部のハッシュと指紋が変わる・PR の ref に元のコミットが残る・Rulesets・LICENSE と依存のライセンス） |
| [day94](day094/README.md) | ポートフォリオサイト（外部フォントが転送量の 99%・push から公開まで 46 秒・サブドメインの証明書まで 33 秒・CDN の MISS と query の無視） |
| [day95](day095/README.md) | SNS: メールを本番で届ける（SES の DKIM まで 54 秒・SMTP で 1 通 309ms・既定の MAIL FROM では SPF が揃わない・署名の設定は数分ずれる・bounce と苦情を SQS で受けて止める・自動返信は Transient） |
