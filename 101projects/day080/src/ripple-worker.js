// Worker の中: メインスレッドを通らずに描く（day80 ステップ3）
import { setupGL } from './gl-setup.js';

onmessage = ({ data }) => {
  const draw = setupGL(data.canvas, data.oct);
  const frame = (now) => { draw(now / 1000); requestAnimationFrame(frame); };
  requestAnimationFrame(frame);
};
