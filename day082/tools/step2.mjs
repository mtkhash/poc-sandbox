// ステップ2: SNS のカードのクローラーと同じ読み方（HTML を 1 回取るだけ、JS なし）で og:* を読み、
// og:image の URL（ホストだけ手元に置き換え）を取って、PNG・1200×630 かを確かめる
import { readdirSync, readFileSync } from 'node:fs';
const posts = readdirSync('content/posts').map((f) => ({ slug: f.replace('.md', ''), title: readFileSync(`content/posts/${f}`, 'utf8').match(/^title: (.*)$/m)[1] }));
const sites = { A: 'http://127.0.0.1:4321', B: 'http://127.0.0.1:4322', "B'": 'http://127.0.0.1:4323' };
const og = (html, k) => html.match(new RegExp(`<meta property="og:${k}" content="([^"]*)"`))?.[1];
const rows = [];
for (const [name, base] of Object.entries(sites)) {
  let ogTitle = 0, ogImage = 0, absolute = 0, imgOk = 0, card = 0;
  for (const p of posts) {
    const html = await (await fetch(`${base}/posts/${p.slug}/`, { headers: { 'user-agent': 'Twitterbot/1.0' } })).text();
    if (og(html, 'title') === p.title) ogTitle++;
    const img = og(html, 'image');
    if (!img) continue;
    ogImage++;
    if (/^https:\/\//.test(img)) absolute++;
    const r = await fetch(base + new URL(img).pathname);
    const b = Buffer.from(await r.arrayBuffer());
    const png = b.subarray(1, 4).toString() === 'PNG';
    if (r.ok && png && b.readUInt32BE(16) === 1200 && b.readUInt32BE(20) === 630) imgOk++;
    if (/twitter:card" content="summary_large_image"/.test(html)) card++;
  }
  rows.push({ site: name, 'og:title': ogTitle, 'og:image': ogImage, '絶対 URL': absolute, '画像 1200×630': imgOk, 'twitter:card': card });
}
console.table(rows);
// 画像がない URL を SPA の口で取ると何が返るか
for (const [name, base] of Object.entries(sites)) {
  const r = await fetch(`${base}/og/nai.png`);
  console.log(name, '/og/nai.png →', r.status, r.headers.get('content-type'));
}
