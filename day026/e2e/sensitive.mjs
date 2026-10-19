// day26 ステップ5: 画面から登録・投稿・ログアウト・ログインを通し、トークン・Cookie・パスワードがトレースに載らないかを調べる元を作る
// docker run --rm -v "$PWD/e2e":/pw -w /pw mcr.microsoft.com/playwright:v1.64.1-noble sh -c 'npm i -s playwright@1.64.1 >/dev/null 2>&1 && node sensitive.mjs'
import net from "node:net";
import { chromium } from "playwright";

// Cookie は Secure なので、http で受け取れるのは localhost だけ。コンテナの localhost:8100 をホストの 8100 へ中継する（day25 の step2.mjs と同じ）
net.createServer((c) => {
  const up = net.connect(8100, "host.docker.internal");
  for (const s of [c, up]) s.on("error", () => { c.destroy(); up.destroy(); });
  c.pipe(up).pipe(c);
}).listen(8100, "127.0.0.1");
const APP = "http://localhost:8100";
const name = `t${Date.now() % 100000}`;
const password = `${name}-secret-pass-1`;

const browser = await chromium.launch();
const page = await (await browser.newContext()).newPage();
await page.goto(`${APP}/register`);
await page.fill('input[name="name"]', name);
await page.fill('input[name="displayName"]', `${name} さん`);
await page.fill('input[name="password"]', password);
await page.click("button:has-text('登録する')");
await page.waitForURL(`${APP}/`);
await page.fill('textarea[name="body"]', "トレースに載るか調べる投稿");
await page.click("button:has-text('投稿する')");
await page.waitForSelector("text=トレースに載るか調べる投稿");
const sid = (await page.context().cookies()).find((c) => c.name === "sid")?.value;
await page.click("button:has-text('ログアウト')");
await page.goto(`${APP}/login`);
await page.fill('input[name="name"]', name);
await page.fill('input[name="password"]', password);
await page.click("button:has-text('ログイン')");
await page.waitForURL(`${APP}/`);
const sid2 = (await page.context().cookies()).find((c) => c.name === "sid")?.value;
// 探す値を出す（ホストの側で Tempo の中身と突き合わせる）
console.log(JSON.stringify({ name, password, sid, sid2 }));
await browser.close();
process.exit(0);
