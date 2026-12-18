// day64 ステップ1: 画面（edge :8100）から6つの操作を流し、成否・状態・文言・時間を1行の JSON で出す。 node check.mjs <ラベル>
//   a 未ログインのプロフィール  b ログイン済みのタイムライン（state.json）  c ログイン（新しい context）
//   d 本文だけの投稿  e 画像つきの投稿  f パスワードのリセット（受け付けの表示と mailpit に届いたか）
// 各操作の上限は 15 秒。ログインとリセットの人は、呼ぶたびに spof64u01..10 を順に回す（回数の上限を避ける）
import { chromium } from "playwright";
import fs from "node:fs";
import zlib from "node:zlib";

const WEB = "http://localhost:8100", MAIL = "http://127.0.0.1:8025/api/v1", PW = "spof-password-day64-river";
const LIMIT = 15000;
const label = process.argv[2] || "-";
const n = Number(fs.existsSync("counter") ? fs.readFileSync("counter", "utf8") : 0) + 1;
fs.writeFileSync("counter", String(n));
const POOL = Number(process.env.SPOF_POOL || 10); // day64 ステップ2: 回す人の数
const who = `spof64u${String(((n - 1) % POOL) + 1).padStart(2, "0")}`;
const sleep = (ms) => new Promise((ok) => setTimeout(ok, ms));
const short = (s) => (s ?? "").replace(/\s+/g, " ").trim().slice(0, 80);

function png() {
  const chunk = (type, data) => {
    const len = Buffer.alloc(4); len.writeUInt32BE(data.length);
    const td = Buffer.concat([Buffer.from(type), data]);
    const crc = Buffer.alloc(4); crc.writeUInt32BE(zlib.crc32(td));
    return Buffer.concat([len, td, crc]);
  };
  const ihdr = Buffer.alloc(13); ihdr.writeUInt32BE(8, 0); ihdr.writeUInt32BE(8, 4); ihdr[8] = 8; ihdr[9] = 2;
  const raw = Buffer.concat(Array.from({ length: 8 }, () => Buffer.from([0, ...Array(8).fill([0, 0, 255]).flat()])));
  return Buffer.concat([Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]), chunk("IHDR", ihdr), chunk("IDAT", zlib.deflateSync(raw)), chunk("IEND", Buffer.alloc(0))]);
}

// 1つの操作。fn は { ok, note } を返す。投げたら失敗。状態は、その間に受けた文書・POST の応答の最後のもの
async function op(page, name, fn) {
  let status = "-";
  const onResp = (r) => {
    const t = r.request().resourceType();
    if (t === "document" || (r.request().method() === "POST" && r.url().startsWith(WEB))) status = r.status();
  };
  page.on("response", onResp);
  const t0 = Date.now();
  let res;
  try {
    res = await Promise.race([fn(), sleep(LIMIT).then(() => ({ ok: false, note: "15秒で打ち切り" }))]);
  } catch (e) {
    res = { ok: false, note: short(String(e.message).split("\n")[0]) };
  }
  page.off("response", onResp);
  return { op: name, ok: res.ok, status, ms: Date.now() - t0, note: res.note };
}

// 画面に出ている文言の要点（エラーの表示・本文の先頭）
async function pageText(page) {
  const err = await page.locator(".error").allInnerTexts().catch(() => []);
  if (err.length) return "error: " + short(err.join(" / "));
  return short(await page.locator("body").innerText({ timeout: 2000 }).catch(() => ""));
}

const browser = await chromium.launch();
const out = [];
const fresh = async (state) => {
  const ctx = await browser.newContext(state ? { storageState: "state.json" } : {});
  ctx.setDefaultTimeout(LIMIT);
  ctx.setDefaultNavigationTimeout(LIMIT);
  return { ctx, page: await ctx.newPage() };
};

// a
{
  const { ctx, page } = await fresh(false);
  out.push(await op(page, "a", async () => {
    const r = await page.goto(`${WEB}/u/spof64a`);
    // 本文は後から流れてくる（Suspense）。「読み込んでいます…」が消えるまで待つ
    await page.waitForFunction(() => !document.body.innerText.includes("読み込んでいます"));
    const text = await page.locator("main").innerText();
    const m = text.match(/(\d+)\s*投稿/);
    const ok = r.status() === 200 && !!m && !text.includes("いま表示できません");
    return { ok, note: ok ? `プロフィールが見える（${m[1]} 投稿）` : await pageText(page) };
  }));
  await ctx.close();
}

