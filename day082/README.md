# day82 オウンドメディアの SEO

同じ記事 12 本（[content/posts/](content/posts/)、[tools/gen-content.mjs](tools/gen-content.mjs) で作る）を、A=Astro（ビルドで記事ごとに HTML。day20 と同じ形）と B=Vite + React 19 の SPA（`index.html` 1 枚、react-router。day19 と同じ形）で作り、クローラー・SNS のカードから見た違いを測る。

ステップ: 1=クローラーが見る HTML、2=OGP と SNS のカード、3=構造化データ、4=サイトマップ・robots・canonical・404、5=Lighthouse、6=まとめ

```sh
cd day082 && npm install && (cd astro && npm install && npm run build) && (cd spa && npm install && npm run build)
node tools/serve.mjs astro/dist 4321 &        # 静的ファイル。ないものは 404
node tools/serve.mjs spa/dist 4322 --spa &    # どの URL にも index.html を 200（SPA の普通の設定）
node tools/step1.mjs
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
