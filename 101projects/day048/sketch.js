// ステップ1: 円を1つ動かし、fps と draw にかかった時間を出す
let x = 0;
const stats = { frames: 0, drawMs: 0 }; // Playwright から読む
window.stats = stats;

function setup() {
  createCanvas(windowWidth, windowHeight).parent('bg');
  window.setupAt = performance.now();
}

function draw() {
  const t0 = performance.now();
  background(14, 26, 31);
  noStroke();
  fill(200, 220, 190);
  circle(x, height * 0.7, 40);
  x = (x + 2) % width;
  stats.frames++;
  stats.drawMs += performance.now() - t0;
  if (frameCount % 30 === 0) {
    document.getElementById('hud').textContent =
      `${frameRate().toFixed(0)} fps / draw ${(stats.drawMs / stats.frames).toFixed(2)} ms / ${width}x${height} x${pixelDensity()}`;
  }
}

function windowResized() {
  resizeCanvas(windowWidth, windowHeight);
}
