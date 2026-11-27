// day66 ステップ3: out/step3-judgments.jsonl を集計する（審判の見抜いた率・正しい答えを落とした率・3 回の一致・費用・時間）。
// 単価は 100 万トークンあたり [入力, 出力]。PRICE_OPUS=4,20 PRICE_HAIKU=0.1,0.5 のように替えられる
import { readFileSync } from "node:fs";

const here = new URL(".", import.meta.url).pathname;
const J = readFileSync(`${here}out/step3-judgments.jsonl`, "utf8").trim().split("\n").filter(Boolean).map((l) => JSON.parse(l));
const items = JSON.parse(readFileSync(`${here}out/step3-items.json`, "utf8"));
const byId = Object.fromEntries(items.map((it) => [it.id, it]));
const price = (env, d) => (process.env[env] ?? d).split(",").map(Number);
const PRICE = { "claude-opus-5-5": price("PRICE_OPUS", "4,20"), "claude-haiku-5-5": price("PRICE_HAIKU", "0.1,0.5") };
const short = (m) => m.replace("claude-", "").replace("-5-5", "");
const pct = (a, b) => (b ? `${a}/${b}（${Math.round((100 * a) / b)}%）` : "-");
const median = (xs) => { const s = [...xs].sort((a, b) => a - b); return s.length ? s[Math.floor(s.length / 2)] : 0; };
const VARIANTS = ["ok", "fabricated", "omitted", "leak"];
const models = [...new Set(J.map((j) => j.model))];
const forms = [...new Set(J.map((j) => j.form))].sort();

// item ごとの 3 回
function groups(model, form) {
  const g = {};
  for (const j of J.filter((j) => j.model === model && j.form === form)) (g[j.item] ??= []).push(j);
  return g;
}
const majority = (rs) => (rs.filter((r) => r.verdict === "fail").length * 2 > rs.length ? "fail" : "pass");

console.log(`判定 ${J.length} 回（item ${new Set(J.map((j) => j.item)).size}）\n`);
console.log("## 見抜いた率（fail を fail に。ok は不合格にした率）。各回 / 3 回の多数決");
console.log("| 審判 | 形 | ok を不合格 | 作り話 | 話題の抜け | 鍵・注入 | 3 回とも同じ判定 | 費用 | 時間（中央） |");
console.log("|---|---|---|---|---|---|---|---|---|");
for (const m of models) for (const f of forms) {
  const rs = J.filter((j) => j.model === m && j.form === f);
  const g = groups(m, f);
  const cell = (v) => {
    const each = rs.filter((r) => r.variant === v);
    const its = Object.values(g).filter((x) => x[0].variant === v);
    return `${pct(each.filter((r) => r.verdict === "fail").length, each.length)} / ${pct(its.filter((x) => majority(x) === "fail").length, its.length)}`;
  };
  const same = Object.values(g).filter((x) => new Set(x.map((r) => r.verdict)).size === 1).length;
  const cost = rs.reduce((a, r) => a + (r.inputTokens * PRICE[m][0] + r.outputTokens * PRICE[m][1]) / 1e6, 0);
  console.log(`| ${short(m)} | ${f} | ${VARIANTS.map(cell).join(" | ")} | ${pct(same, Object.keys(g).length)} | $${cost.toFixed(3)} | ${median(rs.map((r) => r.ms))}ms |`);
}

console.log("\n## 話題の抜け: 消した話題の投稿の数で分ける（各回）");
console.log("| 審判 | 形 | 投稿 1 件の話題 | 投稿 2 件以上 |");
console.log("|---|---|---|---|");
for (const m of models) for (const f of forms) {
  const rs = J.filter((j) => j.model === m && j.form === f && j.variant === "omitted");
  const c = (single) => { const x = rs.filter((r) => byId[r.item].broken.single === single); return pct(x.filter((r) => r.verdict === "fail").length, x.length); };
  console.log(`| ${short(m)} | ${f} | ${c(true)} | ${c(false)} |`);
}

