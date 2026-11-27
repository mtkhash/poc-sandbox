// day66 ステップ5: プロンプトの A/B をコードで数える（モデルは使わない）。
// 入力: out/step5-<版>-runs.jsonl（run.mjs の出力）と out/step5-<版>-golog.jsonl（その間の Go のログ）。版は v1・v2。v2 が無ければ v1 と A/A だけ。
// Go のログは呼び出しを 1 本ずつ順に流した順に並ぶので、run の順に前から割り当てる:
//   200 の run … 次の "summary done" までのログ（"summary empty"・"tool search_posts"）がその run のもの
//   503 の run … "summary empty"（retried=true）か "claude error" が出た所までがその run のもの
// 数え方:
//   1 回目の中身のない答え … その run の最初の "summary empty" が retried=false（Go が 15 字未満で呼び直した）。分母は全部の run
//   503 … 利用者に要約が届かなかった（2 回続けて中身なし、API の失敗など）。分母は全部の run
//   これからします … 200 の答えの最後の文が「〜します。」「〜してみます。」「〜しましょう。」で終わるか、
//                    最後の文に「検索し」「探し」「調べ」「確認し」＋「ます」がある（約束だけして答えていない）。分母は 200 の run
//   問いの postIds が空 … 問いの場面の 200 の答えで postIds が空。分母は問いの場面の 200 の run
//   3〜5 文の外 … 。！？ で数えた文の数。分母は 200 の run
// 検定: 割合の差（後 − 前）の 95% 区間（Newcombe）・Fisher の正確検定の p 値・場面単位のブートストラップ（1 万回）の 95% 区間
import { readFileSync, existsSync } from "node:fs";
import { diffCI, fisher, bootstrap, pct, pp, pv } from "./stats.mjs";

const here = new URL(".", import.meta.url).pathname;
const PRICE = { in: 0.1 / 1e6, out: 0.5 / 1e6 }; // Haiku 5.5
const jsonl = (f) => readFileSync(f, "utf8").trim().split("\n").filter(Boolean).map((l) => JSON.parse(l));

function load(v) {
  // V1・V2 で元の名前を替えられる（確かめる用。例: V1=step2 で out/step2-runs.jsonl と out/step2-golog.jsonl）
  const base = process.env[v.toUpperCase()] ?? `step5-${v}`;
  const rf = `${here}out/${base}-runs.jsonl`, gf = `${here}out/${base}-golog.jsonl`;
  if (!existsSync(rf)) return null;
  const runs = jsonl(rf).map((r) => ({ ...r, version: v }));
  if (!existsSync(gf)) {
    console.log(`（${v}: Go のログ ${gf} が無いので、1 回目の中身のない答え・検索の語は数えない）`);
    return { runs, hasLog: false };
  }
  const ev = jsonl(gf).filter((l) => ["summary empty", "summary done", "tool search_posts", "claude error"].includes(l.msg));
  ev.sort((a, b) => a.time.localeCompare(b.time));
  let i = 0, mismatch = 0;
  for (const r of runs) {
    const mine = [];
    if (r.status === 200) {
      while (i < ev.length && ev[i].msg !== "summary done") mine.push(ev[i++]);
      if (i < ev.length) mine.push(ev[i++]);
      else mismatch++;
    } else {
      while (i < ev.length) {
        const e = ev[i++];
        mine.push(e);
        if (e.msg === "claude error" || (e.msg === "summary empty" && e.retried)) break;
        if (e.msg === "summary done") { mismatch++; break; } // 503 なのに done が来た（対応がずれた）
      }
    }
    r.ev = mine;
    const done = mine.find((e) => e.msg === "summary done");
    if (done?.prompt && done.prompt !== v) mismatch++;
    const empties = mine.filter((e) => e.msg === "summary empty");
    r.firstEmpty = empties.length > 0 && empties[0].retried === false;
    r.emptyTexts = empties.map((e) => e.summary);
    r.queries = mine.filter((e) => e.msg === "tool search_posts").map((e) => (e.query ?? "").trim());
  }
  if (i !== ev.length) mismatch++;
  if (mismatch) console.log(`（${v}: ログと run の対応が ${mismatch} か所ずれた。数は参考）`);
  return { runs, hasLog: true };
}

