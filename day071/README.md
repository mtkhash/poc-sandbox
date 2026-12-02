# day71: gRPC / Connect（day14 の掲示板を protobuf で・3つのプロトコル・ストリーミング・ブラウザから・互換性）

## ステータス

完了

day14 の掲示板（投稿とコメントの CRUD、OpenAPI が先）を、protobuf のスキーマが先（Go + connect-go v2.0.2、buf v1.75.0）で作り直す。gRPC は「型の約束を全言語に配ること」と「送る量・CPU」を得る代わりに、「線の上が読めない・ブラウザからの制限・HTTP の文化（状態コード・キャッシュ）から外れる」を払う。Connect はその払う分を、1つのハンドラーが gRPC・gRPC-Web・Connect（ただの HTTP POST + JSON）を話すことで減らす。day70 の GraphQL とも並べる。

1=proto と生成（スキーマで守れる決まり）、2=1つのハンドラーを3つのプロトコルで呼ぶ、3=ストリーミング、4=ブラウザから（day14・day70 と同じ画面）、5=互換性（フィールド番号・buf breaking と oasdiff）、6=まとめ。

```sh
cd day071/api
go tool buf lint && go tool buf generate          # proto/board/v1/board.proto から gen/ を作る（生成器は go.mod の tool）
go test ./server/ -run TestSchemaOnlyValidation -v # ステップ1（DB なし）
cd .. && docker compose up -d --wait               # DB（127.0.0.1:5471）。テーブルは day014/db/migrations
docker compose exec -T db psql -U app board < seed/seed.sql   # 投稿 200 件・各コメント 5 件（day70 と同じ）
go run ./api                                       # :8071 で Connect・gRPC（h2c）・gRPC-Web を受ける
./step2.sh                                         # ステップ2: 話し方ごとのバイト数と、無い投稿の状態コード
cd api && go run ./cmd/streamcheck                 # ステップ3: 3つの形 × HTTP/1.1・h2c × 3つの話し方
go build -o /tmp/day71api . && go run ./cmd/resume /tmp/day71api   # ステップ3: 途中で止めて張り直す（:8072 で子プロセス）
go run ./cmd/relay                                 # ステップ4: 50ms 遅らせる中継 :8171（DELAY で変える。GET /__count でメソッドごとの数）
cd ../web && npm ci && npx playwright install chromium && npm run gen   # gen は src/gen に TypeScript を作る
npm run dev                                        # 画面 :5173（API とは別のオリジン。CORS_MAX_AGE=600 go run . で Max-Age を付ける）
node step4.mjs && node step4b.mjs                  # ステップ4: 画面のデータを A・B・C で、同じページで続けて、ブラウザからのストリーム
cd ../api && go test ./compat/ -v && ../step5.sh   # ステップ5: 新しい版を古い型で読む・buf breaking の3つの物差し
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

## ステップ2: 1つのハンドラーを3つの話し方で呼ぶ

DB につないだハンドラー（[server/board.go](api/server/board.go)・[store/store.go](api/store/store.go)）を、1つのポートで HTTP/1.1 と h2c（TLS なしの HTTP/2）で開けた（[main.go](api/main.go)）。`ListPosts`（20件、本文200字の日本語）と、無い投稿の `GetPost` を、curl で話し方ごとに送った（[step2.sh](step2.sh)。gRPC 系の本文は protobuf のバイトと5バイトの包みを `printf` で組む）。

| 話し方 | ListPosts の本文 | 無い投稿の HTTP | 結果の置き場所 |
|---|---|---|---|
| Connect JSON | 16,346 B | **404** | 本文 `{"code":"not_found"}` |
| Connect protobuf | 14,018 B（**85.8%**） | 404 | 同 |
| gRPC（h2c） | 14,023 B（包み5） | 200 | trailer の `grpc-status: 5` |
| gRPC-Web | 14,044 B（包み5＋末尾の trailer の包み21） | 200 | ヘッダーの `Grpc-Status: 5`（本文なしの時） |
| Connect JSON + gzip | 700 B | | |
| Connect protobuf + gzip | 600 B | | |

予想は、大きさが「半分くらい」（ユーザー）・「8割以上」（Claude）、状態コードは「Connect だけ 404」（ユーザー・Claude）。結果は 85.8% と、Connect だけ 404。

- **protobuf が削るのは包みだけ**: 14,018 B のうち 12,000 B は本文の UTF-8（200字×3B×20件）。1件あたりの差は約116 B で、欄の名前（約50 B）と時刻（JSON の29字 → `Timestamp` の約12 B）×2。day70 の 1/5.6 は送らない欄（取りすぎ）の差で、包み方の差ではなかった
- **gzip で差はほぼ消える**: JSON + gzip（700 B）は、圧縮しない protobuf の 1/20。種のデータは同じ文の繰り返しで、圧縮が効きすぎてはいる。protobuf の大きさの利点が効くのは、数・列挙が多いデータ
- **gRPC の失敗は HTTP では 200**: ストリームの途中で失敗することもあるので、結果は本文の後ろ（trailer）に置く。アクセスログ・ロードバランサーの 5xx の割合からは成功に見え、`grpc-status` を読む道具が要る。Connect の単発は day14 と同じ 404
- **人が叩く道具**: Connect の JSON はただの curl で呼べた（`idempotency_level = NO_SIDE_EFFECTS` のメソッドは GET でも可）。`buf curl` は3つとも話せるが、`.proto`（`--schema`）かリフレクションがないと `failed to find service named "board.v1.BoardService"` で止まる

## ステップ3: ストリーミング

[board.proto](api/proto/board/v1/board.proto) に、`WatchPosts`（サーバー。after_id より後と、これから作られる投稿）・`ImportPosts`（クライアント）・`CommentStream`（双方向）を足した（[server/stream.go](api/server/stream.go)）。`WatchPosts` は day56 と同じく、先に Hub の受け口を作ってから DB の after_id より後を出し直し、重なった分（送った最大の id 以下）を捨てる。Go のクライアントで組み合わせを試した（[cmd/streamcheck](api/cmd/streamcheck/main.go)、双方向は「1通送って、閉じる前に1通受ける」を2回）。

| 接続 | 話し方 | 単発 | サーバー | クライアント | 双方向 |
|---|---|---|---|---|---|
| HTTP/1.1 | Connect・gRPC・gRPC-Web | 動いた | 動いた | 動いた | **505** |
| h2c | Connect・gRPC・gRPC-Web | 動いた | 動いた | 動いた | 動いた |

次に、`WatchPosts` の途中でサーバーを止め、止まっている間に DB へ B・C を入れて起こし直した（[cmd/resume](api/cmd/resume/main.go)）。

| | 届いたもの |
|---|---|
| 止めた直後の Receive | なし。`internal: protocol error: incomplete envelope`（5ms） |
| 起こし直した後、前のストリーム | なし。同じエラーのまま |
| after_id なしで張り直す | なし（B・C を取りこぼす） |
| after_id = A で張り直す | B・C・D（D は張り直した後に作った分） |

予想は、HTTP/1.1 で動くのが「サーバーとクライアント」、切れた時は「張り直しは自分で」（ユーザー・Claude とも）。どちらも当たり。

- **半二重は HTTP/1.1 で動き、全二重だけ止まる**: 双方向は、connect-go のサーバーが HTTP/1.x のリクエストを読む前に 505 で断り、接続を閉じる（ソースのコメントは「全二重を期待するクライアントが固まらないように」）
- **gRPC も HTTP/1.1 で動いた**: connect-go 同士なら、chunked の後ろの trailer で `grpc-status` を運べた。gRPC の仕様は HTTP/2 で、ほかの実装とでは当てにできない
- **切れた時のコードは `internal`**: gRPC で「やり直してよい」を表す `unavailable` ではないので、コードで自動のやり直しを決めると、この切れ方はやり直されない
- **張り直しと after_id はアプリが書く**: day56 の EventSource は、自分で張り直して `Last-Event-ID` を送った。サーバー側の出し直しの作りは day56 と同じで済んだ

## ステップ4: ブラウザから呼ぶ

connect-es v2.3.0（[web/src/main.ts](web/src/main.ts)。TypeScript は protoc-gen-es v2.17.0 で [buf.gen.web.yaml](api/buf.gen.web.yaml) から作る）で、day70 のステップ4と同じ画面（投稿20件＋各コメント3件 = 21本）を Chromium（Playwright）で取った（[web/step4.mjs](web/step4.mjs)）。画面（`localhost:5173`）と API は別のオリジンで、サーバーに CORS を足した（[server/cors.go](api/server/cors.go)）。間に 50ms 遅らせる中継を置き（[cmd/relay](api/cmd/relay/main.go)）、プリフライトは Playwright の `request` のイベントに出ないので、中継で数えた。各回新しいコンテキスト、10回の中央値。画面の中身は3つとも同じ。

| 方式 | 時間 | リクエスト | うちプリフライト |
|---|---|---|---|
| A: Connect POST + JSON（既定） | **506 ms** | 42 | **21** |
| B: Connect GET（`useHttpGet`） | 289 ms | 21 | 0 |
| C: gRPC-Web（protobuf） | 504 ms | 42 | 21 |
| （day70）day14 の REST、同時6本 | 299 ms | 21 | — |
| （day70）GraphQL | 61 ms | 1 | — |

同じページで A を続けて取ると（[web/step4b.mjs](web/step4b.mjs)）、プリフライトは1回目 21・直後の2回目 0・6秒後の3回目 21（`Access-Control-Max-Age: 600` を付けると 21・0・0）。ブラウザからのストリームは、`WatchPosts` は Connect・gRPC-Web とも動き、`CommentStream`（双方向）は `The fetch API does not support streaming request bodies` で、ネットワークに出る前に止まった。

予想は、プリフライトが「3〜10本」（ユーザー・Claude）、時間が「REST より速い」（ユーザー）・「REST より遅い」（Claude）。結果は 21本と、REST の 1.7倍。

- **同時に出したリクエストは、全部がプリフライトを送る**: 覚えは答えが返った後に始まるリクエストにしか効かない。20本の `ListComments` は `Promise.all` で同時に始まり、20本とも覚えが空だった。`ListPosts` の分は URL が違う（Connect の URL はメソッドごと）。Max-Age は1回目には効かず、5秒より後の再読み込みにだけ効いた
- **時間は往復の段の数で決まる**: B は 1+⌈20/6⌉ = 5段で、day14 の REST と同じ 289ms。A はプリフライトで 2+⌈40/6⌉ = 9段の 506ms。プリフライトは往復を倍にし、同時6本の枠も食う。protobuf のバイトの差（ステップ2で14%）はほとんど効かない
- **避け方**: 読むメソッドを GET にする（プリフライトなし、HTTP のキャッシュも効く）、同じオリジンから呼ぶ（day23 の BFF の後ろ）、画面用のメソッドで1本にする（day70 の GraphQL にあたるが、画面ごとに口が増える）
- **ブラウザで双方向は作れない**: fetch はリクエストの本文を少しずつ送れない（HTTP/1.1 では）。サーバーストリームは HTTP/1.1 の同時6本の枠を1本使い続ける（day56 の SSE と同じ）

## ステップ5: 互換性

`Post` の新しい版を5通り書き（[compat.proto](api/proto/compat/v1/compat.proto)）、今の `board.v1.Post`（古いクライアント）でバイナリと JSON から読んだ（[compat/compat_test.go](api/compat/compat_test.go)。JSON は connect-go と同じ `DiscardUnknown: true`）。

| # | 変更 | バイナリ | JSON |
|---|---|---|---|
| A | 名前の変更（`author_name` → `display_name`、番号4は同じ） | 読めた | **黙って空** |
| B | 番号の変更（`title` 2 → 8） | **黙って空**（番号8は知らない欄として取っておく） | 読めた |
| C | 消した番号3を `summary` に使い直す | **黙って別の値**（`body="要約です"`） | 黙って空 |
| D | `comment_count` int32 → int64（5） | 読めた | 読めた（int64 は JSON で `"5"`） |
| D' | 同（2147483657） | **黙って負の数**（-2147483639） | エラー（`invalid value for int32 field`） |
| E | 欄を足す | 読めた | 読めた |

`board.proto` を同じように書き換えた写しを、今の版と `buf breaking` で比べた（[step5.sh](step5.sh)）。R は `body` を `reserved 3; reserved "body";` にして消したもの。

| # | WIRE | WIRE_JSON | FILE |
|---|---|---|---|
| A 名前 | 通す | 止める | 止める |
| B 番号 | **止める**（`reserved` せずに消した） | 止める | 止める |
| C 使い直し | **通す** | 止める（名前の変更として） | 止める |
| D 型を広げる | **通す** | 止める | 止める |
| E 足す | 通す | 通す | 通す |
| R `reserved` で消す | 通す | 通す | 止める（生成したコードから欄が消える） |

予想は、A が「バイナリだけ読める」（ユーザー・Claude）、C が「body が空」（ユーザー）・「body に要約」（Claude）、WIRE が止めるのは「1個」（ユーザー・Claude）。結果は、A はバイナリだけ、C は要約が body に入り、WIRE は B の1個。

- **バイナリは番号、JSON は名前が約束**: A と B で壊れる方が入れ替わった。Connect は1つのサーバーが両方を話すので、両方を守る。C も、バイナリでは「黙って別の値」、JSON では「黙って空」と壊れ方が逆
- **壊れてもエラーにならない**: エラーは D' の JSON だけ。ステップ1の「知らない欄を捨てる・必須がない」が、壊れたことを隠す側に働く
- **WIRE は「番号と種類が読めるか」しか見ない**: C は番号3が同じ種類で残り、D は int32 と int64 が同じ varint なので通した。実際には C は別の意味の値を出し、D' は符号まで変わった。JSON も話すなら WIRE_JSON 以上
- **消す時は `reserved`**: R は WIRE・WIRE_JSON を通り、`reserved 3` の後に `summary = 3` を足すと `use of reserved field number 3` でビルドが止まった。day14 の OpenAPI と oasdiff（JSON の名前と型を見る。WIRE_JSON に近い）には、「この名前・番号を二度と使わない」を書く場所がない

## まとめ

| | REST + OpenAPI（day14） | GraphQL（day70） | gRPC / Connect（day71） |
|---|---|---|---|
| スキーマだけで守れる day14 の決まり | 7つ | 2つ（必須・知らない欄） | 0（素の proto3）。protovalidate で5つ（知らない欄と null は無理） |
| 線の上 | JSON | JSON | protobuf は JSON の 85.8%（本文が日本語の時）。gzip で差はほぼ消える |
| 失敗の HTTP の状態コード | 400・404 | 検証 422、実行 200 | Connect の単発は 400・404。gRPC・gRPC-Web とストリームは 200（結果は trailer か最後の包み） |
| 画面（50ms の中継・ブラウザの同時6本） | 21本・299 ms | 1本・61 ms | GET 21本・289 ms。POST は全部にプリフライトで 42本・506 ms |
| ストリーム | なし（SSE・WebSocket を別に作る） | Subscription | `.proto` に書ける。HTTP/1.1 は半二重まで、ブラウザで双方向は不可。張り直しと after_id はアプリが書く |
| 人が叩く | curl | playground | Connect の JSON は curl。gRPC は `buf curl` ＋ `.proto` かリフレクション |
| 互換性 | 名前が約束。oasdiff | 名前が約束 | バイナリは番号・JSON は名前。壊れても黙って空か別の値。`reserved` と buf breaking（WIRE_JSON 以上） |

**gRPC は「型の約束を全言語に配ること」と「ストリームを仕様に持つこと」を得て、「人とブラウザと HTTP の道具から遠くなること」を払う**。バイトの節約は、文字の多いデータでは1〜2割で、主な得ではなかった。Connect は、払う分のうち「curl で叩けない・ブラウザに中継が要る・失敗が 200」を、単発の呼び出しについて REST に近づける。ただしブラウザからの POST はプリフライトが毎回付き、双方向は HTTP/2 のサーバー同士でしか使えない。

- **向く**: サービス同士の内部の呼び出し（day79–80 のマイクロサービス）、多くの言語に同じ型を配る時、サーバー同士の双方向のストリーム
- **向かない**: 公開 API・CDN のキャッシュを効かせたい読み物（GET にはできるが、URL が中身の符号化になる）、入力の中身まで仕様で約束したい時（protovalidate は付け忘れられる部品）、ブラウザから別オリジンで多くの呼び出しを並べる画面（GET か同じオリジンにする）
- **Connect を使う時の決まり**: 読むメソッドに `idempotency_level = NO_SIDE_EFFECTS` を付けてブラウザから GET で呼ぶ、検証のインターセプターを必ず付ける、`buf breaking` は WIRE_JSON 以上、消した欄は `reserved`

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| day14 の決まりのうち、スキーマだけで守れるのは | 素の proto3 で0、protovalidate で5（知らない欄は読む時に捨て、null は省略と同じ） |
| 3つの話し方で、バイトと失敗の出し方はどう違うか | protobuf は 85.8%。無い投稿は Connect だけ 404、gRPC・gRPC-Web は 200 と `grpc-status: 5` |
| HTTP/1.1 で使えるストリームと、切れた時 | サーバー・クライアントは動き、双方向は 505。切れると `internal` で終わり、after_id を渡して張り直せば取りこぼさない |
| ブラウザから同じ画面を取ると | POST は21本すべてにプリフライトで 506 ms、GET なら REST と同じ 289 ms。双方向は fetch で作れない |
| 互換性の壊れ方と buf breaking | バイナリは番号・JSON は名前が約束。番号の使い直しは黙って別の値。WIRE は使い直しと桁あふれを通す |

## 後片付け

- `day071` の Compose は `docker compose down -v` で消した（データは `seed/seed.sql` で作り直せる）
- 手元で動かした API・中継・Vite は止めた
