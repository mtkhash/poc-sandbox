# day71: gRPC / Connect（day14 の掲示板を protobuf で・3つのプロトコル・ストリーミング・ブラウザから・互換性）

## ステータス

進行中

day14 の掲示板（投稿とコメントの CRUD、OpenAPI が先）を、protobuf のスキーマが先（Go + connect-go v2.0.2、buf v1.75.0）で作り直す。gRPC は「型の約束を全言語に配ること」と「送る量・CPU」を得る代わりに、「線の上が読めない・ブラウザからの制限・HTTP の文化（状態コード・キャッシュ）から外れる」を払う。Connect はその払う分を、1つのハンドラーが gRPC・gRPC-Web・Connect（ただの HTTP POST + JSON）を話すことで減らす。day70 の GraphQL とも並べる。

1=proto と生成（スキーマで守れる決まり）、2=1つのハンドラーを3つのプロトコルで呼ぶ、3=ストリーミング、4=ブラウザから（day14・day70 と同じ画面）、5=互換性（フィールド番号・buf breaking と oasdiff）、6=まとめ。

```sh
cd day071/api
go tool buf lint && go tool buf generate          # proto/board/v1/board.proto から gen/ を作る（生成器は go.mod の tool）
go test ./server/ -run TestSchemaOnlyValidation -v # ステップ1（DB なし）
```

## ステップ1: proto を書いて、スキーマで守れる決まりを数える

[board.proto](api/proto/board/v1/board.proto) に day14 と同じ操作を書いた。day14 の決まりは protovalidate の注釈（`(buf.validate.field).string = {max_len: 100, pattern: "\\S"}`、PATCH の「1つ以上」はメッセージの CEL）で書いた。注釈は検証のインターセプター（[server/validate.go](api/server/validate.go)）を付けた時だけ効く。connect-go v2 用の `connectrpc.com/validate/v2` はまだ公開されていなかったので、`protovalidate.Validate` を `Receive` の後に呼ぶものを自分で書いた。仮のハンドラー（[server/stub.go](api/server/stub.go)、届いた値を覚える）に、Connect の JSON で送った（[server/validation_test.go](api/server/validation_test.go)）。

| # | day14 の決まり | 素の proto3 | protovalidate あり |
|---|---|---|---|
| a | 必須（`authorName` なし） | 通った（`""` で届く） | 弾いた |
| b | 知らない欄（`admin: true`） | 通った（捨てる） | 通った |
| c | 文字数（101字・空文字） | 通った | 弾いた |
| d | 空白だけ | 通った | 弾いた |
| e | UUID の形 | 通った | 弾いた。v7 は通る |
| f | PATCH は1つ以上 | 通った | 弾いた（CEL） |
| g | PATCH の `title: null` | 通った（省略と同じ） | 通った |
| — | 型違い（`title: 1`） | 弾いた | 弾いた |

予想は、素の proto3 が「1〜2個」（ユーザー）・「0個」（Claude）、protovalidate が「5〜6個」（ユーザー）・「5個」（Claude）。結果は **0個と5個**。day70 の GraphQL のスキーマは2個（a・b）。

- **protobuf は「違う版同士が話す」前提で開いている**: proto3 には必須がない（新しい版で欄を消した時、古い版が全部断らないため）。connect-go の JSON の読み手は `DiscardUnknown: true`（コメントは「違う版のスキーマでも読めるように」）。GraphQL のスキーマは閉じていて、どちらも実行の前に弾いた
- **空と無いが線の上でも同じ**: 空文字の `title` は、応答の JSON から欄ごと消えた（既定値は書き出さない）
- **b と g は protovalidate でも無理**: 検証は読んだ後のメッセージを見るので、捨てた欄は残っていない。protojson は `null` を省略として読み、`optional` でも「送ったか」しか分からない
- **状態コードは 400**（Connect の話し方の `invalid_argument`）。day70 は検証 422・実行 200 だった。悪い所は3つとも返ったが、`message` の文字列の中に並ぶだけで、day14 の欄ごとの `errors` の配列ではない
- **検証は付け忘れられる部品**: 注釈を書いても、インターセプターがなければ素の proto3 と同じ
