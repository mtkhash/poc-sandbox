// テスト用の写真（4000×3000 の JPEG・品質 0.9）を作って web/photo.jpg に置く。
// グラデーション・決まった乱数の円・軽いノイズで、実際の写真に近い大きさにする
import { chromium } from 'playwright';
import { writeFile } from 'node:fs/promises';
const browser = await chromium.launch();
const page = await browser.newPage();
const b64 = await page.evaluate(async () => {
  const c = new OffscreenCanvas(4000, 3000);
  const ctx = c.getContext('2d');
  const g = ctx.createLinearGradient(0, 0, 4000, 3000);
  g.addColorStop(0, '#2a4d69'); g.addColorStop(0.5, '#e8b77d'); g.addColorStop(1, '#4b8f5a');
  ctx.fillStyle = g;
  ctx.fillRect(0, 0, 4000, 3000);
  let s = 3;
  const rnd = () => { s ^= s << 13; s >>>= 0; s ^= s >>> 17; s ^= s << 5; s >>>= 0; return s / 4294967296; };
  for (let i = 0; i < 400; i++) {
    ctx.fillStyle = `hsla(${rnd() * 360}, 60%, 55%, 0.5)`;
    ctx.beginPath();
    ctx.arc(rnd() * 4000, rnd() * 3000, 20 + rnd() * 300, 0, Math.PI * 2);
    ctx.fill();
  }
  const img = ctx.getImageData(0, 0, 4000, 3000);
  for (let i = 0; i < img.data.length; i++) if (i % 4 !== 3) img.data[i] += (rnd() * 16 - 8) | 0;
  ctx.putImageData(img, 0, 0);
  const blob = await c.convertToBlob({ type: 'image/jpeg', quality: 0.9 });
  const bytes = new Uint8Array(await blob.arrayBuffer());
  let bin = '';
  for (let i = 0; i < bytes.length; i += 0x8000) bin += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  return btoa(bin);
});
await writeFile(new URL('photo.jpg', import.meta.url), Buffer.from(b64, 'base64'));
await browser.close();
