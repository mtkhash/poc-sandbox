// Strapi の REST から公開済みの記事を読む（ビルドの時だけ動く）。
// 公開の役（Public）が読めるのは published だけ。下書きは ?status=draft でも、トークンがなければ返らない
const CMS = process.env.CMS_URL ?? 'http://strapi:1337';
const PUBLIC = process.env.CMS_PUBLIC_URL ?? 'http://localhost:5410';

export async function articles(category) {
  const out = [];
  for (let page = 1; ; page++) {
    const q = `filters[category][$eq]=${category}&sort[0]=date:desc&sort[1]=publishedAt:desc&populate=attachment&pagination[pageSize]=100&pagination[page]=${page}`;
    const res = await fetch(`${CMS}/api/articles?${q}`);
    if (!res.ok) throw new Error(`strapi ${res.status}`);
    const { data, meta } = await res.json();
    out.push(...data.map(toArticle));
    if (page >= meta.pagination.pageCount) return out;
  }
}

const toArticle = (a) => ({
  slug: a.slug, title: a.title, date: a.date, category: a.category,
  paragraphs: (a.body ?? '').split('\n\n'),
  pdf: a.attachment ? PUBLIC + a.attachment.url : null,
});
