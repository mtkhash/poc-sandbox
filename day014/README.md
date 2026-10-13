# day14: 掲示板API + OpenAPI（仕様が先）

簡易メモ/掲示板のCRUD APIを、**OpenAPIで仕様を先に書いてから**Goで作る。仕様から、ドキュメント・型とサーバーの枠（コード生成）・リクエストの検証・Postmanのコレクションとモックを作り、「仕様が唯一の正しい情報源」になると何が楽になり、何が新しく手間になるかを見る。day6（Go API）はコードが先で、APIの形はコードを読まないと分からなかった。day13（BaaS）はAPIを書かず、ブラウザがクエリを組み立てた。その対比として、**APIの約束（契約）を先に決める**作り方を体験する。

## ステータス

進行中（2026-10-13〜）

## 位置づけ

- 言語はGo（day4・day6と同じ）。違いを「仕様を先に書く」ことだけに絞る。保存先はPostgreSQL（Docker Compose、day6と同じ構成）
- OpenAPIは、コード生成（`oapi-codegen`）が対応している版（3.0.x。3.1は対応が限られる）を最初に確認して選ぶ
- APIを叩く道具はPostman。コレクション・環境変数がクラウド（Postmanのワークスペース）に同期されるので、**何を置いてよいかを最初に決める**（トークンなどの秘密は置かない。ローカルのAPIだけを叩く）。ファイルでリポジトリに置ける Bruno や VS Codeの `.http` は今回は試さない
- 認証（ログイン）は入れない。APIの設計（リソース・エラー・ページング・検証）と、仕様からの生成に集中する

## 進め方（案）

1. **設計**: リソース（投稿・コメントなど）と操作を決める。エラーの形（RFC 9457 Problem Details）、一覧のページング（カーソル / オフセット）、IDの形、日時の形式、検証のルール（文字数など）を決める
2. **仕様を書く**: `openapi.yaml` を手で書く。lint（Redocly CLI か Spectral）で書き方の誤りを見つけ、Swagger UI / Redoc でドキュメントにする
3. **モックで叩く**: 仕様をPostmanに取り込み、コレクションを作る。Postmanのモックサーバーで、実装の前にAPIを叩く（フロントが先に作り始められる、という使い方の体験）
4. **コード生成**: `oapi-codegen` で、仕様から型とサーバーのインターフェース（strict server）を生成する。仕様に書いた検証を、生成したコードとミドルウェア（リクエストの検証）がどこまでしてくれるかを見る
5. **実装**: 生成したインターフェースを、PostgreSQL（Compose）につないで実装する。インターフェースを満たさないとコンパイルが通らないことで、仕様とのずれを防げるかを見る
6. **Postmanでテスト**: 環境（ローカル）を作り、レスポンスのテスト（状態コード・本文の形）を書いて、コレクションをまとめて流す（Collection Runner）。モックから本物に切り替える
7. **仕様を変える**: フィールドを足す（互換あり）・名前を変える（互換なし）変更をして、生成・実装・テストのどこで気づけるかを見る。破壊的な変更を検出する道具（oasdiff など）を試す
8. **まとめ**: 仕様が先 / コードが先（day6）/ APIを書かない（day13）の比較

## ステップ1: 設計（2026-10-13）

リソースは**投稿とコメント**（親子）。投稿だけより、親がない時の404・親を消した時の子の扱い・URLの入れ子まで設計できる。

```
GET    /posts                               投稿の一覧（新しい順）
POST   /posts                               投稿を作る
GET    /posts/{postId}                      投稿を1件
PATCH  /posts/{postId}                      投稿を部分的に更新（送ったフィールドだけ変える）
DELETE /posts/{postId}                      投稿を消す（コメントも一緒に消える）
GET    /posts/{postId}/comments             コメントの一覧（古い順）
POST   /posts/{postId}/comments             コメントを作る
DELETE /posts/{postId}/comments/{commentId} コメントを消す（コメントの更新はなし）
```

