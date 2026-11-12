// day56 ステップ6: 画面の知らせ（代表のタブ・開き直し・ログアウト）を Playwright で測る。alice が受ける人、bob がいいねする人で、別の browser context。
// api は LAB_SSE_LOG=1 で起動しておく（Go の接続の数をログで数える）。
//   node step6.mjs latency   … A: bob が画面でいいねを押してから alice の画面に知らせが出るまで（10 回）。F の画面の写しも撮る
//   node step6.mjs tabs      … B: alice が 7 つのタブを開く
//   node step6.mjs handoff   … C: 代表のタブを閉じた直後にいいね（web を LAB_SSE=noafter で起動すると after なし）
//   node step6.mjs bad [ms]  … D: edge に /api/events を 502 にさせ、CLOSED からの開き直し（ms はいいねの後も 502 を続ける長さ）
//   node step6.mjs logout    … E: 1つのタブでログアウト
import { execSync } from "node:child_process";
import path from "node:path";
import { chromium } from "playwright";
import { WEB, call, login, median, sleep } from "./lib.mjs";

const SNS = path.resolve(import.meta.dirname, "../../products/sns");
const dc = (args) => execSync(`docker compose ${args}`, { cwd: SNS, encoding: "utf8" });
const PW = (n) => `${n}-password-day56-xyz`;

const aliceTok = await login("d56alice");
const bobTok = await login("d56bob");
const { body: post } = await call("POST", "/posts", { body: `day56 step6 ${Date.now()}` }, aliceTok);
const browser = await chromium.launch();

async function signedIn(name) {
  const ctx = await browser.newContext();
  const page = await ctx.newPage();
  await page.goto(`${WEB}/login`);
  await page.fill('input[name="name"]', name);
  await page.fill('input[name="password"]', PW(name));
  await page.click('button:has-text("ログイン")');
  await page.waitForURL(`${WEB}/`);
  return { ctx, page };
}

// watch は、ページに知らせ（.notice-toast）が出た時刻と文言を window.__seen に積む
const watch = (page) =>
  page.evaluate(() => {
    window.__seen = [];
    new MutationObserver((ms) => {
      for (const m of ms) for (const n of m.addedNodes) if (n.nodeType === 1 && n.matches?.(".notice-toast")) window.__seen.push({ t: Date.now(), text: n.textContent });
    }).observe(document.body, { childList: true, subtree: true });
  });
const seen = (page) => page.evaluate(() => window.__seen.length).catch(() => "閉じた");

// 開いた /api/events（check 以外）を、どのページがいつ開いて答えをもらったかで記録する
function trackEvents(ctx, t0 = Date.now()) {
  const log = [];
  ctx.on("request", (r) => {
    const u = new URL(r.url());
    if (u.pathname === "/api/events") log.push({ at: Date.now() - t0, page: r.frame()?.page(), kind: u.searchParams.has("check") ? "check" : "open", after: u.searchParams.get("after"), status: null, req: r });
  });
  ctx.on("response", (res) => {
    const e = log.find((x) => x.req === res.request());
    if (e) Object.assign(e, { status: res.status(), answeredAt: Date.now() - t0 });
  });
  return log;
}