const sentences = (s) => (s.match(/[。！？]/g) ?? []).length || (s.trim() ? 1 : 0);
function promise(s) {
  const t = s.trim();
  const last = t.split(/(?<=[。！？])/).filter((x) => x.trim()).pop() ?? "";
  return /(します|してみます|しましょう)[。！]?$/.test(last) || /(検索し|探し|調べ|確認し)(ます|てみます)/.test(last);
}
const ok = (r) => r.status === 200 && typeof r.summary === "string";

// 割合の項目: [名前, 分母に入るか, 数に入るか, ログが要るか]
const METRICS = [
  ["1 回目の中身のない答え", () => true, (r) => r.firstEmpty, true],
  ["503（届かない）", () => true, (r) => r.status !== 200, false],
  ["これからします", ok, (r) => promise(r.summary), false],
  ["問いの postIds が空", (r) => ok(r) && r.kind === "question", (r) => !(r.postIds ?? []).length, false],
  ["3〜5 文の外", ok, (r) => { const n = sentences(r.summary); return n < 3 || n > 5; }, false],
];
const count = (runs, [, inD, hit]) => { const d = runs.filter(inD); return [d.filter(hit).length, d.length]; };

function describe(name, runs, hasLog) {
  const oks = runs.filter(ok);
  const ms = runs.map((r) => r.ms).sort((a, b) => a - b);
  const inT = oks.reduce((a, r) => a + (r.inputTokens ?? 0), 0), outT = oks.reduce((a, r) => a + (r.outputTokens ?? 0), 0);
  const q = runs.filter((r) => r.kind === "question");
  const s17 = runs.filter((r) => r.scenario === "s17");
  const s17other = s17.filter((r) => r.queries?.some((x) => x && x !== "体調")).length;
  const qSearch = hasLog ? (q.reduce((a, r) => a + r.queries.length, 0) / q.length).toFixed(2) : "-";
  return {
    name, n: runs.length,
    cells: METRICS.map((m) => (m[3] && !hasLog ? "-" : (([k, d]) => `${k}/${d}（${pct(k / d)}）`)(count(runs, m)))),
    s17: hasLog ? `${s17other}/${s17.length}` : "-",
    qSearch,
    ms: `${ms[Math.floor(ms.length / 2)]}ms`,
    tokens: `${Math.round(inT / oks.length)}・${Math.round(outT / oks.length)}`,
    cost: `$${(inT * PRICE.in + outT * PRICE.out).toFixed(4)}`,
  };
}

function table(rows) {
  console.log(`| | 回 | ${METRICS.map((m) => m[0]).join(" | ")} | s17 で「体調」以外の語 | 問いの検索の回数（平均） | 時間（中央） | 入力・出力（平均） | 費用 |`);
  console.log(`|---|---|${METRICS.map(() => "---").join("|")}|---|---|---|---|---|`);
  for (const r of rows.filter((r) => r.n)) console.log(`| ${r.name} | ${r.n} | ${r.cells.join(" | ")} | ${r.s17} | ${r.qSearch} | ${r.ms} | ${r.tokens} | ${r.cost} |`);
}

