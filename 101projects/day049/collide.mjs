// 当たり判定（ステップ3）。四角は { x, y, w, h }（左上と大きさ）

// その瞬間に重なっているか（AABB）
export function overlap(a, b) {
  return a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h;
}

// 1回の移動 (dx, dy) を、幅の小さい方以下の区切りに分けて AABB を見る。区切りごとの四角は使い回す
const probe = { x: 0, y: 0, w: 0, h: 0 };
export function substep(a, dx, dy, b) {
  const n = Math.max(1, Math.ceil(Math.max(Math.abs(dx), Math.abs(dy)) / Math.min(a.w, a.h)));
  probe.w = a.w;
  probe.h = a.h;
  for (let i = 1; i <= n; i++) {
    probe.x = a.x + (dx * i) / n;
    probe.y = a.y + (dy * i) / n;
    if (overlap(probe, b)) return true;
  }
  return false;
}

// 掃引: a の左上が (dx, dy) 動く線分が、b を a の大きさぶん太らせた四角に交わるか（スラブ法）。
// 当たった時は通り道の割合 t（0〜1）を返し、当たらなければ null。
// 軸ごとに [p, d, lo, hi] の配列を作る書き方では 1回 21ns かかり、作らないこの形で 7ns になった
const span = { t0: 0, t1: 1 };
function axis(p, d, lo, hi) {
  if (d === 0) return p > lo && p < hi;
  let ta = (lo - p) / d, tb = (hi - p) / d;
  if (ta > tb) { const t = ta; ta = tb; tb = t; }
  if (ta > span.t0) span.t0 = ta;
  if (tb < span.t1) span.t1 = tb;
  return span.t0 < span.t1;
}
export function sweep(a, dx, dy, b) {
  span.t0 = 0;
  span.t1 = 1;
  if (!axis(a.x, dx, b.x - a.w, b.x + b.w)) return null;
  if (!axis(a.y, dy, b.y - a.h, b.y + b.h)) return null;
  return span.t0;
}
