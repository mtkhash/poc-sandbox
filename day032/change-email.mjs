// メールを変える（day32 ステップ3）。
// 本人 m が確認済みのメールを持つ状態から、盗んだセッションだけ・API キー・パスワードの総当たりで変えられないか、
// 本人が変える時に新旧のメールへ何が届くか、打ち間違えて頼み直した時に古いリンクが使えなくなるかを見る
const GO = "http://127.0.0.1:8101";
const MAIL = "http://127.0.0.1:8025/api/v1";
const run = Date.now() % 100000;
const name = `m${run}`;
const PW = `${name} counts the lighthouse beams`;
const OLD = `${name}@old.test`;

const call = async (method, p, b, token) => {
  const res = await fetch(GO + p, {
    method,
    headers: { "content-type": "application/json", ...(token ? { authorization: `Bearer ${token}` } : {}) },
    body: b ? JSON.stringify(b) : undefined,
  });
  const text = await res.text();
  return { status: res.status, body: text ? JSON.parse(text) : null };
};
const post = (p, b, t) => call("POST", p, b, t);

async function mails(to, since) {
  await new Promise((ok) => setTimeout(ok, 800));
  const r = await (await fetch(`${MAIL}/search?query=${encodeURIComponent(`to:${to}`)}&limit=10`)).json();
  const out = [];
  for (const m of r.messages ?? []) {
    if (new Date(m.Created).getTime() < since) continue;
    out.push({ subject: m.Subject, text: (await (await fetch(`${MAIL}/message/${m.ID}`)).json()).Text });
  }
  return out;
}
const tokenIn = (m) => m.text.match(/token=(\S+)/)[1];
const subjects = async (to, since) => (await mails(to, since)).map((m) => m.subject).join("・") || "なし";

// 準備: m が登録して、古いメールを確かめる
let t = Date.now();
await post("/users", { name, password: PW, displayName: name, email: OLD });
const { accessToken } = (await post("/tokens", { name, password: PW })).body;
await post("/email-verifications/confirm", { token: tokenIn((await mails(OLD, t))[0]) }, accessToken);
console.log("準備: m のメール →", JSON.stringify((await call("GET", "/me/email", null, accessToken)).body));

// 盗んだセッション（アクセストークン）だけの攻撃者
console.log("盗んだセッション・パスワードなし →", (await post("/me/email", { email: "evil@attacker.test" }, accessToken)).status);
console.log("盗んだセッション・違うパスワード →", (await post("/me/email", { email: "evil@attacker.test", password: "wrong password!!" }, accessToken)).status);

// API キー（write の範囲）
const key = (await post("/me/api-keys", { name: "script", scopes: ["read", "write"] }, accessToken)).body.key;
console.log("API キーで内部の口 →", (await post("/me/email", { email: "evil@attacker.test", password: PW }, key)).status);
console.log("API キーで /v2 →", (await post("/v2/me/email", { email: "evil@attacker.test", password: PW }, key)).status);
console.log("API キーで /v2/me にメールが出るか →", "email" in ((await call("GET", "/v2/me", null, key)).body ?? {}));

// 本人が変える。打ち間違えてから、頼み直す
t = Date.now();
const typo = `${name}@nwe.test`;
const fixed = `${name}@new.test`;
console.log("本人（打ち間違い） →", (await post("/me/email", { email: typo, password: PW }, accessToken)).status);
console.log("  古いメールに届いた →", await subjects(OLD, t));
console.log("  打ち間違えた先に届いた →", await subjects(typo, t));
console.log("  設定の表示 →", JSON.stringify((await call("GET", "/me/email", null, accessToken)).body));
const typoLink = tokenIn((await mails(typo, t))[0]);
t = Date.now();
console.log("本人（頼み直し） →", (await post("/me/email", { email: fixed, password: PW }, accessToken)).status);
console.log("  打ち間違えた方のリンク →", (await post("/email-verifications/confirm", { token: typoLink }, accessToken)).status);
let r0 = Date.now();
await post("/password-resets", { email: OLD });
await post("/password-resets", { email: fixed });
console.log("  確かめる前のリセットの宛先 → 古い:", await subjects(OLD, r0), "/ 新しい:", await subjects(fixed, r0));
console.log("  新しい方のリンク →", (await post("/email-verifications/confirm", { token: tokenIn((await mails(fixed, t)).find((m) => m.subject === "メールの確認")) }, accessToken)).status);
console.log("  設定の表示 →", JSON.stringify((await call("GET", "/me/email", null, accessToken)).body));
r0 = Date.now();
await post("/password-resets", { email: OLD });
await post("/password-resets", { email: fixed });
console.log("  確かめた後のリセットの宛先 → 古い:", await subjects(OLD, r0), "/ 新しい:", await subjects(fixed, r0));

// 盗んだセッションから、パスワードを総当たり
const codes = {};
for (let i = 0; i < 15; i++) {
  const s = (await post("/me/email", { email: "evil@attacker.test", password: `guess number ${i}` }, accessToken)).status;
  codes[s] = (codes[s] ?? 0) + 1;
}
console.log("盗んだセッションから 15 回試す →", JSON.stringify(codes));