| 論点 | 決めたこと | 理由 |
|---|---|---|
| IDの形 | UUIDv7 | 連番だと件数や他人の投稿のIDを推測できる。v7は時刻順に並ぶので、ページングにそのまま使える。PostgreSQL 18 に `uuidv7()` がある |
| 日時 | RFC 3339（UTC） | OpenAPIの `format: date-time`。day13のタイムゾーンのバグの教訓 |
| JSONの名前 | camelCase（`authorName`） | JavaScriptから使いやすい |
| ページング | カーソル方式（`?limit=20&cursor=...` → `{ items, nextCursor }`） | オフセット方式（`?page=3`）は、途中で投稿が増えるとずれて、同じ投稿が2回出る。カーソルは「最後に見たID」で、UUIDv7なら順番どおり |
| エラーの形 | RFC 9457 Problem Details（`application/problem+json`） | 標準の形。検証のエラーでは、拡張メンバーの `errors` にフィールドごとの理由を入れる |
| 状態コード | 作成 201（`Location` 付き）、削除 204、検証の失敗 400、見つからない 404 | |
| パスのバージョン（`/v1`） | 最初は付けない | ステップ7（互換のない変更）で考える |
| 認証 | 入れない | 学習用で手元だけで動かす。**誰でも他人の投稿を編集・削除できる**。本番なら認証・認可が要る（ルートのREADMEのアイデアメモに「認証・認可」として追加した） |

## ステップ2: 仕様を書く（2026-10-13）

`openapi.yaml` を手で書いた。Go のAPIからもPostmanからも使う、唯一の正しい情報源として、`day014/` の一番上に置く。

- **OpenAPI 3.1.0** にした。3.1は JSON Schema とそろえた新しい版（`nullable: true` の代わりに `type: [string, 'null']`、`example` の代わりに `examples` など）。コード生成の `oapi-codegen` v2.8.0 も、リクエストの検証に使う `kin-openapi` v0.149.0 も3.1に対応している（`oapi-codegen` は「初期の対応」なので、生成でつまずいたら3.0.3に下げる）
- **共通の部品**（`components`）: パラメーター（`PostId`・`CommentId`・`Limit`・`Cursor`）、レスポンス（`BadRequest`・`NotFound`）、文字列の決まり（`Title` 1〜100文字・`PostBody` 1〜2000文字・`CommentBody` 1〜500文字・`AuthorName` 1〜30文字）を1か所に書き、`$ref` で使い回す
- **空白だけの文字列は不可**: `pattern: '\S'`（空白以外の文字が1つ以上ある）
- **知らないフィールドは受け付けない**: リクエストの本文に `additionalProperties: false`。day13のFirestoreのルールの `hasOnly` と同じ役割を、仕様で表す
- **PATCHは1つ以上のフィールドが必要**: `minProperties: 1`
- **lint**（Redocly CLI 2.62.1、`recommended` のルール）: 最初はエラーが8件・警告が1件
  - エラーはすべて `security-defined`（「どの操作にも認証が定義されていない」）。認証は入れないと決めたので、エラーを消すために無効にするのではなく、仕様のルートに `security: []`（意図して認証なし）を書いた。lintは「書き忘れ」と「意図して無し」を区別させるためにある
  - 警告は `no-server-example.com`（`servers` が `localhost`）。手元だけで動かすAPIなので、`redocly.yaml` でこのルールを外した
- **ドキュメント**: `npx @redocly/cli build-docs openapi.yaml -o docs/index.html` で、1つのHTML（123KiB）にした。仕様から作り直せるのでコミットしない（`day014/.gitignore`）

## ステップ3: Postmanに取り込み、モックで叩く（2026-10-13）

### 準備

- Postmanはデスクトップ版（Web版は、手元の `localhost` を叩くのに別のエージェントが要る）。昔メールアドレスで作ったアカウントを使い、Freeプランのまま。2026年3月から、無料プランは1人だけで使う形
- ワークスペースは Personal（Publicにしない）
- **クラウドに載せるもの**: `openapi.yaml` の中身・そこから作るコレクション・モックサーバーの定義。仕様に秘密はない。トークンやパスワードは載せない（今回は認証がないので、もともとない）

### 取り込み

左上の Import で `openapi.yaml` を選ぶと、選択肢は出ずに、仕様（Specs の `openapi.yaml`）と、それにつながったコレクション（`掲示板API`、タグごとに `posts`・`comments` のフォルダ）ができた。

**本文の値が `"3"`・`"0"`・`"8"` になった**。例の値を書く場所は2種類ある。

| 書く場所 | 書き方 | 意味 |
|---|---|---|
| スキーマの中 | `examples: ['はじめての投稿']` | JSON Schemaのキーワード（3.1で使える） |
| リクエスト・レスポンスの本文（Media Type） | `example: { title: ..., ... }` | OpenAPI自体のキーワード |

