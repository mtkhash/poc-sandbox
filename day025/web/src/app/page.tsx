import { PostForm } from "~/components/forms";
import { PostList } from "~/components/PostList";
import { requireLogin } from "~/lib/bff";

// ホームのタイムライン。人ごとに中身が違う（自分とフォローしている人の投稿）
export default async function Home({ searchParams }: { searchParams: Promise<{ cursor?: string }> }) {
  const { cursor } = await searchParams;
  const { session, go } = await requireLogin();
  const { data, error } = await go.GET("/timeline", { params: { query: { cursor, limit: 20 } } });
  if (!data) throw new Error(`timeline: ${error?.status}`);
  return (
    <>
      <PostForm />
      <PostList page={data} me={session.userName} moreHref={(c) => `/?cursor=${c}`} />
    </>
  );
}
