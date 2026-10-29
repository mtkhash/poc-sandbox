// 2つのタブで同時に打ち、何文字残るかを数える（day39 ステップ1）。
// 使い方: node step1/race.mjs [URL]（サーバーは別に立てておく）
import { chromium } from "playwright";

const URL = process.argv[2] ?? "http://localhost:8039";
const N = 20;
const KEY_DELAY = 50;

const count = (s, ch) => [...s].filter((c) => c === ch).length;

async function open(browser) {
  const page = await browser.newPage();
  await page.goto(URL);
  await page.waitForFunction(() => document.getElementById("status").textContent === "接続済み");
  await page.click("#memo");
  return page;
}

async function run(label, typeBoth) {
  await fetch(`${URL}/reset`, { method: "POST" });
  const browser = await chromium.launch();
  const [a, b] = [await open(browser), await open(browser)];
  await typeBoth(a, b);
  await new Promise((r) => setTimeout(r, 1000)); // 配り終わるのを待つ
  const ta = await a.inputValue("#memo");
  const tb = await b.inputValue("#memo");
  const server = await (await fetch(`${URL}/state`)).json();
  await browser.close();
  console.log(
    `${label}: A=${JSON.stringify(ta)} B=${JSON.stringify(tb)}\n` +
      `  サーバー a=${count(server.text, "a")}/${N} b=${count(server.text, "b")}/${N} ` +
      `書き込み${server.writes}回 タブの一致=${ta === tb && tb === server.text}`,
  );
}

await run("交互", async (a, b) => {
  await a.keyboard.type("a".repeat(N), { delay: KEY_DELAY });
  await new Promise((r) => setTimeout(r, 500));
  await b.keyboard.press("End");
  await b.keyboard.type("b".repeat(N), { delay: KEY_DELAY });
});

await run("同時", async (a, b) => {
  await Promise.all([
    a.keyboard.type("a".repeat(N), { delay: KEY_DELAY }),
    b.keyboard.type("b".repeat(N), { delay: KEY_DELAY }),
  ]);
});
