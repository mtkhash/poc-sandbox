import { Suspense } from 'react';
import { notFound } from 'next/navigation';
import { articles } from '@/lib/cms';
import List from '@/lib/List';

const LABEL = { news: 'ニュース', ir: 'IR' };
export const generateStaticParams = () => Object.keys(LABEL).map((category) => ({ category }));

// params を読むところは <Suspense> の中に置く（day21）。ビルドの時に作った2つは、丸ごと作り置きになる
export default function CategoryPage({ params }) {
  return <Suspense fallback={<p>読み込み中…</p>}><Category params={params} /></Suspense>;
}

async function Category({ params }) {
  const { category } = await params;
  if (!LABEL[category]) notFound();
  return <><h1>{LABEL[category]}</h1><List items={await articles(category)} /></>;
}
