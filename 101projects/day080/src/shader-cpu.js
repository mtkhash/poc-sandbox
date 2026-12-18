// CPU の版: Canvas 2D の ImageData に、JS で1画素ずつ書く（day80 ステップ2）
import { shadeCPU } from './ripple.js';
import { mark } from './cup.js';

const stage = document.getElementById('stage');
const canvas = document.createElement('canvas');
stage.appendChild(canvas);
const ctx = canvas.getContext('2d');
const scale = Number(new URLSearchParams(location.search).get('scale') ?? 1); // 1 未満で小さく描いて引き伸ばす（ステップ3）
canvas.width = Math.round(stage.clientWidth * devicePixelRatio * scale);
canvas.height = Math.round(stage.clientHeight * devicePixelRatio * scale);
const img = ctx.createImageData(canvas.width, canvas.height);
window.__work = [];
function frame(now) {
  const t0 = performance.now();
  shadeCPU(img.data, canvas.width, canvas.height, now / 1000);
  ctx.putImageData(img, 0, 0);
  window.__work.push(performance.now() - t0);
  mark('firstFrame');
  requestAnimationFrame(frame);
}
requestAnimationFrame(frame);
