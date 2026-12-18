# day82 オウンドメディアの SEO

同じ記事 12 本（[content/posts/](content/posts/)、[tools/gen-content.mjs](tools/gen-content.mjs) で作る）を、A=Astro（ビルドで記事ごとに HTML。day20 と同じ形）と B=Vite + React 19 の SPA（`index.html` 1 枚、react-router。day19 と同じ形）で作り、クローラー・SNS のカードから見た違いを測る。

ステップ: 1=クローラーが見る HTML、2=OGP と SNS のカード、3=構造化データ、4=サイトマップ・robots・canonical・404、5=Lighthouse、6=まとめ

```sh
cd day082 && npm install && (cd astro && npm install && npm run build) && (cd spa && npm install && npm run build)
node tools/serve.mjs astro/dist 4321 &        # 静的ファイル。ないものは 404
node tools/serve.mjs spa/dist 4322 --spa &    # どの URL にも index.html を 200（SPA の普通の設定）
node tools/serve.mjs spa/dist 4323 --spa-head &   # 同じだが、記事の URL なら head だけ差し替える（ステップ2 の B'）
node tools/step1.mjs && node tools/step2.mjs && node tools/step3.mjs && node tools/step4.mjs
CHROME_PATH=… ./tools/step5.sh                                           # Lighthouse（simulate）
CHROME_PATH=… LH_TAG=-devtools LH_FLAGS=--throttling-method=devtools ./tools/step5.sh
```

## ステータス

完了

## ステップ1: クローラーが見る HTML

12 本の記事を、`fetch`（JS なし。SNS のカードのクローラー・Google の取ってくる段階と同じ）と Playwright の Chromium（JS あり。Google の描く段階と同じ）で読み、記事ごとの題・説明・本文の目印・ほかの記事へのリンクが取れたページを数えた（[tools/step1.mjs](tools/step1.mjs)）。

| | 題 | 説明 | 本文 | リンク | 4 つとも |
|---|---|---|---|---|---|
| A JS なし | 12 | 12 | 12 | 12 | 12 |
| A JS あり | 12 | 12 | 12 | 12 | 12 |
| B JS なし | 0 | 0 | 0 | 0 | 0 |
| B JS あり | 12 | 12 | 12 | 12 | 12 |

- B の HTML はどの URL でも同じ 315 字（題は「手元メディア」1 種類、`<div id="root">` は空）。JS は 308.6KB（gzip 95.9KB）で、記事の中身も JS に入っている
- B でも JS を動かせば A と同じになる。React 19 が部品の中の `<title>`・`<meta>` を `<head>` に移すため。ただし `index.html` の `<title>` は消えず、`<head>` に `<title>` が 2 つ並ぶ（React のものが先なので `document.title` は記事の題）。`<Link>` は普通の `<a href>` を書くので、リンクもたどれる
- 違いは「JS を動かすかどうか」だけで決まる。JS を動かさない読み手には B は 12 本とも空のページに見える

## ステップ2: OGP と SNS のカード

A は `Base.astro` に `og:*`・`twitter:card` を書き、`og:url`・`og:image` は `site` から絶対 URL にした。記事ごとの OG 画像は、エンドポイント [src/pages/og/[slug].png.ts](astro/src/pages/og/[slug].png.ts) で satori（JSX の木 → SVG、Noto Sans JP Bold 5.7MB）と resvg（SVG → PNG）を使ってビルドの時に作る。B は React 19 で同じ `og:*` を書いた。B' は、B と同じ JS のまま、サーバー（[tools/serve.mjs](tools/serve.mjs) の `--spa-head`）が URL を見て、`index.html` の `<title>` を記事の title・description・`og:*` に差し替える。

カードのクローラーと同じく HTML を 1 回取るだけで読み、`og:image` の画像も取った（[tools/step2.mjs](tools/step2.mjs)）。

| | og:title | og:image（絶対 URL） | 画像が PNG・1200×630 | JS の後の `<title>`・`og:title` の数 |
|---|---|---|---|---|
| A | 12 | 12 | 12 | 1・1 |
| B | 0 | 0 | — | 2・1 |
| B' | 12 | 12 | 12 | 2・2 |

- B' は、本文は JS のままでも、カードには A と同じだけ出る。払うものは、記事の題・説明をサーバー（`content/posts` を読む）と JS の 2 か所で持つことと、JS が動いた後に React も同じタグを足して `<head>` で重なること
- SPA の「何でも index.html」の口では、ない画像（`/og/nai.png`）も **200 の `text/html`** で返る。A は 404
- OG 画像のビルドは、resvg の既定の `loadSystemFonts: true` のままだと 1 枚 1.6 秒（Mac の OS のフォント 564MB を毎回読む）で、ビルドが 0.41 秒 → 19.7 秒になった。satori が文字を path にしているのでフォントは要らず、`loadSystemFonts: false` で 1 枚 10ms、ビルドは 0.62 秒。PNG は 1 枚 12〜19KB

