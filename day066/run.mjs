// day66 ステップ1: 各場面を閲覧者として POST /timeline/summary を RUNS 回ずつ呼び、out/<OUT>.jsonl に1行1回で残す。
// トークンは Go のログの "summary done"（呼び出しごとの合計）から取る。ログと対応させるため、1本ずつ順に呼ぶ。
// PREFIX（既定 e1）・RUNS（既定 5）・ONLY（s01,s02）・OUT（既定 step1-runs）
import { readFileSync, appendFileSync, writeFileSync } from "node:fs";
import { execFileSync } from "node:child_process";

const B = process.env.API ?? "http://127.0.0.1:8101";
const P = process.env.PREFIX ?? "e1";
const RUNS = Number(process.env.RUNS ?? 5);
const ONLY = process.env.ONLY?.split(",");
const here = new URL(".", import.meta.url).pathname;
const outFile = `${here}out/${process.env.OUT ?? "step1-runs"}.jsonl`;
const scenarios = JSON.parse(readFileSync(`${here}scenarios.json`, "utf8")).filter((s) => !ONLY || ONLY.includes(s.id));
const seed = Object.fromEntries(JSON.parse(readFileSync(`${here}out/seed-${P}.json`, "utf8")).map((s) => [s.id, s]));
const json = { "content-type": "application/json" };
if (!process.env.APPEND) writeFileSync(outFile, "");

async function token(s) {
  const r = await fetch(`${B}/tokens`, { method: "POST", headers: json, body: JSON.stringify({ name: s.viewer, password: s.password }) });
  return (await r.json()).accessToken;
}
// 呼んだ間に出た Go のログの summary done / claude の行
function logsSince(since) {
  const out = execFileSync("docker", ["logs", "--since", since, "sns-api-1"], { encoding: "utf8", stdio: ["ignore", "pipe", "pipe"] });
  return out.split("\n").filter((l) => l.startsWith("{")).map((l) => JSON.parse(l)).filter((l) => l.msg === "summary done" || l.msg === "claude" || l.msg === "claude error");
}

for (const s of scenarios) {
  const t = await token(seed[s.id]);
  for (let run = 1; run <= RUNS; run++) {
    const since = new Date(Date.now() - 50).toISOString();
    const start = performance.now();
    const r = await fetch(`${B}/timeline/summary`, {
      method: "POST", headers: { ...json, authorization: `Bearer ${t}` }, body: JSON.stringify(s.question ? { question: s.question } : {}),
    });
    const ms = Math.round(performance.now() - start);
    const body = await r.json();
    await new Promise((res) => setTimeout(res, 300)); // ログが書き出されるのを待つ
    const logs = logsSince(since);
    const done = logs.find((l) => l.msg === "summary done");
    const rec = {
      scenario: s.id, kind: s.kind, run, status: r.status, ms,
      summary: body.summary, postIds: body.postIds, detail: body.detail,
      turns: done?.turns, toolCalls: done?.tool_calls, inputTokens: done?.input_tokens, outputTokens: done?.output_tokens,
      modelPostIds: done?.post_ids, droppedIds: done?.dropped_ids,
      calls: logs.filter((l) => l.msg !== "summary done").map((l) => ({ op: l.op, ms: l.ms, in: l.input_tokens, out: l.output_tokens, stop: l.stop_reason, err: l.err })),
    };
    appendFileSync(outFile, JSON.stringify(rec) + "\n");
    console.log(s.id, run, r.status, ms, "ms", (body.summary ?? body.detail ?? "").slice(0, 60));
  }
}
