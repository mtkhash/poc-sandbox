# day82 オウンドメディアの SEO

同じ記事 12 本（[content/posts/](content/posts/)、[tools/gen-content.mjs](tools/gen-content.mjs) で作る）を、A=Astro（ビルドで記事ごとに HTML。day20 と同じ形）と B=Vite + React 19 の SPA（`index.html` 1 枚、react-router。day19 と同じ形）で作り、クローラー・SNS のカードから見た違いを測る。

ステップ: 1=クローラーが見る HTML、2=OGP と SNS のカード、3=構造化データ、4=サイトマップ・robots・canonical・404、5=Lighthouse、6=まとめ

```sh
cd day082 && npm install && (cd astro && npm install && npm run build) && (cd spa && npm install && npm run build)
node tools/serve.mjs astro/dist 4321 &        # 静的ファイル。ないものは 404
node tools/serve.mjs spa/dist 4322 --spa &    # どの URL にも index.html を 200（SPA の普通の設定）
node tools/serve.mjs spa/dist 4323 --spa-head &   # 同じだが、記事の URL なら head だけ差し替える（ステップ2 の B'）
node tools/step1.mjs && node tools/step2.mjs && node tools/step3.mjs
```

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
