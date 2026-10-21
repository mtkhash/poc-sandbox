// パスワードのリセットを、本物のブラウザで最後まで通す（day31 ステップ4）。
// alice が「ほかの端末」（B）でログインしたまま、「この端末」（A）でリセットし、B のログインがいつ切れるかを見る。
// 前提: alice のメールが alice@example.test、パスワードが OLD。api は ACCESS_TTL=30s で起動しておく
import { chromium } from "playwright";

const WEB = "http://localhost:8100";
const MAIL = "http://127.0.0.1:8025/api/v1";
const OLD = process.env.OLD ?? "sunshine2024";
const NEW = process.env.NEW ?? `orange ferry quietly hums ${Date.now() % 1000}`;
const t0 = Date.now();
const log = (...x) => console.log(`[${((Date.now() - t0) / 1000).toFixed(1)}s]`, ...x);

async function latestMail(subject) {
  for (let i = 0; i < 20; i++) {
    const r = await (await fetch(`${MAIL}/search?query=${encodeURIComponent(`to:alice@example.test subject:"${subject}"`)}&limit=1`)).json();
    const m = r.messages?.[0];
    if (m && new Date(m.Created).getTime() > t0) return (await (await fetch(`${MAIL}/message/${m.ID}`)).json()).Text;
    await new Promise((ok) => setTimeout(ok, 250));
  }
  throw new Error(`メールが届かない: ${subject}`);
}

async function login(page, pw) {
  await page.goto(`${WEB}/login`);
  await page.fill('input[name="name"]', "alice");
  await page.fill('input[name="password"]', pw);
  await page.click("button:has-text('ログイン')");
  await page.waitForLoadState("networkidle");
  return new URL(page.url()).pathname === "/" ? "入れた" : (await page.locator(".error").first().textContent());
}

const browser = await chromium.launch();
const b = await (await browser.newContext()).newPage(); // ほかの端末
const a = await (await browser.newContext()).newPage(); // この端末
log("B: 古いパスワードでログイン →", await login(b, OLD));
log("B: 名前が画面にある →", await b.locator("text=@alice").count() > 0);

// A: リセットを頼む
await a.goto(`${WEB}/reset`);
await a.fill('input[name="email"]', "alice@example.test");
await a.click("button:has-text('リセットのリンクを送る')");
log("A: 依頼 →", await a.locator("form .muted").textContent());
const text = await latestMail("パスワードのリセット");
const link = text.match(/http\S+/)[0];
log("メールのリンク:", link.replace(/token=.{6}\S+/, "token=…"), "（トークンは", link.split("token=")[1].length, "文字）");

// A: リンクを開くと、アドレスバーからトークンが消える
await a.goto(link);
await a.waitForFunction(() => !location.hash);
log("A: リンクを開いた後のアドレスバー:", a.url());
await a.fill('input[name="password"]', NEW);
await a.click("button:has-text('パスワードを替える')");
await a.waitForSelector("text=パスワードを替えました");
log("A: 確定 →", await a.locator(".card").first().textContent());
log("「変わりました」のメール:", (await latestMail("パスワードが変わりました")).split("\n")[0]);

// 同じリンクをもう一度（# だけが違う URL への移動は読み直しにならないので、いったん離れる）
await a.goto("about:blank");
await a.goto(link);
await a.waitForFunction(() => !location.hash);
await a.fill('input[name="password"]', `${NEW} again`);
await a.click("button:has-text('パスワードを替える')");
await a.waitForSelector("form .error");
log("A: 同じリンクをもう一度 →", await a.locator(".error").first().textContent());

// B: いつまでログインが続くか
for (;;) {
  // ページは先に 200 で返り、ログインの画面への切り替えはその後（<meta refresh> とクライアント。day25 ステップ5）。落ち着くまで待ってから見る
  await b.goto(`${WEB}/`);
  await b.waitForLoadState("networkidle");
  await b.waitForTimeout(1000);
  if (new URL(b.url()).pathname === "/login" || (await b.locator('input[name="password"]').count()) > 0) {
    log("B: ログインが切れた →", new URL(b.url()).pathname);
    break;
  }
  log("B: まだログインしている");
  await b.waitForTimeout(5000);
}

log("古いパスワード →", await login(a, OLD));
log("新しいパスワード →", await login(a, NEW));
await browser.close();
