import { connection } from "next/server";

import { PostForm } from "~/app/_components/PostForm";
import { PostList } from "~/app/_components/PostList";
import { api, HydrateClient } from "~/trpc/server";

// Server Component。tRPC の手続きを HTTP を通さず関数として呼び、結果を React Query の入れ物に入れておく。
// HydrateClient がその中身を HTML に埋め込み、ブラウザの PostList は同じ問い合わせを読み直さずに使う
export default async function Home() {
  // リクエストのたびに作る。書かないと、prefetch が headers() の「動的」の合図（例外）を握りつぶし、
  // Next.js がビルドの時に静的なページにしようとして、PostList が HTTP で localhost:3000 を読みに行って失敗した
  await connection();
  await api.post.list.prefetch({});
  return (
    <HydrateClient>
      <main className="mx-auto max-w-2xl p-4">
        <h1 className="mb-4 text-2xl font-bold">掲示板</h1>
        <PostForm />
        <PostList />
      </main>
    </HydrateClient>
  );
}
