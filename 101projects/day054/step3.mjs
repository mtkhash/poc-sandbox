// day54 ステップ3: 予約公開。WordPress（A・D）と Strapi（B・C）に同じ時刻の IR を予約し、予定の時刻から何秒遅れてトップに出るか。
//   node step3.mjs [何秒後に予約] [予定の後に見張る秒]
// トップを 0.5 秒ごとに読む（A を読むことが WP-Cron のきっかけにもなる）。最後に WordPress の記事の状態を出す
import { readFileSync } from 'node:fs';

const [after = '75', watchSec = '180'] = process.argv.slice(2);
const tokens = JSON.parse(readFileSync('data/out/strapi-tokens.json', 'utf8'));
const strapiH = { authorization: `Bearer ${tokens['day54-writer']}`, 'content-type': 'application/json' };
const wpH = { authorization: 'Basic ' + Buffer.from('admin:' + readFileSync('data/out/wp-app-password.txt', 'utf8').trim()).toString('base64'), 'content-type': 'application/json' };
const SITES = { A: 'http://localhost:5401/', B: 'http://localhost:5402/', C: 'http://localhost:5403/', D: 'http://localhost:5404/' };

const stamp = Date.now();
const at = new Date(Math.ceil((stamp + Number(after) * 1000) / 1000) * 1000);   // 秒に揃える（WordPress は秒まで）
const title = `決算短信（予約）${stamp}`;

const wp = await (await fetch('http://localhost:5401/wp-json/wp/v2/posts', {
  method: 'POST', headers: wpH,
  body: JSON.stringify({ title, slug: `t-sch${stamp}`, status: 'future', date_gmt: at.toISOString().slice(0, 19), categories: [3], content: '<p>予約公開を測る。</p>' }),
})).json();
const st = await fetch('http://localhost:5410/api/articles?status=draft', {
  method: 'POST', headers: strapiH,
  body: JSON.stringify({ data: { title, slug: `t-sch${stamp}`, category: 'ir', date: at.toISOString().slice(0, 10), body: '予約公開を測る。', publishAt: at.toISOString() } }),
});
console.log(`予定 ${at.toISOString()}  wp status=${wp.status} strapi ${st.status}`);

const seen = {};
const early = {};
const end = at.getTime() + Number(watchSec) * 1000;
while (Date.now() < end && Object.keys(seen).length < 4) {
  await Promise.all(Object.entries(SITES).map(async ([k, url]) => {
    if (seen[k] !== undefined) return;
    const html = await fetch(url).then((r) => r.text()).catch(() => '');
    if (!html.includes(title)) return;
    const d = Date.now() - at.getTime();
    if (d < 0) early[k] = d; else seen[k] = d;
  }));
  await new Promise((r) => setTimeout(r, 500));
}
const fmt = (k) => (seen[k] !== undefined ? `+${(seen[k] / 1000).toFixed(1)}s` : early[k] !== undefined ? `予定より前 ${(early[k] / 1000).toFixed(1)}s` : `${watchSec}s 出ない`);
const after2 = await (await fetch(`http://localhost:5401/wp-json/wp/v2/posts/${wp.id}?_fields=status`, { headers: wpH })).json();
console.log(`A ${fmt('A')} | B ${fmt('B')} | C ${fmt('C')} | D ${fmt('D')} | 終わりの WP の状態 ${after2.status}`);