前者だけを書いていたが、Postmanは後者を読み、前者を無視して、スキーマの決まり（1文字以上・`pattern: '\S'`）を満たす1文字を自分で作った。**同じ仕様でも、道具によって読む所が違う**。リクエストの本文に、Media Typeの `example` を足した。

**仕様を更新しても、コレクションの値は変わらなかった**。Postmanの仕様は取り込んだ時点のコピーなので、Specsのエディタに貼り直して、コレクションを同期する。同期の設定（Configure Update Settings）に2つある。

- **Sync example values between Spec and Collection**: 既定はオフ。オフだと、仕様の例を変えて同期しても、コレクションの本文の値はそのまま（コレクションで手で書き換えた値を上書きしないため、と思われる）。オンにして反映された
- **Remove orphan requests**: 仕様からなくなったエンドポイントのリクエストを、同期の時にコレクションから消すか。オフのままにした（ステップ7で、オフだと古いリクエストが残ることを確かめる）

### モック

コレクションからモックサーバー（`掲示板API mock`、`https://xxxxxxxx.mock.pstmn.io`）を作った。private はオフ（private にすると、呼ぶたびにPostmanのAPIキーが要る。APIキーはアカウントを操作できる秘密。モックが返すのは仕様の例の値だけなので、URLを知られても困らない）。コレクションの変数 `baseUrl` をモックのURLに変えて叩いた。

**最初は、レスポンスの例を書いていなかった**ので、`GET /posts` は次のような値を返した。

| 見えたこと | 理由 |
|---|---|
| `title` が `"\\"`・`"W"` などの1文字 | スキーマの決まりを満たすだけの値 |
| `id` がUUIDv7ではない（版の桁が `6`） | `format: uuid` は「UUIDの形」としか言っていない。v7であることは説明文にしか書いていない |
| `createdAt` が1950〜2025年でばらばら、新しい順でもない | 「新しい順」も説明文にしか書いていない |
| `nextCursor` が `"string"` | 型の名前がそのまま入る |

**仕様に機械が読める形で書いたことしか、道具には伝わらない**。フロントの開発者がこのモックで画面を作ると、1文字のタイトルや1950年の日付で作ることになる。レスポンスにもMedia Typeの `example` を書いた（投稿・一覧・コメント・コメントの一覧・400・404）。`example` の値はそのままの値として扱われ、中に `$ref` を書いても参照にならない（最初に書きかけて気づいた）。Redoclyの `recommended` には、例がスキーマに合っているかを確かめるルール（`no-invalid-media-type-examples`）があり、通った。同期し直すと、2件が新しい順に並び、`nextCursor` が `null` の一覧が返った。

**仕様に合わないリクエスト**（`{"title": "", "isAdmin": true}`）を `POST /posts` に送っても、モックは201で「作った投稿」の例をそのまま返した。

| | Postmanのモック | 本物のAPI |
|---|---|---|
| リクエストの検証 | しない。何を送っても、そのパスの例を返す | 仕様に合わなければ400 |
| 状態 | 持たない。POSTしても一覧は変わらない | DBに保存する |
| どの例を返すか | メソッドとパスで、保存された例を選ぶ。`x-mock-response-code: 404` のようなヘッダーで、その状態コードの例を選べる | 処理の結果 |

モックは「レスポンスの形」を先に決めて、フロントが画面を作り始めるための道具で、「正しいリクエストか」を確かめる道具ではない。

## ステップ4: コード生成とリクエストの検証（2026-10-13）

### 生成

`day014/api/`（モジュール名 `board-api`、day6の `url-shortener` と同じく短い名前）に、`oapi-codegen` v2.8.0 を、Go 1.24からの `tool` の仕組み（`go get -tool`）でモジュールの道具として版を固定して入れた。`oapi/config.yaml` で、型（models）・標準の `net/http` のルーティング（std-http-server）・strict server・仕様の埋め込み（embedded-spec）を生成し、`go generate ./...` で `oapi/oapi.gen.go` を作る。OpenAPI 3.1 のまま生成できた（約1500行）。生成したコードはコミットする（道具を入れなくてもビルドできるように）。

生成されたもの:

