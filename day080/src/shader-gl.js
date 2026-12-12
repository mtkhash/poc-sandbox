// 素の WebGL の版: 全画面の三角形1枚に、フラグメントシェーダーで色を付ける（day80 ステップ2）
import { glsl } from './ripple.js';
import { mark } from './cup.js';

const stage = document.getElementById('stage');
const canvas = document.createElement('canvas');
stage.appendChild(canvas);
const scale = Number(new URLSearchParams(location.search).get('scale') ?? 1);
canvas.width = Math.round(stage.clientWidth * devicePixelRatio * scale);
canvas.height = Math.round(stage.clientHeight * devicePixelRatio * scale);
const gl = canvas.getContext('webgl2');

function compile(type, src) {
  const s = gl.createShader(type);
  gl.shaderSource(s, src);
  gl.compileShader(s);
  if (!gl.getShaderParameter(s, gl.COMPILE_STATUS)) throw new Error(gl.getShaderInfoLog(s));
  return s;
}
const prog = gl.createProgram();
// 頂点シェーダー: 画面を覆う大きな三角形1枚（頂点は gl_VertexID から作るので、頂点のバッファは要らない）
gl.attachShader(prog, compile(gl.VERTEX_SHADER, 'void main(){vec2 p=vec2((gl_VertexID<<1)&2,gl_VertexID&2);gl_Position=vec4(p*2.0-1.0,0,1);}'.replace('void', '#version 300 es\nvoid')));
gl.attachShader(prog, compile(gl.FRAGMENT_SHADER, '#version 300 es\n' + glsl.replace('precision highp float;', 'precision highp float;\nout vec4 fragColor;').replace('gl_FragColor', 'fragColor')));
gl.linkProgram(prog);
gl.useProgram(prog);
const uRes = gl.getUniformLocation(prog, 'u_res');
const uTime = gl.getUniformLocation(prog, 'u_time');
gl.viewport(0, 0, canvas.width, canvas.height);

window.__work = [];
function frame(now) {
  const t0 = performance.now();
  gl.uniform2f(uRes, canvas.width, canvas.height);
  gl.uniform1f(uTime, now / 1000);
  gl.drawArrays(gl.TRIANGLES, 0, 3);
  window.__work.push(performance.now() - t0);
  mark('firstFrame');
  requestAnimationFrame(frame);
}
requestAnimationFrame(frame);
