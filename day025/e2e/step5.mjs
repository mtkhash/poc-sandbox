// day25 ステップ5: BFF の Server Action（updateTag）だけで、作り置きが消えるかを確かめる（Go からの知らせは止めて流す）
import net from "node:net";
import { chromium } from "playwright";
net.createServer((c) => {
  const up = net.connect(8100, "host.docker.internal");
  for (const s of [c, up]) s.on("error", () => { c.destroy(); up.destroy(); });
  c.pipe(up).pipe(c);
}).listen(8100, "127.0.0.1");
const APP = "http://localhost:8100";
// ログインしていない人の画面（作り置きから出る部分）
async function anon(name) {
  const html = await (await fetch(`${APP}/u/${name}`)).text();
  return `表示名「${html.match(/<h1>([^<]*)/)?.[1].trim()}」/ 投稿 ${(html.match(/<p class="post-body">/g) ?? []).length}件 / 🔒 ${html.includes('<p class="card muted">🔒') ? 1 : 0}`;
}
console.log("  前:", await anon("u02"));
const b = await chromium.launch();
const p = await b.newPage();
await p.goto(`${APP}/login`);
await p.fill('input[name="name"]', "u02");
await p.fill('input[name="password"]', "u02-password-1");
await p.click("button:has-text('ログイン')");
await p.waitForURL(`${APP}/`);
await p.goto(`${APP}/settings`);
await p.fill('input[name="displayName"]', "ユーザー02（鍵）");
await p.check('input[name="isPrivate"]');
await p.click("button:has-text('保存する')");
await p.locator(".ok").waitFor();
const t0 = Date.now();
console.log(`  保存の直後（${Date.now() - t0}ms）:`, await anon("u02"));
await p.goto(`${APP}/u/u02`);
console.log("  本人の画面:", await p.locator("h1").textContent());
// 元に戻す
await p.goto(`${APP}/settings`);
await p.fill('input[name="displayName"]', "ユーザー02");
await p.uncheck('input[name="isPrivate"]');
await p.click("button:has-text('保存する')");
await p.locator(".ok").waitFor();
console.log("  戻した直後:", await anon("u02"));
await b.close();
process.exit(0);
