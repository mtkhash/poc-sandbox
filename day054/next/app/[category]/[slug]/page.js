import { Suspense } from 'react';
import { notFound } from 'next/navigation';
import { article, articles } from '@/lib/cms';

export async function generateStaticParams() {
  const all = await Promise.all(['news', 'ir'].map(async (category) => (await articles(category)).map((a) => ({ category, slug: a.slug }))));
  return all.flat();
}

export default function ArticlePage({ params }) {
  return <Suspense fallback={<p>読み込み中…</p>}><Article params={params} /></Suspense>;
}

async function Article({ params }) {
  const { category, slug } = await params;
  const a = ['news', 'ir'].includes(category) && /^[a-z0-9-]{1,64}$/.test(slug) ? await article(category, slug) : null;
  if (!a) notFound();
  return (
    <article>
      <h1>{a.title}</h1><time>{a.date}</time>
      <div dangerouslySetInnerHTML={{ __html: a.html }} />
      {a.pdf && <p><a href={a.pdf}>PDF</a></p>}
    </article>
  );
}
