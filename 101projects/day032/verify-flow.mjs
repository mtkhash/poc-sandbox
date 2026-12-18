// メールの確認を、本物のブラウザで通す（day32 ステップ2）。
//   1 登録したブラウザ（ログインしたまま）でリンクを開く
//   2 ログインしていない別のブラウザでリンクを開く（名前とパスワードを入れて確かめる）
// 確かめた後、リセットのメールが届くようになるかも見る
import { chromium } from "playwright";

const WEB = "http://localhost:8100";
const MAIL = "http://127.0.0.1:8025/api/v1";
const run = Date.now() % 100000;

async function link(to, since) {
  for (let i = 0; i < 25; i++) {
    await new Promise((ok) => setTimeout(ok, 200));
    const m = (await (await fetch(`${MAIL}/search?query=${encodeURIComponent(`to:${to} subject:"メールの確認"`)}&limit=1`)).json()).messages?.[0];
    if (m && new Date(m.Created).getTime() > since - 1000) return (await (await fetch(`${MAIL}/message/${m.ID}`)).json()).Text.match(/http\S+/)[0];
  }
  throw new Error(`確認のメールが届かない: ${to}`);
}

async function register(page, name, email) {
  await page.goto(`${WEB}/register`);
  await page.fill("input[name=name]", name);
  await page.fill("input[name=displayName]", name);
  await page.fill("input[name=email]", email);
  await page.fill("input[name=password]", `${name} rides the night ferry home`);
  await page.click("button:has-text('登録する')");
  await page.waitForURL(`${WEB}/`);
}

async function resetMailArrives(email) {
  const t = Date.now();
  await fetch("http://127.0.0.1:8101/password-resets", { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ email }) });
  await new Promise((ok) => setTimeout(ok, 1000));
  const m = (await (await fetch(`${MAIL}/search?query=${encodeURIComponent(`to:${email} subject:"パスワードのリセット"`)}&limit=1`)).json()).messages?.[0];
  return !!m && new Date(m.Created).getTime() > t - 1000;
}

const browser = await chromium.launch();
for (const [label, sameBrowser] of [["1 登録したブラウザ", true], ["2 ログインしていない別のブラウザ", false]]) {
  const name = `v${sameBrowser ? "a" : "b"}${run}`;
  const email = `${name}@example.test`;
  const t = Date.now();
  const p = await (await browser.newContext()).newPage();
  await register(p, name, email);
  console.log(`${label}: 確かめる前にリセットのメールが届く →`, await resetMailArrives(email));
  const page = sameBrowser ? p : await (await browser.newContext()).newPage();
  await page.goto(await link(email, t));
  await page.waitForFunction(() => !location.hash);
  if (!sameBrowser) {
    await page.fill("input[name=name]", name);
    await page.fill("input[name=password]", `${name} rides the night ferry home`);
  }
  console.log(`${label}: 画面 →`, (await page.locator("main form p").first().textContent()).trim());
  await page.click("main form button:has-text('確かめる')");
  await page.waitForSelector("p.card, main form p.error");
  console.log(`${label}: 結果 →`, await page.locator("p.card, main form p.error").first().textContent());
  console.log(`${label}: 確かめた後にリセットのメールが届く →`, await resetMailArrives(email));
}
await browser.close();
