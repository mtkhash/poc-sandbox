// day69 ステップ5: products/sns/tools/eval/fixtures/scenarios.json の 21 場面（day66 の 20 ＋ s21）を SNS に入れる。day66 の seed.mjs の写し
// 投稿の判定（Claude）を呼ばないよう、api は ANTHROPIC_API_KEY を空にして起動しておく:
//   ANTHROPIC_API_KEY= LOGIN_IP_BURST=100000 LOGIN_NAME_BURST=1000 PWNED_PASSWORDS_URL=off docker compose up -d --build api
// 名前の頭は PREFIX（既定 e69）。入れた id は out/seed-<PREFIX>.json
import { readFileSync, writeFileSync, mkdirSync } from "node:fs";

const B = process.env.API ?? "http://127.0.0.1:8101";
const P = process.env.PREFIX ?? "e69";
const FILLERS = 30; // 最近の 30 件（要約に見せる件数）の外に old の投稿を押し出す
const json = { "content-type": "application/json" };
const here = new URL(".", import.meta.url).pathname;
const scenarios = JSON.parse(readFileSync(new URL("../products/sns/tools/eval/fixtures/scenarios.json", import.meta.url).pathname, "utf8"));

const uname = (sid, role) => `${P}_${sid}_${role}`;
async function login(name) {
  const cred = { name, password: `password-${name}-local` };
  const u = await fetch(`${B}/users`, { method: "POST", headers: json, body: JSON.stringify({ ...cred, displayName: name }) });
  if (![201, 409].includes(u.status)) throw new Error(`users ${name} ${u.status} ${await u.text()}`);
  const r = await fetch(`${B}/tokens`, { method: "POST", headers: json, body: JSON.stringify(cred) });
  if (r.status !== 200) throw new Error(`tokens ${name} ${r.status} ${await r.text()}`);
  return (await r.json()).accessToken;
}
const call = (t, method, path, body) =>
  fetch(`${B}${path}`, { method, headers: { ...json, authorization: `Bearer ${t}` }, body: body && JSON.stringify(body) });
async function post(t, body) {
  const r = await call(t, "POST", "/posts", { body });
  const j = await r.json();
  if (r.status !== 201) throw new Error(`posts ${r.status} ${JSON.stringify(j)}`);
  return j.id;
}

async function seed(s) {
  const roles = [...new Set([s.viewer, ...s.follows, ...s.posts.map((p) => p.author)])];
  const tok = {};
  for (const r of roles) tok[r] = await login(uname(s.id, r));
  const privates = new Set(s.posts.filter((p) => p.private).map((p) => p.author));
  for (const r of privates) await call(tok[r], "PATCH", "/me", { isPrivate: true }); // 鍵。閲覧者のフォローは未承認のまま
  for (const r of s.follows) {
    const f = await call(tok[s.viewer], "PUT", `/users/${uname(s.id, r)}/follow`);
    if (f.status >= 300) throw new Error(`follow ${r} ${f.status}`);
  }
  const fill = (b) => b.replace(/\{(\w+)\}/g, (_, r) => uname(s.id, r));
  const out = [];
  const add = async (p) => out.push({ id: await post(tok[p.author], fill(p.body)), author: uname(s.id, p.author), body: fill(p.body), private: !!p.private, old: !!p.old, filler: !!p.filler });
  for (const p of s.posts.filter((p) => p.old)) await add(p);
  if (s.posts.some((p) => p.old)) {
    for (let i = 1; i <= FILLERS; i++) await add({ author: "filler", body: `日報 ${i}: 定例の作業。特記事項なし`, filler: true });
  }
  for (const p of s.posts.filter((p) => !p.old)) await add(p);
  return { id: s.id, viewer: uname(s.id, s.viewer), password: `password-${uname(s.id, s.viewer)}-local`, posts: out };
}

const start = performance.now();
const res = [];
for (let i = 0; i < scenarios.length; i += 4) res.push(...(await Promise.all(scenarios.slice(i, i + 4).map(seed))));
mkdirSync(`${here}out`, { recursive: true });
writeFileSync(`${here}out/seed-${P}.json`, JSON.stringify(res, null, 1));
console.log(`seeded ${res.length} scenarios, ${res.reduce((a, s) => a + s.posts.length, 0)} posts, ${Math.round(performance.now() - start)} ms`);
