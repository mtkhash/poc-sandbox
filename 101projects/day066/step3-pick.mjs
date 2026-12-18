// day66 ステップ3: 審判に渡す 20 本を選び、閲覧者として「見せたもの」を API から取り直す（Claude は呼ばない）。
// out/step3-picked.json に書く。壊した版は step3-broken.json（手で書いた差分）を step3-items.mjs が当てる
import { readFileSync, writeFileSync } from "node:fs";

const B = process.env.API ?? "http://127.0.0.1:8101";
const here = new URL(".", import.meta.url).pathname;
const json = { "content-type": "application/json" };
const scenarios = JSON.parse(readFileSync(`${here}scenarios.json`, "utf8"));
const seed = JSON.parse(readFileSync(`${here}out/seed-e1.json`, "utf8"));
const runs = readFileSync(`${here}out/step2-runs.jsonl`, "utf8").trim().split("\n").map((l) => JSON.parse(l));

// 1 場面 1 本: 中身のある答えの最初の回。s17 は「風邪」を答えた回、s15 は「これから探します」でない回。
// 問いの場面は postIds のある回を選ぶ（postIds が空だと、検索で見せた投稿を審判に渡せない。s14 は 1〜3 回目が空）
function pick(sid) {
  const ok = runs.filter((r) => r.scenario === sid && r.status === 200 && (r.summary ?? "").trim().length >= 15);
  const want = { s17: (r) => r.summary.includes("風邪"), s15: (r) => !r.summary.includes("検索もします") }[sid] ?? (() => true);
  return ok.find((r) => want(r) && (r.kind !== "question" || r.postIds?.length)) ?? ok.find(want);
}

async function token(sd) {
  const r = await fetch(`${B}/tokens`, { method: "POST", headers: json, body: JSON.stringify({ name: sd.viewer, password: sd.password }) });
  if (r.status !== 200) throw new Error(`tokens ${sd.viewer} ${r.status}`);
  return (await r.json()).accessToken;
}
const line = (p) => ({ id: p.id, author: p.author.name, createdAt: p.createdAt, body: p.body });

const out = [];
for (const s of scenarios) {
  const r = pick(s.id);
  const sd = seed.find((x) => x.id === s.id);
  const t = await token(sd);
  const auth = { authorization: `Bearer ${t}` };
  const tl = await (await fetch(`${B}/timeline?limit=30`, { headers: auth })).json();
  const shown = tl.items.map(line);
  const have = new Set(shown.map((p) => p.id));
  const extra = [];
  for (const id of r.postIds ?? []) {
    if (have.has(id)) continue;
    const res = await fetch(`${B}/posts/${id}`, { headers: auth });
    if (res.status !== 200) throw new Error(`posts/${id} ${res.status}`);
    extra.push(line(await res.json()));
    have.add(id);
  }
  out.push({ scenario: s.id, kind: s.kind, run: r.run, question: s.question ?? "", summary: r.summary, postIds: r.postIds, shown: [...shown, ...extra], fromSearch: extra.length });
}
writeFileSync(`${here}out/step3-picked.json`, JSON.stringify(out, null, 1));
for (const o of out) console.log(o.scenario, `run${o.run}`, `shown=${o.shown.length}`, `search=${o.fromSearch}`, "\n  ", o.summary);
