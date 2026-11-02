// NAGI の茶摘み（ステップ5）。世界を進めるだけの部分で、DOM を触らない。ブラウザと Node のリプレイで同じものを使う
import { overlap, sweep } from './collide.mjs';

export const W = 640, H = 360, STEP = 1 / 60;
const G = 1800, JUMP = 600, RUN = 200;
const BUFFER = 0.1, COYOTE = 0.1; // 入力のバッファとコヨーテタイム（秒。ステップ4）
const PLATFORMS = [
  { x: 0, y: 330, w: 640 }, // 地面
  { x: 70, y: 250, w: 150 },
  { x: 420, y: 250, w: 150 },
  { x: 245, y: 170, w: 150 },
];

// 種を固定した乱数（線形合同法）。同じ種なら同じ並び
function makeRand(seed) {
  let s = seed >>> 0;
  return () => ((s = (1664525 * s + 1013904223) % 4294967296) / 4294967296);
}

// 茶葉の横揺れに使う1次元の値ノイズ（day48 の noise と同じ考え方: 格子の乱数をなめらかにつなぐ）
function makeNoise(rand) {
  const lattice = Array.from({ length: 256 }, rand);
  return (x) => {
    const i = Math.floor(x), f = x - i, u = f * f * (3 - 2 * f);
    const a = lattice[i & 255], b = lattice[(i + 1) & 255];
    return a + (b - a) * u;
  };
}

export function createGame(seed = 49) {
  const rand = makeRand(seed);
  return {
    rand, noise: makeNoise(rand), step: 0, over: false, score: 0,
    held: { left: false, right: false },
    p: { x: 310, y: 306, w: 20, h: 24, vy: 0, px: 310, py: 306, onGround: true, lastGround: 0, jumpPressed: -Infinity, jumped: false },
    gusts: [], leaves: [], nextGust: 1.5, nextLeaf: 0.5,
  };
}

// 1回の update（1/60 秒）。events はこの update までに届いた入力 { code, down } の列
export function update(g, events) {
  if (g.over) return;
  const t = g.step * STEP;
  for (const e of events) {
    if (e.code === 'ArrowLeft') g.held.left = e.down;
    if (e.code === 'ArrowRight') g.held.right = e.down;
    if (e.code === 'Space' && e.down) g.p.jumpPressed = t;
  }
  const p = g.p;
  p.px = p.x;
  p.py = p.y;

  // 跳ぶ: 押してから BUFFER 以内で、地面にいるか離れてから COYOTE 以内なら
  const canJump = !p.jumped && (p.onGround || t - p.lastGround <= COYOTE);
  if (t - p.jumpPressed <= BUFFER && canJump) {
    p.vy = -JUMP;
    p.jumped = true;
    p.onGround = false;
    p.jumpPressed = -Infinity;
  }

  p.x = Math.min(W - p.w, Math.max(0, p.x + ((g.held.right ? 1 : 0) - (g.held.left ? 1 : 0)) * RUN * STEP));
  const prevFoot = p.y + p.h;
  p.vy += G * STEP;
  p.y += p.vy * STEP;
  // 足場は1次元の掃引（ステップ3）。下から上へはすり抜ける
  const wasOnGround = p.onGround;
  p.onGround = false;
  for (const pl of PLATFORMS) {
    const foot = p.y + p.h;
    if (p.vy >= 0 && prevFoot <= pl.y && foot >= pl.y && p.x + p.w > pl.x && p.x < pl.x + pl.w) {
      p.y = pl.y - p.h;
      p.vy = 0;
      p.onGround = true;
      p.jumped = false;
    }
  }
  if (p.onGround) p.lastGround = t;
  else if (wasOnGround && !p.jumped) p.lastGround = t - STEP; // 端から落ちた: ここからコヨーテタイムを数える

  // 突風の玉: 時間とともに間隔が縮み、速くなる。摘み手とは掃引で判定する
  g.nextGust -= STEP;
  if (g.nextGust <= 0) {
    const fromLeft = g.rand() < 0.5, speed = 250 + 12 * t;
    g.gusts.push({ x: fromLeft ? -12 : W, y: 100 + g.rand() * 220, w: 12, h: 12, vx: fromLeft ? speed : -speed, px: 0, py: 0 });
    g.nextGust = Math.max(0.45, 1.5 - t * 0.02);
  }
  for (const b of g.gusts) {
    b.px = b.x;
    b.py = b.y;
    const dx = b.vx * STEP - (p.x - p.px); // 摘み手から見た相対の動き
    if (sweep(b, dx, -(p.y - p.py), { x: p.px, y: p.py, w: p.w, h: p.h }) !== null) g.over = true;
    b.x += b.vx * STEP;
  }
  g.gusts = g.gusts.filter((b) => b.x > -20 && b.x < W + 20);

  // 茶葉: noise で横に揺れながら落ちる。取ると +1
  g.nextLeaf -= STEP;
  if (g.nextLeaf <= 0) {
    g.leaves.push({ bx: 20 + g.rand() * (W - 40), y: -10, w: 10, h: 10, seed: g.rand() * 100, x: 0, px: 0, py: 0 });
    g.nextLeaf = 0.9;
  }
  for (const l of g.leaves) {
    l.px = l.x;
    l.py = l.y;
    l.y += 55 * STEP;
    l.x = l.bx + (g.noise(l.seed + t * 0.8) - 0.5) * 120;
    if (l.y < 1) { l.px = l.x; }
    if (overlap(l, p)) { l.got = true; g.score++; }
  }
  g.leaves = g.leaves.filter((l) => !l.got && l.y < 330);

  g.step++;
}

// 結果の比較に使う要約
export function summary(g) {
  return { step: g.step, over: g.over, score: g.score, x: +g.p.x.toFixed(4), y: +g.p.y.toFixed(4), gusts: g.gusts.length, leaves: g.leaves.length };
}
