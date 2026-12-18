// ステップ4: 短いタップを、「今押されているか」を毎フレーム見る形と、keydown を溜めて取り出す形で数える
const stats = { taps: [], byState: 0, byQueue: 0, frames: 0 };
window.stats = stats;
let down = false, wasDown = false, downAt = 0;
const queue = [];

addEventListener('keydown', (e) => {
  if (e.code !== 'Space' || e.repeat) return;
  down = true;
  downAt = e.timeStamp;
  queue.push(e.timeStamp);
});
addEventListener('keyup', (e) => {
  if (e.code !== 'Space') return;
  down = false;
  stats.taps.push(e.timeStamp - downAt);
});

function frame() {
  // 「今押されているか」を見る形: 前のフレームで離れていて、今押されていれば1回
  if (down && !wasDown) stats.byState++;
  wasDown = down;
  // 溜める形: 前のフレームから届いた keydown を全部取り出す
  stats.byQueue += queue.splice(0).length;
  stats.frames++;
  document.getElementById('hud').textContent = `タップ ${stats.taps.length} / 状態で数えた ${stats.byState} / 溜めて数えた ${stats.byQueue}`;
  requestAnimationFrame(frame);
}
requestAnimationFrame(frame);
