// ステップ5: 隠れたタブ。Chromium を CDP なしで起動し、同じプロフィールで2つ目の URL を渡して新しいタブを前に出す。
// ページは毎秒 sendBeacon で draw の回数と visibilityState を送ってくる
import { chromium } from 'playwright';
import { execSync, spawn } from 'node:child_process';
import { createServer } from 'node:http';
import { mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const cpu = () =>
  execSync('ps -axo time=,command= | grep ms-playwright | grep -v grep', { encoding: 'utf8' })
    .trim().split('\n')
    .map((l) => l.trim().split(/\s+/)[0].split(':').map(Number))
    .reduce((s, t) => s + t.reduce((a, b) => a * 60 + b), 0);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

let last;
createServer((req, res) => {
  let body = '';
  req.on('data', (c) => (body += c));
  req.on('end', () => { last = JSON.parse(body); res.end(); });
}).listen(8049);

const profile = mkdtempSync(join(tmpdir(), 'day48-'));
const open = (url) => spawn(chromium.executablePath(), [`--user-data-dir=${profile}`, '--no-first-run', url]);
const proc = open('http://localhost:8048/?report=http://localhost:8049/');
await sleep(4000);

async function measure(name) {
  const f0 = last.frames, c0 = cpu();
  await sleep(5000);
  const c1 = cpu();
  console.log(JSON.stringify({ name, cpuPct: Math.round(((c1 - c0) / 5) * 100), draws: last.frames - f0, vis: last.vis }));
}
await measure('visible');
open('about:blank'); // 動いている Chromium に渡され、同じウィンドウの新しいタブになる
await sleep(2000);
await measure('hidden');
proc.kill();
await sleep(500);
rmSync(profile, { recursive: true, force: true });
process.exit(0);