## ステップ3: 構造化データ（JSON-LD）

記事ごとに `BlogPosting`（headline・description・image・datePublished・dateModified・author・mainEntityOfPage）と `BreadcrumbList`（トップ → 記事）を書いた。A は Astro の `<script type="application/ld+json" set:html={…} />`、B は React の `dangerouslySetInnerHTML`（React 19 は script を `<head>` に移さず、`<body>` の部品の位置に置く）。Google のリッチリザルト テストは公開された URL しか読めないので、Google の推奨の項目（画像は絶対 URL、日付はタイムゾーン付きの ISO 8601、パンくずの position は 1 から連番）を [tools/step3.mjs](tools/step3.mjs) で検査した。

| | JS なし | JS あり |
|---|---|---|
| A | 12 | 12 |
| B | 0 | 12 |

JSON-LD は 1 本あたり 681 字で、画面には何も出ない。

題が `</script><script>window.__pwned=1</script>` の記事を一時的に足して開いた（スクリプトの中で足して、ビルドし直し、終わったら消す）。

| | 仕込んだスクリプト | JSON-LD 2 つのうち JSON として読めた数 |
|---|---|---|
| A（`JSON.stringify` をそのまま） | **動いた** | 0 |
| A（`<` を `<` にしてから入れる） | 動かない | 2 |
| B（React、そのまま） | 動かない | 2 |

- A は HTML を文字として書き出す。HTML のパーサーは `<script>` の中身を JSON として読まず、`</script>` の文字列で閉じるので、続きが本物の script になる。`JSON.stringify` は `<` を逃がさない。`<` は JSON としては同じ `<` なので、Google が読む値は変わらない
- B は React が DOM の操作で入れる。`innerHTML` で入れた script は動かず、HTML としても読まれない（`</script>` も文字のまま）。サーバーで HTML に書き出す形（Next.js などの SSR）では A と同じになる
- 同じ題は `<title>`・`<h1>` では Astro がエスケープし、`og:title` の属性の中では `<` のまま書くが、引用符の中なのでタグにならない

## ステップ4: サイトマップ・robots.txt・canonical・404

A に `<link rel="canonical">`（`site` ＋ パス）、[404.astro](astro/src/pages/404.astro)（`noindex`）、`public/robots.txt`（`Sitemap:` の行）、`@astrojs/sitemap` を足した。B には React 19 の `<link rel="canonical">` を足した。

1 本の記事を 6 通りの書き方で取った（[tools/step4.mjs](tools/step4.mjs)）。

| URL | A の状態 | A の canonical | B の状態 | B の JS ありの画面・canonical |
|---|---|---|---|---|
| `/posts/water/` | 200 | `/posts/water/` | 200 | 記事・`/posts/water/` |
| `/posts/water` | 200 | `/posts/water/` | 200 | 記事・`/posts/water/` |
| `/posts/water/index.html` | 200 | `/posts/water/` | 200 | 見つかりません・なし |
| `/posts/water/?utm_source=x` | 200 | `/posts/water/` | 200 | 記事・`/posts/water/` |
| `/POSTS/water/` | 200 | `/posts/water/` | 200 | 記事・`/posts/water/` |
| `/posts/nai/` | **404** | なし | **200** | 見つかりません・なし |

- A でも、手元の素朴な配り方では 5 通りが 200 で記事を返す。末尾の `/` なしと `index.html` はファイルの探し方、大文字は Mac の APFS が大文字・小文字を区別しないため。どれも canonical が代表を指すので、重複は canonical で 1 つにまとまる（301 で寄せるのは配る側の設定）
- B は JS なしでは canonical がなく、6 通りとも同じ 315 字の HTML。JS ありでは react-router が末尾の `/` と大文字を区別しないので 4 通りで記事が出る。ない記事は 200 で「見つかりません」と出る（soft 404）
- A の 404 ページに canonical を書くと、ビルドの時の URL の `/404/` を指した。`noindex` のページでは出さないようにした
- `@astrojs/sitemap` は既定でトップと記事の 13 URL（404・OG 画像は入らない）を `<loc>` だけで書き、`lastmod` は入らない。`serialize` で記事の `date` を渡すと入る（`+09:00` で渡した時刻は UTC の `…T00:00:00.000Z` に書き直される）。B にはどんなページがあるかを知る段階がなく、サイトマップは別に作る必要がある

## ステップ5: Lighthouse

