// 止めたらすぐ効くか（day32 ステップ4）。リセットの後、ほかの端末の古いアクセストークンと、直後にログインし直した新しいトークンを試す。
// ROUNDS 回くり返し、新しいトークンが断られた回数を数える
const GO = "http://127.0.0.1:8101";
const MAIL = "http://127.0.0.1:8025/api/v1";
const ROUNDS = Number(process.env.ROUNDS ?? 5);
const run = Date.now() % 100000;
const name = `r${run}`;
const email = `${name}@example.test`;
const post = async (p, b, t) => {
  const res = await fetch(GO + p, { method: "POST", headers: { "content-type": "application/json", ...(t ? { authorization: `Bearer ${t}` } : {}) }, body: JSON.stringify(b) });
  const text = await res.text();
  return { status: res.status, body: text ? JSON.parse(text) : null };
};
const me = async (t) => (await fetch(`${GO}/me`, { headers: { authorization: `Bearer ${t}` } })).status;
async function token(subject, since) {
  for (let i = 0; i < 25; i++) {
    await new Promise((ok) => setTimeout(ok, 150));
    const m = (await (await fetch(`${MAIL}/search?query=${encodeURIComponent(`to:${email} subject:"${subject}"`)}&limit=1`)).json()).messages?.[0];
    if (m && new Date(m.Created).getTime() >= since - 50) return (await (await fetch(`${MAIL}/message/${m.ID}`)).json()).Text.match(/token=(\S+)/)[1];
  }
  throw new Error(subject);
}

let pw = `${name} sails past the old pier 0`;
let t = Date.now();
await post("/users", { name, password: pw, displayName: name, email });
const first = (await post("/tokens", { name, password: pw })).body.accessToken;
await post("/email-verifications/confirm", { token: await token("メールの確認", t) }, first);

const results = [];
for (let i = 1; i <= ROUNDS; i++) {
  const other = (await post("/tokens", { name, password: pw })).body.accessToken; // ほかの端末
  t = Date.now();
  await post("/password-resets", { email });
  const tok = await token("パスワードのリセット", t);
  pw = `${name} sails past the old pier ${i}`;
  await post("/password-resets/confirm", { token: tok, password: pw });
  const fresh = (await post("/tokens", { name, password: pw })).body.accessToken; // 直後にログインし直す
  const r = { other: await me(other), fresh: await me(fresh) };
  await new Promise((ok) => setTimeout(ok, 1100));
  r.freshAfter1s = await me(fresh);
  results.push(r);
  console.log(`${i}: ほかの端末の古いトークン → ${r.other} / 直後の新しいトークン → ${r.fresh}（1秒後 ${r.freshAfter1s}）`);
}
console.log("新しいトークンが断られた回数:", results.filter((r) => r.fresh !== 200).length, "/", ROUNDS);
