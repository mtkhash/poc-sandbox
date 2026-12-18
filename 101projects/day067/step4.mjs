// day67 ステップ4: サーキットブレーカー。偽の Claude を自分で起こし、
//   1. 529 の間に 20 件を投稿（1 件の時間・偽が受けた回数）
//   2. そのまま 35 秒待つ（判定し直す係が、偽を何回呼ぶか・試した回数がどう増えるか）
//   3. 偽を「すぐ ok」に替え、2 秒ごとに 1 件を 40 秒投稿（いつから判定されるか）
// api は先に、偽（host.docker.internal:8199）に向けて起動しておく。ブレーカーなしは AI_BREAKER_FAILURES=0
// node day067/step4.mjs <名札>   … out/step4-<名札>.json に生の値。前の実験の unchecked は、api を起こす前に ok にしておく
import { execFileSync, spawn } from "node:child_process";
import { mkdirSync, writeFileSync } from "node:fs";

const GO = "http://127.0.0.1:8101";
const SNS = new URL("../products/sns/", import.meta.url).pathname;
const FAKE = new URL("../day028/fake-claude.mjs", import.meta.url).pathname;
const json = { "content-type": "application/json" };
const sql = (q) => execFileSync("docker", ["compose", "exec", "-T", "db", "psql", "-U", "app", "-d", "sns", "-At", "-F", "\t", "-c", q], { cwd: SNS, encoding: "utf8" }).trim();
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const label = process.argv[2] ?? "run";
const t0 = Date.now();
const at = () => Math.round((Date.now() - t0) / 100) / 10;

// 偽の Claude。受けた呼び出しの時刻を残す
const hits = [];
let fake;
async function startFake(env) {
  fake = spawn("node", [FAKE], { env: { ...process.env, ...env }, stdio: ["ignore", "pipe", "inherit"] });
  fake.stdout.on("data", (b) => {
    for (const l of b.toString().split("\n")) if (l.startsWith("#")) hits.push({ at: at(), mode: env.MODE });
  });
  await sleep(500);
}
async function stopFake() {
  fake.kill();
  await new Promise((r) => fake.on("exit", r));
}

const token = (await (await fetch(`${GO}/tokens`, { method: "POST", headers: json, body: JSON.stringify({ name: "bob", password: "password-day67-bob" }) })).json()).accessToken;
async function post(body) {
  const s = performance.now();
  const r = await fetch(`${GO}/posts`, { method: "POST", headers: { ...json, authorization: `Bearer ${token}` }, body: JSON.stringify({ body }) });
  const j = await r.json();
  const ms = Math.round(performance.now() - s); // 判定を DB に聞く前に測る（docker exec の psql は 1 回 約 0.14 秒）
  const verdict = sql(`SELECT verdict FROM moderations WHERE post_id = '${j.id}'`);
  return { at: at(), status: r.status, ms, id: j.id, verdict };
}

// 前の実験の残りの unchecked は、api を起こす前に ok にしておく（係は起動の直後に 1 周し、残りを呼んでブレーカーを開けてしまう）
if (sql(`SELECT count(*) FROM moderations WHERE verdict = 'unchecked'`) !== "0") throw new Error("unchecked が残っています。ok にしてから api を起こし直す");
await startFake({ MODE: "status", STATUS: "529" });
const outage = [];
for (let i = 1; i <= 20; i++) outage.push(await post(`落ちている間の投稿 ${label} ${i}`));
const afterPosts = hits.length;
await sleep(35_000);
const ids = `'{${outage.map((p) => p.id).join(",")}}'`;
const attempts = sql(`SELECT attempts, count(*) FROM moderations WHERE post_id = ANY(${ids}) GROUP BY 1 ORDER BY 1`).replace(/\n/g, " / ");
const afterWait = hits.length;
await stopFake();
await startFake({ MODE: "ok" });
const recovered = at();
const recovery = [];
while (at() - recovered < 40) {
  recovery.push(await post(`戻った後の投稿 ${label}`));
  await sleep(2000);
}
await stopFake();

const ms = outage.map((p) => p.ms).sort((a, b) => a - b);
const firstOk = recovery.find((p) => p.verdict === "ok");
const out = { outage, recovery, hits, attempts, recovered };
mkdirSync(new URL("./out/", import.meta.url), { recursive: true });
writeFileSync(new URL(`./out/step4-${label}.json`, import.meta.url), JSON.stringify(out, null, 1));
console.log(`| ${label} | 値 |`);
console.log(`| 20 件の投稿の時間（ms） | ${outage.map((p) => p.ms).join(",")} |`);
console.log(`| 中央値・合計 | ${ms[10]}ms・${ms.reduce((a, b) => a + b)}ms |`);
console.log(`| 偽が受けた回数: 投稿の間・その後 35 秒（係）・戻った後 | ${afterPosts}・${afterWait - afterPosts}・${hits.length - afterWait} |`);
console.log(`| 35 秒後の試した回数（回数 件数） | ${attempts} |`);
console.log(`| 戻った後の投稿（戻してからの秒: verdict） | ${recovery.map((p) => `${(p.at - recovered).toFixed(1)}:${p.verdict}`).join(" ")} |`);
console.log(`| 戻ってから最初に判定された投稿 | ${firstOk ? (firstOk.at - recovered).toFixed(1) + " 秒" : "なし"} |`);
console.log("偽が受けた時刻:", hits.map((h) => h.at).join(" "));
