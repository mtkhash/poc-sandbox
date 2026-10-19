// day25 ステップ6: エラーの時に、利用者に何が見えるかを確かめる
// node step6.mjs login            … carol でログインし、Cookie を state.json に保存
// node step6.mjs view <パス>      … 画面の見出し・エラーの表示・状態コードを出す
// node step6.mjs post <本文>      … 投稿して、フォームに出た文を出す
// node step6.mjs post-raw <本文>  … ブラウザの maxlength を外してから投稿する（ブラウザでの確かめを通らない場合。Go が守るか）
import net from "node:net";
import { chromium } from "playwright";
net.createServer((c) => {
  const up = net.connect(8100, "host.docker.internal");
  for (const s of [c, up]) s.on("error", () => { c.destroy(); up.destroy(); });
  c.pipe(up).pipe(c);
}).listen(8100, "127.0.0.1");
const APP = "http://localhost:8100";
const [cmd, arg] = process.argv.slice(2);
const b = await chromium.launch();
const ctx = await b.newContext(cmd === "login" ? {} : { storageState: "state.json" });
const p = await ctx.newPage();
const errors = [];
p.on("pageerror", (e) => errors.push(e.message.slice(0, 120)));
p.on("console", (m) => { if (m.type() === "error") errors.push(m.text().slice(0, 120)); });

if (cmd === "login") {
  await p.goto(`${APP}/login`);
  await p.fill('input[name="name"]', "carol");
  await p.fill('input[name="password"]', "carol-password-1");
  await p.click("button:has-text('ログイン')");
  await p.waitForURL(`${APP}/`);
  await ctx.storageState({ path: "state.json" });
  console.log("  ログインした");
} else if (cmd === "view") {
  const r = await p.goto(`${APP}${arg}`);
  await p.waitForLoadState("networkidle");
  const text = (await p.locator("body").innerText()).replace(/\s+/g, " ").slice(0, 160);
  console.log(`  ${r.status()} ${new URL(p.url()).pathname} | ${text}`);
} else if (cmd === "post" || cmd === "post-raw") {
  await p.goto(APP);
  if (!(await p.locator('textarea[name="body"]').count())) {
    console.log(`  投稿の欄がない | 画面: ${(await p.locator("body").innerText()).replace(/\s+/g, " ").slice(0, 120)}`);
    await b.close();
    process.exit(0);
  }
  if (cmd === "post-raw") await p.locator('textarea[name="body"]').evaluate((el) => el.removeAttribute("maxlength"));
  await p.fill('textarea[name="body"]', arg);
  console.log(`  入れた文字数: ${(await p.inputValue('textarea[name="body"]')).length}`);
  await p.click("button:has-text('投稿する')");
  await p.waitForTimeout(1500);
  const shown = await p.locator("form .error").allInnerTexts();
  const main = (await p.locator("body").innerText()).replace(/\s+/g, " ").slice(0, 100);
  console.log(`  フォームの表示: ${JSON.stringify(shown)} | 画面: ${main}`);
}
if (errors.length) console.log("  ブラウザのエラー:", errors.slice(0, 2));
await b.close();
process.exit(0);
