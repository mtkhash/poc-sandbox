# day22: フルスタック TypeScript（T3: Next.js + tRPC + Prisma + Tailwind）で掲示板

Webスタックの変遷の8つ目（2020年代）。day21 と同じ掲示板を、**DB の定義（Prisma のスキーマ）から型を作り、サーバーの関数（tRPC の手続き）を画面から同じ型で呼ぶ**形にする。基準線は day21（Server Component ＋ Supabase。画面と DB の関数の間に型がない）。

## ステータス

完了（2026-10-18）

## 位置づけ

- Next.js（8090）→ tRPC の手続き → Prisma → PostgreSQL 17（54330）。どちらも Docker Compose で手元だけ（`127.0.0.1`）
- 一覧は Server Component が手続きを**関数として**呼ぶ（HTTP を通らない）。ブラウザからの読み直し・投稿は `/api/trpc/<手続き>` の HTTP

## 進め方

1=準備と一覧（create-t3-app・Prisma のスキーマ → 型・tRPC の query）、2=投稿・削除（mutation と zod）、3=型がどこで書き間違いを止めるか（day21 の `rpc()` と比べる）、4=tRPC の通信と安全（HTTP の形・バッチ・CSRF）、5=Prisma と Drizzle、6=まとめ

## ステップ1: 準備と一覧

```sh
docker compose up -d   # npm ci → prisma migrate deploy → next build → next start
curl localhost:8090/
```

**雛形**: `create-t3-app 7.40`（`--CI --trpc --prisma --tailwind --appRouter --dbProvider postgres`）。雛形の版は Next 15・Prisma 6・zod 3 で一世代古く、**Next.js 16.4・Prisma 7.10・tRPC 11.19・zod 4.6・Tailwind 4.3・TypeScript 7.0** に上げた（Prisma の npm の `latest` は 8.0 の RC を指していたので 7.10.1 に固定）。`app/node_modules/` は 139 パッケージ・725MB（day21 の約2倍。Prisma 一式 210MB・Next.js 207MB）。

**Prisma 7 で変わった所**: 接続先の URL はスキーマでなく [prisma.config.ts](app/prisma.config.ts) に書く。生成器は `prisma-client`（TS のソースを `src/generated/prisma/` に出す。別のプロセスで動く Rust のクエリエンジンはなくなり、SQL を組み立てる部品は Rust から作った WASM としてアプリの中で動く。ステップ5）で、接続はドライバーアダプター（`@prisma/adapter-pg` ＝ node-postgres）。

**DB（[prisma/schema.prisma](app/prisma/schema.prisma)）**: `prisma migrate dev` がスキーマから [migration.sql](app/prisma/migrations/20261018044535_posts/migration.sql) を作る。`@db.VarChar(30)` は SQL にも入るが、**CHECK 制約（本文が1文字以上など）はスキーマに書けない**。削除キーのハッシュは PrismaClient の `omit: { post: { deleteKeyHash: true } }` で既定の SELECT から外した（[src/server/db.ts](app/src/server/db.ts)）。戻り値の型からも消えるので、画面で `p.deleteKeyHash` と書くと型エラー。HTML にも入っていない（day21 は列の GRANT で同じことをした）。

**動かすまでに止まった所**:

| | 起きたこと | 直し方 |
|---|---|---|
| 型だけの import | 雛形の `import { type AppRouter } from "~/server/api/root"` は、`verbatimModuleSyntax` の下で `import "~/server/api/root"` が残る。ルーター → DB（pg）までブラウザ向けの JS に入ろうとし、`server-only` と `Can't resolve 'net'` でビルドが止まった | `import type { AppRouter }` |
| TypeScript 7 | `baseUrl` が廃止されて型検査が止まった（TS5102） | `baseUrl` を消す（`paths` は tsconfig の場所から読まれる） |
| 静的なページになった | `/` が prefetch だけだと、ビルドで `ECONNREFUSED 127.0.0.1:3000`。tRPC のサーバー用の呼び出しは `headers()` を読み、ビルドの時はそれが「動的」の合図の例外を投げる。React Query の `prefetchQuery` は `.catch(noop)` で全部のエラーを捨てるので、Next.js は静的と判断した。その後、ブラウザ用の PostList がサーバーで描かれる時に、`/api/trpc` を HTTP で読みに行った | ページの頭で `await connection()`（`/` が ƒ になった） |

