// パスワードのリセットを API だけで最後まで通す（day35 ステップ4。構造を移す前と後で、同じ出力になるかを比べる）。
// 前提: db・api・mailpit が起動していて、api の PWNED_PASSWORDS_URL=off。使い方: node reset-api.mjs
const GO = "http://127.0.0.1:8101";
const MAIL = "http://127.0.0.1:8025/api/v1";
const run = Date.now() % 100000;
const name = `z${run}`;
const email = `${name}@example.test`;
const OLD = `${name} hums by the quiet harbor`;
const NEW = `${name} counts the copper kettles`;
const call = async (method, p, b, t) => {
  const res = await fetch(GO + p, { method, headers: { "content-type": "application/json", ...(t ? { authorization: `Bearer ${t}` } : {}) }, body: b ? JSON.stringify(b) : undefined });
  const text = await res.text();
  return { status: res.status, body: text ? JSON.parse(text) : null };
};
const post = (p, b, t) => call("POST", p, b, t);
async function mails(to, since) {
  await new Promise((ok) => setTimeout(ok, 400));
  const r = await (await fetch(`${MAIL}/search?query=${encodeURIComponent(`to:${to}`)}&limit=20`)).json();
  const out = [];
  for (const m of r.messages ?? []) if (new Date(m.Created).getTime() >= since - 50) out.push({ subject: m.Subject, text: (await (await fetch(`${MAIL}/message/${m.ID}`)).json()).Text });
  return out;
}
const tokenIn = (m) => m.text.match(/token=([\w-]+)/)[1];

let t = Date.now();
await post("/users", { name, password: OLD, displayName: name, email });
const a = (await post("/tokens", { name, password: OLD })).body;
console.log("確認のリンク →", (await post("/email-verifications/confirm", { token: tokenIn((await mails(email, t)).find((m) => m.subject === "メールの確認")) }, a.accessToken)).status);
const key = (await post("/me/api-keys", { name: "script", scopes: ["read", "write"] }, a.accessToken)).body.key;
console.log("リセット前: アクセストークン", (await call("GET", "/me", null, a.accessToken)).status, "/ API キー", (await call("GET", "/v2/me", null, key)).status);

t = Date.now();
console.log("いない人のリセット →", (await post("/password-resets", { email: "nobody-" + run + "@example.test" })).status, "/ メール", (await mails("nobody-" + run + "@example.test", t)).length, "通");
t = Date.now();
console.log("いる人のリセット →", (await post("/password-resets", { email: email.toUpperCase() })).status);
const got = (await mails(email, t)).filter((m) => m.subject.includes("リセット"));
console.log("  届いたメール →", got.map((m) => m.subject), "リンクの頭 →", got[0].text.match(/(http\S*?)#token/)[1]);
const token = tokenIn(got[0]);
console.log("短いパスワードで確定 →", (await post("/password-resets/confirm", { token, password: "short" })).status);
console.log("でたらめなトークン →", (await post("/password-resets/confirm", { token: "x".repeat(43), password: NEW })).status);
t = Date.now();
console.log("確定 →", (await post("/password-resets/confirm", { token, password: NEW })).status);
const notice = (await mails(email, t)).find((m) => m.subject === "パスワードが変わりました");
console.log("  知らせ →", notice?.subject, "/ API キーの行:", /API キー 1 個/.test(notice?.text ?? ""));
console.log("同じリンクをもう一度 →", (await post("/password-resets/confirm", { token, password: NEW + " 2" })).status);
console.log("古いパスワードでログイン →", (await post("/tokens", { name, password: OLD })).status, "/ 新しいパスワード →", (await post("/tokens", { name, password: NEW })).status);
console.log("リセット後: 古いアクセストークン", (await call("GET", "/me", null, a.accessToken)).status, "/ 古いリフレッシュ", (await post("/tokens/refresh", { refreshToken: a.refreshToken })).status, "/ API キー", (await call("GET", "/v2/me", null, key)).status);
