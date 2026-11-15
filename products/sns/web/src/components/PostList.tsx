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
            {process.env.LAB_XSS === "1" ? (
              // 実験用（day59 ステップ5）。本文を HTML として描く＝わざと XSS を作る。CSP で止まるかを見る
              <p className="post-body" dangerouslySetInnerHTML={{ __html: p.body }} />
            ) : (
              <p className="post-body">{p.body}</p>
            )}
            {p.media.length > 0 && (
              // 画像の URL は Go が署名した物（day55 ステップ6）。見てよい投稿にだけ付き、2時間で切れる。サムネイルを出し、押すと表示用
              <div className="post-media">
                {p.media.map((m) => {
                  const k = Math.min(1, 400 / Math.max(m.width, m.height));
                  return (
                    <a key={m.id} href={m.url} target="_blank" rel="noreferrer">
                      {/* 署名した URL は毎時変わるので、next/image の変換（取りに行って作り置き）を通さない */}
                      <img src={m.thumbUrl} width={Math.round(m.width * k)} height={Math.round(m.height * k)} alt="" loading="lazy" />
                    </a>
                  );
                })}
              </div>
            )}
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