// b・d・e は同じログイン済みの context
const me = await fresh(true);
out.push(await op(me.page, "b", async () => {
  const r = await me.page.goto(`${WEB}/`);
  const form = (await me.page.locator('textarea[name="body"]').count()) > 0;
  return { ok: r.status() === 200 && form && new URL(me.page.url()).pathname === "/", note: form ? "タイムラインと投稿の欄が見える" : `${new URL(me.page.url()).pathname} ${await pageText(me.page)}` };
}));

// c
{
  const { ctx, page } = await fresh(false);
  out.push(await op(page, "c", async () => {
    await page.goto(`${WEB}/login`);
    await page.fill('input[name="name"]', who);
    await page.fill('input[name="password"]', PW);
    await page.click('button:has-text("ログイン")');
    await Promise.race([page.waitForURL(`${WEB}/`), page.locator(".error").first().waitFor()]);
    const ok = new URL(page.url()).pathname === "/";
    return { ok, note: ok ? `${who} で入れた` : await pageText(page) };
  }));
  await ctx.close();
}

async function post(withImage) {
  const page = me.page;
  if (new URL(page.url()).pathname !== "/" || (await page.locator('textarea[name="body"]').count()) === 0) await page.goto(`${WEB}/`);
  if ((await page.locator('textarea[name="body"]').count()) === 0) return { ok: false, note: `投稿の欄がない: ${await pageText(page)}` };
  const body = `spof64 ${label} ${withImage ? "画像" : "本文"} ${Date.now()}`;
  await page.fill('textarea[name="body"]', body);
  if (withImage) await page.setInputFiles('input[name="files"]', { name: "blue.png", mimeType: "image/png", buffer: png() });
  await page.click('button:has-text("投稿する")');
  const shown = page.locator(`text=${body}`);
  await Promise.race([shown.first().waitFor(), page.locator("form .error").first().waitFor()]);
  if ((await shown.count()) === 0) return { ok: false, note: await pageText(page) };
  if (!withImage) return { ok: true, note: "一覧に出た" };
  // 画像が表示できたか（img が読み込めて幅がある）
  const item = page.locator("li, article").filter({ hasText: body }).first();
  const img = item.locator("img").first();
  if ((await img.count()) === 0) return { ok: false, note: "本文は出たが img がない" };
  const w = await img.evaluate((el) => new Promise((ok) => (el.complete ? ok(el.naturalWidth) : (el.onload = () => ok(el.naturalWidth), el.onerror = () => ok(0)))));
  return { ok: w > 0, note: w > 0 ? `画像も出た（幅 ${w}）` : "本文は出たが画像が読めない" };
}
out.push(await op(me.page, "d", () => post(false)));
out.push(await op(me.page, "e", () => post(true)));
await me.ctx.close();

// f
{
  const { ctx, page } = await fresh(false);
  const t0 = Date.now() - 1000;
  out.push(await op(page, "f", async () => {
    await page.goto(`${WEB}/reset`);
    await page.fill('input[name="email"]', `${who}@example.test`);
    await page.click('button:has-text("リセットのリンクを送る")');
    const msg = page.locator("form .muted, form .error").first();
    await msg.waitFor();
    const shown = short(await msg.innerText());
    const accepted = (await page.locator("form .muted").count()) > 0;
    // mailpit に届いたか（5 秒まで見る）
    let mail = "届かない";
    for (let i = 0; i < 20; i++) {
      try {
        const r = await (await fetch(`${MAIL}/search?query=${encodeURIComponent(`to:${who}@example.test subject:"パスワードのリセット"`)}&limit=1`)).json();
        const m = r.messages?.[0];
        if (m && new Date(m.Created).getTime() > t0) { mail = "届いた"; break; }
      } catch { mail = "mailpit に聞けない"; }
      await sleep(250);
    }
    return { ok: accepted && mail === "届いた", note: `${accepted ? "受け付け" : "error"}「${shown}」・メール${mail}` };
  }));
  await ctx.close();
}

await browser.close();
for (const r of out) console.log(JSON.stringify({ label, ...r }));
