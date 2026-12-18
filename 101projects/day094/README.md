# day094: ポートフォリオサイト（www を Astro と GitHub Pages で作り直す）

ステータス: 完了

既存の private リポジトリ mtkhash/www（素の HTML/CSS/JS で作りかけ）を、Astro で作り直して GitHub Pages に置き、Route53 で取ってあるドメインのサブドメイン `www` で公開する。作業は www リポジトリで行い、ここには README と計測のスクリプトだけを置く。

前提として決めたこと:

- 会社員の経験者は、職務経歴書で評価されることがほとんど。サイトは、職務経歴書に書く URL を 1 つ用意するだけの最小限の 1 ページにする。101projects は載せない
- コミットのメールアドレス: www の 19 コミット・poc-sandbox の全コミットとも、author と committer は `users.noreply.github.com` か `github.com`（画面からマージした時）だった。PR にはメールアドレスが出ない。別のリポジトリを作る理由にはならないので、www をそのまま使う（Free プランの Pages は公開リポジトリが必要なので、公開に変える）
- サブドメインは無料。既存のホストゾーンに CNAME を 1 行足すだけで、apex は day96 のメールなどのために空けておく

進め方: 1=Astro で作り、旧サイトと転送量を比べる、2=Actions で Pages に公開する、3=Route53 でサブドメインと HTTPS を設定する、4=応答のヘッダーと TTFB を測る

## 置き場所の比較

| | GitHub Pages | S3 + CloudFront | Amplify Hosting | Cloudflare Pages |
|---|---|---|---|---|
| お金 | 無料 | 月数十円 | 月数十円〜（ビルドの分数） | 無料 |
| 作る手間 | 小（Actions と DNS） | 大（OAC・ACM（us-east-1）・ディストリビューション） | 中 | 小（DNS を移すのが筋） |
| 自由度 | `max-age=600` 固定・ヘッダーを付けられない | ヘッダー・キャッシュ・WAF を設定できる | 中 | `_headers` で設定できる |
| 条件 | Free プランは公開リポジトリだけ | AWS | AWS | DNS を Cloudflare に移す |

1 ページで更新も少ないので、GitHub Pages にした。

## ステップ1: Astro で作り、旧サイトと転送量を比べる

Astro 7.5.2 で 1 ページを作った。フォントはシステムフォント（`system-ui, "Hiragino Sans", "Noto Sans JP", "Yu Gothic UI"`）、アイコンはインラインの SVG にした。`astro build` の出力は `index.html` 3.3KB（CSS はインライン）と `favicon.svg` だけで、JS は 0 バイト。`npm audit` は moderate を 4 件出した（`css-what`）が、ビルドの時だけ使う依存なので、配るファイルには入らない。

[measure-transfer.mjs](measure-transfer.mjs)（Playwright と CDP の `encodedDataLength`。ローカルは gzip で配る）で、初めて開いた時の転送量を数えた。

| | 旧サイト | 旧サイト（アイコンを 1 つ表示） | 新サイト |
|---|---|---|---|
| リクエスト | 16 件 | 17 件 | 1 件 |
| 合計 | 330.5 KB | 4,271 KB | 1.6 KB |
| 内訳 | Google Fonts の CSS 89KB・Noto Sans JP 10 ファイル 237KB・自分のファイル 3KB | ＋ Material Symbols 3,941KB | HTML のみ |

- 転送量の 99% は `<head>` で読む外部のフォントだった。自分で書いたファイルは、旧 3KB・新 1.6KB で大差がない
- Noto Sans JP は unicode-range ごとに分けた woff2 を、使う文字の分（10 個）だけ取る。CSS も 3 つの太さぶんの `@font-face` が並んで 89KB ある
- Material Symbols は、旧サイトではアイコンが常に `display-none`（外す処理がない作りかけ）なので、0 バイトだった。ブラウザーは、そのフォントで描く文字が画面に出た時にだけフォントを取る。アイコンを 1 つ表示させると（`SHOW_ICON=1`）、4 軸を全範囲で指定した variable font の 3.9MB を丸ごと取る
- この差を生んだのは Astro ではなく、外部フォントをやめたこと。払うのは、OS によって字形が変わること

## ステップ2: GitHub Actions で Pages に公開する

www を公開に変え、Pages の Source を GitHub Actions にした（`gh api -X POST repos/mtkhash/www/pages -f build_type=workflow`）。workflow は build（checkout → setup-node → `npm ci` → `astro build` → upload-pages-artifact）と deploy（deploy-pages）の 2 つの job で、actions は SHA で固定した。[time-deploy.sh](time-deploy.sh) で、push してから URL が新しい中身を返すまでを測った。

| | 初回 | 2 回目（npm のキャッシュあり） |
|---|---|---|
| push から公開まで | 61 秒 | 46 秒 |
| build: runner を待つ | 20 秒 | 8 秒 |
| build: 実行（うち `npm ci`・`astro build`） | 23 秒（5 秒・1 秒） | 18 秒（4 秒・1 秒未満） |
| deploy: runner を待つ | 8 秒 | 10 秒 |
| deploy: 実行（deploy-pages） | 9 秒 | 10 秒 |

