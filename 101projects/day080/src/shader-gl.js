// 素の WebGL の版: 全画面の三角形1枚に、フラグメントシェーダーで色を付ける（day80 ステップ2）
// ?oct=24 で noise の段を増やす・?scale=0.5 で小さく描いて引き伸ばす（ステップ3）
import { setupGL } from './gl-setup.js';
import { mark } from './cup.js';

const q = new URLSearchParams(location.search);
const stage = document.getElementById('stage');
const canvas = document.createElement('canvas');
stage.appendChild(canvas);
const scale = Number(q.get('scale') ?? 1);
canvas.width = Math.round(stage.clientWidth * devicePixelRatio * scale);
canvas.height = Math.round(stage.clientHeight * devicePixelRatio * scale);
const draw = setupGL(canvas, Number(q.get('oct')) || 0);

window.__work = [];
function frame(now) {
  const t0 = performance.now();
  draw(now / 1000);
  window.__work.push(performance.now() - t0);
  mark('firstFrame');
  requestAnimationFrame(frame);
}
requestAnimationFrame(frame);