TypeScript 7 の型検査は 0.8〜0.9秒。

**一覧（[src/app/page.tsx](app/src/app/page.tsx)・[_components/PostList.tsx](app/src/app/_components/PostList.tsx)・[routers/post.ts](app/src/server/api/routers/post.ts)）**: Server Component が `api.post.list.prefetch({})` で手続きを直接呼び、`HydrateClient` が結果を HTML に埋め込む。ブラウザの PostList は `useSuspenseQuery` で同じ結果を使う。`createdAt` は superjson のおかげで、ブラウザでも `Date` のまま届く（JSON だけだと文字列になる）。

| | day21（Next.js ＋ Supabase） | day22（T3） |
|---|---|---|
| ページ | Static（作り置き、投稿で捨てる） | **Dynamic**（リクエストのたびに DB を読む。T3 の既定） |
| 最初の HTML | 17.0KB。投稿が2回（HTML・RSC のデータ） | 14.6KB。投稿が2回（HTML・React Query に渡す中身。superjson の JSON） |
| JS | 6本・570KB（gzip 175KB） | **9本・670KB（gzip 207KB）**。差の約100KB が tRPC・React Query・superjson |
| 応答（200回の中央値） | 11ms（作り置き） | 8ms（毎回 DB。p95 13ms） |
| 見る時に動くもの | Node 122MB ＋ Supabase の6コンテナ | Node 197MB ＋ PostgreSQL 50MB |

## ステップ2: 投稿・削除

**流れ**: フォーム（[PostForm.tsx](app/src/app/_components/PostForm.tsx)）→ `POST /api/trpc/post.create`（tRPC の mutation）→ zod → bcryptjs → Prisma → 成功したら `utils.post.list.invalidate()` で一覧を `GET /api/trpc/post.list` で読み直す。削除（[DeleteButton.tsx](app/src/app/_components/DeleteButton.tsx)）も同じ形。

**入力のルールは1つ（[src/lib/postInput.ts](app/src/lib/postInput.ts)）**: 同じ zod のスキーマを、手続きの `.input()` とブラウザの送る前の確認の両方で使う。ブラウザで止まった空の本文は、送信が0回だった。サーバーのエラーは `errorFormatter` で `zodError.fieldErrors` として項目ごとに届き、型も付く。

| curl で手続きを直接 | 結果 |
|---|---|
| 空白だけの本文・対になっていないサロゲート（`\ud800`）・数字の本文・551文字 | 400（`BAD_REQUEST`）。項目ごとのメッセージ（数字は zod の英語の既定文） |
| 絵文字20個の名前 | 通る。**zod 4.6 の `.max()` は文字列を文字の数（コードポイント）で数える**（UTF-16 の数では 40）。DB の `VARCHAR(30)`・`char_length` と同じ |
| `GET` で `post.create` | 405（mutation は POST だけ） |
| 削除: 違うキー・キーなしの投稿・ない id・消した後 | どれも `{ ok: false }`（言い分けない） |
| 削除: id が文字の `"26"` | 400 |

**削除キー**: bcryptjs（純粋な JS）でコスト10、1回 78ms。投稿の手続きは、キーありで 79ms、キーなしで 8ms（一覧の読み直しは 5ms）。照合の時だけ `omit: { deleteKeyHash: false }` で読み、`deleteMany({ where: { id, deleteKeyHash } })` で消す（読んでから消すまでに他の人が消していても例外にしない）。day21 は照合まで DB の中（pgcrypto）で、ハッシュが DB の外に出なかった。day22 ではアプリに読み込む。bcrypt は 72 バイトより後ろを無視する（73バイト目だけ違うキーで照合が通った）。削除キーは16文字（UTF-8 で最大64バイト）なので収まる。

**Prisma が送る SQL**（PostgreSQL の `log_statement = all` で見た）: 一覧は `omit` した列を書かない `SELECT … WHERE id < $1 ORDER BY id DESC LIMIT $2 OFFSET $3`。投稿の `created_at` は、DB の `DEFAULT` ではなく **Prisma がアプリの時計で作って `$4` として送っていた**（`@default(now())` はアプリ側で値を作る）。削除は `SELECT`（ハッシュ込み）→ `DELETE … WHERE id = $1 AND delete_key_hash = $2` の2文。全部の文をログに出すと、パラメーターとしてハッシュがログに残る（day21 は平文のキーを DB の関数に渡していたので、残るのは平文）。