- **8つのメソッドの `StrictServerInterface`**。リクエストは型付きで渡され、レスポンスは状態コードごとに別の型（`CreatePost201JSONResponse`・`CreatePost400ApplicationProblemPlusJSONResponse` …）。**仕様にない状態コード（409など）は、返す型がないのでコンパイルの段階で返せない**。`var _ oapi.StrictServerInterface = (*server)(nil)` で、仕様の操作をすべて実装しているかもコンパイルで確かめる
- PATCHの本文（`PostUpdate`）は全部ポインター。「送られなかった」（`nil`）と「送られた」を区別できる
- `nextCursor`（`type: [string, 'null']`）は `*string` で `omitempty` なし。`nil` は `null` として出る
- **生成されたコードがしないこと**: 文字数・`pattern`・知らないフィールドの拒否・`limit` の既定値（20）。型には `minLength` などの情報が入らない
- Problemの `errors` が、名前のない構造体のスライス（`*[]struct{...}`）になった。仕様の中で名前を付けずに書いたため。仕様で `FieldError` という名前のスキーマに切り出すと、`[]FieldError` になった。**仕様の書き方が、生成されるコードの使いやすさに直結する**

### リクエストの検証

生成されたコードの前に、仕様を読んで検証するミドルウェア（`nethttp-middleware` v1.2.0、中身は `kin-openapi`）を置いた。`kin-openapi` は、最初に入った v0.142.0 から、3.1への対応を確かめた v0.149.0 に上げた。ハンドラーは、DBにつなぐ前の仮のもの（どれもエラーを返して500）にして、**仕様だけでどこまで検証できるか**を見た（`validation_test.go` に12のケース）。

| 送ったもの | 最初の結果 | 直した後 |
|---|---|---|
| `title` 空・必須なし・`isAdmin` | 400。`MultiError: true` で悪い所を5つまとめて返す | （そのまま） |
| 空白だけ・101文字の `title` | 400。日本語も「文字」で数える（100文字は通る） | （そのまま） |
| PATCHが空（`{}`） | 400（`minProperties: 1`） | （そのまま） |
| `postId` がUUIDでない | **400だが、Problem Detailsではなくただの文字列** | Problem Detailsの400（`field: postId`） |
| `limit=0` | 400だが `field` が空 | `field: limit` |
| 仕様にないメソッド（`PUT /posts`） | 404 | 405 |
| **正しいUUIDv7**（`/posts/019a…-7f00-…`） | （UUIDの検証を入れた直後）**400** | 通る |

- **`format: uuid` は、既定では誰も確かめていなかった**: 検証のミドルウェアは素通りし、生成されたコードがパスのパラメーターをGoのUUID型に変換する所で弾いたので、エラーの形も生成されたコードの既定（ただの文字列）になった。`openapi3.DefineStringFormatValidator("uuid", ...)` で、検証のミドルウェアで確かめるようにした。**仕様に書いた `format` を誰が確かめるかは、道具の設定しだい**
- **ライブラリのUUIDの正規表現は、UUIDv7を弾く**: `kin-openapi` の `FormatOfStringForUUIDOfRFC4122` は版の桁が `[1-5]`。2005年のRFC 4122の時点の版で、v6〜v8は2024年のRFC 9562で追加された。版の桁を1〜8にした正規表現を自分で書いた。仮のハンドラーの段階でテストに入れていなかったら、実装した後に「自分で発行したIDで取得すると400」になっていた
- 生成されたコードがパラメーターを変換できない時（`ErrorHandlerFunc`）と、strictハンドラーが本文を読めない時・ハンドラーがエラーを返した時も、Problem Detailsにそろえた（`problem.go`）。ハンドラーのエラーの中身は外に出さず、ログにだけ残す
- エラーを辿るのに `errors.As` を使うと、`RequestError` の中の `MultiError` を先に見つけて、パラメーターの名前（`limit`）を落とした。外側から1段ずつ型で見るようにした
- 3.1のパラメーターの検証はJSON Schemaのライブラリが行い、理由の先頭に内部の文言（`jsonschema validation failed with 'https://example.com/schema.json#'`）が付くので取り除いた
- **まだ残っていること**: メッセージは英語（`kin-openapi` の文言）。日本語にするなら、自分で言い換える。知らないフィールド（`isAdmin`）と、PATCHが空のエラーは、`field` が空になる
- `gofmt` が、コメントの中の `''`（シングルクォート2つ）を `”` に変えた（Goのドキュメントコメントの書式で、閉じ引用符として扱われる）。コメントの書き方を変えて避けた。golangci-lint v2.14.0 は0件

## ステップ5: 実装（2026-10-13）

