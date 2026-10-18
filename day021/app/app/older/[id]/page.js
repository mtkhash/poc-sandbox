import { Suspense } from 'react';
import { notFound } from 'next/navigation';
import { getPosts } from '@/lib/posts';
import PostList from '@/components/PostList';

// /older/<id>: その id より古い20件。ビルドの時には作らない（id は無数にある）。
// ビルドの時は <Suspense> の外側（見出しと「読み込み中」）だけを外枠（App Shell）として作る。
// 初めての URL は外枠をすぐ返して中身を後から流し込み、裏で完成したページを作って覚える（ISR）。2人目からはそれを返す
// ビルドの時に作るのは、最新のページから「古い投稿」で行く先の1つだけ。
// 書かないと、開かれた id のページを作り置きに格上げしなかった（毎回、外枠＋流し込み）。
// 空の配列はビルドのエラー（Cache Components では1件以上が要る）
export async function generateStaticParams() {
  const { next } = await getPosts();
  return [{ id: String(next ?? 1) }];
}

export default function Older({ params }) {
  return (
    <main>
      <h1>掲示板（古い投稿）</h1>
      <Suspense fallback={<p>読み込み中…</p>}>
        <OlderList params={params} />
      </Suspense>
    </main>
  );
}

async function OlderList({ params }) {
  const { id } = await params;
  if (!/^[1-9][0-9]{0,15}$/.test(id)) notFound();   // 数字以外・大きすぎる値は 404（作り置きの種類を無駄に増やさない）
  return <PostList {...await getPosts(Number(id))} />;
}
