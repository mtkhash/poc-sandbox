# day33: Docusaurus で SNS の開発者向けドキュメント（PoC）

アイデアメモの「ドキュメントサイト」。SNS（[products/sns/](../products/sns/README.md)）の外向けの API（day27 の `/v2`・`/v1`）を使う人に向けたドキュメントを、Docusaurus で PoC として作る。作り込むのではなく、何ができて、どこで詰まるかを確かめる。

## ステータス

進行中

## 位置づけ

- サイトは `day033/site/`（Docusaurus 3.10.2）。公開しない。ずっと育てることになったら `products/` へ移す
- リファレンスの元は外向けの仕様 `products/sns/api/oapi/v2.yaml`・`v1.yaml`（外向けの 15 の操作）。`openapi.yaml` は内部の操作（BFF だけが呼ぶ `/me/email` など）を含むので使わない
- 比べる相手は、同じ中身を Astro Starlight で作ったもの（`day033/starlight/`）と、day27 で Go が出している Redoc のページ（`/docs/v2`・`/docs/v1-to-v2`）

## 進め方

1=準備、2=手引きのページ、3=API のリファレンス、4=版の管理と検索、5=Starlight で同じものを作る、6=ビルドと比べる・CI、7=まとめ

| ステップ | やること |
|---|---|
| 1 準備 | 雛形（classic・TypeScript）から見本のページを消し、日本語・サイトの名前・ナビを設定する |
| 2 手引きのページ | 「はじめに（API キーの発行と最初の呼び出し）」「回数の制限（429・`Retry-After`・`RateLimit`）」「エラー（Problem Details）」の3枚を Markdown（MDX）で書く。MDX で `<`・`{` が壊れる所、コードのタブ（curl・JavaScript）を試す |
| 3 API のリファレンス | `v2.yaml` から、操作ごとのページを生成する（`docusaurus-openapi-docs`）。内部の操作が載らないこと、仕様を変えて生成し直した時の差を見る |
| 4 版の管理と検索 | docs の版を API の `v1`・`v2` に合わせる（v1 には終わりの知らせ）。日本語の全文検索（`@easyops-cn/docusaurus-search-local`）で、日本語の言葉が引けるか |
| 5 Starlight で同じものを作る | 同じ手引きの3枚と、同じ `v2.yaml` からのリファレンス（`starlight-openapi`）を Astro Starlight で作る。版の管理と検索（Pagefind）は何で代わるか |
| 6 ビルドと比べる・CI | Docusaurus・Starlight のビルドの時間・出力の大きさ・ブラウザに送る JS・壊れたリンクで止まるか・日本語の検索。day27 の Redoc（Go が1枚の HTML で出す）とも、書く手間・仕様とのずれの防ぎ方を比べる。GitHub Actions で、サイトか外向けの仕様が変わった時だけ Docusaurus をビルドし（壊れたリンク・MDX で止める）、`v2.yaml` から生成し直したリファレンスがコミット済みと違えば失敗させる（SNS の `check-generated.sh` と同じ考え方）。成果物に残すだけで公開しない |
| 7 まとめ | 表にまとめ、後片付け |

## 確かめたいこと

| 確かめたいこと | 結果 |
|---|---|
| 手書きの手引きと、仕様から作るリファレンスを、1つのサイトにまとめられるか | |
| 外向けの仕様だけを載せ、内部の操作を出さずに済むか | |
| docs の版を、API の版（v1・v2）に合わせられるか | |
| 日本語の検索が引けるか | |
| Starlight と比べて、何が違うか（送る JS・検索・版の管理） | |
| day27 の Redoc と比べて、何が増えて何が減るか | |
| 仕様を変えて、ドキュメントの生成し直しを忘れた時に、CI で止まるか | |
