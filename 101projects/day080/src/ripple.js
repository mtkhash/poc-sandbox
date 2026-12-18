// 茶の水面の揺らぎ（day80 ステップ2）。3段の value noise を、JS と GLSL で同じ式で書く
export const glsl = /* glsl */ `
precision highp float;
uniform vec2 u_res;
uniform float u_time;
float hash(vec2 p) { return fract(sin(dot(p, vec2(127.1, 311.7))) * 43758.5453); }
float noise(vec2 p) {
  vec2 i = floor(p), f = fract(p);
  vec2 u = f * f * (3.0 - 2.0 * f);
  return mix(mix(hash(i), hash(i + vec2(1, 0)), u.x), mix(hash(i + vec2(0, 1)), hash(i + vec2(1, 1)), u.x), u.y);
}
void main() {
  vec2 p = gl_FragCoord.xy / u_res.y * 3.0;
  float t = u_time * 0.15;
  float v = noise(p + t) * 0.5 + noise(p * 2.0 - t) * 0.3 + noise(p * 4.0 + vec2(t, -t)) * 0.2;
  gl_FragColor = vec4(mix(vec3(0.055, 0.102, 0.122), vec3(0.18, 0.33, 0.27), v), 1.0);
}`;

// 同じ式を JS で（1画素ずつ）
const fract = (x) => x - Math.floor(x);
const hash = (x, y) => fract(Math.sin(x * 127.1 + y * 311.7) * 43758.5453);
function noise(x, y) {
  const ix = Math.floor(x), iy = Math.floor(y), fx = x - ix, fy = y - iy;
  const ux = fx * fx * (3 - 2 * fx), uy = fy * fy * (3 - 2 * fy);
  const a = hash(ix, iy), b = hash(ix + 1, iy), c = hash(ix, iy + 1), d = hash(ix + 1, iy + 1);
  return (a + (b - a) * ux) + ((c + (d - c) * ux) - (a + (b - a) * ux)) * uy;
}
export function shadeCPU(data, w, h, time) {
  const t = time * 0.15;
  for (let y = 0; y < h; y++) {
    const fy = h - 1 - y + 0.5; // gl_FragCoord は下から数える
    for (let x = 0; x < w; x++) {
      const px = (x + 0.5) / h * 3, py = fy / h * 3;
      const v = noise(px + t, py + t) * 0.5 + noise(px * 2 - t, py * 2 - t) * 0.3 + noise(px * 4 + t, py * 4 - t) * 0.2;
      const i = (y * w + x) * 4;
      data[i] = (0.055 + (0.18 - 0.055) * v) * 255;
      data[i + 1] = (0.102 + (0.33 - 0.102) * v) * 255;
      data[i + 2] = (0.122 + (0.27 - 0.122) * v) * 255;
      data[i + 3] = 255;
    }
  }
}

// 段の数を変えられる版（day80 ステップ3）。1段ごとに倍の細かさ・半分の強さで重ねる
export const glslOct = (oct) => glsl.replace(
  /float v = .*;/,
  `float v = 0.0, a = 0.5, s = 0.0;
  for (int i = 0; i < ${oct}; i++) { v += noise(p + t * float(i % 3 - 1)) * a; s += a; p *= 2.0; a *= 0.5; }
  v /= s;`,
);
