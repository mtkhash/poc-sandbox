import { Suspense } from 'react';
import { draftMode } from 'next/headers';
import { notFound } from 'next/navigation';
import { article, articles, draftArticle } from '@/lib/cms';

export async function generateStaticParams() {
  const all = await Promise.all(['news', 'ir'].map(async (category) => (await articles(category)).map((a) => ({ category, slug: a.slug }))));
  return all.flat();
}

export default function ArticlePage({ params }) {
  return <Suspense fallback={<p>読み込み中…</p>}><Article params={params} /></Suspense>;
}

async function Article({ params }) {
  const { category, slug } = await params;
  if (!['news', 'ir'].includes(category) || !/^[a-z0-9-]{1,64}$/.test(slug)) notFound();
  // Draft Mode の Cookie がある時だけ、作り置きを通らずに下書きを読む（day54 ステップ2）
  const { isEnabled } = await draftMode();
  const a = isEnabled ? await draftArticle(category, slug) : await article(category, slug);
  if (!a) notFound();
  return (
    <article>
      {isEnabled && <p className="draft">プレビュー（下書き）</p>}
      <h1>{a.title}</h1><time>{a.date}</time>
      <div dangerouslySetInnerHTML={{ __html: a.html }} />
      {a.pdf && <p><a href={a.pdf}>PDF</a></p>}
    </article>
  );
}