**CHECK 制約**: `prisma migrate dev --create-only` で空のマイグレーションを作り、[SQL を手で書いた](app/prisma/migrations/20261018053715_post_checks/migration.sql)（空の文字列を止める）。Prisma は CHECK を見ないので、`prisma migrate diff`（DB → スキーマ）は空で、消そうともしない。

**DB が断った時**: 一時的に zod の上限を 600 にして 550 文字を送ると、500 で **Prisma の文がそのままブラウザに返った**（`Invalid prisma.post.create() invocation: The provided value for the column is too long…`。値は入っていない）。tRPC は本番でも例外の `message` を返すので、`errorFormatter` で `INTERNAL_SERVER_ERROR` の文を差し替え、中身は `route.ts` の `onError` でログにだけ出した（雛形は開発の時だけ出していた）。

**DB が止まっている時の `GET /`**: 500。手続きが**2回**動いた（prefetch の失敗は握りつぶされ、サーバーで描く PostList が `http://localhost:3000/api/trpc/post.list` を**自分自身に HTTP で**呼んだ）。DB が動いている時は1回。

**ブラウザで確かめた**（Playwright 1.64 の Chromium）:

- JS あり: 読み込みの時の `/api/trpc` は0回。投稿は `POST post.create` → `GET post.list` の**2往復**で、一覧に出るまで約0.5秒（day21 の Server Action は1往復で、応答に新しい一覧が入っていた）。削除は違うキーで alert、正しいキーで消える。`<b>` は文字のまま
- JS なし: 雛形と同じ `onSubmit` だけのフォームは、**`GET /?name=…&body=…&deleteKey=himitsu` で送られ、削除キーが URL に載った**（`<form>` の既定は GET）。`method="post"` にしても、Next.js は `POST /` でページを描き直して 200 を返すだけで、**投稿は黙って捨てられた**（tRPC の入口は `/api/trpc` だけ）。day21 は JS なしでも投稿できた

**型検査で止まった所**: `isWellFormed` が `lib: ES2022` になく TS2550。`ES2024` に上げても止まり続け、Next.js が `.next/cache/.tsbuildinfo` に残した TypeScript 7 の差分検査の記録が古い設定のままだった（消すと通った）。

## ステップ3: 型がどこで書き間違いを止めるか

わざと壊して `tsc --noEmit`（`next build` の型検査と同じ。0.53〜0.58秒）を走らせ、試した後は git で戻した。

| 壊したもの | 気づいた所 |
|---|---|
| 画面で手続きの名前 `post.delete` → `post.remove` | 型検査（`DeleteButton.tsx`。メッセージは tRPC の型が長々と出る） |
| 画面で引数の名前 `deleteKey` → `deleteKy` | 型検査（`Did you mean to write 'deleteKey'?`） |
| 画面で引数の型（id を文字に） | 型検査 |
| 画面で戻り値の `ok` → `okay` | 型検査 |
| 手続きの戻り値 `posts` → `items` | 型検査（画面の `PostList.tsx`） |
| スキーマの列 `body` → `content`（generate する） | 型検査。手続きの `create` と、**画面の `p.body`** の2か所（Prisma → tRPC → 画面と型が渡る） |
| 同じ（generate を忘れる） | **通る**（型は前の `body` のまま） |
| スキーマ・コードを全部直して generate、マイグレーションは作り忘れる | **型検査もビルドも通る**。起動後に `GET /`・投稿が 500（`P2022 ColumnNotFound`） |
| 古い版の JS が、ない手続き・古い形の引数で呼ぶ（デプロイの直後） | 実行の時。tRPC が 404（`NOT_FOUND`）、zod が 400 |

