import { notFound } from "next/navigation";
import { setFollow } from "~/app/actions";
import { PostList } from "~/components/PostList";
import { api } from "~/lib/bff";

const followLabel = { none: "フォローする", pending: "承認待ち（取り下げる）", accepted: "フォロー中（やめる）" } as const;

// プロフィール。誰でも見られるが、見る人によって「フォローの状態」と「投稿が見えるか」が変わる
export default async function Profile({ params, searchParams }: {
  params: Promise<{ name: string }>;
  searchParams: Promise<{ cursor?: string }>;
}) {
  const { name } = await params;
  const { cursor } = await searchParams;
  const { session, go } = await api();
  const path = { path: { name } };
  // プロフィールと投稿は互いに依存しないので、Go へ同時に頼む
  const [prof, posts] = await Promise.all([
    go.GET("/users/{name}", { params: path }),
    go.GET("/users/{name}/posts", { params: { ...path, query: { cursor, limit: 20 } } }),
  ]);
  if (prof.response.status === 404) notFound();
  if (!prof.data) throw new Error(`profile: ${prof.response.status}`);
  const p = prof.data;
  const following = p.viewer?.following ?? "none";
  return (
    <>
      <section className="card profile">
        <h1>{p.displayName} {p.isPrivate && <span title="鍵アカウント">🔒</span>}</h1>
        <p className="muted">@{p.name}{p.viewer?.followedBy === "accepted" && " ・ フォローされています"}</p>
        {p.bio && <p>{p.bio}</p>}
        <p className="counts">
          <span><b>{p.postCount}</b> 投稿</span>
          <span><b>{p.followingCount}</b> フォロー</span>
          <span><b>{p.followerCount}</b> フォロワー</span>
        </p>
        {session && p.viewer && (
          <form action={setFollow.bind(null, p.name, following === "none")}>
            <button>{followLabel[following]}</button>
          </form>
        )}
      </section>
      {posts.data ? (
        <PostList page={posts.data} me={session?.userName} moreHref={(c) => `/u/${name}?cursor=${c}`} />
      ) : posts.response.status === 403 ? (
        <p className="card muted">🔒 {posts.error?.detail}</p>
      ) : (
        <p className="error">投稿を読めませんでした</p>
      )}
    </>
  );
}
