// Motion で四角を左右に動かし続ける（day80 ステップ5）
import { animate } from 'motion';

const mode = new URLSearchParams(location.search).get('mode') ?? 'x';
const box = document.getElementById('box');
const opts = { duration: 1, repeat: Infinity, repeatType: 'reverse', ease: 'easeInOut' };
if (mode === 'x') window.__anim = animate(box, { x: [0, 600] }, opts);
if (mode === 'transform') window.__anim = animate(box, { transform: ['translateX(0px)', 'translateX(600px)'] }, opts);
// x と rotate を別の長さで動かす: 1つの transform の WAAPI にまとめられない
if (mode === 'mixed') window.__anim = animate(box, { x: [0, 600], rotate: [0, 90] }, { ...opts, rotate: { ...opts, duration: 1.7 } });
