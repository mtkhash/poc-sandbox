"use client";
// ブラウザでも動く部品。最初はサーバーが入れておいた結果を使い、後で読み直す時は /api/trpc/post.list を呼ぶ
import Link from "next/link";

import { DeleteButton } from "~/app/_components/DeleteButton";
import { api } from "~/trpc/react";

const fmt = (d: Date) => d.toLocaleString("ja-JP", { timeZone: "Asia/Tokyo" });

export function PostList({ before }: { before?: number }) {
  // data の型は、サーバーの手続きの戻り値から推論される（posts[].createdAt は superjson のおかげで Date のまま）
  const [data] = api.post.list.useSuspenseQuery({ before });
  return (
    <>
      <p className="text-sm text-gray-500">この一覧は {fmt(data.generatedAt)} に DB から読んだ</p>
      {data.posts.map((p) => (
        <article key={p.id} id={`post-${p.id}`} className="border-b py-2">
          <header className="flex gap-2 text-sm">
            <strong>{p.name}</strong>
            <time dateTime={p.createdAt.toISOString()}>{fmt(p.createdAt)}</time>
            <DeleteButton id={p.id} />
          </header>
          {/* React の {} はエスケープする */}
          <p className="whitespace-pre-wrap">{p.body}</p>
        </article>
      ))}
      <nav className="mt-4 flex gap-4 text-blue-700 underline">
        <Link href="/">最新の投稿</Link>
        {data.next && <Link href={`/older/${data.next}`}>古い投稿</Link>}
      </nav>
    </>
  );
}
