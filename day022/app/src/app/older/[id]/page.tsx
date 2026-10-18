import { notFound } from "next/navigation";

import { PostList } from "~/app/_components/PostList";
import { api, HydrateClient } from "~/trpc/server";

// /older/<id>: その id より古い20件
export default async function Older({ params }: PageProps<"/older/[id]">) {
  const { id } = await params;
  if (!/^[1-9][0-9]{0,8}$/.test(id)) notFound(); // Prisma の Int（PostgreSQL の integer）に収まる桁まで
  const before = Number(id);
  await api.post.list.prefetch({ before });
  return (
    <HydrateClient>
      <main className="mx-auto max-w-2xl p-4">
        <h1 className="mb-4 text-2xl font-bold">掲示板（古い投稿）</h1>
        <PostList before={before} />
      </main>
    </HydrateClient>
  );
}
