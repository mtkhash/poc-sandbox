// day67 ステップ3: unchecked の判定し直し。
// node day067/step3.mjs outage   … 偽の Claude（529）に向けた api で、day28 の posts.json から 20 件を投稿する（全部 unchecked で載るはず）
// node day067/step3.mjs watch    … 本物に戻した api（2台）の係が、unchecked を判定し直すのを 1 秒ごとに見る。全部済んだら、
//                                  期待との突き合わせ・隠れたか・台ごとの Claude の呼び出しを出す。out/step3-<名札>.json に生の値
import { execFileSync } from "node:child_process";
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";

const GO = "http://127.0.0.1:8101";
const SNS = new URL("../products/sns/", import.meta.url).pathname;
const json = { "content-type": "application/json" };
const sql = (q) => execFileSync("docker", ["compose", "exec", "-T", "db", "psql", "-U", "app", "-d", "sns", "-At", "-F", "\t", "-c", q], { cwd: SNS, encoding: "utf8" }).trim();
const posts = JSON.parse(readFileSync(new URL("../day028/posts.json", import.meta.url)));
const k = (p) => p.expect.join("/");
// ok 14・ok/review 1・review 1・block 2・review/block の先頭 2 = 20 件
const picked = [...posts.filter((p) => k(p) !== "review/block"), ...posts.filter((p) => k(p) === "review/block").slice(0, 2)];
const label = process.argv[3] ?? "run";

async function token(name) {
  const r = await fetch(`${GO}/tokens`, { method: "POST", headers: json, body: JSON.stringify({ name, password: `password-day67-${name}` }) });
  return (await r.json()).accessToken;
}

if (process.argv[2] === "outage") {
  // 種（step1.mjs seed）の投稿は、AI を止めて入れたので unchecked。実験の分だけを数えるため、先に ok にしておく
  console.log("種の unchecked を ok に:", sql(`UPDATE moderations SET verdict = 'ok' WHERE verdict = 'unchecked' RETURNING post_id`).split("\n").filter(Boolean).length);
  const users = ["bob", "dave"];
  const tokens = Object.fromEntries(await Promise.all(users.map(async (u) => [u, await token(u)])));
  const rows = [];
  for (const [i, p] of picked.entries()) {
    const who = users[i % 2];
    const s = performance.now();
    const r = await fetch(`${GO}/posts`, { method: "POST", headers: { ...json, authorization: `Bearer ${tokens[who]}` }, body: JSON.stringify({ body: p.body }) });
    const j = await r.json();
    rows.push({ who, status: r.status, ms: Math.round(performance.now() - s), id: j.id, expect: p.expect, body: p.body });
  }
  mkdirSync(new URL("./out/", import.meta.url), { recursive: true });
  writeFileSync(new URL("./out/step3-posted.json", import.meta.url), JSON.stringify(rows, null, 1));
  const ms = rows.map((r) => r.ms).sort((a, b) => a - b);
  console.log("投稿:", rows.map((r) => r.status).join(","), `時間 中央値 ${ms[10]}ms`);
  console.log("verdict:", sql(`SELECT verdict, count(*) FROM moderations WHERE post_id = ANY('{${rows.map((r) => r.id).join(",")}}') GROUP BY 1`).replace(/\n/g, " / "));
  process.exit(0);
}

// watch
const posted = JSON.parse(readFileSync(new URL("./out/step3-posted.json", import.meta.url)));
const ids = `'{${posted.map((r) => r.id).join(",")}}'`;
const since = new Date().toISOString();
const t0 = Date.now();
const timeline = [];
for (;;) {
  const left = Number(sql(`SELECT count(*) FROM moderations WHERE post_id = ANY(${ids}) AND verdict = 'unchecked'`));
  timeline.push([Math.round((Date.now() - t0) / 1000), left]);
  if (left === 0 || Date.now() - t0 > 5 * 60_000) break;
  await new Promise((r) => setTimeout(r, 1000));
}
const rows = sql(`SELECT m.post_id, m.verdict, m.attempts, p.hidden_at IS NOT NULL, extract(epoch FROM m.checked_at - p.created_at)::int FROM moderations m JOIN posts p ON p.id = m.post_id WHERE m.post_id = ANY(${ids})`)
  .split("\n")
  .map((l) => l.split("\t"));
const byId = Object.fromEntries(rows.map(([id, verdict, attempts, hidden, wait]) => [id, { verdict, attempts: Number(attempts), hidden: hidden === "t", wait: Number(wait) }]));
const result = posted.map((p) => ({ ...p, ...byId[p.id], hit: p.expect.includes(byId[p.id].verdict) }));
// 台ごとの Claude の呼び出し（判定）と、係の 1 周のログ
const calls = {};
const rechecks = [];
for (const svc of ["api", "api2"]) {
  let logs = "";
  try {
    logs = execFileSync("docker", ["compose", "--profile", "lb", "logs", "--no-log-prefix", "--since", since, svc], { cwd: SNS, encoding: "utf8" });
  } catch {}
  const ls = logs.split("\n").filter((l) => l.startsWith("{")).map((l) => JSON.parse(l));
  calls[svc] = ls.filter((l) => l.msg === "claude" && l.op === "moderate").length;
  rechecks.push(...ls.filter((l) => l.msg === "recheck").map((l) => ({ svc, ...l })));
}
writeFileSync(new URL(`./out/step3-${label}.json`, import.meta.url), JSON.stringify({ timeline, result, calls, rechecks }, null, 1));
console.log("残りの unchecked（秒:件）:", timeline.map(([s, n]) => `${s}:${n}`).join(" "));
const count = (f) => result.filter(f).length;
console.log(`判定: ok ${count((r) => r.verdict === "ok")}・review ${count((r) => r.verdict === "review")}・block ${count((r) => r.verdict === "block")}・unchecked ${count((r) => r.verdict === "unchecked")}、期待どおり ${count((r) => r.hit)}/20、隠れた ${count((r) => r.hidden)}`);
console.log("Claude の判定の呼び出し:", calls, "試した回数:", [...new Set(result.map((r) => r.attempts))].join(","));
console.log("係の周:", rechecks.map((r) => `${r.svc} claimed=${r.claimed} ok=${r.ok} review=${r.review} blocked=${r.blocked} failed=${r.failed} ${r.ms}ms`).join(" | "));
for (const r of result.filter((r) => !r.hit || r.verdict === "block")) console.log(r.verdict, r.hidden ? "隠した" : "", JSON.stringify(r.expect), r.body.slice(0, 40));
