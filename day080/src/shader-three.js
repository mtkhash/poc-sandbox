// Three.js の ShaderMaterial に同じ GLSL を載せる版（day80 ステップ2）
import { WebGLRenderer, Scene, OrthographicCamera, PlaneGeometry, ShaderMaterial, Mesh, Vector2 } from 'three';
import { glsl } from './ripple.js';
import { mark } from './cup.js';

const stage = document.getElementById('stage');
const scale = Number(new URLSearchParams(location.search).get('scale') ?? 1);
const renderer = new WebGLRenderer();
renderer.setPixelRatio(devicePixelRatio * scale);
renderer.setSize(stage.clientWidth, stage.clientHeight, false);
stage.appendChild(renderer.domElement);
const size = renderer.getDrawingBufferSize(new Vector2());
const material = new ShaderMaterial({
  uniforms: { u_res: { value: size }, u_time: { value: 0 } },
  vertexShader: 'void main(){gl_Position=vec4(position.xy,0,1);}',
  // three が precision を付けるので、自前の行は外す
  fragmentShader: glsl.replace('precision highp float;', ''),
});
const scene = new Scene();
scene.add(new Mesh(new PlaneGeometry(2, 2), material));
const camera = new OrthographicCamera();

window.__work = [];
renderer.setAnimationLoop((now) => {
  const t0 = performance.now();
  material.uniforms.u_time.value = now / 1000;
  renderer.render(scene, camera);
  window.__work.push(performance.now() - t0);
  mark('firstFrame');
});
