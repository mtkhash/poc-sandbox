# day70: GraphQL（day14 の掲示板を GraphQL で・N+1 と DataLoader・OpenAPI と比べる）

## ステータス

完了

day14 の掲示板（投稿とコメントの CRUD、OpenAPI が先）を、GraphQL のスキーマが先（Go + gqlgen v0.17.98）で作り直す。GraphQL は「往復の数と取りすぎ」を減らす代わりに、「どんなクエリにも答えるサーバーの実行の難しさ」（N+1・重いクエリ・HTTP キャッシュ）を払う。その交換を測る。

1=スキーマと生成、2=N+1、3=DataLoader、4=REST と比較、5=重いクエリの守り、6=まとめ。

```sh
cd day070 && docker compose up -d --wait                       # DB（127.0.0.1:5470）。テーブルは day014/db/migrations
docker compose exec -T db psql -U app board < seed/seed.sql     # 投稿 200 件・各コメント 5 件
cd api && go tool gqlgen generate                               # graph/schema.graphqls から graph/generated.go・model を作る
go test ./graph/ -run TestSchemaOnlyValidation -v               # ステップ1（DB なし）
go run .                                                        # http://localhost:8070/graphql（GET / は playground）
cd .. && node bench.mjs step2                                   # SQL の本数（応答の extensions.sql）と時間
LOADER=on node bench.mjs step2                                  # ステップ3: DataLoader（LOADER=1ms で wait を変える）
# ステップ4: day14 の API を同じ DB で（cd ../day014/api && DATABASE_URL=postgres://app:app@127.0.0.1:5470/board PORT=8014 go run .）
node step4.mjs                                                  # 50ms 遅らせる中継を挟んで、画面のデータを揃える（DELAY=0 で中継の遅れなし）
GQL_COMPLEXITY_LIST=1 GQL_COMPLEXITY=1000 go run ./api          # ステップ5: 件数を掛ける点数で上限 1000（GQL_COMPLEXITY だけなら gqlgen の既定の点数）
node step5.mjs screen a b c                                     # 重いクエリを送る（DEPTH=6 で a の深さ）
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
- **「GraphQL は常に 200」ではない**: gqlgen は、解析・型・必須の失敗（コード `GRAPHQL_VALIDATION_FAILED`）を **422**、それ以外を **200 + `errors`** で返した。状態コードは段階ではなくエラーのコードの種類で決まる（`transport` の `statusFor`）。UUID スカラーの失敗は実行の段階なので、変数で送っても 200 で、`data.post` が null になる。実行の前に断る複雑さの上限（ステップ5）も 200
- **組み込みの UUID スカラーは緩い**: 中身は `uuid.Parse` で、v7 は通る（day14 の kin-openapi は版の桁が `[1-5]` で v7 を弾いた）。ただし `{…}`・`urn:uuid:…`・ハイフンなし32桁も通り、正しい形に直して返す
- スカラーを `ID` から `UUID` に変えると、生成し直した resolver の型が変わり、仮の値がコンパイルで止まった（day14 の「名前の変更はコンパイルで分かる」と同じ）

## ステップ2: N+1 を数える

DB につないだ素朴な resolver にした。`Post.comments` は自分の投稿のコメントを、`Comment.post` は自分のコメントの `post_id` で投稿を、それぞれ1本ずつ引く（[schema.resolvers.go](api/graph/schema.resolvers.go)）。pgx のトレーサーで、1リクエストの SQL の本数を数えて応答の `extensions.sql` に載せた（[store/count.go](api/store/count.go)）。データは投稿 200 件・各コメント5件（[seed/seed.sql](seed/seed.sql)）、各50回の中央値（[bench.mjs](bench.mjs)）。プールは pgxpool の既定（8本 = CPU の数）。

- A: `posts(first: N) { … comments(first: 3) { … body } }`
- B: A のコメントに `post { title }`（自分の投稿へ戻る）を足す

| クエリ | N | SQL の本数 | 応答 | 中央値 ms | p95 ms |
|---|---|---|---|---|---|
| A | 10 | 11 | 1.7 KB | 2.8 | 4.6 |
| A | 20 | **21** | 3.3 KB | 4.4 | 14.1 |
| A | 100 | 101 | 16.3 KB | 12.7 | 21.9 |
| B | 10 | 41 | 2.7 KB | 4.7 | 8.0 |
| B | 20 | **81** | 5.4 KB | 8.8 | 17.2 |
| B | 100 | 401 | 26.8 KB | 41.9 | 60.2 |

予想は A=21本（ユーザー・Claude）、B=21本（ユーザー）・81本（Claude）。結果は A=21本、B=81本。

- **resolver は自分の親しか知らない**。A は 1+N、B は 1+N+3N で、同じ20件の投稿を、取った後にもう60回引き直した。gqlgen は、すでに取った値を覚えて使い回さない。覚えるのは DataLoader の役（ステップ3）
- **本数ほどは遅くならない**。gqlgen は同じ階層の欄を並行に解決するので、20本は同時に DB へ飛ぶ（上限はプールの8本）。それでも B の N=100 は 401本・42ms で、A の N=10 の15倍。DB が同じマシンにあってこの時間で、別のマシンなら、往復の時間が本数の分（8本ずつ並行）だけ足される
- REST（day14）では、この N 回は**クライアントからの HTTP の往復**だった。GraphQL では往復は1回になり、その N 回が**サーバーの中の SQL**に移った
- **DB のエラーが外に出た**: 101字のタイトルは、スキーマを通って DB の CHECK 制約で止まり、`ERROR: new row for relation "posts" violates check constraint "posts_title_check" (SQLSTATE 23514)` が 200 でそのまま返った。gqlgen の既定のエラーの出し方は `err.Error()` をそのまま使う。day14 は `problem.go` で中身を隠していた。error presenter（[graph/errors.go](api/graph/errors.go)）で、DB のエラーは「内部のエラー」にしてログに残し、23514 だけを `BAD_USER_INPUT` で返すようにした
- `first` の上限（100）もスキーマに書けないので、resolver で確かめる（[graph/paging.go](api/graph/paging.go)）

## ステップ3: DataLoader

dataloadgen v0.0.10 で、`Post.comments` と `Comment.post` を、溜めて1本で取るようにした（[graph/loaders.go](api/graph/loaders.go)・[store/batch.go](api/store/batch.go)）。Loader はリクエストごとに作り、ヘッダー `x-loader` がある時だけ使う（値で wait を変える）。投稿ごとの3件は `ROW_NUMBER() OVER (PARTITION BY post_id ORDER BY id)` で絞る（まとめた SQL の `LIMIT` は全体に効くため）。`first` は Loader のキーに入れた。素朴な時と同じ data が返ることを確かめた。

SQL の本数（N=20）と中央値（ms、各50回）:

| クエリ | N | 素朴 | wait 16ms（既定） | wait 1ms | wait 0 |
|---|---|---|---|---|---|
| A | 10 | 11本・4.2 | 2本・**23.3** | 2本・4.2 | 11本・2.5 |
| A | 20 | 21本・4.1 | 2本・23.2 | 2本・4.7 | 17本・3.2 |
| A | 100 | 101本・11.9 | 2本・27.5 | 2本・6.3 | 30本・6.1 |
| B | 10 | 41本・4.9 | 3本・41.7 | 3本・5.3 | 18本・3.3 |
| B | 20 | 81本・8.7 | **3本**・42.7 | 3本・6.0 | 38本・4.8 |
| B | 100 | 401本・37.2 | 3本・45.9 | 3本・**7.7** | 43本・9.8 |

予想は B=3本（ユーザー・Claude）、A の N=10 は遅くなる（ユーザー・Claude）。結果は B=3本、A の N=10 は 4.2 → 23.3ms。

- **B は 81 → 3本**: 投稿・コメント・戻る先の投稿が1本ずつ。戻る先の投稿は `Query.posts` で取ったものだが、id で取る Loader には入っていないので、もう1本出る（`Prime` で入れれば2本）。60件のコメントが指す20件の投稿は、1本の `WHERE id = ANY($1)` で20件だけ取った
- **既定の wait 16ms は、待つ段の数だけ足される**: A（待つのはコメントの1段）は +19ms、B（コメントと戻る先の投稿の2段）は +34ms。手元の DB では SQL 1本が速いので、本数を減らした得より待ちの損が大きく、N=100 の B 以外は素朴より遅くなった
- **wait 1ms で、本数も時間も両方得た**: 同じ階層の resolver は 1ms の間にすべて `Load` を呼んでいて、本数は 16ms の時と同じ 2本・3本になった。B の N=100 は 37.2 → 7.7ms
- **wait 0 は、まとまり方が当てにならない**: A の N=20 で 17本、B の N=100 で 43本。最初の `Load` の直後にバッチを閉じるので、その時までに並んだ分だけがまとまる
- wait は「同じ階層の resolver が全部 `Load` を呼び終えるまでの時間」より長ければよい。既定の 16ms は、DB が遠く SQL 1本の往復が長い環境向けの値で、手元の構成では大きすぎた

## ステップ4: REST（day14）と並べる

掲示板のトップ画面（投稿20件の題・作者＋各投稿のコメント最新3件）のデータを、day14 の REST API（同じ DB、`:8014`）と GraphQL（DataLoader・wait 1ms）で揃えた。間に「1リクエストごとに 50ms 遅らせる中継」を置き、回線の往復の代わりにした（[step4.mjs](step4.mjs)）。REST は一覧の後にコメントを20本。同時に6本（HTTP/1.1 のブラウザの上限）と20本（HTTP/2 の多重化の代わり）で測った。揃った画面の中身は3つとも同じ。各30回の中央値。

| 方式 | リクエスト | 応答の合計 | 50ms の中継 | 中継の遅れなし |
|---|---|---|---|---|
| REST（同時6本） | 21 | 27.6 KB | 299 ms | 19 ms |
| REST（同時20本） | 21 | 27.6 KB | 128 ms | 11 ms |
| GraphQL | 1 | **4.9 KB** | **61 ms** | 5 ms |

予想は、時間が「同じくらい」（ユーザー）・「GraphQL が数倍速い」（Claude）、バイトが「GraphQL の方が大きい」（ユーザー）・「GraphQL が半分以下」（Claude）。結果は、GraphQL が 4.9倍速く（6本の時）、バイトは 1/5.6。

- **時間は往復の段の数で決まった**: REST（6本）は 1+⌈20/6⌉ = 5段で 299ms ≒ 5×50ms＋処理。同時20本にしても一覧の後でないとコメントを頼めないので、2段の 128ms が下限。GraphQL は1段で 61ms。往復の遅れがない手元でも、21本の HTTP の処理の分だけ REST が遅い（19 対 5ms）
- **取りすぎが、包みの分より大きかった**: REST の一覧だけで 16.2 KB で、うち約 12 KB は一覧に出さない `body`（200字×20件）。コメントの口も `id`・`createdAt`・`nextCursor` を毎回返す。GraphQL の `edges { node { … } }` と欄名の繰り返しは、それに比べて小さい
- **エラー**: 存在しない投稿は、REST が 404（`application/problem+json`）、GraphQL が 200 で `{"data":{"post":null}}`。GraphQL では「無い」は状態コードでなく、null の欄で表す
- **HTTP キャッシュ**: day14 も day70 も `Cache-Control`・`ETag` を付けていない。付ければ REST の GET は URL ごとにブラウザ・CDN で効く。GraphQL は POST の1つの URL なので、そのままでは効かない（GET で受ける `transport.GET` も足していない）

## ステップ5: 重いクエリへの守り

守りが `first` の上限（100）だけの状態で、次のクエリを1回ずつ送った（[step5.mjs](step5.mjs)、DataLoader・wait 1ms）。

- screen: 掲示板の画面（ステップ4）
- a: 投稿20件 → コメント5件 → 投稿 → コメント5件 … を深さ分辿る（`Comment.post` があるので循環できる）
- b: 別名で `posts(first: 100) { … title }` を100個
- c: screen と同じ形で `posts(first: 100)`・`comments(first: 100)`

| クエリ | クエリの長さ | 応答 | 時間 | SQL | サーバーの RSS |
|---|---|---|---|---|---|
| a（深さ2） | 220 B | 142 KB | 0.12 s | 3 | 39 MB |
| a（深さ4） | 344 B | 3.5 MB | 0.45 s | 3 | 252 MB |
| a（深さ6） | **468 B** | **87.2 MB** | **32 s** | **3** | **940 MB** |
| b | 5.2 KB | 373 KB | 0.26 s | 100 | — |
| c | 121 B | 35 KB | 0.03 s | 3 | — |

次に、gqlgen の複雑さの上限（`extension.FixedComplexityLimit`）を入れた。点数は gqlgen の既定（欄1つ1点、子を足すだけ）と、リストの欄に件数を掛ける関数（[graph/complexity.go](api/graph/complexity.go)）の2通り。

| クエリ | 既定の点数 | 上限 10（画面ぎりぎり） | 件数を掛けた点数 | 上限 1000 |
|---|---|---|---|---|
| screen | 10 | 通る | 341 | 通る |
| a（深さ6） | 44 | 止まる | 7,031,181 | 止まる |
| b | 400 | 止まる | 30,100 | 止まる |
| c | **10** | **通る** | 40,501 | 止まる |

予想は、a の応答が「数十 MB」（ユーザー・Claude）、上限で「a・b は止まり c は通る」（ユーザー・Claude）。どちらも当たり。

- **468バイトのクエリで、87 MB・32秒・メモリ 940 MB**。DataLoader がどの深さでも同じ id をまとめ、覚えた値を返すので、SQL は3本のまま。DB は無傷で、Go のサーバーが応答を組む所で膨らむ。深さが1増えるごとに約5倍（コメント5件）
- **既定の点数は深さに比例するだけで、量は深さの指数で増える**: 深さ6の a は 44点で、画面（10点）の4.4倍しかない。上限を 50 に緩めると、a が通って 87 MB・97秒かかった。正当なクエリのために上限を少し上げるだけで、穴が開く
- **既定の点数では c が素通り**: `first: 100` も `first: 3` も同じ10点。今のデータは各投稿にコメント5件なので 35 KB で済んだが、コメントが増えれば 100×100 件まで返す
- **件数を掛けると、3つとも画面との差がはっきりした**（a は画面の2万倍）。代わりに、点数の関数をリストの欄ごとに書き、スキーマに欄を足すたびに直す
- 上限で断る時の状態コードは **200**（ステップ1の検証の失敗は 422）。断った時の SQL は 0本で、実行の前に止まる
- `handler.New` ではイントロスペクション（`__schema`）が既定で閉じていた（`introspection disabled`）。`handler.NewDefaultServer` は開けるが、Deprecated になっている。Postman や playground で補完を使うには、`extension.Introspection{}` を足す

## まとめ

| | REST + OpenAPI（day14） | GraphQL（day70） |
|---|---|---|
| 画面1つの往復（50ms の中継） | 21本・299 ms（同時6本） | 1本・61 ms |
| 応答 | 27.6 KB（一覧の `body` などの取りすぎ） | 4.9 KB |
| N+1 | クライアントの HTTP の往復として出る | サーバーの SQL として出る（81本）。DataLoader で3本 |
| DataLoader の払うもの | — | 待つ段ごとに wait が足される（既定 16ms で +19〜34ms。1ms で十分まとまった） |
| 入力の決まり | 文字数・pattern・format まで仕様に書ける | 型・必須・知らない欄だけ。PATCH の省略と null を区別できない |
| エラー | 状態コード（400・404）＋ Problem Details | 検証は 422、実行は 200 ＋ `errors`、無いは `null`。既定で DB のエラー文が外に出る |
| 重いクエリ | 口ごとに重さが決まっている | 468バイトで 87 MB。既定の複雑さは件数を掛けず、点数の関数を自分で書く |
| HTTP キャッシュ | GET は URL ごとに効く | POST の1つの URL で、そのままでは効かない |

**GraphQL は速いのではなく、「往復と取りすぎ」を「サーバーの実行の難しさ」と交換している**。往復と取りすぎは数字のとおり大きく減った。代わりに、N+1（DataLoader と wait の調整）、重いクエリ（件数を掛ける点数）、エラーの出し方（presenter）、入力の中身の検証（resolver と DB）を、サーバー側が自分で埋めることになった。

- **向く**: 画面・クライアントが多く、要るものがばらばら（モバイルと Web）で、回線の往復が効く時。BFF（day23）を画面ごとに増やす代わりになる
- **向かない**: 公開 API・CDN のキャッシュを効かせたい読み物・単純な CRUD。day14 の OpenAPI のように、入力の中身まで仕様で約束したい時
- N+1 は GraphQL 固有ではなく「親1件ごとに子を取る関数を、親の数だけ呼ぶ」ことで起きる。GraphQL は、画面を知らないまま欄ごとの resolver で答えるので、何もしなければそうなる

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| day14 の決まりのうち、スキーマだけで守れるのは | 6つのうち2つ（必須・知らない欄）。UUID は組み込みのスカラーで3つ |
| 素朴な resolver の SQL の本数 | 1+N。コメントから投稿へ戻ると 1+N+3N（N=20 で 81本） |
| DataLoader で本数と時間はどうなるか | 81 → 3本。時間は wait しだいで、16ms だと遅くなり、1ms で両方得た |
| REST と比べて、往復・バイト・時間は | 21本 → 1本、27.6 → 4.9 KB、50ms の中継で 299 → 61 ms |
| 重いクエリをどこまで止められるか | 既定の複雑さは深さ・別名を止め、`first` の大きさは素通り。件数を掛ける点数で3つとも止まる |

## 後片付け

- `day070` の Compose は `docker compose down -v` で消した（データは `seed/seed.sql` で作り直せる）
- 手元で動かした day14 と day70 の API は止めた
