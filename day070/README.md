# day70: GraphQL（day14 の掲示板を GraphQL で・N+1 と DataLoader・OpenAPI と比べる）

## ステータス

進行中

day14 の掲示板（投稿とコメントの CRUD、OpenAPI が先）を、GraphQL のスキーマが先（Go + gqlgen v0.17.98）で作り直す。GraphQL は「往復の数と取りすぎ」を減らす代わりに、「どんなクエリにも答えるサーバーの実行の難しさ」（N+1・重いクエリ・HTTP キャッシュ）を払う。その交換を測る。

1=スキーマと生成、2=N+1、3=DataLoader、4=REST と比較、5=重いクエリの守り、6=まとめ。

```sh
cd day070/api
go tool gqlgen generate            # graph/schema.graphqls から graph/generated.go・model を作る
go test ./graph/ -run TestSchemaOnlyValidation -v
```

## ステップ1: スキーマを書いて生成する

[graph/schema.graphqls](api/graph/schema.graphqls) に day14 と同じ操作を書いた。`posts`・`post` が Query、作る・変える・消すが Mutation。ページングは Relay のコネクション（`edges`・`pageInfo`）にした。DB なしの仮の resolver（届いた値をそのまま返す）を置き、day14 の OpenAPI がコードなしで守っていた決まりを、スキーマだけで守れるかを見た（[validation_test.go](api/graph/validation_test.go)）。

| # | day14 の決まり | GraphQL のスキーマだけで | 状態コード |
|---|---|---|---|
| a | 必須（`authorName` なし） | 弾いた（`must be defined`） | 422 |
| b | 知らない欄（`admin: true`） | 弾いた（`unknown field`） | 422 |
| c | 文字数（101字・空文字） | 通った | 200 |
| d | 空白だけ | 通った | 200 |
| e | UUID の形（`ID` 型） | 通った（`ID` はただの文字列） | 200 |
| e' | 同（組み込みの `UUID` スカラーに変更） | 弾いた（`invalid UUID length: 10`）。v7 は通る | 200（`data.post: null`） |
| f | PATCH は1つ以上（`input: {}`） | 通った | 200 |
| g | PATCH の `title: null` | 通った。省略と同じ扱い | 200 |

予想は「2〜3個」（ユーザー）、「2個」（Claude）。結果は **2個（a・b）** で、e は設定（`gqlgen.yml` で `UUID` を gqlgen の組み込みに結ぶ）を足せば3個になる。

- **スキーマに書けるのは「形」だけ**: 型・必須・input の欄までは、実行の前に弾く。文字数・pattern は書く場所がない（ディレクティブを自作しても、中身は Go のコード）。day14 の OpenAPI は JSON Schema で「中身」まで書けた
- **PATCH の「省略」と「null」が区別できない**: 生成した型は `Title *string` で、省略も `title: null` も `nil` になる。OpenAPI は「省略してよいが null は不可」を書けたが、GraphQL の型は「必須（`!`）か null 可か」の2つしかない。区別するには、gqlgen の `nullable_input_omittable`（`graphql.Omittable`）を使う
- **エラーは1つだけ返る**: 必須なしと知らない欄を同時に送ると、`unknown field` だけが返った。day14（kin-openapi）は悪い所をまとめて返した
- **「GraphQL は常に 200」ではない**: gqlgen は、検証の段階（解析・型・必須）の失敗を **422**、実行の段階（引数の変換・resolver）の失敗を **200 + `errors`** で返した。UUID スカラーの失敗は実行の段階なので、変数で送っても 200 で、`data.post` が null になる
- **組み込みの UUID スカラーは緩い**: 中身は `uuid.Parse` で、v7 は通る（day14 の kin-openapi は版の桁が `[1-5]` で v7 を弾いた）。ただし `{…}`・`urn:uuid:…`・ハイフンなし32桁も通り、正しい形に直して返す
- スカラーを `ID` から `UUID` に変えると、生成し直した resolver の型が変わり、仮の値がコンパイルで止まった（day14 の「名前の変更はコンパイルで分かる」と同じ）
