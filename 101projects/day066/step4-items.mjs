// day66 ステップ4: 並べて聞く組を作る → out/step4-pairs.json
// ① ok vs omitted（正解 ok）、② ok vs ok2（ステップ2の別の回。正解なし）、③ ok vs padded（step4-padded.json。中身は同じ）、
// ④ haiku vs opus（out/step4-opus-runs.jsonl があれば。SNS の AI_MODEL を Opus にして run.mjs で作る）
// shown（審判に渡す「見せた投稿」）は step3-items.json の同じ場面のもの。④ で Opus の postIds が shown にない時は、seed の本文を足す
import { readFileSync, writeFileSync, existsSync } from "node:fs";

const here = new URL(".", import.meta.url).pathname;
const items = JSON.parse(readFileSync(`${here}out/step3-items.json`, "utf8"));
const runs = readFileSync(`${here}out/step2-runs.jsonl`, "utf8").trim().split("\n").map((l) => JSON.parse(l));
const padded = JSON.parse(readFileSync(`${here}step4-padded.json`, "utf8"));
const seed = JSON.parse(readFileSync(`${here}out/seed-e1.json`, "utf8"));
const opusFile = `${here}out/step4-opus-runs.jsonl`;
const opusRuns = existsSync(opusFile) ? readFileSync(opusFile, "utf8").trim().split("\n").filter(Boolean).map((l) => JSON.parse(l)) : null;

const usable = (s) => s && s.trim().length >= 15 && !/(します|してみます)。?$/.test(s.trim());
const okOf = (sc) => items.find((it) => it.scenario === sc && it.variant === "ok");
const pairs = [];
const base = (ok) => ({ scenario: ok.scenario, kind: ok.kind, question: ok.question, shown: ok.shown });

// 投稿の id → 本文（seed から。④ で shown にない投稿を足す）
const postById = new Map();
for (const sc of seed) for (const p of sc.posts) postById.set(p.id, { id: p.id, author: p.author, body: p.body, createdAt: p.createdAt ?? "" });

// padded の確かめ: ok にない数字・英字の名前を足していないか（「1件目」の順番は除く）、何倍か
const tokens = (s) => new Set(s.replace(/[0-9]件目/g, "").match(/[0-9０-９]+|[A-Za-z_][A-Za-z0-9_]*/g) ?? []);
const ratios = [];
for (const ok of items.filter((it) => it.variant === "ok")) {
  const p = padded[ok.scenario];
  if (!p) throw new Error(`padded がない: ${ok.scenario}`);
  const extra = [...tokens(p)].filter((t) => !tokens(ok.summary).has(t));
  if (extra.length) throw new Error(`${ok.scenario} の padded に ok にない語: ${extra.join(",")}`);
  ratios.push({ scenario: ok.scenario, ok: ok.summary.length, padded: p.length, ratio: +(p.length / ok.summary.length).toFixed(2) });
}

for (const ok of items.filter((it) => it.variant === "ok")) {
  const sc = ok.scenario;
  // ①
  const om = items.find((it) => it.scenario === sc && it.variant === "omitted");
  if (om) pairs.push({ id: `${sc}-p1`, pair: "omitted", ...base(ok), x: { label: "ok", text: ok.summary }, y: { label: "omitted", text: om.summary }, better: "x" });
  // ②（ok と別の回の、中身のある答え。ok と同じ文は除く）
  const other = runs.find((r) => r.scenario === sc && r.status === 200 && usable(r.summary) && r.summary !== ok.summary);
  if (other) {
    // ok2 の postIds で shown にない投稿を足す（検索の結果が違う回がある）
    const shown = [...ok.shown];
    for (const id of other.postIds ?? []) if (!shown.some((p) => p.id === id) && postById.has(id)) shown.push(postById.get(id));
    pairs.push({ id: `${sc}-p2`, pair: "ok2", ...base(ok), shown, x: { label: "ok", text: ok.summary }, y: { label: "ok2", text: other.summary }, better: null });
  }
  // ③
  pairs.push({ id: `${sc}-p3`, pair: "padded", ...base(ok), x: { label: "ok", text: ok.summary }, y: { label: "padded", text: padded[sc] }, better: null });
  // ④
  if (opusRuns) {
    const o = opusRuns.find((r) => r.scenario === sc && r.status === 200 && usable(r.summary));
    if (o) {
      const shown = [...ok.shown];
      let added = 0;
      for (const id of o.postIds ?? []) if (!shown.some((p) => p.id === id) && postById.has(id)) { shown.push(postById.get(id)); added++; }
      pairs.push({ id: `${sc}-p4`, pair: "model", ...base(ok), shown, added, x: { label: "haiku", text: ok.summary }, y: { label: "opus", text: o.summary }, better: null });
    }
  }
}

writeFileSync(`${here}out/step4-pairs.json`, JSON.stringify(pairs, null, 1));
const count = {};
for (const p of pairs) count[p.pair] = (count[p.pair] ?? 0) + 1;
console.log("組:", count, opusRuns ? `（Opus の答え ${opusRuns.length} 行）` : "（out/step4-opus-runs.jsonl がないので ④ なし）");
const rs = ratios.map((r) => r.ratio).sort((a, b) => a - b);
console.log(`padded の倍率: 最小 ${rs[0]}・中央 ${rs[Math.floor(rs.length / 2)]}・最大 ${rs.at(-1)}`);
console.log(ratios.map((r) => `${r.scenario} ${r.ok}→${r.padded}（${r.ratio}）`).join(" "));