**型と DB の食い違いを見つける**: `prisma migrate status` は「`Database schema is up to date!`」（マイグレーションのフォルダーと DB を比べるだけ）。`prisma migrate diff --from-config-datasource --to-schema prisma/schema.prisma --exit-code` は終了コード 2 で見つけた。差分の SQL は `DROP COLUMN "body"` ＋ `ADD COLUMN "content"` で、Prisma は名前の変更を「消して作る」と読む（`migrate dev` は「26件の値が消える」と警告し、必須の列を足せずに止まった）。TS の名前だけを変えるなら `content String @map("body")`（差分は空）。DB の列も変えるなら、マイグレーションの SQL を手で `RENAME COLUMN` に書き換える。

**day21 の同じ書き間違い**（day21 の Supabase を手元で一時的に立て、`rpc()` と同じ `POST /rest/v1/rpc/…` を送った。day21 のコードは JS なので型検査はない）:

| | day21（`rpc()`） | day22（tRPC） |
|---|---|---|
| 引数の名前 `p_nmae`・足りない引数・関数の名前 | 実行して 404（`PGRST202`。`Perhaps you meant … p_name` と候補が出る） | 型検査で止まる。外から送られたら zod が 400・tRPC が 404 |
| 数字の本文 `123` | **200 で文字列 `"123"` として保存** | 型検査で止まる。外から送られたら zod が 400 |

## ステップ4: tRPC の通信と安全

**HTTP の形**: query は `GET /api/trpc/post.list?input=<JSON>`、mutation は `POST`（GET は 405）。`?batch=1` で `post.list,post.list` のように並べると1回にまとまり、応答は配列。雛形の `httpBatchStreamLink`（`trpc-accept: application/jsonl`）では、番号付きの行が終わった順に流れてくる。値は superjson の `{"json":…, "meta":{"values":{"posts.0.createdAt":["Date"]}}}`。GET の応答に `cache-control` は付かない。

**CSRF**（`Origin: http://evil.example` の curl と、別のオリジン `localhost:9999` に置いたページから Playwright で）:

| 送り方 | 足す前 | 足した後 |
|---|---|---|
| curl・`application/json` | **200（保存された）** | 403 |
| ブラウザの `fetch`・`application/json` | プリフライトに `Access-Control-Allow-Origin` がなく、ブラウザが止めた（OPTIONS は 204・`allow: GET, HEAD, OPTIONS, POST`） | 同じ |
| `fetch` no-cors・`text/plain`、`<form enctype=text/plain>` | 415（tRPC が JSON 以外を断る） | 403 |
| `<form enctype=multipart/form-data>` | **tRPC は受け取り**、`FormData` が zod に渡って 400 | 403 |
| `Origin: null` | — | 403 |
| 別のサイトからの GET（query） | 200 | 200（応答は相手の JS から読めない） |

守っていたのは「JSON 以外を断る」と「CORS を開けていない」で、Origin は見ていない。CORS を開ける・`FormData` を受ける手続きを足すと穴が開き、Cookie でログインする形（雛形で選べる NextAuth）にすると効いてくるので、[route.ts](app/src/app/api/trpc/[trpc]/route.ts) で POST の Origin と Host（`x-forwarded-host`）を比べて 403 にした（day21 の Server Action が自分でしていたこと）。

**上限**:

| | 既定 | 起きたこと | 足した後 |
|---|---|---|---|
| バッチの数（`maxBatchSize`） | **上限なし** | 削除キー付きの `post.create` を200個まとめた1回（13.8KB）で200件保存、18秒。bcrypt が Node を占め、**その間の `GET /` が 16.9秒待たされた** | 10（[trpc/limits.ts](app/src/trpc/limits.ts)。ブラウザのリンクの `maxItems` も同じ数）。200個は 400（7ms） |
| 本文の大きさ | **上限なし**（`maxBodySize` は Node の HTTP 用のアダプターにだけあり、Next.js が使う fetch 用にはない） | 20MB の JSON を読み切ってから zod が 400（0.37秒、メモリ +18MB） | 64KB を超える `Content-Length` は 413（chunked は止まらない） |

足した後も、ブラウザの投稿・削除（ステップ2の確認）はそのまま動いた。

## ステップ5: Prisma と Drizzle

一覧（`post.list`）と同じものを Drizzle 0.45.4 で `post.listDrizzle` として書いた（[src/server/drizzle/](app/src/server/drizzle/)。表は Prisma のマイグレーションのまま、Drizzle は読むだけ）。

