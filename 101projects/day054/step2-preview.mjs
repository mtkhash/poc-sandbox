// day54 ステップ2: 下書きのプレビュー。下書きを作り、(1) 外から見えないか (2) プレビューで見えるか (3) プレビューの後に他の人へ漏れないか を見る。
// 公開済みの記事を下書きで直した場合（題だけ変える）も見る。node step2-preview.mjs
import { readFileSync } from 'node:fs';

const STRAPI = 'http://localhost:5410';
const WP = 'http://localhost:5401';
const tokens = JSON.parse(readFileSync('data/out/strapi-tokens.json', 'utf8'));
const strapiAuth = { authorization: `Bearer ${tokens['day54-writer']}`, 'content-type': 'application/json' };
const wpAuth = { authorization: 'Basic ' + Buffer.from('admin:' + readFileSync('data/out/wp-app-password.txt', 'utf8').trim()).toString('base64'), 'content-type': 'application/json' };
const stamp = Date.now();
const has = async (url, text, headers = {}) => {
  const res = await fetch(url, { headers, redirect: 'manual' });
  const body = await res.text();
  return `${res.status}${body.includes(text) ? ' 見える' : ''}`;
};
const row = (label, ...cols) => console.log([label, ...cols].join(' | '));

// --- 新しい下書き ---
const title = `下書きP-${stamp}`;
const sSlug = `t-ps${stamp}`, wSlug = `t-pw${stamp}`;
await fetch(`${STRAPI}/api/articles?status=draft`, { method: 'POST', headers: strapiAuth, body: JSON.stringify({ data: { title, slug: sSlug, category: 'news', date: '2026-11-09', body: '未公開。' } }) });
const wp = await (await fetch(`${WP}/wp-json/wp/v2/posts`, { method: 'POST', headers: wpAuth, body: JSON.stringify({ title, slug: wSlug, status: 'draft', categories: [2], content: '<p>未公開。</p>' }) })).json();
await new Promise((r) => setTimeout(r, 4000));   // B のビルドが走るなら終わるのを待つ（下書きでは Webhook は飛ばないはず）

row('外から: 記事のページ', 'A ' + await has(`${WP}/news/${wSlug}/`, title), 'A ?p= ' + await has(`${WP}/?p=${wp.id}`, title),
  'B ' + await has(`http://localhost:5402/news/${sSlug}/`, title), 'C ' + await has(`http://localhost:5403/news/${sSlug}/`, title), 'D ' + await has(`http://localhost:5404/news/${wSlug}/`, title));
row('外から: CMS の API', 'Strapi status=draft ' + await has(`${STRAPI}/api/articles?status=draft&filters[slug][$eq]=${sSlug}`, title),
  'WP status=draft ' + await has(`${WP}/wp-json/wp/v2/posts?status=draft&slug=${wSlug}`, title), 'WP ?p 経由 REST ' + await has(`${WP}/wp-json/wp/v2/posts/${wp.id}`, title));

// --- プレビュー ---
// A: 管理画面にログインした Cookie で ?preview=true
const login = await fetch(`${WP}/wp-login.php`, {
  method: 'POST', redirect: 'manual', headers: { cookie: 'wordpress_test_cookie=WP%20Cookie%20check', 'content-type': 'application/x-www-form-urlencoded' },
  body: 'log=admin&pwd=admin-pass&wp-submit=Log+In&testcookie=1',
});
const wpCookie = login.headers.getSetCookie().map((c) => c.split(';')[0]).join('; ');
// C・D: 合言葉付きの入口で Draft Mode の Cookie をもらう
async function draftCookie(port, path, secret = 'local-preview-secret') {
  const res = await fetch(`http://localhost:${port}/api/draft/?secret=${secret}&path=${encodeURIComponent(path)}`, { redirect: 'manual' });
  return { status: res.status, cookie: res.headers.getSetCookie().map((c) => c.split(';')[0]).join('; ') };
}
const c = await draftCookie(5403, `/news/${sSlug}/`), d = await draftCookie(5404, `/news/${wSlug}/`);
row('プレビュー', 'A ' + await has(`${WP}/?p=${wp.id}&preview=true`, title, { cookie: wpCookie }),
  'C ' + await has(`http://localhost:5403/news/${sSlug}/`, title, { cookie: c.cookie }), 'D ' + await has(`http://localhost:5404/news/${wSlug}/`, title, { cookie: d.cookie }),
  `合言葉違い C ${(await draftCookie(5403, `/news/${sSlug}/`, 'wrong-secret-0000000')).status}`, `Cookie の名前 ${c.cookie.split('=')[0]}`);
row('プレビューの後に外から', 'C ' + await has(`http://localhost:5403/news/${sSlug}/`, title), 'D ' + await has(`http://localhost:5404/news/${wSlug}/`, title));

// --- 公開済みの記事を、題だけ下書きで直す ---
// Strapi 5 は公開版と下書きを別の行で持つので、下書きだけ直せる。WordPress は REST で直すとそのまま公開になるので、自動保存（autosaves）に入れる
const newTitle = `直した題-${stamp}`;
const [pub] = (await (await fetch(`${STRAPI}/api/articles?filters[slug][$eq]=news-100`, { headers: strapiAuth })).json()).data;
await fetch(`${STRAPI}/api/articles/${pub.documentId}?status=draft`, { method: 'PUT', headers: strapiAuth, body: JSON.stringify({ data: { title: newTitle } }) });
const [wpPub] = await (await fetch(`${WP}/wp-json/wp/v2/posts?slug=news-100&_fields=id`, { headers: wpAuth })).json();
const auto = await fetch(`${WP}/wp-json/wp/v2/posts/${wpPub.id}/autosaves`, { method: 'POST', headers: wpAuth, body: JSON.stringify({ title: newTitle, content: '<p>直した本文。</p>' }) });
await new Promise((r) => setTimeout(r, 4000));
const c2 = await draftCookie(5403, '/news/news-100/'), d2 = await draftCookie(5404, '/news/news-100/');
row('公開済みを下書きで直す: 外から', 'A ' + await has(`${WP}/news/news-100/`, newTitle), 'B ' + await has('http://localhost:5402/news/news-100/', newTitle),
  'C ' + await has('http://localhost:5403/news/news-100/', newTitle), 'D ' + await has('http://localhost:5404/news/news-100/', newTitle), `WP autosave ${auto.status}`);
row('公開済みを下書きで直す: プレビュー', 'C ' + await has('http://localhost:5403/news/news-100/', newTitle, { cookie: c2.cookie }),
  'D ' + await has('http://localhost:5404/news/news-100/', newTitle, { cookie: d2.cookie }));

// 後片付け: news-100 の下書きを公開版に戻す（Strapi は discardDraft、WP の自動保存は消す）
await fetch(`${STRAPI}/api/articles/${pub.documentId}?status=draft`, { method: 'PUT', headers: strapiAuth, body: JSON.stringify({ data: { title: pub.title } }) });
console.log(`戻した: news-100 の題 ${pub.title}`);