// goConns は、api のログの最後の events open/close の conns
function goConns() {
  const lines = dc("logs api --since 10m").split("\n").filter((l) => /events (open|close)/.test(l));
  const m = /conns[=":]+\s*(-?\d+)/.exec(lines.at(-1) ?? "");
  return m ? Number(m[1]) : null;
}

const likeViaGo = async (on = true) => call(on ? "PUT" : "DELETE", `/posts/${post.id}/like`, undefined, bobTok);
const mode = process.argv[2];

if (mode === "latency") {
  const alice = await signedIn("d56alice");
  await alice.page.waitForTimeout(500); // 代表が開くまで
  await watch(alice.page);
  const bob = await signedIn("d56bob");
  await bob.page.goto(`${WEB}/u/d56alice`);
  const likeBtn = () => bob.page.locator("li.post", { hasText: post.body }).locator(".post-actions button").first();
  await likeViaGo(false);
  await bob.page.reload();
  const ms = [];
  for (let i = 0; i < 10; i++) {
    const before = await seen(alice.page);
    const t0 = Date.now();
    await likeBtn().click();
    await alice.page.waitForFunction((n) => window.__seen.length > n, before, { timeout: 5000 });
    const t = await alice.page.evaluate(() => window.__seen.at(-1).t);
    ms.push(t - t0);
    await bob.page.locator("li.post", { hasText: post.body }).locator("button.liked").waitFor();
    await likeBtn().click(); // 外す（知らせは出ない）
    await bob.page.locator("li.post", { hasText: post.body }).locator(".post-actions button:not(.liked)").first().waitFor();
    await sleep(300);
  }
  console.log(`A: 画面のいいねから alice の画面に出るまで 中央値 ${median(ms)}ms・最大 ${Math.max(...ms)}ms・各回 ${ms.join(" ")}`);
  await likeBtn().click();
  await alice.page.waitForFunction(() => document.querySelector(".notice-toast"));
  await alice.page.screenshot({ path: path.join(import.meta.dirname, "notice.png") });
  console.log("F: notice.png を撮った。未読の印:", await alice.page.locator(".notice-badge").textContent());
}

if (mode === "tabs") {
  const alice = await signedIn("d56alice");
  const log = trackEvents(alice.ctx);
  const pages = [alice.page];
  const loads = [];
  await alice.page.close();
  pages.length = 0;
  for (let i = 0; i < 7; i++) {
    const p = await alice.ctx.newPage();
    const t0 = Date.now();
    await p.goto(`${WEB}/`, { timeout: 15000 });
    loads.push(Date.now() - t0);
    await watch(p);
    pages.push(p);
  }
  await sleep(1000);
  const conns = goConns();
  await likeViaGo(false);
  await likeViaGo(true);
  await sleep(1500);
  const got = await Promise.all(pages.map(seen));
  const opens = log.filter((x) => x.kind === "open");
  console.log(`B: 画面の読み込み(ms) ${loads.join(" ")}・知らせが出たタブ ${got.filter((n) => n > 0).length}/7（各 ${got.join(" ")}）・/api/events を開いた数 ${opens.length}（${opens.map((o) => `p${pages.indexOf(o.page) + 1}:${o.status}`).join(" ")}）・Go の接続 ${conns}`);
}

if (mode === "handoff") {
  for (const d of [0, 100, 500]) {
    const alice = await signedIn("d56alice");
    await alice.page.close();
    const t0 = Date.now();
    const log = trackEvents(alice.ctx, t0);
    const pages = [];
    for (let i = 0; i < 3; i++) {
      const p = await alice.ctx.newPage();
      await p.goto(`${WEB}/`);
      await watch(p);
      pages.push(p);
    }
    await sleep(1000);
    await likeViaGo(false);
    const leader = log.find((x) => x.kind === "open" && x.status === 200)?.page;
    const rest = pages.filter((p) => p !== leader);
    const before = log.length;
    const tClose = Date.now() - t0;
    await leader.close();
    if (d) await sleep(d);
    const tLike = Date.now() - t0;
    await likeViaGo(true);
    await sleep(2500);
    const got = await Promise.all(rest.map(seen));
    const next = log.slice(before).find((x) => x.kind === "open");
    console.log(
      `C ${d}ms: 閉じてからいいねまで ${tLike - tClose}ms・残り2タブの知らせ ${got.join(" ")}・新しい代表 ` +
        (next ? `after=${next.after}・閉じてから要求まで ${next.at - tClose}ms・答え ${next.status}（${next.answeredAt - tClose}ms）` : "開かなかった"),
    );
    await alice.ctx.close();
  }
}

if (mode === "bad") {
  const alice = await signedIn("d56alice");
  await alice.page.close();
  const t0 = Date.now();
  const log = trackEvents(alice.ctx, t0);
  const p = await alice.ctx.newPage();
  await p.goto(`${WEB}/`);
  await watch(p);
  await sleep(1000);
  await likeViaGo(false);
  const conf = "/etc/nginx/conf.d/default.conf";
  dc(`exec -T edge sh -c "cp ${conf} /tmp/edge.bak && sed -i 's#^  location / {#  location /api/events { return 502; }\\n  location / {#' ${conf} && nginx -s reload"`);
  const tBreak = Date.now() - t0;
  dc("restart api"); // 開いている流れを切る（古いワーカーは開いた接続を持ち続けるので、上流を切って張り直させる）
  await sleep(2000);
  await likeViaGo(true);
  const tLike = Date.now() - t0;
  await sleep(Number(process.argv[3] ?? 500)); // 502 を続ける長さ（いいねの後）
  dc(`exec -T edge sh -c "cp /tmp/edge.bak ${conf} && nginx -s reload"`);
  const tFix = Date.now() - t0;
  await sleep(30000);
  const rows = log.map((x) => `${x.at}ms ${x.kind}${x.after ? `(after=${x.after})` : ""}→${x.status ?? "答えなし"}`);
  console.log(`D: 502 にした ${tBreak}ms・いいね ${tLike}ms・戻した ${tFix}ms・知らせ ${await seen(p)} 件`);
  console.log("   /api/events: " + rows.join(", "));
}

if (mode === "logout") {
  const alice = await signedIn("d56alice");
  await alice.page.close();
  const t0 = Date.now();
  const log = trackEvents(alice.ctx, t0);
  const pages = [];
  for (let i = 0; i < 3; i++) {
    const p = await alice.ctx.newPage();
    await p.goto(`${WEB}/`);
    await watch(p);
    pages.push(p);
  }
  await sleep(1000);
  const connsBefore = goConns();
  const tOut = Date.now() - t0;
  await pages[2].click('form[data-logout] button');
  await pages[2].waitForURL(`${WEB}/login`);
  await sleep(1500);
  const connsAfter = goConns();
  await likeViaGo(false);
  await likeViaGo(true);
  await sleep(15000);
  const got = await Promise.all(pages.slice(0, 2).map(seen));
  const after = log.filter((x) => x.at > tOut);
  console.log(`E: ログアウト前の Go の接続 ${connsBefore}・後 ${connsAfter}・残り2タブの知らせ ${got.join(" ")}・ログアウトの後の /api/events ${after.length} 回（${after.map((x) => `${x.at - tOut}ms ${x.kind}→${x.status}`).join(", ")}）`);
}

await browser.close();
process.exit(0);
