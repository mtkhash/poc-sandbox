// Yjs のメモ帳を、ステップ1・2と同じ打ち方で崩す（day39 ステップ3）。段落はここでは行。
// 使い方: node step3/race.mjs [URL]（サーバーは別に立てておく）
import { chromium } from "playwright";

const URL = process.argv[2] ?? "http://localhost:8039";
const N = 20;
const KEY_DELAY = 50;
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const count = (s, ch) => [...s].filter((c) => c === ch).length;

async function open(browser, name) {
  const page = await browser.newPage();
  await page.goto(`${URL}/?name=${name}&caret=${process.env.CARET ?? "rel"}`);
  await page.waitForFunction(() => document.getElementById("status").textContent.startsWith("接続済み"));
  return page;
}

// line 行目（1から）の末尾にカーソルを置く
async function endOfLine(page, line) {
  await page.focus("#memo");
  await page.evaluate((line) => {
    const ta = document.getElementById("memo");
    const lines = ta.value.split("\n");
    const pos = lines.slice(0, line).reduce((n, l) => n + l.length + 1, 0) - 1;
    ta.setSelectionRange(pos, pos);
    ta.dispatchEvent(new Event("keyup"));
  }, line);
}

async function run(label, seed, body) {
  await fetch(`${URL}/reset`, { method: "POST", body: seed });
  const browser = await chromium.launch();
  const a = await open(browser, "A");
  const b = await open(browser, "B");
  const note = (await body(a, b)) ?? "";
  await sleep(1500);
  const [ta, tb] = [await a.inputValue("#memo"), await b.inputValue("#memo")];
  const server = await (await fetch(`${URL}/state`)).json();
  await browser.close();
  const same = ta === tb && tb === server.text;
  console.log(
    `${label}: サーバー=${JSON.stringify(server.text)} a=${count(server.text, "a")} b=${count(server.text, "b")} ` +
      `更新${server.updates}回 ${server.bytes}B 3か所の一致=${same}${same ? "" : ` A=${JSON.stringify(ta)} B=${JSON.stringify(tb)}`} ${note}`,
  );
}

const type = (page, ch, n = N) => page.keyboard.type(ch.repeat(n), { delay: KEY_DELAY });

await run("別の行", "\n", async (a, b) => {
  await Promise.all([endOfLine(a, 1), endOfLine(b, 2)]);
  await Promise.all([type(a, "a"), type(b, "b")]);
});

await run("同じ行", "", async (a, b) => {
  await Promise.all([endOfLine(a, 1), endOfLine(b, 1)]);
  await Promise.all([type(a, "a"), type(b, "b")]);
});

await run("同時に行を足す", "top", async (a, b) => {
  await Promise.all([endOfLine(a, 1), endOfLine(b, 1)]);
  await Promise.all([a.keyboard.press("Enter"), b.keyboard.press("Enter")]);
  await Promise.all([type(a, "a", 5), type(b, "b", 5)]);
});

await run("消す×書く", "top\nmiddle\nend", async (a, b) => {
  await endOfLine(b, 2);
  const typing = type(b, "b");
  await sleep(300);
  // A は、その時に見えている2行目を改行ごと選んで消す
  const seen = await a.evaluate(() => {
    const ta = document.getElementById("memo");
    const [first, second] = ta.value.split("\n");
    ta.focus();
    ta.setSelectionRange(first.length + 1, first.length + 1 + second.length + 1);
    return second;
  });
  await a.keyboard.press("Backspace");
  await typing;
  return `A が消した2行目=${JSON.stringify(seen)}`;
});

await run("プレゼンス", "\n", async (a, b) => {
  await endOfLine(b, 2);
  const t0 = Date.now();
  await a.waitForFunction(() => document.getElementById("peers").textContent.includes("B"));
  return `A に見えるまで ${Date.now() - t0}ms「${await a.textContent("#peers")}」`;
});