Lighthouse 13.8 のモバイルの既定（遅い 4G 150ms・1.6Mbps、CPU 4 倍）で、`/posts/water/` を 3 回ずつ測った（[tools/step5.sh](tools/step5.sh)。中央の値）。配る口は gzip で送る（B の JS は 96KB）。既定の `simulate`（手元で 1 回読み、その記録から遅い回線の時間を計算する Lantern）と、`devtools`（ブラウザの中で回線と CPU を本当に絞る。day81 と同じ）を並べた。

| | SEO | 落ちた検査 | 転送 | simulate の LCP | devtools の LCP | devtools の Performance |
|---|---|---|---|---|---|---|
| A | 100 | なし | 1.8KB | 606ms | 664ms | 100 |
| B | 92 | `robots-txt` | 96.1KB | 603ms | 1811ms | 98 |

- Lighthouse は JS を動かしてから検査するので、B も題・説明・canonical・状態コード・リンクは合格した。落ちたのは、`/robots.txt` に `index.html` が 200 で返り、12 か所の書式の誤りになった 1 つだけ。ない記事が 200 で返ること（ステップ4）も検査されない
- `simulate` は A・B とも LCP を約 600ms と見積もった。手元で実際に描けたのは B 90ms・A 481ms で、B の JS（`type="module"`、描画を止めない扱い）を描く前の要るものに数えていない。`devtools` で本当に絞ると、B は JS が届いて動くまで何も描けず 1.8 秒、A は 0.66 秒になった
- それでも B の Performance は 98〜99。モバイルの LCP は 2.5 秒までが「良い」なので、記事 12 本・JS 96KB の SPA では点に差がほとんど出ない
- 3 回の揺れは、LCP で A 629〜714ms・B 1789〜1873ms、SEO の点は 3 回とも同じだった

## ステップ6: まとめ

最終の状態でステップ1〜4 を流し直し、同じ値だった。

| 作り方 | JS なしの読み手（カード・Google の取ってくる段階） | 良い所 | 払うもの |
|---|---|---|---|
| A: SSG（Astro） | 題・説明・本文・OGP・JSON-LD・canonical とも 12/12。ない URL は 404 | 転送 1.8KB・LCP 0.66 秒。サイトマップ・OG 画像もビルドで作れる（0.62 秒） | HTML の文字を組み立てる側がエスケープを負う（JSON-LD の `</script>`）。共通のレイアウトの canonical が 404 にも漏れる。ライブラリの既定でビルドが 0.4 → 19.7 秒 |
| B: CSR の SPA | 0/12。6 通りの URL・ない記事・`/robots.txt`・ない画像まで同じ HTML を 200 | DOM で入れるので `</script>` の穴が起きない。JS を動かせば Lighthouse の SEO も 92 | カードが出ない、soft 404、サイトマップは別に作る、LCP 1.8 秒（JS 96KB が届くまで描けない）、`<head>` に `<title>` が 2 つ |
| B': SPA ＋ head の差し替え | 題・説明・OGP は 12/12、本文・JSON-LD はなし | 今の SPA のままカードが出る | 題・説明をサーバーと JS の 2 か所で持つ。JS の後にタグが 2 つずつ |

- 記事を読ませるメディアは A。B は、ログインの後の画面のように、検索・カードに出さない所に向く
- Lighthouse の SEO は「JS の後の 1 ページ」の機械的な検査なので、JS なしの中身・soft 404 は映らない。既定の `simulate` は CSR の描画の遅れを見落とした。CI で見るなら、JS なしの `fetch` の検査と、`devtools` の計測か転送量の予算を足す

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| SPA を JS なしで読むと、記事ごとの題が取れるか | 0/12。どの URL も同じ 315 字の `index.html` |
| JS を動かした後、SPA は Astro に追いつくか | 追いつく（題・説明・本文・リンクとも 12/12） |
| 記事ごとの OG 画像 12 枚でビルドはどれだけ延びるか | 既定のままで 0.41 → 19.7 秒、resvg の `loadSystemFonts: false` で 0.62 秒 |
| SPA の head だけ差し替えて、カードは Astro と同じになるか | 同じ（og:title・og:image とも 12/12） |
| 題の `</script>` で JSON-LD から script が動くか | Astro の `set:html` で動く（`<` で止まる）。React の DOM 操作では動かない |
| 1 本の記事が 6 通りの URL で 200 になる数 | Astro 5（canonical はすべて代表）、SPA 6（ない記事も 200） |
| `@astrojs/sitemap` の既定に lastmod は入るか | 入らない（`serialize` で記事の日付を渡す） |
| Lighthouse の SEO と LCP の差 | SEO 100 対 92。LCP は simulate で同じ、devtools で 0.66 対 1.8 秒 |

## 後片付け

`tools/serve.mjs` の 3 つを止めた。`dist/`・`lh/`（Lighthouse の JSON）・`node_modules/` はコミットしない。
