// OffscreenCanvas の版: canvas の描く権利を Worker に渡し、Worker の rAF で描く（day80 ステップ3）
const q = new URLSearchParams(location.search);
const stage = document.getElementById('stage');
const canvas = document.createElement('canvas');
stage.appendChild(canvas);
const scale = Number(q.get('scale') ?? 1);
canvas.width = Math.round(stage.clientWidth * devicePixelRatio * scale);
canvas.height = Math.round(stage.clientHeight * devicePixelRatio * scale);
const off = canvas.transferControlToOffscreen();
const worker = new Worker(new URL('./ripple-worker.js', import.meta.url), { type: 'module' });
worker.postMessage({ canvas: off, oct: Number(q.get('oct')) || 0 }, [off]);
