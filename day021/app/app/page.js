import { getPosts } from '@/lib/posts';
import PostForm from '@/components/PostForm';
import PostList from '@/components/PostList';

// Server Component。サーバーで動いて HTML になり、このコンポーネントの JS はブラウザに配らない
export default async function Page() {
  return (
    <main>
      <h1>掲示板</h1>
      <PostForm />
      <PostList {...await getPosts()} />
    </main>
  );
}
