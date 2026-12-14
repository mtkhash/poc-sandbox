// day87 ステップ1: SNS の PWA（Service Worker）で、圏外の時とログアウトの後に何が見えるか。
// 圏外は、入口の nginx（edge、:8100）を止めて作る（ブラウザからは繋がらない＝サーバーが落ちたのと同じ）
// 使い方: node step1.mjs > step1.txt
import { execSync } from "node:child_process";
import { chromium } from "playwright";

const BASE = "http://localhost:8100";
const SNS = new URL("../products/sns", import.meta.url).pathname;
const NAME = `d87_${Date.now().toString(36)}`;
const PASSWORD = "day87 の PWA を試すためのパスワード";
const POST = `day87 圏外のテスト ${NAME}`;

const edge = (cmd) => execSync(`docker compose ${cmd} edge`, { cwd: SNS, stdio: "ignore" });
const log = (...a) => console.log(...a);

// いま見えているもの: URL・見出し・投稿が見えるか・SW が受けているか・写しの中身
async function look(page, label) {
  const r = await page.evaluate(async (post) => {
    const keys = await caches.keys();
    const entries = {};
    for (const k of keys) entries[k] = (await (await caches.open(k)).keys()).map((q) => new URL(q.url).pathname + new URL(q.url).search);
    return {
      url: location.pathname,
      title: document.title,
      h1: document.querySelector("h1")?.textContent ?? null,
      post: document.body.innerText.includes(post),
      controlled: !!navigator.serviceWorker?.controller,
      caches: entries,
    };
  }, POST).catch((e) => ({ error: String(e).split("\n")[0] }));
  log(`## ${label}`);
  log(JSON.stringify(r, (k, v) => (k === "caches" ? Object.fromEntries(Object.entries(v).map(([n, xs]) => [n, n.startsWith("static") ? `${xs.length} 件` : xs])) : v)));
}

const browser = await chromium.launch();
const ctx = await browser.newContext();
const page = await ctx.newPage();
const failed = [];
page.on("requestfailed", (r) => failed.push(`${r.method()} ${new URL(r.url()).pathname}${new URL(r.url()).search} ${r.failure()?.errorText}`));
page.on("console", (m) => m.type() === "error" && failed.push(`console: ${m.text().slice(0, 160)}`));

try {
  // 1. 利用者を作り、投稿する（登録の後は / へ移る）
  await page.goto(`${BASE}/register`);
  await page.fill('input[name="name"]', NAME);
  await page.fill('input[name="displayName"]', NAME);
  await page.fill('input[name="password"]', PASSWORD);
  await page.click('button:has-text("登録する")');
  await page.waitForURL(`${BASE}/`);
  await page.fill('textarea[name="body"]', POST);
  await page.click('button:has-text("投稿する")');
  await page.getByText(POST).first().waitFor();
  await page.evaluate(() => navigator.serviceWorker.ready);
  await look(page, "1. 登録して投稿した直後（/ はまだ SW を通っていない）");

  // 2. / を開き直す（navigate。ここから SW が受け、写しを置く）
  await page.goto(`${BASE}/`);
  await page.waitForLoadState("networkidle");
  await look(page, "2. / を開き直した（SW を通った）");

  // 3. 圏外にして / を開き直す
  edge("stop");
  failed.length = 0;
  await page.goto(`${BASE}/`).catch((e) => log("goto:", String(e).split("\n")[0]));
  await page.waitForTimeout(1500);
  await look(page, "3. 圏外で / を開き直した");
  log("失敗した要求:", JSON.stringify(failed));

  // 4. 圏外のまま、ナビの自分のプロフィールへのリンクを押す
  failed.length = 0;
  const link = page.locator(`a[href="/u/${NAME}"]`).first();
  if (await link.count()) {
    await link.click().catch((e) => log("click:", String(e).split("\n")[0]));
    await page.waitForTimeout(3000);
  } else log("リンクが見つからない");
  await look(page, `4. 圏外でリンク /u/${NAME} を押した`);
  log("失敗した要求:", JSON.stringify(failed));

  // 5. つないでログアウトし、また圏外にして / を開く
  edge("start");
  await page.waitForTimeout(2000);
  await page.goto(`${BASE}/`);
  await page.click('form[data-logout] button');
  await page.waitForURL(`${BASE}/login`);
  await look(page, "5. つないでログアウトした");
  edge("stop");
  await page.goto(`${BASE}/`).catch((e) => log("goto:", String(e).split("\n")[0]));
  await page.waitForTimeout(1500);
  await look(page, "6. ログアウトの後、圏外で / を開いた");

  // 7. もう一度ログインして / を写させ、Cookie だけを消す（期限切れ・別の端末でのログアウトの代わり。ボタンを通らない）
  edge("start");
  await page.waitForTimeout(2000);
  await page.goto(`${BASE}/login`);
  await page.fill('input[name="name"]', NAME);
  await page.fill('input[name="password"]', PASSWORD);
  await page.click('button:has-text("ログイン")');
  await page.waitForURL(`${BASE}/`);
  await page.goto(`${BASE}/`);
  await page.waitForLoadState("networkidle");
  await look(page, "7. ログインし直して / を開いた");
  await ctx.clearCookies();
  await page.goto(`${BASE}/`);
  await look(page, "8. Cookie を消して、つないだまま / を開いた（ログインへ送られる）");
  edge("stop");
  await page.goto(`${BASE}/`).catch((e) => log("goto:", String(e).split("\n")[0]));
  await page.waitForTimeout(1500);
  await look(page, "9. その後、圏外で / を開いた");
} finally {
  edge("start");
  await browser.close();
}
