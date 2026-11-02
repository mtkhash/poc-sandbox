// ステップ1: タブを 3 秒隠して戻した時の dt と、四角が足場から落ちるか。
// day48 と同じく CDP なしで起動し、ページから sendBeacon で報告させる。
// 隠すのは同じプロフィールで hide.html を開くこと、戻すのは hide.html が自分を閉じること
import { chromium } from 'playwright';
import { spawn } from 'node:child_process';
import { createServer } from 'node:http';
import { mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
let last;
const server = createServer((req, res) => {
  let body = '';
  req.on('data', (c) => (body += c));
  req.on('end', () => { last = JSON.parse(body); res.end(); });
}).listen(8050);

// Q を渡すと、その条件で上限なしの1回だけ（ステップ3: Q='?ledge=0&sweep=1'）
const runs = process.env.Q ? [{ clamp: null, extra: process.env.Q.slice(1) }] : [{ clamp: null, extra: 'ledge=16' }, { clamp: 100, extra: 'ledge=16' }];
for (const { clamp, extra } of runs) {
  const profile = mkdtempSync(join(tmpdir(), 'day49-'));
  const open = (url) => spawn(chromium.executablePath(), [`--user-data-dir=${profile}`, '--no-first-run', url]);
  const query = `?${extra}&report=http://localhost:8050/${clamp ? `&clamp=${clamp}` : ''}`;
  const proc = open(`http://localhost:8049/step1.html${query}`);
  await sleep(3000);
  const before = last;
  open('http://localhost:8049/hide.html?ms=3000');
  await sleep(1500);
  const hidden = last;
  await sleep(4000);
  console.log(JSON.stringify({ clamp, extra, before, hidden, after: last }));
  proc.kill();
  await sleep(500);
  rmSync(profile, { recursive: true, force: true });
}
server.close();
