// ステップ2: 遅い 3G で、投稿が見えた直後（hydration の前）に、いいね・投稿を押す。押した操作が結果として残るか
import { BASE, MARKS, NET, STATE, launch, throttle } from "./lib.mjs";

const browser = await launch();
const t0 = Date.now();
const rows = [];

async function open() {
  const c = await browser.newContext({ storageState: STATE });
  const p = await c.newPage();
  await p.addInitScript(MARKS);
  await throttle(p, NET.slow3g);
  const navs = [];
  p.on("framenavigated", (f) => f === p.mainFrame() && navs.push(Math.round(performance.now())));
  p.on("pageerror", (e) => console.log("  pageerror:", e.message.slice(0, 120)));
  p.on("request", (r) => r.method() === "POST" && console.log("  POST", r.url().replace(BASE, ""), r.headers()["next-action"] ? "(fetch の Action)" : "(form の送信)"));
  await p.goto(BASE + "/", { waitUntil: "commit" });
  await p.waitForSelector(".post");
  return { c, p, navs };
}

// HTML のままの form を見る（hydration の前）
{
  const { c, p } = await open();
  const forms = await p.evaluate(() => {
    const like = document.querySelector(".post-actions form");
    const post = document.querySelector("textarea[name=body]").form;
    const attrs = (f) => ({ action: f.getAttribute("action")?.slice(0, 60), method: f.getAttribute("method"), enctype: f.getAttribute("enctype"), hidden: [...f.querySelectorAll("input[type=hidden]")].map((i) => i.name.slice(0, 20)) });
    return { hydrated: !!window.__marks.hydrated, like: attrs(like), post: attrs(post) };
  });
  console.log(JSON.stringify(forms, null, 1));
  await c.close();
}

for (let run = 0; run < (process.env.SKIP1 ? 0 : 3); run++) {
  // いいね: 1 件目の数を読み、hydration の前に押す
  {
    const { c, p } = await open();
    const btn = p.locator(".post-actions button").first();
    const before = await btn.textContent();
    const pressed = await btn.getAttribute("aria-pressed");
    const early = await p.evaluate(() => !window.__marks.hydrated);
    const t = Date.now();
    await btn.click({ noWaitAfter: true });
    // 押してから、数が変わるか、10 秒たつまで待つ
    let after = before;
    for (let i = 0; i < 100 && after === before; i++) { await p.waitForTimeout(100); after = await p.locator(".post-actions button").first().textContent().catch(() => before); }
    rows.push({ run, op: "いいね", beforeHydration: early, before: `${before}(${pressed})`, after, ms: after !== before ? Date.now() - t : "10 秒で変わらない" });
    // 元に戻す（押されていない状態に）
    await c.close();
  }
  // 投稿: 文を入れて、hydration の前に押す
  {
    const { c, p } = await open();
    const body = `JS の前に押した投稿 ${t0}-${run}`;
    await p.fill("textarea[name=body]", body);
    const early = await p.evaluate(() => !window.__marks.hydrated);
    const t = Date.now();
    await p.click('button:has-text("投稿する")', { noWaitAfter: true });
    await p.waitForFunction(() => window.__marks.hydrated, null, { timeout: 60_000, polling: 100 });
    await p.waitForTimeout(3000);
    const textLeft = await p.inputValue("textarea[name=body]").catch(() => "(なし)");
    const onScreen = await p.locator(".post-body", { hasText: body }).count();
    // 新しいページで DB にできたかを見る（遅くしない）
    const q = await c.newPage();
    await q.goto(BASE + "/");
    const inDb = await q.locator(".post-body", { hasText: body }).count();
    rows.push({ run, op: "投稿", beforeHydration: early, textLeft: textLeft === body ? "残る" : JSON.stringify(textLeft), onScreen, inDb, ms: Date.now() - t });
    await c.close();
  }
}
console.table(rows);
await browser.close();

// 2 回押す: 押しても 3 秒ほど何も変わらないので、もう一度押す人がいる。投稿は何件できるか・いいねはどうなるか
{
  const b2 = await launch();
  const rows2 = [];
  for (const presses of [2, 3]) {
    const c = await b2.newContext({ storageState: STATE });
    const p = await c.newPage();
    await p.addInitScript(MARKS);
    await throttle(p, NET.slow3g);
    await p.goto(BASE + "/", { waitUntil: "commit" });
    await p.waitForSelector(".post");
    const body = `${presses} 回押した投稿 ${t0}`;
    await p.fill("textarea[name=body]", body);
    for (let i = 0; i < presses; i++) { await p.click('button:has-text("投稿する")', { noWaitAfter: true }); await p.waitForTimeout(300); }
    const early = await p.evaluate(() => !window.__marks.hydrated);
    const queued = await p.evaluate(() => (document.$$reactFormReplay?.length ?? 0) / 3);
    await p.waitForFunction(() => window.__marks.hydrated, null, { timeout: 60_000, polling: 100 });
    await p.waitForTimeout(4000);
    const q = await c.newPage();
    await q.goto(BASE + "/");
    rows2.push({ op: "投稿", presses, beforeHydration: early, queued, inDb: await q.locator(".post-body", { hasText: body }).count() });
    await c.close();
  }
  console.table(rows2);
  await b2.close();
}
