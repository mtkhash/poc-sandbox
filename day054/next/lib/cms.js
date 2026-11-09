import 'server-only';
import { readFileSync } from 'node:fs';
import { cacheLife, cacheTag } from 'next/cache';

// C は Strapi、D は WordPress の REST から読む（day54 ステップ1）。画面の側は同じ形 { slug, title, date, category, html, pdf } だけを見る。
// 'use cache' の作り置きは、時間では捨てない（cacheLife('max')）。CMS からの知らせ（app/api/revalidate）で名札 'articles' ごと捨てる
const SOURCE = process.env.SOURCE ?? 'strapi';
const CMS = process.env.CMS_URL;
const PUBLIC = process.env.CMS_PUBLIC_URL ?? '';

export async function articles(category) {
  'use cache';
  cacheLife('max');
  cacheTag('articles', `articles:${category}`);
  return SOURCE === 'wp' ? fromWordPress(category) : fromStrapi(category);
}

export async function article(category, slug) {
  return (await articles(category)).find((a) => a.slug === slug) ?? null;
}

// day21 で、Next.js の fetch-cache が勝手に古い応答を使ったので、作り置きは 'use cache' だけで持つ
const get = async (url) => {
  const res = await fetch(url, { cache: 'no-store' });
  if (!res.ok) throw new Error(`${SOURCE} ${res.status} ${url}`);
  return [await res.json(), res.headers];
};

async function fromStrapi(category) {
  const out = [];
  for (let page = 1; ; page++) {
    const q = `filters[category][$eq]=${category}&sort[0]=date:desc&sort[1]=publishedAt:desc&populate=attachment&pagination[pageSize]=100&pagination[page]=${page}`;
    const [{ data, meta }] = await get(`${CMS}/api/articles?${q}`);
    out.push(...data.map((a) => ({
      slug: a.slug, title: a.title, date: a.date, category,
      html: (a.body ?? '').split('\n\n').map((p) => `<p>${escape(p)}</p>`).join(''),
      pdf: a.attachment ? PUBLIC + a.attachment.url : null,
    })));
    if (page >= meta.pagination.pageCount) return out;
  }
}

async function fromWordPress(category) {
  const [[cat]] = await get(`${CMS}/wp-json/wp/v2/categories?slug=${category}`);
  const out = [];
  for (let page = 1; ; page++) {
    const [data, headers] = await get(`${CMS}/wp-json/wp/v2/posts?categories=${cat.id}&per_page=100&page=${page}&_fields=slug,title,date,content,pdf_url`);
    // 本文は WordPress が作った HTML（kses で絞られた、編集者の書いたもの）をそのまま使う。タイトルは文字参照になっているので戻す
    out.push(...data.map((p) => ({ slug: p.slug, title: unescape(p.title.rendered), date: p.date.slice(0, 10), category, html: p.content.rendered, pdf: p.pdf_url })));
    if (page >= Number(headers.get('x-wp-totalpages'))) return out;
  }
}

const escape = (s) => s.replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`);
const unescape = (s) => s.replace(/&#(\d+);/g, (_, n) => String.fromCodePoint(Number(n))).replace(/&amp;/g, '&').replace(/&lt;/g, '<').replace(/&gt;/g, '>').replace(/&quot;/g, '"');

// 下書きのプレビュー（day54 ステップ2）。作り置きを通らず、CMS の資格で下書きを読む。
// 資格は /out（data/out。git の外）から読む: Strapi は読むだけのトークン、WordPress はアプリケーションパスワード

export async function draftArticle(category, slug) {
  if (SOURCE === 'wp') {
    const pw = readFileSync('/out/wp-app-password.txt', 'utf8').trim();
    const auth = 'Basic ' + Buffer.from(`admin:${pw}`).toString('base64');
    const res = await fetch(`${CMS}/wp-json/wp/v2/posts?slug=${slug}&status=draft,pending,future,publish&_fields=slug,title,date,content,pdf_url`, { cache: 'no-store', headers: { authorization: auth } });
    const [p] = res.ok ? await res.json() : [];
    return p ? { slug: p.slug, title: unescape(p.title.rendered), date: p.date.slice(0, 10), category, html: p.content.rendered, pdf: p.pdf_url } : null;
  }
  const token = JSON.parse(readFileSync('/out/strapi-tokens.json', 'utf8'))['day54-preview'];
  const res = await fetch(`${CMS}/api/articles?filters[slug][$eq]=${slug}&status=draft&populate=attachment`, { cache: 'no-store', headers: { authorization: `Bearer ${token}` } });
  const a = res.ok ? (await res.json()).data[0] : null;
  return a ? { slug: a.slug, title: a.title, date: a.date, category, html: (a.body ?? '').split('\n\n').map((p) => `<p>${escape(p)}</p>`).join(''), pdf: a.attachment ? PUBLIC + a.attachment.url : null } : null;
}
