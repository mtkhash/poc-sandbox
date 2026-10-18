// Go でログインし、BFF のセッションの行を作る SQL を出す（ブラウザでログインしたのと同じ状態。sid は自分で決める）
// node e2e/make-session.mjs <名前> <アクセストークンの期限の秒数>  → 1行目に sid、2行目に SQL
import { createCipheriv, createHash, randomBytes } from "node:crypto";
const [name, ttl] = [process.argv[2] ?? "carol", Number(process.argv[3] ?? 300)];
const key = Buffer.from(process.env.BFF_TOKEN_KEY ?? "bG9jYWwtb25seS1iZmYtdG9rZW4ta2V5LWRheTI1ISE=", "base64");
const pair = await (await fetch("http://127.0.0.1:8101/tokens", {
  method: "POST", headers: { "content-type": "application/json" },
  body: JSON.stringify({ name, password: `${name}-password-1` }),
})).json();
const sid = randomBytes(32).toString("base64url");
const h = createHash("sha256").update(sid).digest();
// web/src/lib/seal.ts の encrypt と同じ形（IV 12 ＋ タグ 16 ＋ 本体、aad は sid_hash）
const enc = (t) => {
  const iv = randomBytes(12);
  const c = createCipheriv("aes-256-gcm", key, iv).setAAD(h);
  const e = Buffer.concat([c.update(t), c.final()]);
  return "\\x" + Buffer.concat([iv, c.getAuthTag(), e]).toString("hex");
};
console.log(sid);
console.log(`INSERT INTO bff_sessions VALUES ('\\x${h.toString("hex")}', '${name}', '${enc(pair.accessToken)}', now() + interval '${ttl} seconds', '${enc(pair.refreshToken)}', now(), now() + interval '7 days')`);
