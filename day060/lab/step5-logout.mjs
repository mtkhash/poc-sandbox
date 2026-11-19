// day60 ステップ5: Back-Channel Logout。Google の人を作り、正しくない logout token では何も止まらないこと、
// 正しい token で次の要求から止まること、同じ token の2回目は何もしないことを確かめる
//   node step5-logout.mjs <tag>
import { execFileSync } from "node:child_process";

const API = process.env.API || "http://127.0.0.1:8101";
const IDP = process.env.IDP || "http://127.0.0.1:8199";
const tag = process.argv[2] || "x";
const json = async (method, url, { token, body } = {}) => {
  const r = await fetch(url, { method, headers: { ...(token && { Authorization: `Bearer ${token}` }), ...(body && { "Content-Type": "application/json" }) }, body: body && JSON.stringify(body) });
  const t = await r.text();
  let b = null; try { b = t ? JSON.parse(t) : null; } catch { b = t; }
  return { status: r.status, body: b, headers: r.headers };
};
const sql = (q) => execFileSync("docker", ["compose", "-f", "../../products/sns/compose.yaml", "exec", "-T", "db", "psql", "-U", "app", "-d", "sns", "-At", "-c", q]).toString().trim();
const logoutToken = async (sub, variant) => (await json("POST", `${IDP}/logout-token`, { body: { sub, variant } })).body.logout_token;
async function sendLogout(tok) {
  const t0 = performance.now();
  const r = await fetch(`${API}/backchannel-logout`, { method: "POST", headers: { "Content-Type": "application/x-www-form-urlencoded" }, body: new URLSearchParams({ logout_token: tok }) });
  const ms = performance.now() - t0;
  return { status: r.status, ms: Math.round(ms * 10) / 10, cacheControl: r.headers.get("cache-control"), body: await r.text() };
}

// 1) Google の人を作り、トークンと API キーを持たせる
const sub = `sub-lo-${tag}-${Date.now()}`, name = `g60lo${tag}`;
const n0 = `n-${Math.random()}`;
const t0 = (await json("POST", `${IDP}/id-token`, { body: { sub, nonce: n0 } })).body.id_token;
const reg = await json("POST", `${API}/users/google`, { body: { idToken: t0, nonce: n0, name, displayName: "Google の人" } });
let { accessToken: access, refreshToken: refresh } = reg.body;
const key = (await json("POST", `${API}/me/api-keys`, { token: access, body: { name: "logout の確かめ", scopes: ["read"] } })).body.key;
const gen = () => sql(`SELECT token_generation FROM users WHERE name = '${name}'`);
const doors = async () => ({
  jwt: (await json("GET", `${API}/me`, { token: access })).status,
  apiKey: (await json("GET", `${API}/v2/me`, { token: key })).status,
});
const out = { tag, register: reg.status, before: { ...(await doors()), gen: gen() } };
// リフレッシュも、送る前に1回回して通ることを見る（新しい組に替わる）
const r0 = await json("POST", `${API}/tokens/refresh`, { body: { refreshToken: refresh } });
out.before.refresh = r0.status;
({ accessToken: access, refreshToken: refresh } = r0.body);

// 2) 正しくない logout token。どれも 400 で、JWT は 200 のまま
out.invalid = {};
for (const v of ["nonce", "noevents", "wrongevent", "expired", "aud", "otherkey", "nojti", "oldiat", "idtoken"]) {
  const r = await sendLogout(await logoutToken(sub, v));
  out.invalid[v] = { status: r.status, cacheControl: r.cacheControl, jwtAfter: (await json("GET", `${API}/me`, { token: access })).status, gen: gen() };
}
// 形が違う本文（logout_token なし）
const noField = await fetch(`${API}/backchannel-logout`, { method: "POST", headers: { "Content-Type": "application/x-www-form-urlencoded" }, body: "x=1" });
out.invalid.noField = { status: noField.status };
// 何もしない 200: sid だけ・知らない sub
out.noop = {};
for (const [label, s, v] of [["sidonly", sub, "sidonly"], ["unknownSub", "sub-nobody", "ok"]]) {
  const r = await sendLogout(await logoutToken(s, v));
  out.noop[label] = { status: r.status, jwtAfter: (await json("GET", `${API}/me`, { token: access })).status, gen: gen() };
}

// 3) 正しい logout token
const good = await logoutToken(sub, "ok");
const g = await sendLogout(good);
out.logout = { ...g, gen: gen() };
out.after = {
  ...(await doors()),
  refresh: (await json("POST", `${API}/tokens/refresh`, { body: { refreshToken: refresh } })).status,
  revokedRefresh: sql(`SELECT count(*) FILTER (WHERE revoked_at IS NOT NULL) || '/' || count(*) FROM refresh_tokens r JOIN users u ON u.id = r.user_id WHERE u.name = '${name}'`),
};
// 4) 同じ token をもう一度
const g2 = await sendLogout(good);
out.replay = { status: g2.status, ms: g2.ms, gen: gen() };
// 5) 止めた後に、もう一度 Google でログインできるか
const n9 = `n-${Math.random()}`;
const t9 = (await json("POST", `${IDP}/id-token`, { body: { sub, nonce: n9 } })).body.id_token;
const again = await json("POST", `${API}/tokens/google`, { body: { idToken: t9, nonce: n9 } });
out.loginAgain = { status: again.status, jwt: (await json("GET", `${API}/me`, { token: again.body?.accessToken })).status };
out.usedOnce = sql(`SELECT kind || '=' || count(*) FROM used_once GROUP BY kind ORDER BY kind`).split("\n");
console.log(JSON.stringify(out, null, 1));
