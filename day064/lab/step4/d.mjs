// day64 ステップ4 D: db を落として戻した時、未ログインのプロフィール（/u/spof64a）がいつ見えるか。 node d.mjs <cold|warm> <回>
//   cold: 投稿して札を消した（作り置きが空の）状態で落とす。warm: 札を消した後に2回開いて作り置きを温めてから落とす
//   落ちている間 20 秒と、戻してから最大 360 秒、1秒ごとに edge から取る
import { execSync } from "node:child_process";
const WEB = "http://localhost:8100", API = "http://127.0.0.1:8101", PW = "spof-password-day64-river";
const [mode, rep] = process.argv.slice(2);
const sleep = (ms) => new Promise((ok) => setTimeout(ok, ms));
const sns = new URL("../../../products/sns/", import.meta.url).pathname;
const compose = (args) => execSync(`docker compose ${args}`, { cwd: sns, stdio: "pipe" });

async function look() {
  try {
    const html = await (await fetch(`${WEB}/u/spof64a`, { signal: AbortSignal.timeout(10000) })).text();
    if (html.includes("いま表示できません")) return "error";
    const m = html.match(/<b>(\d+)<\/b>(?:<!-- -->)?\s*投稿/);
    return m ? `ok(${m[1]})` : "other";
  } catch (e) {
    return `fail(${e.name})`;
  }
}

const tok = (await (await fetch(`${API}/tokens`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ name: "spof64a", password: PW }) })).json()).accessToken;
await fetch(`${API}/posts`, { method: "POST", headers: { Authorization: `Bearer ${tok}`, "Content-Type": "application/json" }, body: JSON.stringify({ body: `spof64 d ${mode} ${rep} ${Date.now()}` }) });
await sleep(1500); // 札の知らせと replica の追いつき
if (mode === "warm") {
  console.error("温め", await look(), await look());
}
compose("kill db");
const down = [];
for (let i = 0; i < 20; i++) {
  const s = Date.now();
  down.push(await look());
  await sleep(Math.max(0, 1000 - (Date.now() - s)));
}
compose("up -d --wait --no-build db");
const up = Date.now();
let firstOk = null;
const after = [];
while (Date.now() - up < 360000) {
  const s = Date.now();
  const r = await look();
  after.push(r);
  if (r.startsWith("ok")) { firstOk = (s - up) / 1000; break; }
  await sleep(Math.max(0, 1000 - (Date.now() - s)));
}
const count = (a) => a.reduce((m, x) => ((m[x.replace(/\(\d+\)/, "")] = (m[x.replace(/\(\d+\)/, "")] || 0) + 1), m), {});
console.log(JSON.stringify({ mode, rep, during_down: count(down), first_ok_after_up_s: firstOk, after_up: count(after) }));
