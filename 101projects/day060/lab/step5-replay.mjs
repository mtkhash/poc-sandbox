// day60 ステップ5: 同じ ID トークン＋nonce の組を、何回通せるか
//   node step5-replay.mjs <tag>   → 1人を Google で登録し、同じ組で POST /tokens/google を2回、別の組を10組並べて2回ずつ同時に
import { execFileSync } from "node:child_process";

const API = process.env.API || "http://127.0.0.1:8101";
const IDP = process.env.IDP || "http://127.0.0.1:8199";
const tag = process.argv[2] || "x";
const post = async (url, body) => {
  const r = await fetch(url, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
  const t = await r.text();
  return { status: r.status, body: t ? JSON.parse(t) : null };
};
const idToken = async (sub, nonce) => (await post(`${IDP}/id-token`, { sub, nonce })).body.id_token;
const families = (name) =>
  execFileSync("docker", ["compose", "-f", "../../products/sns/compose.yaml", "exec", "-T", "db", "psql", "-U", "app", "-d", "sns", "-At", "-c",
    `SELECT count(DISTINCT family) FROM refresh_tokens r JOIN users u ON u.id = r.user_id WHERE u.name = '${name}'`]).toString().trim();

const out = { tag };
// 1) 登録（nonce n0）→ 同じ組でログインを2回
const sub = `sub-${tag}-${Date.now()}`, name = `g60${tag}`;
const n0 = `nonce-${tag}-0-${Math.random()}`;
const t0 = await idToken(sub, n0);
const reg = await post(`${API}/users/google`, { idToken: t0, nonce: n0, name, displayName: "Google の人" });
out.register = reg.status;
out.registerAgain = (await post(`${API}/users/google`, { idToken: t0, nonce: n0, name: `${name}b`, displayName: "2回目" })).status;
const n1 = `nonce-${tag}-1-${Math.random()}`;
const t1 = await idToken(sub, n1);
out.login1 = (await post(`${API}/tokens/google`, { idToken: t1, nonce: n1 })).status;
out.login2 = (await post(`${API}/tokens/google`, { idToken: t1, nonce: n1 })).status;
// 登録で使った組（n0）でログイン
out.loginWithRegisterPair = (await post(`${API}/tokens/google`, { idToken: t0, nonce: n0 })).status;
out.families = families(name);

// 2) 10組を、それぞれ2回同時に
let ok = 0, codes = {};
await Promise.all(Array.from({ length: 10 }, async (_, i) => {
  const n = `nonce-${tag}-p${i}-${Math.random()}`;
  const t = await idToken(sub, n);
  const rs = await Promise.all([post(`${API}/tokens/google`, { idToken: t, nonce: n }), post(`${API}/tokens/google`, { idToken: t, nonce: n })]);
  for (const r of rs) { codes[r.status] = (codes[r.status] || 0) + 1; if (r.status === 200) ok++; }
}));
out.parallel = { pairs: 10, requests: 20, ok, codes };
out.familiesAfter = families(name);
console.log(JSON.stringify(out));
