// 画面を1枚撮る: URL=... OUT=img/x.jpg node shot.mjs（day80）
import { chromium } from 'playwright';
const b = await chromium.launch({ headless: false });
const p = await b.newPage({ viewport: { width: 1280, height: 800 } });
await p.goto(process.env.URL, { waitUntil: 'load' });
await p.waitForTimeout(Number(process.env.WAIT ?? 1500));
await p.screenshot({ path: process.env.OUT, type: 'jpeg', quality: 70 });
await b.close();
