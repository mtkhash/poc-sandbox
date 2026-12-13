# day85 アクセシビリティ

SNS（[products/sns/](../products/sns/README.md)）を、自動の検査（axe-core）・キーボードだけ・スクリーンリーダー（VoiceOver）で確かめ、WCAG 2.2 AA に向けて直す。自動の検査で見つかる範囲と、人が触って見つかる範囲を比べる。

ステップ: 1=自動の検査、2=キーボードだけ、3=スクリーンリーダー、4=直して測り直す、5=変化を知らせる、6=拡大と小さい画面、7=まとめ

## ステータス

進行中

```sh
cd products/sns && docker compose --profile web up -d --build
cd day085 && npm install && node step1.mjs > step1.tsv   # 利用者 d85a・d85b と画像付きの投稿を作り、各画面を明暗で検査
```

## ステップ1: 自動の検査

[step1.mjs](step1.mjs) で、Playwright と `@axe-core/playwright` 4.14.1（タグ wcag2a〜wcag22aa と best-practice）を、8 画面 × 明暗（`colorScheme`）で走らせた（結果は [step1.tsv](step1.tsv)）。要確認（incomplete）は 0 件。

| 画面 | 明 | 暗 |
|---|---|---|
| ログイン・ログイン（エラーの後）・登録・リセット | 0 | 各 1（color-contrast） |
| ホーム | 2（label・page-has-heading-one） | 3 |
| プロフィール（画像付きの投稿） | 1（link-name） | 2 |
| 設定 | 0 | 1（ボタン 6 個） |
| 承認待ち | 0 | 0 |

コードを読んで先に決めた 10 個の問題との対応:

| # | 問題 | axe |
|---|---|---|
| A | 投稿の欄にラベルがなく、placeholder だけ | 通る（`non-empty-placeholder` を名前と認める） |
| B | 画像を選ぶ欄にラベルがない | `label`（critical） |
| C | サムネイルのリンクが `alt=""` で名前が空 | `link-name`（serious） |
| D | いいねの名前が「♥ 3」だけ | 見ない |
| E | 知らせの `aria-label` が未読の数を隠す | 見ない |
| F | エラーの文が入力に結び付いていない | 見ない（エラーの状態でも 0） |
| G | 文中のリンクが周りと同じ色・下線なし | 通る（`link-in-text-block`: 色に頼っていない） |
| H | 暗い表示の青いボタン（白 / #4ea1ff） | `color-contrast`（約 2.7:1） |
| I | ホームに h1 がない | `page-has-heading-one`（best-practice） |
| J | 投稿した・失敗したが知らされない | 見ない |

- 見つかったのは 10 個のうち 4 個（WCAG の違反では 3 個）。axe は「名前があるか」を名前の計算（accname）どおりに見るので、placeholder でも名前があれば通り、名前が意味を成すか（D・E）、エラーとの結び付き（F）、変化の知らせ（J）は見ない
- G は見分ける手段がゼロでも、「色だけで見分けさせる」の形に当てはまらないので通る
- H は暗い表示でしか出ない。明るい表示だけを検査すると、全画面で 3 種類しか出ない
