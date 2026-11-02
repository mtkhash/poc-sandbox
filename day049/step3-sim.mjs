// ステップ3: 突風の玉（12px）を、道筋が必ず摘み手（24px）に重なる高さで 1,000 発撃ち、
// 3つの判定で何発を当たったと見るかと、1回の判定の時間を比べる。物理は固定の 1/60 秒
import { overlap, substep, sweep } from './collide.mjs';

const STEP = 1 / 60;
const player = { x: 400, y: 100, w: 24, h: 24 };
let seed = 49;
const rand = () => ((seed = (1664525 * seed + 1013904223) % 4294967296) / 4294967296);

function shoot(speed, method) {
  const dx = speed * STEP;
  // 出だしの位置を 1 回の移動の幅でずらし、摘み手との位相をばらつかせる
  const ball = { x: 0 - rand() * dx, y: player.y - 12 + 1 + rand() * (24 + 12 - 2), w: 12, h: 12 };
  while (ball.x < player.x + player.w + dx) {
    const hit =
      method === 'overlap' ? (ball.x += dx, overlap(ball, player))
      : method === 'substep' ? substep(ball, dx, 0, player)
      : sweep(ball, dx, 0, player) !== null;
    if (hit) return true;
    if (method !== 'overlap') ball.x += dx;
  }
  return false;
}

const rows = [];
for (const speed of [600, 1800, 2160, 3000, 6000, 12000]) {
  const row = { speed, move: speed * STEP, predicted: Math.min(1, 36 / (speed * STEP)).toFixed(2) };
  for (const m of ['overlap', 'substep', 'sweep']) {
    let hits = 0;
    for (let i = 0; i < 1000; i++) hits += shoot(speed, m);
    row[m] = hits / 1000;
  }
  rows.push(row);
}
console.table(rows);

// 1回の判定の時間（ns）。12,000px/s の 1 回の移動 200px で、外れる位置から
function bench(fn) {
  const N = 1e7;
  const a = { x: 0, y: 100, w: 12, h: 12 };
  let s = 0;
  for (let i = 0; i < 1e5; i++) s += fn(a) ? 1 : 0;
  const t0 = performance.now();
  for (let i = 0; i < N; i++) { a.x = (i % 100); s += fn(a) ? 1 : 0; }
  globalThis.sink = s;
  return +(((performance.now() - t0) * 1e6) / N).toFixed(1);
}
console.table({
  overlap: bench((a) => overlap(a, player)),
  substep: bench((a) => substep(a, 200, 0, { x: 1000, y: 100, w: 24, h: 24 })),
  sweep: bench((a) => sweep(a, 200, 0, player) !== null),
});
