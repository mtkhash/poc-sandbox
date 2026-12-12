// 茶碗の断面（半径, 高さ）。LatheGeometry でこれを Y 軸の周りに回して形にする（day80 ステップ1）
export const profile = [
  [0, -0.6], [0.45, -0.6], [0.48, -0.55], [0.42, -0.5], [0.7, -0.3], [1.0, 0.2], [1.1, 0.6],
  [1.05, 0.62], [0.95, 0.22], [0.66, -0.25], [0.4, -0.45], [0, -0.45],
];
export const color = '#6f9c7c';
// 1回目の描画の時刻と、毎フレームの記録（測るスクリプトが読む）
export function mark(name) {
  if (!window.__mark) window.__mark = {};
  if (!(name in window.__mark)) window.__mark[name] = performance.now();
}
