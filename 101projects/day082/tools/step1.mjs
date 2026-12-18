// ステップ1: 記事 12 本を curl 相当（JS なし）と Chromium（JS あり）で読み、
// 記事ごとの題・説明・本文の目印・ほかの記事へのリンクが取れるかを数える
import { readdirSync, readFileSync } from 'node:fs';
import { chromium } from 'playwright';
const posts = readdirSync('content/posts').map((f) => {
  const raw = readFileSync(`content/posts/${f}`, 'utf8');
  return { slug: f.replace('.md', ''), title: raw.match(/^title: (.*)$/m)[1], description: raw.match(/^description: (.*)$/m)[1] };
});
const sites = { A: 'http://127.0.0.1:4321', B: 'http://127.0.0.1:4322' };
function check(html, p) {
  const title = html.match(/<title[^>]*>([^<]*)<\/title>/)?.[1] ?? '';
  const desc = html.match(/<meta name="description" content="([^"]*)"/)?.[1] ?? '';
  return {
    title: title.startsWith(p.title),
    desc: desc === p.description,
    body: html.includes(`${p.slug}-body`),
    link: /<a [^>]*href="\/posts\/(?!PLACEHOLDER)[^"]+\/"/.test(html.replace(`href="/posts/${p.slug}/"`, '')),
  };
}
const sum = (rows) => Object.fromEntries(['title', 'desc', 'body', 'link'].map((k) => [k, rows.filter((r) => r[k]).length]).concat([['all', rows.filter((r) => r.title && r.desc && r.body && r.link).length]]));
const browser = await chromium.launch();
const out = [];
for (const [name, base] of Object.entries(sites)) {
  const raw = [], js = [];
  let bytes = 0, titles = new Set();
  for (const p of posts) {
    const html = await (await fetch(`${base}/posts/${p.slug}/`)).text();
    bytes = html.length; titles.add(html.match(/<title[^>]*>([^<]*)</)?.[1]);
    raw.push(check(html, p));
    const page = await browser.newPage();
    await page.goto(`${base}/posts/${p.slug}/`, { waitUntil: 'networkidle' });
    js.push(check(await page.content(), p));
    await page.close();
  }
  out.push({ site: name, mode: 'JS なし', ...sum(raw), htmlBytes: bytes, distinctTitles: titles.size });
  out.push({ site: name, mode: 'JS あり', ...sum(js) });
}
console.table(out);
await browser.close();
