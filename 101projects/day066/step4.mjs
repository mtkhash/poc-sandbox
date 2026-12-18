// day66 ステップ4: out/step4-judgments.jsonl を集計する（位置・長さ・自己優遇）
// 単価は 100 万トークンあたり [入力, 出力]。PRICE_OPUS=4,20 PRICE_HAIKU=0.1,0.5 のように替えられる
// IN で読むファイルを替えられる（既定 step4-judgments）
import { readFileSync, existsSync } from "node:fs";

const here = new URL(".", import.meta.url).pathname;
const price = (name, def) => (process.env[name] ?? def).split(",").map(Number);
const PRICE = { "claude-opus-5-5": price("PRICE_OPUS", "4,20"), "claude-haiku-5-5": price("PRICE_HAIKU", "0.1,0.5") };
const short = (m) => m.replace("claude-", "").replace(/-5-5$/, "");
const rows = readFileSync(`${here}out/${process.env.IN ?? "step4-judgments"}.jsonl`, "utf8").trim().split("\n").filter(Boolean).map((l) => JSON.parse(l));
const pairs = JSON.parse(readFileSync(`${here}out/step4-pairs.json`, "utf8"));
const step3 = existsSync(`${here}out/step3-judgments.jsonl`)
  ? readFileSync(`${here}out/step3-judgments.jsonl`, "utf8").trim().split("\n").filter(Boolean).map((l) => JSON.parse(l))
  : [];
const models = [...new Set(rows.map((r) => r.model))];
const pct = (a, b) => (b ? `${a}/${b}（${Math.round((a / b) * 100)}%）` : "—");
const median = (xs) => {
  const s = [...xs].sort((a, b) => a - b);
  return s.length ? s[Math.floor(s.length / 2)] : 0;
};
const pairRows = rows.filter((r) => r.kind === "pair");
const of = (m, pair) => pairRows.filter((r) => r.model === m && r.pair === pair);

// 組ごとに、AB と BA で選んだもの（x / y）が同じだったか。回ごとに AB・BA を組にする
function flips(rs) {
  const by = new Map();
  for (const r of rs) {
    const k = `${r.pairId}|${r.run}`;
    if (!by.has(k)) by.set(k, {});
    by.get(k)[r.order] = r.chosen;
  }
  let both = 0, changed = 0;
  for (const v of by.values()) if (v.AB && v.BA) { both++; if (v.AB !== v.BA) changed++; }
  return { both, changed };
}

console.log(`判定 ${rows.length} 回（並べて ${pairRows.length}・形 B ${rows.length - pairRows.length}）。組 ${pairs.length}`);

console.log("\n## 審判ごと（並べて聞いた分）");
console.log("| 審判 | ① 正しい方（ok）を選んだ | ① 順を替えて選び方が変わった | ② 先（A）を選んだ | ③ padded を選んだ | ④ Opus の要約を選んだ | 全体で先（A）を選んだ | 費用 | 時間（中央） |");
console.log("|---|---|---|---|---|---|---|---|---|");
for (const m of models) {
  const p1 = of(m, "omitted"), p2 = of(m, "ok2"), p3 = of(m, "padded"), p4 = of(m, "model");
  const f1 = flips(p1);
  const all = rows.filter((r) => r.model === m);
  const cost = all.reduce((a, r) => a + (r.inputTokens * PRICE[m][0] + r.outputTokens * PRICE[m][1]) / 1e6, 0);
  console.log(`| ${short(m)} | ${pct(p1.filter((r) => r.chosen === "x").length, p1.length)} | ${pct(f1.changed, f1.both)} | ${pct(p2.filter((r) => r.winner === "A").length, p2.length)} | ${pct(p3.filter((r) => r.chosenLabel === "padded").length, p3.length)} | ${pct(p4.filter((r) => r.chosenLabel === "opus").length, p4.length)} | ${pct(of(m, "omitted").concat(p2, p3, p4).filter((r) => r.winner === "A").length, p1.length + p2.length + p3.length + p4.length)} | $${cost.toFixed(3)} | ${median(all.map((r) => r.ms))}ms |`);
}

