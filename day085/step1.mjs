// ステップ1: 画面ごと・明暗ごとに axe-core を走らせ、違反（violations）と要確認（incomplete）を規則ごとに出す
// 先に、画像付きの投稿・ほかの人のいいね（知らせ）・入力のエラーの状態を作る
import { BASE, PASSWORD, STATE, axe, ensureUser, launch } from "./lib.mjs";

const browser = await launch();
// 種のデータ: d85b が画像付きで投稿、d85a が投稿
const b = await ensureUser(browser, "d85b");
const png = await b.page.screenshot({ clip: { x: 0, y: 0, width: 300, height: 200 } });
await b.page.goto(`${BASE}/`);
if ((await b.page.locator(".post").count()) === 0) {
  await b.page.fill('textarea[name="body"]', "画像つきの投稿（day85）");
  await b.page.setInputFiles('input[name="files"]', { name: "shot.png", mimeType: "image/png", buffer: png });
  await b.page.click('button:has-text("投稿する")');
  await b.page.locator(".post img").first().waitFor({ timeout: 20000 });
}
await b.ctx.close();
const a = await ensureUser(browser, "d85a");
await a.page.goto(`${BASE}/`);
if ((await a.page.locator(".post").count()) === 0) {
  await a.page.fill('textarea[name="body"]', "はじめての投稿（day85）");
  await a.page.click('button:has-text("投稿する")');
  await a.page.locator(".post").first().waitFor();
}
await a.ctx.close();

const pages = [
  { name: "login", path: "/login", login: false },
  { name: "login-error", path: "/login", login: false, act: async (p) => { await p.fill('input[name="name"]', "d85a"); await p.fill('input[name="password"]', "違うパスワード違うパスワード"); await p.click('button:has-text("ログイン")'); await p.locator(".error").first().waitFor(); } },
  { name: "register", path: "/register", login: false },
  { name: "reset", path: "/reset", login: false },
  { name: "home", path: "/", login: true },
  { name: "profile-b", path: "/u/d85b", login: true }, // 画像付きの投稿（d85a は d85b をフォローしていないので、プロフィールで見る）
  { name: "settings", path: "/settings", login: true },
  { name: "requests", path: "/requests", login: true },
];
const rows = [];
for (const scheme of ["light", "dark"]) {
  for (const pg of pages) {
    const ctx = await browser.newContext({ colorScheme: scheme, storageState: pg.login ? STATE : undefined, viewport: { width: 1280, height: 800 } });
    const p = await ctx.newPage();
    await p.goto(BASE + pg.path, { waitUntil: "networkidle" });
    if (pg.act) await pg.act(p);
    const r = await axe(p);
    for (const v of r.violations) rows.push({ scheme, page: pg.name, kind: "violation", ...v });
    for (const v of r.incomplete) rows.push({ scheme, page: pg.name, kind: "incomplete", ...v });
    console.error(scheme, pg.name, "violations", r.violations.length, "incomplete", r.incomplete.length, "passes", r.passes);
    await ctx.close();
  }
}
await browser.close();
for (const r of rows) console.log([r.scheme, r.page, r.kind, r.id, r.impact, r.tags, r.nodes.length, r.nodes.slice(0, 3).join(" | ")].join("\t"));
