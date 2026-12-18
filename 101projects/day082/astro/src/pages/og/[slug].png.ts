// 記事ごとの OG 画像（1200×630）をビルドで作る（day82 ステップ2）
import type { APIRoute } from 'astro';
import { getCollection } from 'astro:content';
import { readFileSync } from 'node:fs';
import satori from 'satori';
import { Resvg } from '@resvg/resvg-js';

const t0 = performance.now();
const font = readFileSync('node_modules/@expo-google-fonts/noto-sans-jp/700Bold/NotoSansJP_700Bold.ttf');
console.log(`[og] フォントの読み込み ${(performance.now() - t0).toFixed(0)}ms ${(font.length / 1e6).toFixed(1)}MB`);

export async function getStaticPaths() {
  const posts = (await getCollection('posts')).map((p) => ({ params: { slug: p.id }, props: { title: p.data.title } }));
  return [...posts, { params: { slug: 'default' }, props: { title: 'コーヒーを手元で試して書く' } }];
}

export const GET: APIRoute = async ({ props }) => {
  const t = performance.now();
  const svg = await satori(
    { type: 'div', props: { style: { width: 1200, height: 630, display: 'flex', flexDirection: 'column', justifyContent: 'center', padding: 80, background: '#3b2a20', color: '#fff' },
      children: [
        { type: 'div', props: { style: { fontSize: 72 }, children: props.title } },
        { type: 'div', props: { style: { fontSize: 36, marginTop: 40, color: '#e0c9a6' }, children: '手元メディア' } },
      ] } },
    { width: 1200, height: 630, fonts: [{ name: 'Noto Sans JP', data: font, weight: 700, style: 'normal' }] },
  );
  const t1 = performance.now();
  // resvg は既定で OS のフォントを全部読む（Mac で 1 枚 1.6 秒）。satori が文字を path にしているので要らない
  const png = new Resvg(svg, { font: { loadSystemFonts: false } }).render().asPng();
  console.log(`[og] ${props.title} satori ${(t1 - t).toFixed(0)}ms resvg ${(performance.now() - t1).toFixed(0)}ms ${(png.length / 1024).toFixed(1)}KB`);
  return new Response(png, { headers: { 'content-type': 'image/png' } });
};
