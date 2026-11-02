// ステップ1: 自前のループと可変の dt。四角が薄い足場の上で跳び続ける
// ?clamp=100 で dt の上限（ms）、?ledge=16 で足場の厚み（px）、?sweep=1 で足場の判定を掃引に（ステップ3）、?report=URL で毎秒の様子を sendBeacon で送る
const q = new URLSearchParams(location.search);
const CLAMP = Number(q.get('clamp') ?? Infinity) / 1000;
const G = 1800; // 重力（px/s²）
const JUMP = 600; // 跳ぶ瞬間の速度（px/s）。理想の高さは JUMP² / 2G = 100px
const ctx = document.getElementById('c').getContext('2d');
const ledge = { x: 200, y: 260, w: 240, h: Number(q.get('ledge') ?? 8) }; // 薄い足場
const p = { x: 300, y: 260 - 24, w: 24, h: 24, vy: 0 };

const stats = { frames: 0, dts: [], maxDt: 0, afterShow: null, fell: false, peak: Infinity };
window.stats = stats;
let showPending = false;
document.addEventListener('visibilitychange', () => { if (!document.hidden) showPending = true; });

const SWEEP = q.get('sweep') === '1';

function update(dt) {
  const prevFoot = p.y + p.h;
  p.vy += G * dt;
  p.y += p.vy * dt;
  // 素直な判定: 足の裏が足場の厚みの中にある時だけ、落ちている四角を足場に乗せる
  // 掃引（ステップ3）: 前の足の裏が上面より上で、今の足の裏が上面以下なら乗せる。厚みを見ない
  const foot = p.y + p.h;
  const crossed = SWEEP ? prevFoot <= ledge.y && foot >= ledge.y : foot >= ledge.y && foot <= ledge.y + ledge.h;
  if (p.vy > 0 && crossed && p.x + p.w > ledge.x && p.x < ledge.x + ledge.w) {
    p.y = ledge.y - p.h;
    p.vy = -JUMP; // 着地したらすぐ跳ぶ
  }
  stats.peak = Math.min(stats.peak, p.y);
  if (p.y > 360) stats.fell = true;
}

function render() {
  ctx.clearRect(0, 0, 640, 360);
  ctx.fillStyle = '#5b7f6e';
  ctx.fillRect(ledge.x, ledge.y, ledge.w, Math.max(ledge.h, 2));
  ctx.fillStyle = stats.fell ? '#e08a78' : '#c8dcbe';
  ctx.fillRect(p.x, p.y, p.w, p.h);
}

let last;
function frame(t) {
  if (last !== undefined) {
    const raw = (t - last) / 1000;
    if (showPending) { stats.afterShow = Math.round(raw * 1000); showPending = false; }
    stats.dts.push(raw * 1000);
    stats.maxDt = Math.max(stats.maxDt, raw * 1000);
    update(Math.min(raw, CLAMP));
  }
  last = t;
  render();
  stats.frames++;
  if (stats.frames % 30 === 0) {
    document.getElementById('hud').textContent = `dt ${(stats.dts.at(-1) ?? 0).toFixed(1)} ms / y ${p.y.toFixed(0)}${stats.fell ? ' / 落ちた' : ''}`;
  }
  requestAnimationFrame(frame);
}
requestAnimationFrame(frame);

if (q.get('report')) {
  setInterval(() => {
    navigator.sendBeacon(q.get('report'), JSON.stringify({
      frames: stats.frames, vis: document.visibilityState, maxDt: Math.round(stats.maxDt),
      afterShow: stats.afterShow, fell: stats.fell, y: Math.round(p.y),
    }));
  }, 500);
}
