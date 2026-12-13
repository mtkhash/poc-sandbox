// day84 ステップ3: コマンドを動かしている間（前後 2 秒も）、トップページを 0.05 秒ごとに取り、状態を数える
// 使い方: node tools/step3-poll.mjs [URL] -- <コマンド...>
import { spawn } from 'node:child_process';
const sep = process.argv.indexOf('--');
const url = sep > 2 ? process.argv[2] : 'http://localhost:8086/';
const cmd = process.argv.slice(sep + 1);
const log = [];
let polling = true;
const t0 = Date.now();
(async () => {
  while (polling) {
    const at = Date.now() - t0;
    try {
      const res = await fetch(url, { redirect: 'manual' });
      const body = await res.text();
      log.push({ at, status: res.status, retry: res.headers.get('retry-after'), first: res.status === 503 ? body.replace(/<[^>]*>/g, ' ').replace(/\s+/g, ' ').trim().slice(0, 120) : '' });
    } catch (e) {
      log.push({ at, status: 'ERR ' + e.cause?.code });
    }
    await new Promise((r) => setTimeout(r, 50));
  }
})();
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
await sleep(2000);
const c0 = Date.now() - t0;
const code = await new Promise((resolve) => {
  const p = spawn(cmd[0], cmd.slice(1), { stdio: ['ignore', 'pipe', 'pipe'] });
  let out = '';
  p.stdout.on('data', (d) => (out += d));
  p.stderr.on('data', (d) => (out += d));
  p.on('exit', (code) => { console.log(out.trim().split('\n').slice(-3).join('\n')); resolve(code); });
});
const c1 = Date.now() - t0;
await sleep(2000);
polling = false;
await sleep(200);
const count = {};
for (const e of log) count[e.status] = (count[e.status] || 0) + 1;
const s503 = log.filter((e) => e.status === 503);
console.log(JSON.stringify({
  exit: code, command_ms: c1 - c0, command_window_ms: [c0, c1], requests: log.length, count,
  first503_ms: s503[0]?.at, last503_ms: s503.at(-1)?.at, span503_ms: s503.length ? s503.at(-1).at - s503[0].at : 0,
  retry_after: s503[0]?.retry, body503: s503[0]?.first,
}, null, 1));
