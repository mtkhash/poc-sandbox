// day54 ステップ6: 問い合わせのフォームにボットを 100 回ずつ送らせ、受け付けられた数（戻り先が ?sent=1）を数える。
//   node step6.mjs [回数]
// 素朴: フォームを見ずに直接 POST、全部の欄を埋める / 読む: 毎回フォームを読み、隠れた欄を写して全部埋め、すぐ送る /
// 慎重: ハニーポット（website）は空、開いてから 3.5 秒待って送る（B はブラウザの JS と同じく C から時刻を取る）
const N = Number(process.argv[2] ?? 100);
const T = {
  A: { form: 'http://localhost:5401/contact/', action: 'http://localhost:5401/wp-admin/admin-post.php', extra: { action: 'day54_contact' } },
  B: { form: 'http://localhost:5402/contact/', action: 'http://localhost:5403/api/contact/', token: 'http://localhost:5403/api/contact/token/' },
  C: { form: 'http://localhost:5403/contact/', action: 'http://localhost:5403/api/contact/' },
  D: { form: 'http://localhost:5404/contact/', action: 'http://localhost:5404/api/contact/' },
};
const fill = { name: 'bot', email: 'bot@spam.test', message: 'Cheap pills http://spam.test', website: 'http://spam.test' };

async function post(t, fields) {
  const res = await fetch(t.action, { method: 'POST', redirect: 'manual', body: new URLSearchParams({ ...t.extra, ...fields }) });
  const loc = res.headers.get('location') ?? '';
  return loc.includes('sent=1') ? 'ok' : (loc.match(/error=([\w-]+)/)?.[1] ?? String(res.status));
}

async function hidden(t) {
  if (t.token) return await (await fetch(t.token)).json();
  const html = await (await fetch(t.form)).text();
  return Object.fromEntries([...html.matchAll(/<input type="hidden" name="(\w+)" value="([^"]*)"/g)].map((m) => [m[1], m[2]]).filter(([k]) => k !== 'action'));
}

async function run(name, t, bot) {
  const counts = {};
  const add = (r) => (counts[r] = (counts[r] ?? 0) + 1);
  if (bot === '素朴') for (let i = 0; i < N; i++) add(await post(t, fill));
  if (bot === '読む') for (let i = 0; i < N; i++) {
    const h = t.token ? await hidden({ form: t.form }) : await hidden(t);   // B の静的な HTML の隠れた欄は空
    add(await post(t, { ...fill, ...h }));
  }
  if (bot === '慎重') {
    const tokens = await Promise.all(Array.from({ length: N }, () => hidden(t)));
    await new Promise((r) => setTimeout(r, 3500));
    for (const h of tokens) add(await post(t, { ...fill, website: '', ...h }));
  }
  console.log(`${name} ${bot} 通った ${counts.ok ?? 0}/${N} ${JSON.stringify(counts)}`);
}

for (const bot of ['素朴', '読む', '慎重']) for (const [name, t] of Object.entries(T)) await run(name, t, bot);
