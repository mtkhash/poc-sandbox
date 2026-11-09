// day54 ステップ2: ニュースを公開してから、各構成のトップに出るまでの時間。
//   node step2.mjs publish [回数] [待つ秒]  … Strapi に1本公開して B・C を、WordPress に1本公開して A・D を見張る
//   node step2.mjs cleanup                  … このスクリプトが入れた記事（slug が t- で始まる）を消す
// （cleanup は本文の「測る」で探す。ステップ3 の予約の記事も消す）
// トップを 50ms ごとに読み、題が出た時刻を、公開の API を送った時刻から数える
import { readFileSync } from 'node:fs';

const STRAPI = 'http://localhost:5410';
const WP = 'http://localhost:5401';
const SITES = { A: 'http://localhost:5401/', B: 'http://localhost:5402/', C: 'http://localhost:5403/', D: 'http://localhost:5404/' };
const tokens = JSON.parse(readFileSync('data/out/strapi-tokens.json', 'utf8'));
const wpAuth = 'Basic ' + Buffer.from('admin:' + readFileSync('data/out/wp-app-password.txt', 'utf8').trim()).toString('base64');
const strapiAuth = `Bearer ${tokens['day54-writer']}`;

async function json(url, init = {}) {
  const res = await fetch(url, { ...init, headers: { 'content-type': 'application/json', ...init.headers } });
  const body = await res.json().catch(() => null);
  if (!res.ok) throw new Error(`${res.status} ${url} ${JSON.stringify(body)}`);
  return body;
}

// 題がトップに出るまで待つ。出なければ null
async function watch(site, title, t0, limitMs) {
  while (Date.now() - t0 < limitMs) {
    const html = await fetch(SITES[site]).then((r) => r.text()).catch(() => '');
    if (html.includes(title)) return Date.now() - t0;
    await new Promise((r) => setTimeout(r, 50));
  }
  return null;
}

const fmt = (ms) => (ms === null ? '出ない' : `${(ms / 1000).toFixed(2)}s`);

async function publishOnce(i, limitMs) {
  const stamp = Date.now();
  const today = new Date().toISOString().slice(0, 10);

  // Strapi → B・C
  const sTitle = `速報S${i}-${stamp}`;
  let t0 = Date.now();
  const s = await json(`${STRAPI}/api/articles`, {
    method: 'POST', headers: { authorization: strapiAuth },
    body: JSON.stringify({ data: { title: sTitle, slug: `t-s${stamp}`, category: 'news', date: today, body: '公開の速さを測る記事。' } }),
  });
  const sApi = Date.now() - t0;
  const [b, c] = await Promise.all([watch('B', sTitle, t0, limitMs), watch('C', sTitle, t0, limitMs)]);

  // WordPress → A・D
  const wTitle = `速報W${i}-${stamp}`;
  t0 = Date.now();
  await json(`${WP}/wp-json/wp/v2/posts`, {
    method: 'POST', headers: { authorization: wpAuth },
    body: JSON.stringify({ title: wTitle, slug: `t-w${stamp}`, status: 'publish', categories: [2], content: '<p>公開の速さを測る記事。</p>' }),
  });
  const wApi = Date.now() - t0;
  const [a, d] = await Promise.all([watch('A', wTitle, t0, limitMs), watch('D', wTitle, t0, limitMs)]);

  console.log(`#${i} strapi API ${sApi}ms publishedAt=${s.data.publishedAt ? 'あり' : 'なし'} | B ${fmt(b)} C ${fmt(c)} | wp API ${wApi}ms | A ${fmt(a)} D ${fmt(d)}`);
}

async function cleanup() {
  const { data } = await json(`${STRAPI}/api/articles?filters[slug][$startsWith]=t-&pagination[pageSize]=100&status=draft`, { headers: { authorization: strapiAuth } });
  for (const a of data) await fetch(`${STRAPI}/api/articles/${a.documentId}`, { method: 'DELETE', headers: { authorization: strapiAuth } });
  const posts = await json(`${WP}/wp-json/wp/v2/posts?search=測る&per_page=100&status=publish,draft,future&_fields=id,slug`, { headers: { authorization: wpAuth } });
  for (const p of posts.filter((p) => p.slug.startsWith('t-'))) await fetch(`${WP}/wp-json/wp/v2/posts/${p.id}?force=true`, { method: 'DELETE', headers: { authorization: wpAuth } });
  console.log(`deleted strapi=${data.length} wp=${posts.length}`);
}

const [cmd = 'publish', n = '3', wait = '20'] = process.argv.slice(2);
if (cmd === 'cleanup') await cleanup();
else for (let i = 1; i <= Number(n); i++) await publishOnce(i, Number(wait) * 1000);
