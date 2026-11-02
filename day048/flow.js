// ステップ4: フローフィールド。noise で決めた向きに点を流し、半透明の背景を重ねて尾を引かせる
const q = new URLSearchParams(location.search);
const N = Number(q.get('n') ?? 5000);
const FADE = Number(q.get('fade') ?? 20); // 毎フレーム重ねる背景の不透明度（0〜255）
const DENSITY = q.get('density'); // 1 にすると Retina でも 1 CSS ピクセル = 1 画素で塗る
const REDUCE = matchMedia('(prefers-reduced-motion: reduce)').matches;
const BG = [14, 26, 31];
const stats = { frames: 0, drawMs: 0, noiseMs: 0 };
window.stats = stats;
window.particlesOn = true; // false にすると点を描かず、薄める処理だけを続ける
let ps;

function setup() {
  createCanvas(windowWidth, windowHeight).parent('bg');
  if (DENSITY) pixelDensity(Number(DENSITY));
  window.setupAt = performance.now();
  noiseSeed(48);
  background(...BG);
  ps = Array.from({ length: N }, spawn);
  if (REDUCE) {
    // 動きを減らす設定の人には、200 フレーム分を先に描いた止まった1枚を見せる（ステップ5）
    for (let i = 0; i < 200; i++) draw();
    noLoop();
  }
}

function spawn() {
  return { x: random(width), y: random(height), life: random(100, 300) };
}

function draw() {
  const t0 = performance.now();
  background(...BG, FADE);
  if (window.particlesOn) {
    const t = frameCount * 0.002;
    let nMs = performance.now();
    for (const p of ps) {
      const a = noise(p.x * 0.003, p.y * 0.003, t) * TWO_PI * 2;
      p.x += Math.cos(a);
      p.y += Math.sin(a);
      if (--p.life < 0 || p.x < 0 || p.x > width || p.y < 0 || p.y > height) Object.assign(p, spawn());
    }
    stats.noiseMs += performance.now() - nMs;
    stroke(200, 220, 190, 60);
    strokeWeight(1.5);
    beginShape(POINTS);
    for (const p of ps) vertex(p.x, p.y);
    endShape();
  }
  stats.frames++;
  stats.drawMs += performance.now() - t0;
  if (frameCount % 30 === 0) {
    document.getElementById('hud').textContent =
      `${N} / ${frameRate().toFixed(0)} fps / draw ${(stats.drawMs / stats.frames).toFixed(2)} ms`;
  }
}

function windowResized() {
  resizeCanvas(windowWidth, windowHeight);
  background(...BG);
}

// 画面全体の画素と背景色との差（RGB の差の最大）を数える
window.residue = () => {
  const c = document.querySelector('canvas');
  const d = c.getContext('2d').getImageData(0, 0, c.width, c.height).data;
  const hist = {};
  let max = 0, dirty = 0;
  for (let i = 0; i < d.length; i += 4) {
    const diff = Math.max(Math.abs(d[i] - BG[0]), Math.abs(d[i + 1] - BG[1]), Math.abs(d[i + 2] - BG[2]));
    if (diff > 0) dirty++;
    if (diff > max) max = diff;
    hist[diff] = (hist[diff] ?? 0) + 1;
  }
  return { max, dirtyRatio: +(dirty / (d.length / 4)).toFixed(3), hist };
};

// ?report=URL の時は、毎秒 draw の回数と見えているかを送る（ステップ5。CDP でつながずに隠れたタブを測るため）
if (q.get('report')) {
  setInterval(() => navigator.sendBeacon(q.get('report'), JSON.stringify({ frames: stats.frames, vis: document.visibilityState })), 1000);
}
