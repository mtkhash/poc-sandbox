// day71 ステップ4: 同じページで画面を3回取る（直後・6秒後）と、ブラウザからのストリーム（サーバー・双方向）。
// プリフライトの数は中継（:8171）で数える
import { chromium } from "playwright";

const browser = await chromium.launch();
const ctx = await browser.newContext();
const page = await ctx.newPage();
await page.goto("http://localhost:5173/");
await page.waitForFunction(() => document.getElementById("out")?.textContent === "ready");
const count = async () => (await fetch("http://127.0.0.1:8171/__count")).json();

await count();
for (const [label, wait] of [["1回目", 0], ["直後の2回目", 0], ["6秒後の3回目", 6000]]) {
  await page.waitForTimeout(wait);
  const r = await page.evaluate(() => window.screen("post"));
  console.log(`A（POST）${label}: ${r.ms.toFixed(0)}ms`, JSON.stringify(await count()));
}

// サーバーストリーム: 待っている間に node から投稿を1件作る（Connect の JSON をただの fetch で）
for (const mode of ["post", "grpcweb"]) {
  const p = page.evaluate((m) => window.watchFirst(m, 3000), mode);
  await page.waitForTimeout(300);
  await fetch("http://127.0.0.1:8071/board.v1.BoardService/CreatePost", {
    method: "POST", headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ title: `browser watch ${mode}`, body: "本文", authorName: "browser" }),
  });
  console.log(`WatchPosts（${mode}）:`, JSON.stringify(await p));
}
const postId = (await (await fetch("http://127.0.0.1:8071/board.v1.BoardService/ListPosts", {
  method: "POST", headers: { "Content-Type": "application/json" }, body: '{"pageSize":1}',
})).json()).posts[0].id;
for (const mode of ["post", "grpcweb"]) {
  console.log(`CommentStream（${mode}）:`, JSON.stringify(await page.evaluate(([m, id]) => window.bidi(m, id), [mode, postId])));
}
console.log("中継で数えたもの:", JSON.stringify(await count()));
await browser.close();
