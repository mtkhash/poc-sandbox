// day81 の共通の道具。遅い回線（CDP の Network.emulateNetworkConditions）・ログイン・画面の中の時刻の記録
import { chromium } from "playwright";

export const BASE = "http://localhost:8100";
export const STATE = new URL("./.state.json", import.meta.url).pathname; // ログインの Cookie（コミットしない）

// RTT は ms、速さは bytes/秒
export const NET = {
  normal: null,
  slow4g: { latency: 150, downloadThroughput: 1_600_000 / 8, uploadThroughput: 750_000 / 8 },
  slow3g: { latency: 400, downloadThroughput: 400_000 / 8, uploadThroughput: 400_000 / 8 },
};

export async function throttle(page, profile, offline = false) {
  const cdp = await page.context().newCDPSession(page);
  await cdp.send("Network.enable");
  const p = profile ?? { latency: 0, downloadThroughput: -1, uploadThroughput: -1 };
  await cdp.send("Network.emulateNetworkConditions", { offline, ...p });
  return cdp;
}

// 画面の中で、投稿が見えた時刻と、投稿のボタンに React が付いた（hydration の済んだ）時刻を performance.now() で残す
export const MARKS = () => {
  window.__marks = {};
  const t = () => Math.round(performance.now());
  const tick = () => {
    const m = window.__marks;
    if (!m.post && document.querySelector(".post")) m.post = t();
    const btn = [...document.querySelectorAll("button")].find((b) => b.textContent === "投稿する");
    if (btn && !m.button) m.button = t();
    if (btn && !m.hydrated && Object.keys(btn).some((k) => k.startsWith("__reactProps"))) m.hydrated = t();
    if (!m.hydrated) setTimeout(tick, 10);
  };
  tick();
};

export async function launch(opts = {}) {
  const browser = await chromium.launch(opts);
  return browser;
}

// 利用者を作る（いれば、ログインし直す）。Cookie を STATE に保存する
export async function ensureUser(browser, name, password = "day81 の遅い回線を試すためのパスワード") {
  const ctx = await browser.newContext();
  const page = await ctx.newPage();
  await page.goto(`${BASE}/register`);
  await page.fill('input[name="name"]', name);
  await page.fill('input[name="displayName"]', name);
  await page.fill('input[name="password"]', password);
  await page.click('button:has-text("登録する")');
  await page.waitForLoadState("networkidle");
  if (page.url().includes("/register")) {
    console.error("register:", await page.locator(".error").allTextContents());
    await page.goto(`${BASE}/login`);
    await page.fill('input[name="name"]', name);
    await page.fill('input[name="password"]', password);
    await page.click('button:has-text("ログイン")');
    await page.waitForURL(`${BASE}/`);
  }
  await ctx.storageState({ path: STATE });
  return { ctx, page };
}
