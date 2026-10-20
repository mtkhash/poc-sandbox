import Link from "next/link";
import { deletePost, setLike } from "~/app/actions";
import type { Schemas } from "~/lib/api/client";

const fmt = new Intl.DateTimeFormat("ja-JP", { timeZone: "Asia/Tokyo", dateStyle: "short", timeStyle: "short" });

// PostList は Server Component。いいね・削除は <form action> なので、JS がなくても動く
export function PostList({ page, me, moreHref }: {
  page: Schemas["PostPage"];
  me?: string;
  moreHref?: (cursor: string) => string;
}) {
  if (page.items.length === 0) return <p className="muted">まだ投稿がありません</p>;
  return (
    <>
      <ul className="posts">
        {page.items.map((p) => (
          <li key={p.id} className="post">
            <div className="post-head">
              <Link href={`/u/${p.author.name}`}><b>{p.author.displayName}</b> <span className="muted">@{p.author.name}</span></Link>
              <time className="muted" dateTime={p.createdAt}>{fmt.format(new Date(p.createdAt))}</time>
            </div>
            <p className="post-body">{p.body}</p>
            <div className="post-actions">
              {me ? (
                <form action={setLike.bind(null, p.id, !p.likes.byMe, p.author.name)}>
                  <button className={p.likes.byMe ? "liked" : ""} aria-pressed={p.likes.byMe}>♥ {p.likes.count}</button>
                </form>
              ) : (
                <span className="muted">♥ {p.likes.count}</span>
              )}
              {me === p.author.name && (
                <form action={deletePost.bind(null, p.id)}>
                  <button className="link">消す</button>
                </form>
              )}
            </div>
          </li>
        ))}
      </ul>
      {page.nextCursor && moreHref && <Link className="more" href={moreHref(page.nextCursor)}>もっと見る</Link>}
    </>
  );
}
