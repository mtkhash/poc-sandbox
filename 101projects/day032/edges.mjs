// 崩して試す（day32 ステップ5）。
//   1 確認のリンクの期限切れ
//   2 確認待ちの間に、ほかの人が同じメールを先に確かめた
//   3 登録をくり返して、相手の受信箱を確認のメールで埋める（毎回違う IP から）
//   4 day32 より前に出した、gen の入っていないアクセストークン
// IP は合言葉付きの X-Client-IP で替える（手元の実験だけ）。JWT_SECRET は compose.yaml の手元の固定値
import { createHmac } from "node:crypto";
import { execSync } from "node:child_process";

const GO = "http://127.0.0.1:8101";
const MAIL = "http://127.0.0.1:8025/api/v1";
const SECRET = "local-only-jwt-secret-sns-0123456789";
const run = Date.now() % 100000;
let ipn = 0;
const call = async (method, p, b, t) => {
  const res = await fetch(GO + p, {
    method,
    headers: {
      "content-type": "application/json",
      "x-proxy-secret": "local-only-proxy-secret-sns",
      "x-client-ip": `198.51.100.${ipn++ % 250}`,
      ...(t ? { authorization: `Bearer ${t}` } : {}),
    },
    body: b ? JSON.stringify(b) : undefined,
  });
  const text = await res.text();
  return { status: res.status, body: text ? JSON.parse(text) : null };
};
const post = (p, b, t) => call("POST", p, b, t);
const sql = (q) => execSync(`docker exec sns-db-1 psql -U app -d sns -tAc "${q}"`).toString().trim();
async function mails(to, since) {
  await new Promise((ok) => setTimeout(ok, 1000));
  const r = await (await fetch(`${MAIL}/search?query=${encodeURIComponent(`to:${to}`)}&limit=50`)).json();
  const out = [];
  for (const m of r.messages ?? []) {
    if (new Date(m.Created).getTime() < since) continue;
    out.push({ subject: m.Subject, text: (await (await fetch(`${MAIL}/message/${m.ID}`)).json()).Text });
  }
  return out;
}
const tokenIn = (m) => m.text.match(/token=(\S+)/)[1];
const signup = async (name, email) => {
  const pw = `${name} keeps the garden gate shut`;
  await post("/users", { name, password: pw, displayName: name, email });
  return { pw, access: (await post("/tokens", { name, password: pw })).body.accessToken };
};

// 1 期限切れ
{
  const t = Date.now();
  const name = `x${run}`;
  const { access } = await signup(name, `${name}@example.test`);
  const tok = tokenIn((await mails(`${name}@example.test`, t))[0]);
  sql(`UPDATE email_verifications SET expires_at = now() - interval '1 second' WHERE email = '${name}@example.test'`);
  console.log("1 期限切れの確認のリンク →", (await post("/email-verifications/confirm", { token: tok }, access)).status);
}

// 2 同じメールの確認待ちが2人。先に p が確かめ、後から q
{
  const t = Date.now();
  const shared = `shared${run}@example.test`;
  const p = await signup(`p${run}`, shared);
  const q = await signup(`q${run}`, shared);
  const ms = await mails(shared, t);
  const linkOf = (who) => tokenIn(ms.find((m) => m.text.startsWith(`@${who} `)));
  console.log("2 p が確かめる →", (await post("/email-verifications/confirm", { token: linkOf(`p${run}`) }, p.access)).status);
  const r = await post("/email-verifications/confirm", { token: linkOf(`q${run}`) }, q.access);
  console.log("2 後から q が確かめる →", r.status, r.body?.detail ?? "");
}

// 3 被害者のメールで 10 回登録する
{
  const t = Date.now();
  const victim = `bomb${run}@example.test`;
  for (let i = 0; i < 10; i++) await post("/users", { name: `b${run}x${i}`, password: `bomber number ${i} wants mail`, displayName: "b", email: victim });
  console.log("3 10 回登録して、被害者に届いたメール →", (await mails(victim, t)).length, "通");
}

// 4 gen のないアクセストークン（day32 より前に出したもの）
{
  const name = `g${run}`;
  const t = Date.now();
  await signup(name, `${name}@example.test`);
  const id = sql(`SELECT id FROM users WHERE name = '${name}'`);
  const b64 = (o) => Buffer.from(JSON.stringify(o)).toString("base64url");
  const now = Math.floor(Date.now() / 1000);
  const body = `${b64({ alg: "HS256", typ: "JWT" })}.${b64({ name, sub: id, iss: "sns", aud: ["sns"], iat: now, exp: now + 300 })}`;
  const legacy = `${body}.${createHmac("sha256", SECRET).update(body).digest("base64url")}`;
  console.log("4 gen のないトークン（世代 0 のまま） →", (await call("GET", "/me", null, legacy)).status);
  // メールを確かめてからリセットして、世代を 1 にする
  const { access } = { access: (await post("/tokens", { name, password: `${name} keeps the garden gate shut` })).body.accessToken };
  await post("/email-verifications/confirm", { token: tokenIn((await mails(`${name}@example.test`, t))[0]) }, access);
  const t2 = Date.now();
  await post("/password-resets", { email: `${name}@example.test` });
  await post("/password-resets/confirm", { token: tokenIn((await mails(`${name}@example.test`, t2)).find((m) => m.subject.includes("リセット"))), password: `${name} changed the lock today` });
  console.log("4 リセットで世代が", sql(`SELECT token_generation FROM users WHERE name = '${name}'`), "になった後 →", (await call("GET", "/me", null, legacy)).status);
}
