import { Suspense } from "react";
import { PostForm, SummaryForm } from "~/components/forms";
import { PostList } from "~/components/PostList";
import { requireLogin } from "~/lib/bff";

// ホームのタイムライン。人ごとに中身が違うので作り置きしない（毎回 Go に聞く）
export default function Home({ searchParams }: { searchParams: Promise<{ cursor?: string }> }) {
  return (
    <Suspense fallback={<p className="muted">読み込んでいます…</p>}>
      <Timeline searchParams={searchParams} />
    </Suspense>
  );
}

async function Timeline({ searchParams }: { searchParams: Promise<{ cursor?: string }> }) {
  const { cursor } = await searchParams;
  const { session, go } = await requireLogin();
  const { data, error } = await go.GET("/timeline", { params: { query: { cursor, limit: 20 } } });
  if (!data) throw new Error(`timeline: ${error?.status}`);
  return (
    <>
      <h1>タイムライン</h1>
      <SummaryForm />
      {/* 投稿の最初の Idempotency-Key（day81 ステップ4）。HTML に入れておけば、hydration の前に押した送信にも付く */}
      <PostForm idemKey={crypto.randomUUID()} />
      <PostList page={data} me={session.userName} moreHref={(c) => `/?cursor=${c}`} />
    </>
  );
}
