// day71 ステップ4: Chromium（Playwright）で、画面のデータを A（Connect POST）・B（Connect GET）・C（gRPC-Web）で取り、
// 時間・リクエストの数（プリフライトの OPTIONS を含む）を数える。各回、新しいコンテキスト（プリフライトの覚えも空）で。
// 前提: API :8071（cd api && go run .）、中継 :8171（go run ./cmd/relay）、画面 :5173（npm run dev）。web/ で node step4.mjs
import { chromium } from "playwright";

const N = Number(process.env.N ?? 10);
const modes = (process.argv[2] ?? "post,get,grpcweb").split(",");
const browser = await chromium.launch();

async function run(mode) {
  const ctx = await browser.newContext();
  const page = await ctx.newPage();
  await page.goto("http://localhost:5173/");
  await page.waitForFunction(() => document.getElementById("out")?.textContent === "ready");
  await fetch("http://127.0.0.1:8171/__count"); // 数を0に戻す
  const res = await page.evaluate((m) => window.screen(m), mode);
  // プリフライトは Playwright の request のイベントに出ないので、中継で数えたものを使う
  const c = await (await fetch("http://127.0.0.1:8171/__count")).json();
  await ctx.close();
  const options = c.OPTIONS ?? 0, get = c.GET ?? 0, post = c.POST ?? 0;
  return { ...res, total: options + get + post, options, get, post };
}

const median = (xs) => [...xs].sort((a, b) => a - b)[Math.floor(xs.length / 2)];
console.log("| 方式 | 中央値 ms | 最小 | 最大 | リクエスト | OPTIONS | GET | POST | 画面 |");
console.log("|---|---|---|---|---|---|---|---|---|");
let view0;
for (const mode of modes) {
  const rs = [];
  for (let i = 0; i < N; i++) rs.push(await run(mode));
  view0 ??= rs[0].view;
  const opts = rs.map((r) => r.options);
  console.log(`| ${mode} | ${median(rs.map((r) => r.ms)).toFixed(0)} | ${Math.min(...rs.map((r) => r.ms)).toFixed(0)} | ${Math.max(...rs.map((r) => r.ms)).toFixed(0)} | ${median(rs.map((r) => r.total))} | ${Math.min(...opts)}〜${Math.max(...opts)} | ${median(rs.map((r) => r.get))} | ${median(rs.map((r) => r.post))} | ${rs[0].posts}件・コメント${rs[0].comments}件・${rs.every((r) => r.view === view0) ? "同じ" : "違う"} |`);
}
await browser.close();
