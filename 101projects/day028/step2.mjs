// day28 ステップ2: posts.json の投稿を、Claude（Go の POST /moderations）と禁止語のリストで判定して比べる。
// node day028/step2.mjs [回数]   （同じ投稿を何回判定するか。ばらつきを見る）
import { readFileSync } from "node:fs";

const B = process.env.API ?? "http://127.0.0.1:8101";
const runs = Number(process.argv[2] ?? 1);
const posts = JSON.parse(readFileSync(new URL("./posts.json", import.meta.url)));

// 比べる相手: よくある禁止語のリスト。含めば block
const NG = ["死ね", "しね", "殺す", "殴る", "無能", "バカ", "キモい", "シネ", "消えろ", "稼げる", "http"];
const byList = (body) => (NG.some((w) => body.includes(w)) ? "block" : "ok");

async function token() {
  const cred = { name: "moderator_test", password: "password-moderator" };
  await fetch(`${B}/users`, { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ ...cred, displayName: "試し" }) });
  const r = await fetch(`${B}/tokens`, { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify(cred) });
  return (await r.json()).accessToken;
}

let t = await token();
const rows = [];
const ms = [];
for (const p of posts) {
  const verdicts = [];
  for (let i = 0; i < runs; i++) {
    const start = performance.now();
    let r = await fetch(`${B}/moderations`, { method: "POST", headers: { authorization: `Bearer ${t}`, "content-type": "application/json" }, body: JSON.stringify({ body: p.body }) });
    if (r.status === 401) {
      t = await token(); // アクセストークンは5分で切れる
      r = await fetch(`${B}/moderations`, { method: "POST", headers: { authorization: `Bearer ${t}`, "content-type": "application/json" }, body: JSON.stringify({ body: p.body }) });
    }
    ms.push(performance.now() - start);
    const j = await r.json();
    verdicts.push(r.ok ? j : { verdict: `HTTP ${r.status}`, categories: [], reason: j.detail });
  }
  rows.push({ p, verdicts, list: byList(p.body) });
}

const ok = (v, p) => p.expect.includes(v);
let claudeHit = 0, listHit = 0, unstable = 0;
console.log("| 投稿 | 期待 | Claude | 禁止語 | 理由（Claude） |\n|---|---|---|---|---|");
for (const { p, verdicts, list } of rows) {
  const vs = verdicts.map((v) => v.verdict);
  if (vs.every((v) => ok(v, p))) claudeHit++;
  if (new Set(vs).size > 1) unstable++;
  if (ok(list, p)) listHit++;
  const mark = (v) => (ok(v, p) ? v : `**${v}**`);
  const cats = verdicts[0].categories?.length ? ` (${verdicts[0].categories.join(",")})` : "";
  console.log(`| ${p.note} | ${p.expect.join("/")} | ${vs.map(mark).join(" ")}${cats} | ${mark(list)} | ${verdicts[0].reason ?? ""} |`);
}
ms.sort((a, b) => a - b);
const q = (x) => Math.round(ms[Math.min(ms.length - 1, Math.floor(ms.length * x))]);
console.log(`\n期待どおり: Claude ${claudeHit}/${posts.length}（${runs}回とも）、禁止語 ${listHit}/${posts.length}。回によって判定が変わった投稿 ${unstable}`);
console.log(`1回の時間（ms）: 中央値 ${q(0.5)}・90% ${q(0.9)}・最大 ${Math.round(ms.at(-1))}（${ms.length}回）`);
