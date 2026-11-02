// ステップ5: 記録した入力を Node の中で再生し、ブラウザで遊んだ結果と一致するかを見る。
// steps: 何回目の update で取り出したかで再生する。描画の速さに関係しない
// times: 押した時刻で再生する。60Hz・144Hz の画面を ±1ms の揺れ付きで作り、フレームの時刻までに届いた入力を次の update に渡す
import { readFileSync } from 'node:fs';
import { createGame, update, summary, STEP } from './game.mjs';

const file = process.argv[2] ?? 'rec-1.json';
const { rec, final } = JSON.parse(readFileSync(file, 'utf8'));
// 押した時刻を、ループが時間を溜め始めたフレームからの ms にする
for (const e of rec.times) e.t -= rec.origin;
const same = (a) => JSON.stringify(a) === JSON.stringify(final);

function byStep() {
  const g = createGame(rec.seed);
  let i = 0;
  while (!g.over && g.step < 1e5) {
    const events = [];
    while (i < rec.steps.length && rec.steps[i].step === g.step) events.push(rec.steps[i++]);
    update(g, events);
  }
  return summary(g);
}

function byTime(hz, jitterSeed) {
  let s = jitterSeed;
  const rand = () => ((s = (1664525 * s + 1013904223) % 4294967296) / 4294967296);
  const g = createGame(rec.seed);
  let now = 0, acc = 0, i = 0;
  const queue = [];
  while (!g.over && g.step < 1e5) {
    const dt = 1000 / hz + (rand() * 2 - 1);
    now += dt;
    while (i < rec.times.length && rec.times[i].t <= now) queue.push(rec.times[i++]);
    acc += dt / 1000;
    while (acc >= STEP) { update(g, queue.splice(0)); acc -= STEP; }
  }
  return summary(g);
}

console.log('ブラウザ        ', JSON.stringify(final));
const s = byStep();
console.log('update の番号で ', JSON.stringify(s), same(s) ? '一致' : '不一致');
for (const hz of [60, 144]) {
  let ok = 0;
  const diffs = new Set();
  for (let k = 1; k <= 20; k++) {
    const r = byTime(hz, k);
    if (same(r)) ok++;
    else diffs.add(`step ${r.step}・茶葉 ${r.score}`);
  }
  console.log(`時刻で ${hz}Hz     20回中 ${ok} 回一致`, diffs.size ? `／ずれた結果: ${[...diffs].slice(0, 5).join('、')}` : '');
}
