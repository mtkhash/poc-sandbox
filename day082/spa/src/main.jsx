import { createRoot } from 'react-dom/client';
import { BrowserRouter, Routes, Route, Link, useParams } from 'react-router';
import { posts } from './posts.js';
const SITE = 'https://spa.example.test';

// React 19 は部品の中の <title>・<meta> を <head> に移す（JS が動いた後）
function Home() {
  return (
    <>
      <title>手元メディア</title>
      <meta name="description" content="コーヒーを手元で試して書くメディア" />
      <h1>記事の一覧</h1>
      <ul>{posts.map((p) => <li key={p.slug}><Link to={`/posts/${p.slug}/`}>{p.title}</Link></li>)}</ul>
    </>
  );
}
function Post() {
  const { slug } = useParams();
  const p = posts.find((x) => x.slug === slug);
  if (!p) return <><title>見つかりません | 手元メディア</title><h1>見つかりません</h1></>;
  return (
    <article>
      <title>{`${p.title} | 手元メディア`}</title>
      <meta name="description" content={p.description} />
      {/* day82 ステップ2: React 19 が <head> に移す。JS が動いた後だけ */}
      <meta property="og:type" content="article" />
      <meta property="og:url" content={`${SITE}/posts/${p.slug}/`} />
      <meta property="og:title" content={p.title} />
      <meta property="og:description" content={p.description} />
      <meta property="og:image" content={`${SITE}/og/${p.slug}.png`} />
      <meta name="twitter:card" content="summary_large_image" />
      <h1>{p.title}</h1>
      <time dateTime={p.date}>{p.date}</time>
      <div dangerouslySetInnerHTML={{ __html: p.html }} />
    </article>
  );
}
createRoot(document.getElementById('root')).render(
  <BrowserRouter>
    <header><Link to="/">手元メディア</Link></header>
    <main>
      <Routes>
        <Route path="/" element={<Home />} />
        <Route path="/posts/:slug/" element={<Post />} />
        <Route path="*" element={<><title>見つかりません | 手元メディア</title><h1>見つかりません</h1></>} />
      </Routes>
    </main>
  </BrowserRouter>
);
