// ステップ2: 同じ物理を、可変の dt と固定の 1/60 秒（アキュムレーター）で動かして比べる。
// 画面の速さを変えるため、ブラウザではなく Node の中で dt を作る。dt には実測と同じ ±1ms の揺れを入れる
const G = 1800, JUMP = 600, STEP = 1 / 60;
const LEDGE_Y = 260, H = 24;

// 乱数は再現できるように自前（線形合同法）
let seed = 49;
const rand = () => ((seed = (1664525 * seed + 1013904223) % 4294967296) / 4294967296);

function makeWorld(thick) {
  return { y: LEDGE_Y - H, vy: -JUMP, fell: false, peak: Infinity, landings: 0, thick };
}
// step1.js の update と同じ
function update(w, dt) {
  w.vy += G * dt;
  w.y += w.vy * dt;
  const foot = w.y + H;
  if (w.vy > 0 && foot >= LEDGE_Y && foot <= LEDGE_Y + w.thick) {
    w.y = LEDGE_Y - H;
    w.vy = -JUMP;
    w.landings++;
  }
  w.peak = Math.min(w.peak, w.y);
  if (w.y > 360) w.fell = true;
}

// hz の画面で seconds 秒動かす。mode は 'variable' か 'fixed'。描いた位置の列も返す
function run(hz, mode, { seconds = 60, thick = 8, interp = false } = {}) {
  const w = makeWorld(thick);
  let acc = 0, prevY = w.y;
  const drawn = [];
  for (let t = 0; t < seconds && !w.fell; ) {
    const dt = 1 / hz + (rand() * 2 - 1) / 1000;
    t += dt;
    if (mode === 'variable') {
      update(w, dt);
      drawn.push(w.y);
    } else {
      acc += dt;
      while (acc >= STEP) { prevY = w.y; update(w, STEP); acc -= STEP; }
      drawn.push(interp ? prevY + (w.y - prevY) * (acc / STEP) : w.y);
    }
  }
  return { w, drawn };
}

const rows = [];
for (const hz of [30, 60, 120, 144, 240]) {
  const v = run(hz, 'variable'), f = run(hz, 'fixed');
  rows.push({
    hz,
    peakVariable: +(LEDGE_Y - H - v.w.peak).toFixed(2),
    peakFixed: +(LEDGE_Y - H - f.w.peak).toFixed(2),
    fell8Variable: v.w.fell ? `${v.w.landings}回目の着地で落ちた` : `落ちない（${v.w.landings}回着地）`,
    fell8Fixed: f.w.fell ? `${f.w.landings}回目の着地で落ちた` : `落ちない（${f.w.landings}回着地）`,
  });
}
console.table(rows);

// 描いた位置が前のフレームと同じだった割合（10 秒、厚み 16px で落ちない条件）
const same = (d) => d.slice(1).filter((y, i) => y === d[i]).length / (d.length - 1);
const judder = [60, 120, 144].map((hz) => ({
  hz,
  noInterp: +same(run(hz, 'fixed', { seconds: 10, thick: 16 }).drawn).toFixed(3),
  interp: +same(run(hz, 'fixed', { seconds: 10, thick: 16, interp: true }).drawn).toFixed(3),
}));
console.table(judder);