**スキーマ**: Drizzle は TS で書き、生成しない。`drizzle-kit pull` で DB から作らせると、Prisma では書けなかった **CHECK 制約2つも取り込んだ**が、空の文字列の既定値を `.default(')` と**壊れた TS**で書き出し（型検査で TS1002）、日時を `mode: 'string'`（文字列で返す）にしたので、直して [schema.ts](app/src/server/drizzle/schema.ts) にした。drizzle-kit を入れると `npm audit` が moderate 4件（中の古い esbuild の開発サーバーの問題）を出し、`audit fix --force` は drizzle-kit を 0.18.1 に**下げる**案だった（開発の時だけ使い、esbuild のサーバーも立てないのでそのまま）。

| | Prisma 7.10 | Drizzle 0.45 |
|---|---|---|
| 書き方 | `findMany({ where: { id: { lt } }, orderBy, take })` | `select({…}).from(posts).where(lt(…)).orderBy(desc(…)).limit(…)`（SQL の順） |
| 送った SQL | `SELECT "public"."posts"."id", … WHERE … < $1 ORDER BY … DESC LIMIT $2 OFFSET $3` | `select "id", … from "posts" where "posts"."id" < $1 order by "posts"."id" desc limit $2` |
| ハッシュを読まない | `omit`（クライアント全体の既定にできる） | `select` に列を書く。書かない `select()` の行の型には `deleteKeyHash` が入る |
| 戻り値の型・応答 | 同じ（型のテストで一致を確かめた。応答も時刻を除いて同じ） | ← |
| 1回（300回の中央値） | 3.8ms（p95 5.4ms） | 3.5ms（p95 6.4ms） |
| node_modules | `@prisma` 170MB ＋ `prisma` 42MB | `drizzle-orm` 16MB ＋ `drizzle-kit` 10MB |
| 一覧を読むだけの入口を esbuild で束ねた大きさ（pg を除く） | **4.86MB（gzip 1.74MB）**。うち 4.58MB が SQL を組み立てる WASM（`query_compiler_fast_bg.postgresql.wasm` の base64） | **85KB（gzip 22KB）** |
| 起動して1回読む（3回） | 1回目の問い合わせ 96〜111ms・最大メモリ 87MB | 19〜23ms・61MB |

温まった後の速さは同じで、差は大きさと起動の時（day21 の Vercel のような、冷えた関数が起きるたび）に出る。

**SQL を前もって見る**: Drizzle は `.toSQL()` で DB に送らずに SQL と値を取り出せ、そのまま `EXPLAIN ANALYZE` に渡せた（26件なので `Seq Scan`。day21 の10万件では主キーの索引を使った）。Prisma は実行した後のログで見る。重さはどちらも DB に尋ねないと分からない。

## ステップ6: まとめ

### day15〜22 を並べる

| | day15〜18（CGI〜MVC） | day19 MERN | day20 Jamstack | day21 サーバーレス＋BaaS | day22 T3 |
|---|---|---|---|---|---|
| HTML を作る時 | リクエストのたび | ブラウザで | ビルドの時 | 最初に開かれた時に作って覚える | リクエストのたび（雛形の既定） |
| 画面とサーバーの間 | フォームの POST | 手で決めた JSON | 別に置いた API | Server Action・`rpc()`（型なし） | tRPC（**型が画面まで届く**） |
| 投稿が見えるまで | 1往復 | 2往復 | 次のビルド | 1往復（応答に新しい一覧） | **2往復**（書いてから読み直す） |
| JS なしの投稿 | できる | できない | できない | できる | **できない**（雛形の `onSubmit` だけ） |
| 検証 | サーバー | 両方に別々に | API | アプリ＋DB の CHECK | **1つの zod を両方で**＋DB の CHECK |
| 削除キーの照合 | アプリ | アプリ | API | DB の中（pgcrypto） | アプリ（bcryptjs） |
| 守りの置き場所 | フレームワーク（CSRF・上限） | 自分で | 自分で | DB の権限 | 型と zod。Origin・上限は自分で足した |
| 書き間違いに気づく時 | 実行して（Laravel は黙って null） | 実行して | ビルド（Astro）・実行 | 実行して（404） | **型検査（0.5秒）**。DB の実物とのずれは実行して |
| JS（gzip） | 0 | 222KB | 0〜223KB | 175KB | 207KB |

