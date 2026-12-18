// Three.js を素で使う版（day80 ステップ1）。使う部品だけを名前で取り込む
import { Scene, PerspectiveCamera, WebGLRenderer, LatheGeometry, MeshStandardMaterial, Mesh, DirectionalLight, AmbientLight, Vector2 } from 'three';
import { profile, color, mark } from './cup.js';

mark('scriptStart');
const stage = document.getElementById('stage');
const renderer = new WebGLRenderer({ antialias: true, alpha: true });
renderer.setPixelRatio(devicePixelRatio);
stage.appendChild(renderer.domElement);

const scene = new Scene();
const camera = new PerspectiveCamera(35, 1, 0.1, 100);
camera.position.set(0, 1.6, 6);
camera.lookAt(0, -0.3, 0);

const cup = new Mesh(
  new LatheGeometry(profile.map(([x, y]) => new Vector2(x, y)), 96),
  new MeshStandardMaterial({ color, roughness: 0.45, metalness: 0.05 }),
);
cup.position.y = -0.9;
scene.add(cup, new AmbientLight('#ffffff', 0.6));
const sun = new DirectionalLight('#fff4e0', 2.2);
sun.position.set(3, 4, 5);
scene.add(sun);

function resize() {
  const { clientWidth: w, clientHeight: h } = stage;
  renderer.setSize(w, h, false);
  camera.aspect = w / h;
  camera.updateProjectionMatrix();
}
addEventListener('resize', resize);
resize();

renderer.setAnimationLoop(() => {
  cup.rotation.y += 0.01;
  renderer.render(scene, camera);
  mark('firstFrame');
});
