// 同じ茶碗を R3F で書く版（day80 ステップ1）
import { createRoot } from 'react-dom/client';
import { Canvas, useFrame } from '@react-three/fiber';
import { useMemo, useRef } from 'react';
import { Vector2 } from 'three';
import { profile, color, mark } from './cup.js';

mark('scriptStart');

function Cup() {
  const ref = useRef();
  const points = useMemo(() => profile.map(([x, y]) => new Vector2(x, y)), []);
  useFrame(() => {
    ref.current.rotation.y += 0.01;
  });
  return (
    <mesh ref={ref} position-y={-0.9}>
      <latheGeometry args={[points, 96]} />
      <meshStandardMaterial color={color} roughness={0.45} metalness={0.05} />
    </mesh>
  );
}

// 描いた後に呼ばれる（優先度 1 の useFrame は自分で描く係になるので、描画の後に印を付けるだけにする）
function FirstFrame() {
  useFrame(() => mark('firstFrame'), -1);
  return null;
}

createRoot(document.getElementById('stage')).render(
  <Canvas dpr={devicePixelRatio} gl={{ antialias: true, alpha: true }} camera={{ fov: 35, position: [0, 1.6, 6] }}
    onCreated={({ camera }) => camera.lookAt(0, -0.3, 0)}>
    <ambientLight intensity={0.6} />
    <directionalLight color="#fff4e0" intensity={2.2} position={[3, 4, 5]} />
    <Cup />
    <FirstFrame />
  </Canvas>,
);
