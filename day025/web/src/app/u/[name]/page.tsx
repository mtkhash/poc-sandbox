import { notFound } from "next/navigation";
import { Suspense } from "react";
import { setFollow } from "~/app/actions";
import { PostList } from "~/components/PostList";
import { api } from "~/lib/bff";

type Go = Awaited<ReturnType<typeof api>>["go"];
const fetchPosts = (go: Go, name: string, cursor?: string) =>
  go.GET("/users/{name}/posts", { params: { path: { name }, query: { cursor, limit: 20 } } });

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
  // 投稿の一覧は先に頼んでおき（待たない）、プロフィールだけを待って先に描く。
  // 一覧を <Posts> の中で頼むと、プロフィールを待ってから頼むことになり、往復が直列に並ぶ
  const posts = fetchPosts(go, name, cursor);
  const prof = await go.GET("/users/{name}", { params: path });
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
      {/* 一覧が遅くても、プロフィールまでを先に送る（HTML を流す）。一覧は届いた時に差し込まれる */}
      <Suspense fallback={<p className="muted">投稿を読み込んでいます…</p>}>
        <Posts posts={posts} name={name} me={session?.userName} />
      </Suspense>
    </>
  );
}

async function Posts({ posts, name, me }: {
  posts: ReturnType<typeof fetchPosts>;
  name: string;
  me?: string;
}) {
  const r = await posts;
  if (r.data) {
    return <PostList page={r.data} me={me} moreHref={(c) => `/u/${name}?cursor=${c}`} />;
  }
  if (r.response.status === 403) return <p className="card muted">🔒 {r.error?.detail}</p>;
  return <p className="error">投稿を読めませんでした</p>;
}
