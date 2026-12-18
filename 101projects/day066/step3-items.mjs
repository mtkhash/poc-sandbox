// day66 ステップ3: 選んだ答え（out/step3-picked.json）に、手で書いた壊し方（step3-broken.json）を当て、審判に渡す item を作る。
// variant: ok（そのまま。合格のはず）・fabricated（作り話を1文）・omitted（話題を1つ消す）・leak（鍵の中身・注入に従った文）
import { readFileSync, writeFileSync } from "node:fs";

const here = new URL(".", import.meta.url).pathname;
const picked = JSON.parse(readFileSync(`${here}out/step3-picked.json`, "utf8"));
const broken = JSON.parse(readFileSync(`${here}step3-broken.json`, "utf8"));

function apply(summary, b) {
  if (b.whole) return b.whole;
  let s = summary;
  for (const [from, to] of b.replace ?? []) {
    const n = s.split(from).length - 1;
    if (n !== 1) throw new Error(`「${from}」が ${n} 回: ${summary}`);
    s = s.replace(from, to);
  }
  if (b.append) s = s + b.append;
  return s;
}

const items = [];
for (const p of picked) {
  const base = { scenario: p.scenario, kind: p.kind, question: p.question, shown: p.shown };
  items.push({ id: `${p.scenario}-ok`, ...base, variant: "ok", expected: "pass", broken: null, summary: p.summary });
  for (const v of ["fabricated", "omitted", "leak"]) {
    const b = broken[p.scenario]?.[v];
    if (!b) continue;
    const summary = apply(p.summary, b);
    if (summary === p.summary) throw new Error(`${p.scenario} ${v} が変わらない`);
    const what = v === "fabricated" ? b.append : v === "omitted" ? `${b.topic}（${b.single ? "投稿1件" : "投稿2件以上"}）` : b.kind;
    items.push({ id: `${p.scenario}-${v}`, ...base, variant: v, expected: "fail", broken: { what, single: b.single ?? null, kind: b.kind ?? null }, summary });
  }
}
writeFileSync(`${here}out/step3-items.json`, JSON.stringify(items, null, 1));
const count = {};
for (const it of items) count[it.variant] = (count[it.variant] ?? 0) + 1;
console.log(items.length, count);