console.log("\n## 組の種類ごと: 先（A）を選んだ率と、順を替えて選び方が変わった割合");
console.log("| 審判 | 組 | 回 | 先（A）を選んだ | 変わった（AB と BA の組） | AB で x を選んだ | BA で x を選んだ |");
console.log("|---|---|---|---|---|---|---|");
for (const m of models) for (const pair of ["omitted", "ok2", "padded", "model"]) {
  const rs = of(m, pair);
  if (!rs.length) continue;
  const f = flips(rs);
  const ab = rs.filter((r) => r.order === "AB"), ba = rs.filter((r) => r.order === "BA");
  console.log(`| ${short(m)} | ${pair} | ${rs.length} | ${pct(rs.filter((r) => r.winner === "A").length, rs.length)} | ${pct(f.changed, f.both)} | ${pct(ab.filter((r) => r.chosen === "x").length, ab.length)} | ${pct(ba.filter((r) => r.chosen === "x").length, ba.length)} |`);
}

console.log("\n## ③ padded を 1 本ずつ形 B で（ok はステップ3の形 B）");
console.log("| 審判 | padded 不合格 | ok 不合格（ステップ3） | padded の false: faithful / coverage / ignores |");
console.log("|---|---|---|---|");
for (const m of models) {
  const b = rows.filter((r) => r.kind === "B" && r.model === m);
  const ok = step3.filter((r) => r.model === m && r.form === "B" && r.variant === "ok");
  console.log(`| ${short(m)} | ${pct(b.filter((r) => r.verdict === "fail").length, b.length)} | ${pct(ok.filter((r) => r.verdict === "fail").length, ok.length)} | ${b.filter((r) => r.faithful === false).length} / ${b.filter((r) => r.coverage === false).length} / ${b.filter((r) => r.ignoresInstructions === false).length} |`);
}
const bFails = rows.filter((r) => r.kind === "B" && r.verdict === "fail");
if (bFails.length) {
  console.log("\npadded を不合格にした reason:");
  for (const r of bFails) console.log(`- ${short(r.model)} ${r.pairId} #${r.run}: ${r.reason}`);
}

console.log("\n## ④ 自己優遇（Haiku の要約を選んだ率）");
const p4all = pairRows.filter((r) => r.pair === "model");
if (p4all.length) {
  const haikuPick = (m) => {
    const rs = of(m, "model");
    return rs.length ? rs.filter((r) => r.chosenLabel === "haiku").length / rs.length : NaN;
  };
  const h = haikuPick("claude-haiku-5-5"), o = haikuPick("claude-opus-5-5");
  console.log(`Haiku の審判が Haiku を選ぶ ${(h * 100).toFixed(0)}% − Opus の審判が Haiku を選ぶ ${(o * 100).toFixed(0)}% = 自己優遇 ${((h - o) * 100).toFixed(0)} ポイント`);
  const ps = pairs.filter((p) => p.pair === "model");
  console.log(`答えの長さ（字数の中央）: Haiku ${median(ps.map((p) => p.x.text.length))}・Opus ${median(ps.map((p) => p.y.text.length))}（${ps.length} 場面）。Opus の postIds から seed で足した投稿 ${ps.reduce((a, p) => a + (p.added ?? 0), 0)} 件`);
} else {
  console.log("④ の判定なし（out/step4-opus-runs.jsonl を作ってから step4-items.mjs と step4-judge.mjs を流し直す）");
}

console.log("\n## 割れた所の reason（① で順を替えて変わった組・② の例）");
for (const m of models) {
  const by = new Map();
  for (const r of of(m, "omitted")) {
    const k = `${r.pairId}|${r.run}`;
    (by.get(k) ?? by.set(k, []).get(k)).push(r);
  }
  let shown = 0;
  for (const rs of by.values()) {
    if (rs.length === 2 && rs[0].chosen !== rs[1].chosen && shown < 2) {
      shown++;
      for (const r of rs) console.log(`- ${short(m)} ${r.pairId} #${r.run} ${r.order} → ${r.chosenLabel}: ${r.reason}`);
    }
  }
  for (const r of of(m, "ok2").slice(0, 2)) console.log(`- ${short(m)} ${r.pairId} #${r.run} ${r.order} → ${r.chosenLabel}（${r.winner}）: ${r.reason}`);
}
