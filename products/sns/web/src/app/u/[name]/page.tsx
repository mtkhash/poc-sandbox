import { notFound } from "next/navigation";
import { Suspense } from "react";
import { setFollow } from "~/app/actions";
import { PostList } from "~/components/PostList";
import { api } from "~/lib/bff";
import { publicPosts, publicProfile } from "~/lib/public";

type Go = Awaited<ReturnType<typeof api>>["go"];
const fetchProfile = (go: Go, name: string) => go.GET("/users/{name}", { params: { path: { name } } });
const fetchPosts = (go: Go, name: string, cursor?: string) =>
  go.GET("/users/{name}/posts", { params: { path: { name }, query: { cursor, limit: 20 } } });

const followLabel = { none: "フォローする", pending: "承認待ち（取り下げる）", accepted: "フォロー中（やめる）" } as const;

export default function Page({ params, searchParams }: {
  params: Promise<{ name: string }>;
  searchParams: Promise<{ cursor?: string }>;
}) {
  return (
    <Suspense fallback={<p className="muted">読み込んでいます…</p>}>
      <Profile params={params} searchParams={searchParams} />
    </Suspense>
  );
}

// プロフィール。名前・自己紹介・数は全員に同じなので作り置き（publicProfile）から出し、
// 見る人によって違う部分（フォローの状態・投稿が見えるか・自分のいいね）は、ログインしている時だけ毎回 Go に聞く
async function Profile({ params, searchParams }: {
  params: Promise<{ name: string }>;
  searchParams: Promise<{ cursor?: string }>;
}) {
  const { name } = await params;
  const { cursor } = await searchParams;
  const { session, go } = await api();
  // ログインしている人の分は先に頼んでおき（待たない）、作り置きのプロフィールを待って先に描く（ステップ4）
  const mine = session ? { prof: fetchProfile(go, name), posts: fetchPosts(go, name, cursor) } : null;
  // 先に頼んだ分は、プロフィールで失敗すると誰も待たなくなり、unhandledRejection になった（ステップ6）。
  // 失敗を「扱った」印だけを付けておく（待つ側の await では、これまでどおり失敗が届く）
  mine?.prof.catch(() => {});
  mine?.posts.catch(() => {});
  const pub = await publicProfile(name);
  if (pub.status === 404) notFound();
  if (!pub.data) throw new Error(`profile: ${pub.status}`);
  const p = pub.data;
  return (
    <>
      <section className="card profile">
        <h1>{p.displayName} {p.isPrivate && <span title="鍵アカウント">🔒</span>}</h1>
        <p className="muted">@{p.name}</p>
        {p.bio && <p>{p.bio}</p>}
        <p className="counts">
          <span><b>{p.postCount}</b> 投稿</span>
          <span><b>{p.followingCount}</b> フォロー</span>
          <span><b>{p.followerCount}</b> フォロワー</span>
        </p>
        {mine && (
          <Suspense fallback={null}>
            <FollowBox prof={mine.prof} />
          </Suspense>
        )}
      </section>
      <Suspense fallback={<p className="muted">投稿を読み込んでいます…</p>}>
        {mine ? <MyPosts posts={mine.posts} name={name} me={session!.userName} /> : <PublicPosts name={name} cursor={cursor} />}
      </Suspense>
    </>
  );
}

async function FollowBox({ prof }: { prof: ReturnType<typeof fetchProfile> }) {
  const { data } = await prof;
  if (!data?.viewer) return null; // 自分のプロフィール
  const following = data.viewer.following;
  return (
    <>
      {data.viewer.followedBy === "accepted" && <p className="muted">フォローされています</p>}
      <form action={setFollow.bind(null, data.name, following === "none")}>
        <button>{followLabel[following]}</button>
      </form>
    </>
  );
}

async function MyPosts({ posts, name, me }: { posts: ReturnType<typeof fetchPosts>; name: string; me: string }) {
  const r = await posts;
  if (r.data) return <PostList page={r.data} me={me} moreHref={(c) => `/u/${name}?cursor=${c}`} />;
  if (r.response.status === 403) return <p className="card muted">🔒 {r.error?.detail}</p>;
  return <p className="error">投稿を読めませんでした</p>;
}

async function PublicPosts({ name, cursor }: { name: string; cursor?: string }) {
  // 作り置きの中で 5xx を投げる（day64 ステップ4）。一覧だけが読めない時は、プロフィールは出したまま、今までどおりこの行で知らせる
  const r = await publicPosts(name, cursor).catch(() => null);
  if (!r) return <p className="error">投稿を読めませんでした</p>;
  if (r.data) return <PostList page={r.data} moreHref={(c) => `/u/${name}?cursor=${c}`} />;
  if (r.status === 403) return <p className="card muted">🔒 {r.detail}</p>;
  return <p className="error">投稿を読めませんでした</p>;
}
