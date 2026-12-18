// ステップ2: random() と noise() の線を並べ、隣との差・散らばり・速さを測る
function setup() {
  createCanvas(1200, 600);
  randomSeed(48);
  noiseSeed(48);
  background(14, 26, 31);
  noFill();
  strokeWeight(1.5);

  const r = [], n = [];
  for (let x = 0; x < width; x++) {
    r.push(random());
    n.push(noise(x * 0.01));
  }
  plot(r, 0, color(230, 140, 120));
  plot(n, height / 2, color(160, 220, 190));
  fill(242);
  noStroke();
  text('random()', 10, 20);
  text('noise(x * 0.01)', 10, height / 2 + 20);

  // 散らばりは 100万回分で見る（線の 1200 点では少ない）
  const many = [];
  for (let i = 0; i < 1e6; i++) many.push(noise(i * 0.01));
  window.result = {
    neighborDiff: { random: meanDiff(r), noise: meanDiff(n) },
    noise: summary(many),
    random: summary(Array.from({ length: 1e6 }, () => random())),
    nsPerCall: {
      mathRandom: bench(() => Math.random()),
      random: bench(() => random()),
      noise: bench((i) => noise(i * 0.01)),
    },
  };
}

function plot(vals, top, c) {
  stroke(c);
  noFill();
  beginShape();
  vals.forEach((v, x) => vertex(x, top + 20 + v * (height / 2 - 40)));
  endShape();
}

function meanDiff(a) {
  let s = 0;
  for (let i = 1; i < a.length; i++) s += Math.abs(a[i] - a[i - 1]);
  return +(s / (a.length - 1)).toFixed(4);
}

function summary(a) {
  const s = Float64Array.from(a).sort();
  const q = (p) => +s[Math.floor(p * (s.length - 1))].toFixed(3);
  const inMid = a.filter((v) => v >= 0.3 && v <= 0.7).length / a.length;
  return { min: q(0), p5: q(0.05), p50: q(0.5), p95: q(0.95), max: q(1), in03to07: +inMid.toFixed(3) };
}

function bench(fn) {
  const N = 5e6;
  let sink = 0;
  for (let i = 0; i < 1e5; i++) sink += fn(i); // 温める（JIT）
  const t0 = performance.now();
  for (let i = 0; i < N; i++) sink += fn(i);
  window.sink = sink;
  return +(((performance.now() - t0) * 1e6) / N).toFixed(1);
}
