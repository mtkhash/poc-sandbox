import Link from 'next/link';
import DeleteButton from './DeleteButton';

const fmt = (d) => new Date(d).toLocaleString('ja-JP', { timeZone: 'Asia/Tokyo' });

// 一覧の部分（Server Component）。最新のページと古いページで同じものを使う
export default function PostList({ posts, next, generatedAt }) {
  return (
    <>
      <p><small>この一覧は {fmt(generatedAt)} に DB から読んだ</small></p>
      {posts.map((p) => (
        <article key={p.id} id={`post-${p.id}`}>
          <header>
            <strong>{p.name}</strong>
            <time dateTime={p.created_at}>{fmt(p.created_at)}</time>
            <DeleteButton id={p.id} />
          </header>
          {/* React の {} はエスケープする（サーバーで HTML にする時も同じ） */}
          <p className="body">{p.body}</p>
        </article>
      ))}
      <nav>
        <Link href="/">最新の投稿</Link>
        {next && <> <Link href={`/older/${next}`}>古い投稿</Link></>}
      </nav>
    </>
  );
}
