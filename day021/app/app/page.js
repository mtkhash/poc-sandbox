import { getLatestPosts } from '@/lib/posts';
import PostForm from '@/components/PostForm';
import DeleteButton from '@/components/DeleteButton';

const fmt = (d) => new Date(d).toLocaleString('ja-JP', { timeZone: 'Asia/Tokyo' });

// Server Component。サーバーで動いて HTML になり、このコンポーネントの JS はブラウザに配らない
export default async function Page() {
  const { posts, generatedAt } = await getLatestPosts();
  return (
    <main>
      <h1>掲示板</h1>
      <p><small>この一覧は {fmt(generatedAt)} に DB から読んだ</small></p>
      <PostForm />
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
    </main>
  );
}