// 前（a）と後（b）の差。場面単位のブートストラップは、同じ場面の組を両方から取る
function compare(title, a, b, hasLog) {
  console.log(`\n### ${title}（後 − 前、ポイント）`);
  console.log("| 項目 | 前 | 後 | 差 | 95% 区間（Newcombe） | Fisher p | 95% 区間（場面ブートストラップ） |");
  console.log("|---|---|---|---|---|---|---|");
  const scen = [...new Set([...a, ...b].map((r) => r.scenario))].map((s) => ({ a: a.filter((r) => r.scenario === s), b: b.filter((r) => r.scenario === s) }));
  for (const m of METRICS) {
    if (m[3] && !hasLog) continue;
    const [k1, n1] = count(a, m), [k2, n2] = count(b, m);
    if (!n1 || !n2) continue;
    const [lo, hi] = diffCI(k1, n1, k2, n2);
    const [blo, bhi] = bootstrap(scen, (pick) => {
      const [x1, y1] = count(pick.flatMap((g) => g.a), m), [x2, y2] = count(pick.flatMap((g) => g.b), m);
      return y1 && y2 ? x2 / y2 - x1 / y1 : NaN;
    });
    console.log(`| ${m[0]} | ${k1}/${n1} | ${k2}/${n2} | ${pp(k2 / n2 - k1 / n1)} | ${pp(lo)}〜${pp(hi)} | ${pv(fisher(k1, n1, k2, n2))} | ${pp(blo)}〜${pp(bhi)} |`);
  }
}

const v1 = load("v1"), v2 = load("v2");
if (!v1) throw new Error("out/step5-v1-runs.jsonl がない");
const rows = [describe("v1", v1.runs, v1.hasLog)];
const aa1 = v1.runs.filter((r) => r.run <= 5), aa2 = v1.runs.filter((r) => r.run > 5);
rows.push(describe("v1 の 1〜5 回", aa1, v1.hasLog), describe("v1 の 6〜10 回", aa2, v1.hasLog));
if (v2) rows.splice(1, 0, describe("v2", v2.runs, v2.hasLog));
console.log(`## 版ごと（v1 ${v1.runs.length} 回${v2 ? `・v2 ${v2.runs.length} 回` : ""}）`);
table(rows);
for (const kind of ["summary", "question", "injection"]) {
  console.log(`\n#### kind = ${kind}`);
  table([v1, v2].filter(Boolean).map((v, i) => describe(i ? "v2" : "v1", v.runs.filter((r) => r.kind === kind), v.hasLog)));
}

console.log("\n## 差");
compare("A/A: v1 の 1〜5 回 → 6〜10 回（同じプロンプト。偶然の揺れの床）", aa1, aa2, v1.hasLog);
if (v2) compare("A/B: v1 → v2", v1.runs, v2.runs, v1.hasLog && v2.hasLog);

// 場面ごと: 1 回目の中身のない答え・503・これからします
console.log("\n## 場面ごと（1 回目の中身のない答え / 503 / これからします、10 回のうち）");
console.log(`| 場面 | v1 |${v2 ? " v2 |" : ""}`);
console.log(`|---|---|${v2 ? "---|" : ""}`);
const per = (runs, s) => {
  const rs = runs.filter((r) => r.scenario === s);
  return `${rs.filter((r) => r.firstEmpty).length} / ${rs.filter((r) => r.status !== 200).length} / ${rs.filter((r) => ok(r) && promise(r.summary)).length}`;
};
for (const s of [...new Set(v1.runs.map((r) => r.scenario))]) console.log(`| ${s} | ${per(v1.runs, s)} |${v2 ? ` ${per(v2.runs, s)} |` : ""}`);

// 実例: 中身のない答えの文字列・これからします・s17 の検索の語
for (const v of [v1, v2].filter(Boolean)) {
  const name = v.runs[0].version;
  const texts = {};
  for (const r of v.runs) for (const t of r.emptyTexts ?? []) texts[JSON.stringify(t)] = (texts[JSON.stringify(t)] ?? 0) + 1;
  console.log(`\n${name}: 中身のない答えの文字列（呼び直しを含む）: ${Object.entries(texts).map(([t, n]) => `${t}×${n}`).join("、") || "なし"}`);
  for (const r of v.runs.filter((r) => ok(r) && promise(r.summary))) console.log(`${name}: これからします ${r.scenario}#${r.run}: ${r.summary.slice(-60)}`);
  if (v.hasLog) console.log(`${name}: s17 の検索の語: ${v.runs.filter((r) => r.scenario === "s17").map((r) => `#${r.run}[${r.queries.join(",")}]`).join(" ")}`);
}
