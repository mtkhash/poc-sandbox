// Lenis を入れる版（day80 ステップ5）。入力を JS で受け、毎フレーム 1 割ずつ目標へ近づけて scrollTo する
import Lenis from 'lenis';
import 'lenis/dist/lenis.css';

window.__scrolls = [];
addEventListener('scroll', () => window.__scrolls.push([Date.now(), scrollY]), { passive: true });
if (new URLSearchParams(location.search).get('lenis') === '1') {
  window.__lenis = new Lenis({ autoRaf: true }); // 既定の lerp 0.1
}