day6と同じ構成（PostgreSQL 18・pgx v5・`scratch` に載せるマルチステージビルド・Docker Compose）。`docker compose up -d --build` で起動し、`http://localhost:8080` で叩く。day6のwebもホストの8080を使うので、同時には動かさない。DBは、ホストから `go test` でつなぐ用に `127.0.0.1:5433`（day6の5432とぶつからないように）。

### テーブル（`db/migrations/001_init.sql`）

- IDは PostgreSQL 18 の `uuidv7()` で、DBが発行する
- 文字数・空白だけの禁止は、`openapi.yaml` と同じ決まりをCHECK制約にも書いた（APIの検証を通らずに入る経路があっても守る）。そのぶん、決まりを変える時は2か所を直す（ステップ7）
- `comments.post_id` は `ON DELETE CASCADE`（投稿を消すとコメントも消える）。コメントの一覧用に `(post_id, id)` の索引

### ハンドラー（`server.go`・`store.go`）

- 生成した型（`oapi.Post` など）をそのままDBの読み書きにも使い、DB用の型を別に作らない（小さなAPIなので）
- **ページング**: 1件多く（`limit + 1`）取ってきて、あれば次のページがある。次の `cursor` は、そのページの最後のID。投稿は `WHERE id < $cursor ORDER BY id DESC`、コメントは `WHERE id > $cursor ORDER BY id`。UUIDv7は時刻順なので、IDの大小がそのまま作った順になる
- **生成したコードも検証のミドルウェアも、`limit` の既定値（20）を入れてくれない**。仕様の `default` は、ドキュメントに出るだけで、実装でもう一度書く
- **`cursor` がUUIDかは、ハンドラーで確かめる**。仕様では「前のページの `nextCursor`（中身は決めない文字列）」としているので、検証のミドルウェアでは確かめられない。仕様にない検証は、コードに書くことになる（400は仕様にあるので、生成した型で返せる）
- PATCHは、送られなかったフィールド（`nil`）をSQLの `COALESCE($2, title)` で元の値のままにする。仕様で `null` は受け付けないので、「`null` にしたい」との区別は要らない
- コメントの作成で、親の投稿がない時は、先に確かめずに入れてみて、外部キー違反（`23503`）を404にする（確かめてから入れるまでの間に投稿が消されても正しい）。コメントの一覧は、投稿がない（404）とコメントが0件（200の空の一覧）を区別するため、先に投稿があるかを確かめる
- コメントの削除は `post_id` も条件に入れる（別の投稿のコメントIDを、この投稿のURLで消せないように）
- 日時は `.UTC()` にしてから返す（`Z` の付いたRFC 3339）

### 確かめたこと

curlで一通り（作成201と `Location`・新しい順の一覧・1件・PATCHで `title` と `updatedAt` だけが変わる・コメント・存在しない投稿は404・不正な `cursor` は400・投稿を消すとコメントもDBから消える）。

`api_test.go` に、DBを使うテストを書いた（`TEST_DATABASE_URL=postgres://app:app@127.0.0.1:5433/board go test ./...`。なければ飛ばす）。テストごとに新しいデータベースを作って `db/migrations` を流し、終わったら消すので、手元のデータに影響しない。

- **ページング**: 25件を10件ずつめくり、1ページ目を読んだ後に3件増やしても、25件がちょうど1回ずつ新しい順に出る（オフセット方式だと、増えた分だけ後ろにずれて、1ページ目の最後が2ページ目にも出る）
- 投稿を消すと、そのコメントの一覧・削除も404
- 別の投稿のURLで、他の投稿のコメントを消せない
- PATCHで送っていないフィールドは変わらず、`updatedAt` だけが進む

## ステップ6: Postmanでテスト（2026-10-13）

### 本物のAPIに向ける

- Postmanの仕様を最新の `openapi.yaml`（`FieldError` を切り出した後）に置き換えて、コレクションを同期した
- **環境** `local` を作り、`baseUrl` を `http://localhost:8080` にした。Postmanの環境変数には「初期値」（クラウドに同期され、ワークスペースを共有した相手にも見える）と「現在の値」（手元だけ）がある。`localhost` は秘密ではないのでどちらでもよいが、トークンなどの秘密は現在の値だけに入れる。コレクションの変数 `baseUrl`（モックのURL）は消した
- **最初の `GET /posts` は400**（`cursor` が不正）になった。Postmanは、仕様を取り込む時に、省略できるクエリパラメーター（`limit`・`cursor`）も値を入れて有効にしてリクエストを作る。`cursor` には例がないので、**仕様の説明文（「前のページの `nextCursor`。最初のページでは付けない」）がそのまま値として入っていた**。チェックを外すと200になった。「最初のページでは付けない」という使い方は説明文にしか書いていないので、Postmanには伝わらない（ステップ3のモックの「UUIDv7」「新しい順」と同じ）。APIの側は、仕様どおりに400で `field: cursor` を返していた

