// day66 ステップ5: 割合の差の検定（step5.mjs・step5-judged.mjs で使う）

// Wilson の 95% 区間
export function wilson(k, n, z = 1.96) {
  if (n === 0) return [NaN, NaN];
  const p = k / n, d = 1 + (z * z) / n;
  const c = (p + (z * z) / (2 * n)) / d, h = (z * Math.sqrt((p * (1 - p)) / n + (z * z) / (4 * n * n))) / d;
  return [Math.max(0, c - h), Math.min(1, c + h)];
}

// 2 つの割合の差（p2 − p1）の 95% 区間。Newcombe の方法（両方の Wilson 区間から組む）
export function diffCI(k1, n1, k2, n2) {
  const p1 = k1 / n1, p2 = k2 / n2;
  const [l1, u1] = wilson(k1, n1), [l2, u2] = wilson(k2, n2);
  const d = p2 - p1;
  return [d - Math.sqrt((p2 - l2) ** 2 + (u1 - p1) ** 2), d + Math.sqrt((u2 - p2) ** 2 + (p1 - l1) ** 2)];
}

const lfact = (() => {
  const t = [0];
  return (n) => {
    for (let i = t.length; i <= n; i++) t[i] = t[i - 1] + Math.log(i);
    return t[n];
  };
})();

// Fisher の正確検定（両側）。表は [[k1, n1-k1], [k2, n2-k2]]
export function fisher(k1, n1, k2, n2) {
  const K = k1 + k2, N = n1 + n2;
  const lp = (a) => lfact(K) + lfact(N - K) + lfact(n1) + lfact(n2) - lfact(N) - lfact(a) - lfact(K - a) - lfact(n1 - a) - lfact(n2 - K + a);
  const obs = lp(k1);
  let p = 0;
  for (let a = Math.max(0, K - n2); a <= Math.min(K, n1); a++) {
    const v = lp(a);
    if (v <= obs + 1e-9) p += Math.exp(v);
  }
  return Math.min(1, p);
}

// 符号検定（二項、両側、p = 0.5）
export function signTest(wins, losses) {
  const n = wins + losses, k = Math.min(wins, losses);
  let p = 0;
  for (let i = 0; i <= k; i++) p += Math.exp(lfact(n) - lfact(i) - lfact(n - i) - n * Math.LN2);
  return Math.min(1, 2 * p);
}

// 決まった種の乱数（ブートストラップを再現できるように）
export function rng(seed = 66) {
  let s = seed >>> 0;
  return () => {
    s = (s + 0x6d2b79f5) >>> 0;
    let t = s;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

// 場面単位のブートストラップ。groups は場面ごとの値、stat は選んだ場面の配列から値を出す。95% 区間を返す
export function bootstrap(groups, stat, B = 10000, seed = 66) {
  const r = rng(seed), n = groups.length, vals = [];
  for (let b = 0; b < B; b++) {
    const pick = Array.from({ length: n }, () => groups[Math.floor(r() * n)]);
    const v = stat(pick);
    if (Number.isFinite(v)) vals.push(v);
  }
  vals.sort((a, b) => a - b);
  return [vals[Math.floor(vals.length * 0.025)], vals[Math.floor(vals.length * 0.975)]];
}

export const pct = (x) => (Number.isFinite(x) ? `${(x * 100).toFixed(1)}%` : "-");
export const pp = (x) => (Number.isFinite(x) ? `${x >= 0 ? "+" : ""}${(x * 100).toFixed(1)}` : "-");
export const pv = (p) => (p < 0.001 ? "<0.001" : p.toFixed(3));