- 時間の多くは runner を待つ時間と、job ごとの準備・後片付けだった。ビルドそのものは 1 秒
- deploy-pages が終わった時には、もう新しい中身が返った。CDN への反映を待つ時間はない
- 応答は `cache-control: max-age=600`、`x-served-by: cache-nrt-…`（Fastly の成田）
- ドメインを設定する前の URL は `/www/` のサブパスなので、ルートの `/favicon.svg` を指す favicon は 404 になる（ステップ3で直る）
- 公開にした時点で Dependabot が moderate を 3 件出した（ステップ1の `css-what` と同じ、ビルドの時だけ使う依存）

## ステップ3: Route53 でサブドメインを Pages に向け、HTTPS にする

ドメインは Route53 で登録した `mtkhash.com`（ホストゾーンは NS と SOA だけだった）。次の順で設定した。

1. GitHub のプロフィールの Settings → Pages → Verified domains に `mtkhash.com` を足す（アカウントの単位。API はない）
2. Route53 のコンソールでレコードを 2 つ作る: TXT `_github-pages-challenge-mtkhash`（値は `"` で囲む）と CNAME `www` → `mtkhash.github.io`。どちらも TTL 300、Alias はオフ（Alias は AWS の中の資源しか指せない）
3. 権威サーバー・1.1.1.1・8.8.8.8 で引けるのを確かめてから、GitHub で Verify
4. リポジトリに Custom domain を設定する（`gh api -X PUT repos/mtkhash/www/pages -f cname=www.mtkhash.com`）

[time-cert.sh](time-cert.sh) で、4 から HTTPS が証明書の検証つきで 200 を返すまでを測った。

| 経過 | `https_certificate.state` | `https://www.mtkhash.com/` |
|---|---|---|
| 1 秒 | なし | 000（TLS の検証で失敗） |
| 12 秒 | authorized | 000 |
| 22 秒 | approved | 000 |
| 33 秒 | approved | 200 |

- 33 秒で開けた。DNS と所有確認を先に済ませたので、GitHub の最初の確かめで通った
- 証明書は Let's Encrypt（`CN=YR2`）、SAN は `www.mtkhash.com` だけ、有効期間は 90 日。更新は GitHub がする
- `https_enforced=true` にしても、HTTP は 200 のままだった。次の公開（push）の後に、`http://` から `https://` への 301 になった
- `https://mtkhash.github.io/www/` は `http://www.mtkhash.com/` への 301 で、そこからさらに `https://` への 301 になる（2 回の転送）
- サブドメインのレコードを足しただけなので、追加の費用はない。apex（`mtkhash.com`）は空いたまま

## ステップ4: 応答の中身を測る

[measure-timing.sh](measure-timing.sh)（`curl -w` を毎回起動して新しい接続で 10 回。単位 ms）で、`https://www.mtkhash.com/` の内訳を測った。

| | DNS | TCP | TLS | 待ち（最初の 1 バイトまで） |
|---|---|---|---|---|
| 中央値（HIT、10 回） | 5.0 | 8.2 | 14.9 | 9.8 |
| 最初の 1 回（MISS） | 90.5 | 8.2 | 17.4 | 189.9 |

- HIT の時は、どれも 5〜15ms で差が小さい。TCP は 1 往復（成田の拠点まで約 8ms）。TLS 1.3 は 1 往復と証明書の検証で約 15ms。待ちは 1 往復とほぼ同じで、拠点が即答している
- MISS の時は、待ちが 190ms になった。拠点が GitHub の origin まで取りに行く分。DNS も、OS のキャッシュが切れていると CNAME をたどって 90ms かかった
- キャッシュは `max-age=600` で、最初の 1 回は前の計測から 10 分以上たっていたので MISS だった。訪れる人が少ないサイトでは、多くの人が MISS の方の時間を見ることになる
- 毎回ちがうクエリ（`?nocache=…`）を付けても 10 回とも HIT だった。Pages の CDN は、キャッシュの鍵にクエリを含めない
- ヘッダー: TLS 1.3・HTTP/2、`server: GitHub.com`、`via: 1.1 varnish`、`x-served-by: cache-nrt-…`。HSTS・CSP などのセキュリティのヘッダーはなく、付けることもできない

## 後片付け

- 一時的な構成は作っていない。残るのは www リポジトリ（公開）・Pages・Route53 の TXT と CNAME
- Playwright の Chromium（headless shell v1260）を `~/Library/Caches/ms-playwright` に入れた

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| 外部フォントをやめると転送量はどれだけ減るか | 330.5KB → 1.6KB。アイコンのフォントを 1 文字出すと 4,271KB |
| push から公開まで何秒か | 初回 61 秒・2 回目 46 秒。多くは runner を待つ時間 |
| サブドメインの証明書が出るまでどれくらいか | 33 秒（DNS と所有確認を先に済ませた場合） |
| 新しい接続の内訳で何が長いか | HIT ではどれも 5〜15ms。MISS では待ちが 190ms |
