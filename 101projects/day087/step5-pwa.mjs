// day87 ステップ5 (f): PWA の更新の届き方。v2 の SW が受け持つページを開いたまま、sw.js を v3 にして web を作り直し、
//   (1) 開いたまま何もしない 30 秒の間に、新しい SW が入るか
//   (2) 開き直した（navigate）時に、updatefound・controllerchange がいつ来るか、写しの箱がどう変わるか
// を記録する。終わったら sw.js を v2 に戻して web を作り直す
// 使い方: node step5-pwa.mjs >> step5.txt
import { execSync } from "node:child_process";
import fs from "node:fs";
import { fileURLToPath } from "node:url";
import { chromium } from "playwright";

const BASE = "http://localhost:8100";
const SNS = fileURLToPath(new URL("../products/sns", import.meta.url));
const SW = `${SNS}/web/public/sw.js`;
const log = (...a) => console.log(...a);
const rebuild = () => execSync("docker compose --profile web up -d --build web", { cwd: SNS, stdio: "ignore" });
const setVersion = (v) => fs.writeFileSync(SW, fs.readFileSync(SW, "utf8").replace(/const VERSION = "v\d+";/, `const VERSION = "${v}";`));
const waitUp = async () => {
  for (let i = 0; i < 120; i++) {
    try { if ((await fetch(`${BASE}/sw.js`)).ok) return; } catch {}
    await new Promise((r) => setTimeout(r, 500));
  }
  throw new Error("web が戻らない");
};

// ページの中で、SW の出来事の時刻を記録する（ページを開くたびに入れる）
const INIT = () => {
  window.__ev = [];
  const t0 = performance.timeOrigin;
  const rec = (name) => window.__ev.push({ name, at: Math.round(t0 + performance.now()) });
  navigator.serviceWorker?.addEventListener("controllerchange", () => rec("controllerchange"));
  navigator.serviceWorker?.getRegistration().then((reg) => {
    if (!reg) return;
    if (reg.installing) rec("installing（ページが開いた時に、もうあった）");
    reg.addEventListener("updatefound", () => {
      rec("updatefound");
      const w = reg.installing;
      w?.addEventListener("statechange", () => rec(`新しい SW: ${w.state}`));
    });
  });
};
const state = (page) => page.evaluate(async () => ({ caches: await caches.keys(), ev: window.__ev ?? [] }));

const browser = await chromium.launch();
const ctx = await browser.newContext();
await ctx.addInitScript(INIT);
const page = await ctx.newPage();
try {
  setVersion("v2");
  // v2 の SW が受け持つところから始める
  await page.goto(`${BASE}/login`);
  await page.evaluate(() => navigator.serviceWorker.ready);
  await page.goto(`${BASE}/login`);
  log("## (f) PWA の更新");
  log("始め（v2）:", JSON.stringify(await state(page)));

  // sw.js を v3 にして web を作り直す（ページは開いたまま）
  setVersion("v3");
  const t1 = Date.now();
  rebuild();
  await waitUp();
  log(`web を v3 で作り直した: ${((Date.now() - t1) / 1000).toFixed(1)} 秒`);
  await page.evaluate(() => { window.__ev = []; });

  // (1) 開いたまま 30 秒、何もしない
  const idle0 = Date.now();
  await page.waitForTimeout(30000);
  const s1 = await state(page);
  log(`(1) 開いたまま 30 秒: caches=${JSON.stringify(s1.caches)} 出来事=${JSON.stringify(s1.ev.map((e) => ({ ...e, at: e.at - idle0 })))}`);

  // (2) 開き直す。navigate の始まりからの ms で記録する
  const nav0 = Date.now();
  await page.goto(`${BASE}/login`);
  const samples = [];
  for (let i = 0; i < 40; i++) {
    const s = await state(page);
    samples.push({ ms: Date.now() - nav0, caches: s.caches.join(",") });
    if (s.caches.includes("pages-v3") && !s.caches.includes("pages-v2") && s.ev.some((e) => e.name === "controllerchange")) break;
    await page.waitForTimeout(100);
  }
  const s2 = await state(page);
  log(`(2) 開き直した: 出来事（navigate の始まりからの ms）=${JSON.stringify(s2.ev.map((e) => ({ name: e.name, ms: e.at - nav0 })))}`);
  const changes = samples.filter((s, i) => i === 0 || s.caches !== samples[i - 1].caches);
  log(`(3) 写しの箱の変化: ${JSON.stringify(changes)}`);
  log(`    最後: ${JSON.stringify(s2.caches)}`);
} finally {
  await browser.close();
  setVersion("v2");
  rebuild();
  await waitUp();
  log("後片付け: sw.js を v2 に戻して web を作り直した");
}
