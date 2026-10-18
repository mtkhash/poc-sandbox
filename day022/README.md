# day22: フルスタック TypeScript（T3: Next.js + tRPC + Prisma + Tailwind）で掲示板

Webスタックの変遷の8つ目（2020年代）。day21 と同じ掲示板を、**DB の定義（Prisma のスキーマ）から型を作り、サーバーの関数（tRPC の手続き）を画面から同じ型で呼ぶ**形にする。基準線は day21（Server Component ＋ Supabase。画面と DB の関数の間に型がない）。

## ステータス

進行中（2026-10-18〜）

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

**Prisma 7 で変わった所**: 接続先の URL はスキーマでなく [prisma.config.ts](app/prisma.config.ts) に書く。生成器は `prisma-client`（TS のソースを `src/generated/prisma/` に出す。Rust のクエリエンジンなし）で、接続はドライバーアダプター（`@prisma/adapter-pg` ＝ node-postgres）。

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
