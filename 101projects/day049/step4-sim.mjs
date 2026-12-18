// ステップ4: 入力のバッファとコヨーテタイム。人の押すずれを、狙った瞬間を中心に標準偏差 50ms の正規分布と仮定し、
// 固定の 1/60 秒の update の中で、押した入力が跳ぶことになるかを 1,000 回ずつ試す
const STEP = 1000 / 60;
const SIGMA = Number(process.env.SIGMA ?? 50);
let seed = 49;
const rand = () => ((seed = (1664525 * seed + 1013904223) % 4294967296) / 4294967296);
const gauss = () => Math.sqrt(-2 * Math.log(1 - rand())) * Math.cos(2 * Math.PI * rand());

// 地面にいる時間の区間 [onFrom, onTo)（ms）と、押した時刻 press から、跳べたかを update ごとに確かめる
function jumped({ onFrom, onTo, press, buffer, coyote }) {
  let pending = null; // 溜めた入力の時刻
  for (let t = -500; t < 500; t += STEP) {
    // この update までに届いた入力を取り出す
    if (pending === null && press <= t && press > t - STEP) pending = press;
    const onGround = t >= onFrom && t < onTo;
    const canJump = onGround || (t >= onTo && t < onTo + coyote); // 離れてから coyote ms はまだ跳べる
    if (pending !== null) {
      if (canJump) return true;
      if (t - pending > buffer) pending = null; // buffer ms を過ぎた入力は捨てる
    }
  }
  return false;
}

const rows = [];
for (const ms of [0, 50, 100, 150]) {
  let land = 0, edge = 0;
  for (let i = 0; i < 1000; i++) {
    // 着地の瞬間（t=0）を狙って跳ぶ。着地からは地面にいる
    land += jumped({ onFrom: 0, onTo: Infinity, press: gauss() * SIGMA, buffer: ms, coyote: 0 });
    // 足場の端（t=0 で離れる）を狙って跳ぶ。それまでは地面にいる
    edge += jumped({ onFrom: -Infinity, onTo: 0, press: gauss() * SIGMA, buffer: 0, coyote: ms });
  }
  rows.push({ ms, 'バッファ（着地を狙う）': land / 1000, 'コヨーテ（端を狙う）': edge / 1000 });
}
console.log(`σ = ${SIGMA}ms`);
console.table(rows);
