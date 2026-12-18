// 乗っ取った人が作った API キーが、本人のリセットの後も使えるか（day31 ステップ4）。
// 攻撃者が t2 に入って API キーを作る → 本人がリセットで取り戻す → 攻撃者の持ち物（リフレッシュトークン・アクセストークン・API キー）を試す
const GO = "http://127.0.0.1:8101";
const MAIL = "http://127.0.0.1:8025/api/v1";
const EMAIL = process.env.EMAIL ?? "t2@example.test";
const NAME = process.env.NAME ?? "t2";
const post = (p, b, h = {}) => fetch(GO + p, { method: "POST", headers: { "content-type": "application/json", ...h }, body: JSON.stringify(b) });

async function mail(subject, since) {
  for (let i = 0; i < 25; i++) {
    await new Promise((ok) => setTimeout(ok, 200));
    const m = (await (await fetch(`${MAIL}/search?query=${encodeURIComponent(`to:${EMAIL} subject:"${subject}"`)}&limit=1`)).json()).messages?.[0];
    if (m && new Date(m.Created).getTime() > since - 1000) return (await (await fetch(`${MAIL}/message/${m.ID}`)).json()).Text;
  }
  throw new Error(`メールが届かない: ${subject}`);
}

async function reset(password) {
  const t = Date.now();
  await post("/password-resets", { email: EMAIL });
  const token = (await mail("パスワードのリセット", t)).match(/token=(\S+)/)[1];
  return (await post("/password-resets/confirm", { token, password })).status;
}

// 攻撃者がパスワードを知った（ここではリセットで決める）として入り、API キーを作る
await reset("attacker knows this one 1");
const pair = await (await post("/tokens", { name: NAME, password: "attacker knows this one 1" })).json();
const key = await (await post("/me/api-keys", { name: "backdoor", scopes: ["read", "write"] }, { authorization: `Bearer ${pair.accessToken}` })).json();
console.log("攻撃者が作った API キー:", `${key.key.slice(0, 8)}…`);

const t = Date.now();
console.log("本人のリセット →", await reset("owner takes it back now 2"));
console.log("攻撃者のリフレッシュトークン →", (await post("/tokens/refresh", { refreshToken: pair.refreshToken })).status);
console.log("攻撃者のアクセストークン（期限内） →", (await fetch(`${GO}/me`, { headers: { authorization: `Bearer ${pair.accessToken}` } })).status);
console.log("攻撃者の API キーで /v2/me →", (await fetch(`${GO}/v2/me`, { headers: { authorization: `Bearer ${key.key}` } })).status);
console.log("本人へのメール:", (await mail("パスワードが変わりました", t)).split("\n").filter(Boolean).slice(0, 2).join(" / "));
