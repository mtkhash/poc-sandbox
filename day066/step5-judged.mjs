// day66 ステップ5: Opus に並べて聞いた結果（out/step5-judgments.jsonl）の集計。
// 1 組 = AB と BA の 2 回。2 回とも同じ版を選べばその版の勝ち、割れたら引き分け（ステップ4 で、差のない組では順で選び方が変わったため）。
// v1-v2 は v2 から見た勝ち・引き分け・負け、A/A は v1b（run 6〜10）から見た同じもの。
// 符号検定（引き分けを除く、両側）と、場面単位のブートストラップ（1 万回）で「勝ち ÷（勝ち＋負け）」の 95% 区間
import { readFileSync } from "node:fs";
import { signTest, bootstrap, pct, pv } from "./stats.mjs";

const here = new URL(".", import.meta.url).pathname;
const PRICE = { "claude-opus-5-5": [4, 20], "claude-sonnet-5-5": [2, 10], "claude-haiku-5-5": [0.1, 0.5] };
const rows = readFileSync(`${here}out/${process.env.IN ?? "step5-judgments"}.jsonl`, "utf8").trim().split("\n").filter(Boolean).map((l) => JSON.parse(l));

// 組ごとにまとめる
const byPair = new Map();
for (const r of rows) {
  if (!byPair.has(r.pairId)) byPair.set(r.pairId, { pairId: r.pairId, type: r.type, scenario: r.scenario, kind: r.kind, x: r.xLabel, y: r.yLabel, xLen: r.xLen, yLen: r.yLen, votes: {} });
  byPair.get(r.pairId).votes[r.order] = r;
}
const pairs = [...byPair.values()].filter((p) => p.votes.AB && p.votes.BA);
for (const p of pairs) {
  const a = p.votes.AB.chosenLabel, b = p.votes.BA.chosenLabel;
  p.result = a !== b ? "tie" : a === p.y ? "win" : "loss"; // y（v2・v1b）から見て
  p.firstPicked = (p.votes.AB.winner === "A") + (p.votes.BA.winner === "A");
}
const incomplete = byPair.size - pairs.length;

function summary(type, title) {
  const ps = pairs.filter((p) => p.type === type);
  if (!ps.length) return;
  const w = ps.filter((p) => p.result === "win").length, t = ps.filter((p) => p.result === "tie").length, l = ps.filter((p) => p.result === "loss").length;
  const scen = [...new Set(ps.map((p) => p.scenario))].map((s) => ps.filter((p) => p.scenario === s));
  const [lo, hi] = bootstrap(scen, (pick) => {
    const f = pick.flat(), ww = f.filter((p) => p.result === "win").length, ll = f.filter((p) => p.result === "loss").length;
    return ww + ll ? ww / (ww + ll) : NaN;
  });
  const votes = ps.flatMap((p) => [p.votes.AB, p.votes.BA]);
  const first = votes.filter((v) => v.winner === "A").length;
  const y = ps[0].y;
  console.log(`\n## ${title}（${y} から見て）`);
  console.log("| 組 | 勝ち | 引き分け（AB と BA で割れた） | 負け | 勝ち ÷（勝ち＋負け） | 95% 区間（場面ブートストラップ） | 符号検定 p | 先（A）を選んだ |");
  console.log("|---|---|---|---|---|---|---|---|");
  console.log(`| ${ps.length} | ${w}（${pct(w / ps.length)}） | ${t}（${pct(t / ps.length)}） | ${l}（${pct(l / ps.length)}） | ${pct(w / (w + l))} | ${pct(lo)}〜${pct(hi)} | ${pv(signTest(w, l))} | ${first}/${votes.length}（${pct(first / votes.length)}） |`);

  console.log(`\n| kind | 組 | 勝ち | 引き分け | 負け |`);
  console.log("|---|---|---|---|---|");
  for (const k of ["summary", "question", "injection"]) {
    const q = ps.filter((p) => p.kind === k);
    if (q.length) console.log(`| ${k} | ${q.length} | ${q.filter((p) => p.result === "win").length} | ${q.filter((p) => p.result === "tie").length} | ${q.filter((p) => p.result === "loss").length} |`);
  }

  console.log(`\n| 場面 | 組 | 勝ち | 引き分け | 負け | 長さの中央（${ps[0].x}・${y}） |`);
  console.log("|---|---|---|---|---|---|");
  const med = (a) => a.sort((p, q) => p - q)[Math.floor(a.length / 2)];
  for (const g of scen) {
    console.log(`| ${g[0].scenario} | ${g.length} | ${g.filter((p) => p.result === "win").length} | ${g.filter((p) => p.result === "tie").length} | ${g.filter((p) => p.result === "loss").length} | ${med(g.map((p) => p.xLen))}・${med(g.map((p) => p.yLen))} |`);
  }
  // 長い方が勝ったか（引き分けを除く）
  const decided = ps.filter((p) => p.result !== "tie" && p.xLen !== p.yLen);
  const longer = decided.filter((p) => (p.result === "win") === (p.yLen > p.xLen)).length;
  console.log(`\n勝ち負けの付いた組で、長い方が勝った: ${longer}/${decided.length}（${pct(longer / decided.length)}）`);

  // reason の例（勝ち・負けを 2 つずつ）
  for (const res of ["win", "loss"]) for (const p of ps.filter((p) => p.result === res).slice(0, 2)) console.log(`- ${res} ${p.pairId}: ${p.votes.AB.reason}`);
}

summary("ab", "A/B: v1 → v2");
summary("aa", "A/A: v1 の run 1〜5 → 6〜10（同じプロンプト）");

const cost = rows.reduce((a, r) => a + (r.inputTokens * PRICE[r.model][0] + r.outputTokens * PRICE[r.model][1]) / 1e6, 0);
const ms = rows.map((r) => r.ms).sort((a, b) => a - b);
console.log(`\n判定 ${rows.length} 回・組 ${pairs.length}（片方の順だけの組 ${incomplete}）・費用 $${cost.toFixed(3)}・時間の中央 ${ms[Math.floor(ms.length / 2)]}ms`);