コードは、画面 180行・サーバー 272行（tRPC・Prisma・Drizzle・入力のルール）・つなぎ（`trpc/`）140行・スキーマと SQL 38行。雛形が書いたつなぎを、ほぼ全部読んで直した。

| | 楽になった | 追いにくくなった・新しい落とし穴 |
|---|---|---|
| 型 | 手続きの名前・引数・戻り値・列の名前の書き間違いが、エディタと 0.5秒の型検査で止まる。スキーマの変更が画面のファイルまで届く | 型が見るのはコードどうしだけ。generate・マイグレーションを忘れても型検査とビルドは通り、起動後に 500。`migrate status` は気づかず、`migrate diff --exit-code` が要る。名前の変更は「消して作る」と読まれる |
| 検証 | 1つの zod をブラウザとサーバーで使う。古い版の JS からの呼び出しも zod が 400 で止める | ブラウザの確認は守りではない。zod 4 の数え方など、前提を確かめないと誤る |
| つなぎ目 | API の仕様を書かない（`/api/trpc` はアプリの中の通路） | 部品の組み合わせなので、つなぎ目で止まった（型だけの import がサーバーのコードを連れて行く・prefetch が動的の合図を握りつぶす・TS 7 の `baseUrl` と `.tsbuildinfo`）。DB が止まると自分自身に HTTP を送る |
| 安全 | JSON 以外は tRPC が 415。SQL は全部プレースホルダー | Origin を見ない。バッチの数・本文の大きさが上限なし（1回 13.8KB のリクエストで 17秒止まった）。500 の文が Prisma のまま返る。JS なしのフォームが削除キーを URL に載せた |
| ORM | Prisma の `omit` で隠す列を既定にできる。Drizzle は SQL の形で書け、`.toSQL()` で前もって見られる | Prisma は CHECK を書けず、束ねると 4.86MB（WASM）で起動の1回目が約100ms。Drizzle は隠す列を毎回書く |

**ここまでの流れ**: day15〜18 は1つのアプリの中で HTML まで作り、day19 で画面と API が分かれて約束が人の頭の中に移り、day20・21 で作る場所と時が動いた。day22 はもう一度1つのアプリにまとめ、分かれていた約束を**型**にした。MVC と同じ形に戻ったが、書く量を規約と実行の時の魔法で減らす代わりに、型の推論で減らし、間違いをビルドの前に止める。その代わり、同梱のフレームワークが入口でしていたこと（CSRF・上限・エラーの文）を自分で持つ。型が守るのは「自分が書いたコードどうし」で、外から来るもの（DB の実物・古い版の JS・攻撃）は zod と入口の確かめで受ける。

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| DB の定義から画面まで、型がどこまで届くか | スキーマの列の名前の変更が、手続きと画面の `p.body` の2か所で止まった（3） |
| day21 の `rpc()` の書き間違いがどこで止まるか | day21 は実行して 404・数字の本文は黙って保存。day22 は型検査で止まり、外からは zod が 400（3） |
| 型で止まらないものは何か | generate・マイグレーションの忘れ（起動後に 500）、デプロイ直後の古い JS（zod・tRPC が実行の時に止める）（3） |
| tRPC の通信と CSRF・上限 | JSON 以外は 415 だが Origin は見ない。バッチの数・本文の大きさは上限なし。Origin と上限を足した（4） |
| JS なしで動くか（day21 の Server Action との違い） | 雛形のフォームは削除キーを URL に載せ、`method="post"` でも投稿は黙って捨てられた（2） |
| Prisma と Drizzle の違い | SQL・型・温まった後の速さは同じ。大きさ 4.86MB と 85KB、起動の1回目 約100ms と約20ms。Drizzle の pull は CHECK まで取り込むが壊れた TS も書いた（5） |

## 後片付け

`docker compose down -v`（コンテナと DB のボリューム）。`app/node_modules`（786MB）・`app/.next`（78MB）・`app/src/generated`・Playwright のイメージを消した。`node:24-alpine`・`postgres:17-alpine` のイメージは残す。雛形が作った `app/.env`（git には入らない）は手元に残っている
