// day25 ステップ2: BFF の画面を、ブラウザで端から端まで確かめる
// docker run --rm -v "$PWD/e2e":/pw -w /pw mcr.microsoft.com/playwright:v1.64.1-noble sh -c 'npm i -s playwright@1.64.1 >/dev/null 2>&1 && node step2.mjs'
import net from "node:net";
import { chromium } from "playwright";

// Cookie は Secure なので、http で受け取れるのは localhost だけ。コンテナの localhost:8100 をホストの 8100 へ中継する
net.createServer((c) => {
  const up = net.connect(8100, "host.docker.internal");
  for (const s of [c, up]) s.on("error", () => { c.destroy(); up.destroy(); }); // ブラウザが接続を切った時の ECONNRESET
  c.pipe(up).pipe(c);
}).listen(8100, "127.0.0.1");
const APP = "http://localhost:8100";

const browser = await chromium.launch();
async function user(name) {
  const ctx = await browser.newContext();
  const page = await ctx.newPage();
  const hosts = new Set();
  page.on("request", (r) => hosts.add(new URL(r.url()).host));
  page.on("pageerror", (e) => console.log(`  [${name}] ページのエラー:`, e.message));
  page.on("dialog", (d) => { console.log(`  [${name}] ダイアログが出た:`, d.message()); d.dismiss(); });
  await page.goto(`${APP}/register`);
  await page.fill('input[name="name"]', name);
  await page.fill('input[name="displayName"]', `${name} さん`);
  await page.fill('input[name="password"]', `${name}-password-1`);
  await page.click("button:has-text('登録する')");
  await page.waitForURL(`${APP}/`);
  return { ctx, page, hosts };
}
const texts = (p) => p.locator(".post-body").allTextContents();

console.log("== ログインしていない");
{
  const p = await browser.newPage();
  await p.goto(APP);
  console.log("  / を開くと:", new URL(p.url()).pathname);
  await p.close();
}

const alice = await user("alice");
const bob = await user("bob");
const carol = await user("carol");

console.log("== bob を鍵アカウントに");
await bob.page.goto(`${APP}/settings`);
await bob.page.check('input[name="isPrivate"]');
await bob.page.click("button:has-text('保存する')");
console.log("  ", await bob.page.locator(".ok").textContent());

console.log("== 投稿（alice は HTML を仕込む）");
for (const [u, body] of [[alice, 'alice です <img src=x onerror="alert(1)">'], [bob, "bob の鍵の投稿"]]) {
  await u.page.goto(APP);
  await u.page.fill('textarea[name="body"]', body);
  await u.page.click("button:has-text('投稿する')");
  await u.page.locator(".post-body", { hasText: body.slice(0, 5) }).waitFor();
}
console.log("  alice のタイムライン:", await texts(alice.page));
console.log("  空白だけの投稿:");
await alice.page.fill('textarea[name="body"]', "   ");
await alice.page.click("button:has-text('投稿する')");
console.log("    ", await alice.page.locator("form .error").first().textContent());

console.log("== carol が alice と bob をフォロー");
for (const who of ["alice", "bob"]) {
  await carol.page.goto(`${APP}/u/${who}`);
  await carol.page.click("button:has-text('フォローする')");
  await carol.page.locator("button", { hasText: /承認待ち|フォロー中/ }).waitFor();
  console.log(`  ${who}:`, await carol.page.locator(".profile button").textContent(), "/", (await carol.page.locator("main > p.card, .posts").first().textContent()).slice(0, 40));
}
await carol.page.goto(APP);
console.log("  carol のタイムライン（承認前）:", await texts(carol.page));

console.log("== bob が承認");
await bob.page.goto(`${APP}/requests`);
console.log("  承認待ち:", await bob.page.locator(".post b").allTextContents());
await bob.page.click("button:has-text('承認')");
await bob.page.locator("text=ありません").waitFor();
await carol.page.goto(APP);
console.log("  carol のタイムライン（承認後）:", await texts(carol.page));

console.log("== carol が bob の投稿にいいね");
const bobPost = carol.page.locator(".post", { hasText: "bob の鍵の投稿" });
await bobPost.locator("button").click();
await bobPost.locator("button.liked").waitFor();
console.log("  ボタン:", await bobPost.locator("button").textContent(), "aria-pressed:", await bobPost.locator("button").getAttribute("aria-pressed"));

console.log("== ブラウザに何があるか（carol）");
const cookies = await carol.ctx.cookies();
console.log("  Cookie:", cookies.map((c) => `${c.name}（${c.value.length}文字, httpOnly=${c.httpOnly}, secure=${c.secure}, sameSite=${c.sameSite}）`));
const html = await carol.page.content();
console.log("  ページに JWT（eyJ）が含まれるか:", html.includes("eyJ"), "/ 8101 が含まれるか:", html.includes("8101"));
console.log("  ブラウザが話した相手:", [...new Set([...alice.hosts, ...bob.hosts, ...carol.hosts])]);

console.log("== ログアウト");
await carol.page.click("button:has-text('ログアウト')");
await carol.page.waitForURL(`${APP}/login`);
await carol.page.goto(APP);
console.log("  / を開くと:", new URL(carol.page.url()).pathname, "/ Cookie:", (await carol.ctx.cookies()).length);

await browser.close();
process.exit(0);