### テストとリクエストのつなぎ方

各リクエストの Scripts → Post-response にテストを書き、作った投稿・コメントのIDをコレクションの変数に入れて、後のリクエストのパス変数（Params → Path Variables の `postId` = `{{postId}}`、`commentId` = `{{commentId}}`）で使う。テストは合わせて11件。

```js
// 投稿を作る（POST /posts）
pm.test("201で作れる", () => {
  pm.response.to.have.status(201);
});
const post = pm.response.json();
pm.test("Location が作った投稿のURL", () => {
  pm.expect(pm.response.headers.get("Location")).to.eql(`/posts/${post.id}`);
});
pm.test("IDがUUIDv7（版の桁が7）", () => {
  pm.expect(post.id).to.match(/^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
});
pm.collectionVariables.set("postId", post.id);

// 投稿を1件（GET /posts/:postId）
pm.test("200で取れる", () => pm.response.to.have.status(200));
pm.test("作った投稿", () => pm.expect(pm.response.json().id).to.eql(pm.collectionVariables.get("postId")));

// 投稿を部分的に更新（PATCH /posts/:postId、本文は例の {"title": "タイトルを直しました"}）
pm.test("200で更新できる", () => pm.response.to.have.status(200));
const p = pm.response.json();
pm.test("title だけが変わる", () => pm.expect(p.title).to.eql("タイトルを直しました"));
pm.test("updatedAt が createdAt より後", () => pm.expect(new Date(p.updatedAt) > new Date(p.createdAt)).to.be.true);

// 投稿にコメントする（POST /posts/:postId/comments）
pm.test("201で作れる", () => pm.response.to.have.status(201));
pm.collectionVariables.set("commentId", pm.response.json().id);

// コメントを消す（DELETE /posts/:postId/comments/:commentId）
pm.test("204で消せる", () => pm.response.to.have.status(204));

// 投稿を消す（DELETE /posts/:postId）
pm.test("204で消せる", () => pm.response.to.have.status(204));
```

- 1つずつSendして全部通った後、**Collection Runner** でまとめて流した（作成 → 1件 → 更新 → コメント → コメント削除 → 投稿削除 → 一覧の7つ。状態コードは201・200・200・201・204・204・200、11件すべて通った）。Runnerは**保存した内容**で動くので、各タブで保存してから流す
- **順番が大事**: コレクションの並び（`posts` のフォルダ → `comments` のフォルダ）のまま流すと、「投稿を消す」が先に動いて、コメントのテストが落ちる。Runnerの画面で、必要なものだけにチェックを入れて並べ替えた。Goのテスト（`api_test.go`）はテストごとにDBを作るので順番に左右されないが、Postmanのテストは同じAPI・同じデータを順に使うので、前のリクエストの結果に頼る
- 無料プランのRunnerの実行回数の上限は、画面には表示されなかった
- Runnerの結果画面はコピーできず、記録しにくい

### リポジトリにどう残すか

コレクションは書き出さず（Exportしない）、手で足したスクリプトだけを上に書き写した。

- コレクションの本体（リクエスト・パス・本文の例）は `openapi.yaml` から作り直せる。作り直せないのは、テストのスクリプトとパス変数の設定だけ
- 同じことは `api_test.go` が、より細かく確かめている。Postmanのテストは「Postmanでテストを書くとどうなるか」の体験で、守りの本体ではない
- Collection v2.1 のJSONは、スクリプトが1行ずつの文字列の配列になり、IDなども大量に入って、差分を追いにくい
- PostmanをCIで流す（Postman CLI / Newman）なら、その時に書き出す（ルートのREADMEのアイデアメモの「CI」の案）

## 確かめたいこと

- 仕様が先だと、仕様と実装のずれ（ドキュメントが古い、など）は本当に防げるか。防げないずれは何か
- 検証（必須・文字数・形式）は、仕様・生成したコード・自分のコードのどこに書くことになるか
- エラーの形を決めておくと、クライアント（Postman・フロント）の作りがどう変わるか
- Postmanのクラウドに何が同期されるか。リポジトリにはどう残すか（エクスポート、または仕様から作り直せるようにする）
