// メールの穴を再現する（day32）。直す前と後で同じものを流して比べる。
//   A 打ち間違え … alice が攻撃者の受信箱（exampel.test）のメールで登録する。攻撃者は届いたメールのリンクを全部試し、リセットで取れるか
//   B 先取り     … 攻撃者 eve が被害者のメールで先に登録する。被害者は自分のメールで登録できるか
//   C 登録の有無 … 登録の応答で、そのメールがもう使われている（確認済み）かが分かるか
// 使い方: node holes.mjs [--run 名前の後ろに付ける印（同じ DB で何度も流す時）]
import { parseArgs } from "node:util";

const { values: a } = parseArgs({ options: { run: { type: "string", default: String(Date.now() % 100000) } } });
const GO = "http://127.0.0.1:8101";
const MAIL = "http://127.0.0.1:8025/api/v1";
const r = a.run;
const post = async (p, b, h = {}) => {
  const res = await fetch(GO + p, { method: "POST", headers: { "content-type": "application/json", ...h }, body: JSON.stringify(b) });
  const text = await res.text();
  return { status: res.status, body: text ? JSON.parse(text) : null };
};
const pw = (s) => `${s} walks along the quiet harbor ${r}`;

// その宛先に、since より後に届いたメールの本文（新しい順）
async function inbox(to, since) {
  await new Promise((ok) => setTimeout(ok, 800));
  const res = await (await fetch(`${MAIL}/search?query=${encodeURIComponent(`to:${to}`)}&limit=10`)).json();
  const out = [];
  for (const m of res.messages ?? []) {
    if (new Date(m.Created).getTime() < since - 1000) continue;
    const msg = await (await fetch(`${MAIL}/message/${m.ID}`)).json();
    out.push({ subject: msg.Subject, text: msg.Text });
  }
  return out;
}

// ---- A 打ち間違え ----
{
  const t = Date.now();
  const typo = `alice${r}@exampel.test`;
  const reg = await post("/users", { name: `alice${r}`, password: pw("alice"), displayName: "alice", email: typo });
  console.log(`A: alice が ${typo} で登録 →`, reg.status);
  // 攻撃者は、届いたメールのリンクを、ログインせずに全部開く（確認のリンクがあれば確かめを通そうとする）
  for (const m of await inbox(typo, t)) {
    const token = m.text.match(/token=(\S+)/)?.[1];
    if (m.subject.includes("確認") && token) console.log("A: 攻撃者が確認のリンクを開く →", (await post("/email-verifications/confirm", { token })).status);
  }
  const t2 = Date.now();
  await post("/password-resets", { email: typo });
  const reset = (await inbox(typo, t2)).find((m) => m.subject.includes("リセット"));
  if (!reset) {
    console.log("A: 攻撃者にリセットのメールは届かない");
  } else {
    const token = reset.text.match(/token=(\S+)/)[1];
    await post("/password-resets/confirm", { token, password: pw("attacker") });
    console.log("A: 攻撃者の決めたパスワードで alice にログイン →", (await post("/tokens", { name: `alice${r}`, password: pw("attacker") })).status);
  }
}

// ---- B 先取り ----
{
  const victim = `victim${r}@example.test`;
  console.log("B: eve が被害者のメールで先に登録 →", (await post("/users", { name: `eve${r}`, password: pw("eve"), displayName: "eve", email: victim })).status);
  const t = Date.now();
  const v = await post("/users", { name: `victim${r}`, password: pw("victim"), displayName: "victim", email: victim });
  console.log("B: 被害者が自分のメールで登録 →", v.status, v.body?.detail ?? "");
  // 確認のある時だけ: 被害者の受信箱には、eve の分と自分の分の2通の確認が届く。被害者としてログインして両方を開く
  const login = await post("/tokens", { name: `victim${r}`, password: pw("victim") });
  const auth = { authorization: `Bearer ${login.body?.accessToken}` };
  const mails = (await inbox(victim, t - 60_000)).filter((m) => m.subject.includes("確認"));
  for (const m of mails) {
    const whose = m.text.match(/^@(\S+) のメール/)?.[1];
    console.log(`B: 被害者がログインして、@${whose} の確認のリンクを開く →`, (await post("/email-verifications/confirm", { token: m.text.match(/token=(\S+)/)[1] }, auth)).status);
  }
}

// ---- C 登録の有無 ----
{
  const used = `victim${r}@example.test`; // B で使われた
  const fresh = `nobody${r}@example.test`;
  const t = Date.now();
  const x = await post("/users", { name: `c1x${r}`, password: pw("c1"), displayName: "c", email: used });
  const y = await post("/users", { name: `c2x${r}`, password: pw("c2"), displayName: "c", email: fresh });
  const shape = (o) => `${o.status} ${o.body?.detail ?? Object.keys(o.body ?? {}).sort().join(",")}`;
  console.log("C: 使われているメール →", shape(x));
  console.log("C: 使われていないメール →", shape(y));
  for (const m of (await inbox(used, t)).filter((m) => !m.subject.startsWith("メールの確認"))) console.log(`C: ${used} に届いたメール →`, m.subject);
}
