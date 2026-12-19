// day95 ステップ4: 届かない宛先で登録した人の設定の画面を開き、メールの欄に何が出るかを見る。
//   a 普通の宛先（success@simulator）、b bounce@simulator、c complaint@simulator、d 登録の後に bounce の宛先へ変える
// 知らせが SQS → Go の表に入るまで待ってから開く（ステップ3 で bounce 約 2 秒、苦情約 5 秒）
import { chromium } from "playwright";

const WEB = "http://localhost:8100";
const run = Date.now() % 100000;
const sleep = (ms) => new Promise((ok) => setTimeout(ok, ms));

async function register(page, name, email) {
  await page.goto(`${WEB}/register`);
  await page.fill("input[name=name]", name);
  await page.fill("input[name=displayName]", name);
  await page.fill("input[name=email]", email);
  await page.fill("input[name=password]", `${name} rides the night ferry home`);
  await page.click("button:has-text('登録する')");
  await page.waitForURL(`${WEB}/`);
}

async function emailCard(page) {
  await page.goto(`${WEB}/settings`);
  const card = page.locator(".card", { hasText: "確かめたメール" }).first(); // Suspense の中で後から出る
  await card.waitFor();
  return (await card.innerText()).replace(/\s*\n\s*/g, " / ");
}

const browser = await chromium.launch();
for (const [label, local, wait] of [["a 普通", "success", 3000], ["b bounce", "bounce", 6000], ["c 苦情", "complaint", 10000]]) {
  const name = `s4${label[0]}${run}`;
  const page = await (await browser.newContext()).newPage();
  await register(page, name, `${local}+${name}@simulator.amazonses.com`);
  await sleep(wait);
  console.log(`${label}: ${await emailCard(page)}`);
}
// d: 普通の宛先で登録した後、bounce の宛先に変える（変更のフォームから）
{
  const name = `s4d${run}`;
  const page = await (await browser.newContext()).newPage();
  await register(page, name, `success+${name}@simulator.amazonses.com`);
  await page.goto(`${WEB}/settings`);
  const form = page.locator("form:has(input[name=email])").first();
  await form.locator("input[name=email]").fill(`bounce+${name}@simulator.amazonses.com`);
  await form.locator("input[name=password]").fill(`${name} rides the night ferry home`);
  await form.locator("button").first().click();
  await sleep(6000);
  console.log(`d 変更で bounce: ${await emailCard(page)}`);
  await page.screenshot({ path: "step4-settings.png", fullPage: false });
}
await browser.close();
