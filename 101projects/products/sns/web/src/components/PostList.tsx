import Link from "next/link";
import { deletePost } from "~/app/actions";
import { LikeButton } from "~/components/LikeButton";
import type { Schemas } from "~/lib/api/client";

const fmt = new Intl.DateTimeFormat("ja-JP", { timeZone: "Asia/Tokyo", dateStyle: "short", timeStyle: "short" });

// PostList は Server Component。削除は <form action> なので、JS がなくても動く。いいねは先に数を変えるため Client Component（day81 ステップ5）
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
            {p.media.length > 0 && (
              // 画像の URL は Go が署名した物（day55 ステップ6）。見てよい投稿にだけ付き、2時間で切れる。サムネイルを出し、押すと表示用
              <div className="post-media">
                {p.media.map((m, i) => {
                  const k = Math.min(1, 400 / Math.max(m.width, m.height));
                  return (
                    // 画像に説明の文（alt）を書く欄はないので、リンクに何の画像かの名前を付ける（day85 ステップ4）
                    <a key={m.id} href={m.url} target="_blank" rel="noreferrer" aria-label={`画像 ${i + 1}/${p.media.length} を開く（新しいタブ）`}>
                      {/* 署名した URL は毎時変わるので、next/image の変換（取りに行って作り置き）を通さない */}
                      <img src={m.thumbUrl} width={Math.round(m.width * k)} height={Math.round(m.height * k)} alt="" loading="lazy" />
                    </a>
                  );
                })}
              </div>
            )}
            <div className="post-actions">
              {me ? (
                <LikeButton postId={p.id} author={p.author.name} liked={p.likes.byMe} count={p.likes.count} />
              ) : (
                <span className="muted"><span aria-hidden="true">♥</span><span className="sr-only">いいね</span> {p.likes.count}</span>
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
