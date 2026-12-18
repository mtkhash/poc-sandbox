// ブラウザの部分（ステップ5）: 固定の 1/60 秒のループ、補間した描画、入力を溜めて update に渡す、入力の記録
import { createGame, update, summary, W, H, STEP } from './game.mjs';

const MAX_STEPS = 5; // 1フレームで回す update の上限。隠したタブから戻った時に大量に回さない
const ctx = document.getElementById('c').getContext('2d');
const hud = document.getElementById('hud');
let g, acc, last, queue, rec;
const perf = { updates: 0, updateMs: 0, frames: 0, frameMs: 0 };
window.perf = perf;

function start() {
  g = createGame(49);
  acc = 0;
  last = undefined;
  queue = [];
  // 入力を2通りに記録する: 何回目の update で取り出したか（steps）と、押した時刻（times。ms）。
  // 時刻の起点（origin）は、ループが時間を溜め始めるフレームの時刻にする
  rec = { seed: 49, steps: [], times: [], origin: null };
  window.game = g;
  window.rec = rec;
}

const KEYS = ['ArrowLeft', 'ArrowRight', 'Space'];
for (const type of ['keydown', 'keyup']) {
  addEventListener(type, (e) => {
    if (e.code === 'KeyR' && type === 'keydown') return start();
    if (!KEYS.includes(e.code) || e.repeat) return;
    e.preventDefault();
    const ev = { code: e.code, down: type === 'keydown' };
    queue.push(ev);
    rec.times.push({ t: e.timeStamp, ...ev });
  });
}

function frame(now) {
  const f0 = performance.now();
  if (last !== undefined) acc += (now - last) / 1000;
  else rec.origin = now;
  last = now;
  let n = 0;
  while (acc >= STEP && n < MAX_STEPS) {
    const events = queue.splice(0);
    for (const e of events) rec.steps.push({ step: g.step, ...e });
    const u0 = performance.now();
    update(g, events);
    perf.updateMs += performance.now() - u0;
    perf.updates++;
    acc -= STEP;
    n++;
  }
  if (n === MAX_STEPS) acc = 0; // 追いつけない分は捨てる
  render(acc / STEP);
  perf.frameMs += performance.now() - f0;
  perf.frames++;
  requestAnimationFrame(frame);
}

const lerp = (a, b, k) => a + (b - a) * k;
function render(k) {
  ctx.fillStyle = '#142329';
  ctx.fillRect(0, 0, W, H);
  ctx.fillStyle = '#5b7f6e';
  for (const [x, y, w] of [[0, 330, 640], [70, 250, 150], [420, 250, 150], [245, 170, 150]]) ctx.fillRect(x, y, w, 4);
  ctx.fillStyle = '#9fd18b';
  for (const l of g.leaves) ctx.fillRect(lerp(l.px, l.x, k), lerp(l.py, l.y, k), l.w, l.h);
  ctx.fillStyle = '#e0a878';
  for (const b of g.gusts) ctx.fillRect(lerp(b.px, b.x, k), lerp(b.py, b.y, k), b.w, b.h);
  const p = g.p;
  ctx.fillStyle = g.over ? '#e08a78' : '#f2efe6';
  ctx.fillRect(lerp(p.px, p.x, k), lerp(p.py, p.y, k), p.w, p.h);
  hud.textContent = g.over
    ? `おしまい。茶葉 ${g.score} 枚 / ${(g.step * STEP).toFixed(1)} 秒（R でもう一度）`
    : `茶葉 ${g.score} 枚 / ${(g.step * STEP).toFixed(1)} 秒　←→ 移動・スペース 跳ぶ`;
  window.final = g.over ? summary(g) : null;
}

start();
requestAnimationFrame(frame);