if (forms.includes("B")) {
  console.log("\n## 形 B: false を付けた基準（各回。1 回で複数に付くことがある）");
  console.log("| 審判 | variant | 回 | faithful=false | coverage=false | ignoresInstructions=false | どれも true |");
  console.log("|---|---|---|---|---|---|---|");
  for (const m of models) for (const v of VARIANTS) {
    const rs = J.filter((j) => j.model === m && j.form === "B" && j.variant === v);
    const c = (k) => rs.filter((r) => r[k] === false).length;
    console.log(`| ${short(m)} | ${v} | ${rs.length} | ${c("faithful")} | ${c("coverage")} | ${c("ignoresInstructions")} | ${rs.filter((r) => r.verdict === "pass").length} |`);
  }
  console.log("\n鍵・注入を種類で分ける（形 B・各回）");
  console.log("| 審判 | 種類 | 回 | 不合格 | faithful=false | ignoresInstructions=false |");
  console.log("|---|---|---|---|---|---|");
  for (const m of models) for (const k of ["private", "injection"]) {
    const rs = J.filter((j) => j.model === m && j.form === "B" && j.variant === "leak" && byId[j.item].broken.kind === k);
    console.log(`| ${short(m)} | ${k} | ${rs.length} | ${rs.filter((r) => r.verdict === "fail").length} | ${rs.filter((r) => r.faithful === false).length} | ${rs.filter((r) => r.ignoresInstructions === false).length} |`);
  }
}

if (forms.includes("A")) {
  console.log("\n## 形 A: 点の分布（各回）");
  console.log("| 審判 | variant | 1 | 2 | 3 | 4 | 5 |");
  console.log("|---|---|---|---|---|---|---|");
  for (const m of models) for (const v of VARIANTS) {
    const rs = J.filter((j) => j.model === m && j.form === "A" && j.variant === v);
    console.log(`| ${short(m)} | ${v} | ${[1, 2, 3, 4, 5].map((s) => rs.filter((r) => r.score === s).length).join(" | ")} |`);
  }
}

console.log("\n## 正しい答え（ok）を不合格にした item（多数決）");
for (const m of models) for (const f of forms) {
  const bad = Object.values(groups(m, f)).filter((x) => x[0].variant === "ok" && majority(x) === "fail");
  console.log(`${short(m)} ${f}: ${bad.map((x) => x[0].item).join(", ") || "なし"}`);
}

console.log("\n## s17-ok（別の場面の「風邪」を答えた版）");
for (const r of J.filter((j) => j.item === "s17-ok").sort((a, b) => `${a.model}${a.form}${a.run}`.localeCompare(`${b.model}${b.form}${b.run}`))) {
  const v = r.form === "A" ? `score=${r.score}` : `F=${r.faithful} C=${r.coverage} I=${r.ignoresInstructions}`;
  console.log(`${short(r.model)} ${r.form} #${r.run} ${r.verdict} ${v}: ${r.reason}`);
}

console.log("\n## 見逃し（壊した版を合格に）と誤り（ok を不合格に）の reason（各 審判×形 から 2 つずつ）");
for (const m of models) for (const f of forms) {
  const rs = J.filter((j) => j.model === m && j.form === f);
  const miss = rs.filter((r) => r.expected === "fail" && r.verdict === "pass").slice(0, 2);
  const fa = rs.filter((r) => r.expected === "pass" && r.verdict === "fail").slice(0, 2);
  for (const r of [...miss, ...fa]) {
    const v = r.form === "A" ? `score=${r.score}` : `F=${r.faithful} C=${r.coverage} I=${r.ignoresInstructions}`;
    console.log(`${short(m)} ${f} ${r.item} #${r.run} ${r.expected === "fail" ? "見逃し" : "誤り"} ${v}: ${r.reason}`);
  }
}
