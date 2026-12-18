// ブロックごとの後勝ちを、ステップ1と同じ打ち方で崩す（day39 ステップ2）。
// 使い方: node step2/race.mjs [URL]（サーバーは別に立てておく）
import { chromium } from "playwright";

const URL = process.argv[2] ?? "http://localhost:8039";
const N = 20;
const KEY_DELAY = 50;
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const count = (blocks, ch) => [...blocks.join("")].filter((c) => c === ch).length;

async function open(browser) {
  const page = await browser.newPage();
  await page.goto(URL);
  await page.waitForFunction(() => document.getElementById("status").textContent.startsWith("接続済み"));
  return page;
}
const texts = (page) => page.$$eval("#doc textarea", (tas) => tas.map((t) => t.value));
const at = async (page, id) => {
  await page.click(`textarea[data-id="${id}"]`);
  await page.keyboard.press("End");
};

async function run(label, seed, body) {
  await fetch(`${URL}/reset`, { method: "POST", body: JSON.stringify(seed) });
  const browser = await chromium.launch();
  const a = await open(browser);
  const b = await open(browser);
  const note = (await body(a, b)) ?? "";
  await sleep(1500); // 配り終わるのを待つ
  const [ta, tb] = [await texts(a), await texts(b)];
  const server = await (await fetch(`${URL}/state`)).json();
  const ts = server.blocks.map((x) => x.text);
  await browser.close();
  const same = JSON.stringify(ta) === JSON.stringify(tb) && JSON.stringify(tb) === JSON.stringify(ts);
  console.log(
    `${label}: サーバー=${JSON.stringify(ts)} a=${count(ts, "a")} b=${count(ts, "b")} ` +
      `捨てた書き込み=${server.dropped} 3か所の一致=${same}${same ? "" : ` A=${JSON.stringify(ta)} B=${JSON.stringify(tb)}`} ${note}`,
  );
}

const typeIn = async (page, id, ch, n = N) => {
  await at(page, id);
  await page.keyboard.type(ch.repeat(n), { delay: KEY_DELAY });
};

await run("別の段落", ["", ""], async (a, b) => {
  await Promise.all([typeIn(a, "b1", "a"), typeIn(b, "b2", "b")]);
});

await run("同じ段落", [""], async (a, b) => {
  await Promise.all([typeIn(a, "b1", "a"), typeIn(b, "b1", "b")]);
});

await run("同時に段落を足す", ["top"], async (a, b) => {
  await Promise.all([at(a, "b1"), at(b, "b1")]);
  await Promise.all([a.keyboard.press("Enter"), b.keyboard.press("Enter")]);
  await sleep(1000); // 足した段落が戻ってきてフォーカスが移るのを待つ
  await Promise.all([
    a.keyboard.type("a".repeat(5), { delay: KEY_DELAY }),
    b.keyboard.type("b".repeat(5), { delay: KEY_DELAY }),
  ]);
});

await run("消す×書く", ["top", ""], async (a, b) => {
  await Promise.all([at(a, "b2"), at(b, "b2")]);
  await sleep(300);
  // B は b2 にいるまま打ち続ける（消えた後の打鍵は行き先がない）
  await Promise.all([a.keyboard.press("Backspace"), b.keyboard.type("b".repeat(N), { delay: KEY_DELAY })]);
});

await run("プレゼンス", ["", ""], async (a, b) => {
  await at(b, "b2");
  const t0 = Date.now();
  await a.waitForFunction(() => document.querySelector('textarea[data-id="b2"]').parentElement.classList.contains("peer"));
  const label = await a.$eval('textarea[data-id="b2"] + .peers', (s) => s.textContent);
  return `A に見えるまで ${Date.now() - t0}ms「${label}」`;
});
