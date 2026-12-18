# SNS の ADR

戻すのにデータの移行や利用者の操作が要る判断だけを、1 判断 1 ファイルで書く（day92）。採用した後は本文を直さない。中身を足した時は末尾の「追記」に書き、判断を逆にした時は新しい ADR を書いて、古い方の状態を「置き換え済み」にする。どちらも、その変更の PR で一緒に直す。

## 今の決定

| 話題 | 今の決定 | ADR |
|---|---|---|
| 構成 | Next.js の BFF を通して Go を呼ぶ | [0001](0001-bff.md) |
| トークン | ブラウザには sid、トークンは BFF が持つ | [0002](0002-tokens.md) |
| コードの置き場 | products/sns の 1 か所、その時点はタグ | [0003](0003-one-product.md) |
| API の約束 | OpenAPI が先、Go と TS を生成 | [0004](0004-openapi-first.md) |
| Go の構造 | モジュールに分けたモノリス、core と adapter | [0005](0005-modules.md) |
| パスワード | argon2id | [0009](0009-argon2id.md)（[0006](0006-bcrypt-keep.md) を置き換え） |
| 画像 | presigned PUT と隔離・書き直し | [0007](0007-image-upload.md) |
| 知らせ | SSE を BFF で中継 | [0008](0008-sse.md) |
| 読み取りの分散 | replica へ逃がせる（既定は未決） | [0010](0010-replica-reads.md) |
| 退会 | 台帳と鍵の両方で消す | [0011](0011-erasure.md) |
