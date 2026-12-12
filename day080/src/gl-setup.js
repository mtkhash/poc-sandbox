// 全画面の三角形1枚に GLSL を描く準備（shader-gl と Worker の版で共通。day80 ステップ3）
import { glsl, glslOct } from './ripple.js';

export function setupGL(canvas, oct) {
  const gl = canvas.getContext('webgl2');
  const src = oct ? glslOct(oct) : glsl;
  const compile = (type, s) => {
    const sh = gl.createShader(type);
    gl.shaderSource(sh, s);
    gl.compileShader(sh);
    if (!gl.getShaderParameter(sh, gl.COMPILE_STATUS)) throw new Error(gl.getShaderInfoLog(sh));
    return sh;
  };
  const prog = gl.createProgram();
  // 頂点シェーダー: 画面を覆う大きな三角形1枚（頂点は gl_VertexID から作るので、頂点のバッファは要らない）
  gl.attachShader(prog, compile(gl.VERTEX_SHADER, '#version 300 es\nvoid main(){vec2 p=vec2((gl_VertexID<<1)&2,gl_VertexID&2);gl_Position=vec4(p*2.0-1.0,0,1);}'));
  gl.attachShader(prog, compile(gl.FRAGMENT_SHADER, '#version 300 es\n' + src.replace('precision highp float;', 'precision highp float;\nout vec4 fragColor;').replace('gl_FragColor', 'fragColor')));
  gl.linkProgram(prog);
  gl.useProgram(prog);
  const uRes = gl.getUniformLocation(prog, 'u_res');
  const uTime = gl.getUniformLocation(prog, 'u_time');
  gl.viewport(0, 0, canvas.width, canvas.height);
  return (seconds) => {
    gl.uniform2f(uRes, canvas.width, canvas.height);
    gl.uniform1f(uTime, seconds);
    gl.drawArrays(gl.TRIANGLES, 0, 3);
  };
}
