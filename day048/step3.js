// ステップ3: N 個の点を動かして描く。?n=10000&mode=circle|points
const q = new URLSearchParams(location.search);
const N = Number(q.get('n') ?? 1000);
const MODE = q.get('mode') ?? 'circle';
const stats = { frames: 0, drawMs: 0 };
window.stats = stats;
let ps;

function setup() {
  createCanvas(windowWidth, windowHeight).parent('bg');
  window.setupAt = performance.now();
  ps = Array.from({ length: N }, () => ({
    x: random(width), y: random(height), vx: random(-1, 1), vy: random(-1, 1),
  }));
}

function draw() {
  const t0 = performance.now();
  background(14, 26, 31);
  for (const p of ps) {
    p.x = (p.x + p.vx + width) % width;
    p.y = (p.y + p.vy + height) % height;
  }
  if (MODE === 'points') {
    // 全部の点を1本の形にまとめて、Canvas に1回で頼む
    stroke(200, 220, 190, 180);
    strokeWeight(3);
    beginShape(POINTS);
    for (const p of ps) vertex(p.x, p.y);
    endShape();
  } else {
    noStroke();
    fill(200, 220, 190, 180);
    for (const p of ps) circle(p.x, p.y, 3);
  }
  stats.frames++;
  stats.drawMs += performance.now() - t0;
  if (frameCount % 30 === 0) {
    document.getElementById('hud').textContent =
      `${N} ${MODE} / ${frameRate().toFixed(0)} fps / draw ${(stats.drawMs / stats.frames).toFixed(2)} ms`;
  }
}

function windowResized() {
  resizeCanvas(windowWidth, windowHeight);
}
