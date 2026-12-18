// day57: 画面から load0001 でログインして、BFF の Cookie（Cookie ヘッダーの値）を標準出力に出す。day056/lab/lib.mjs の cookie() と同じ
// node_modules は day056/lab のもの（playwright）を使う: ln -s ../../day056/lab/node_modules node_modules
import { chromium } from "playwright";

const WEB = process.env.WEB || "http://localhost:8100";
const name = process.argv[2] || "load0001";
const browser = await chromium.launch();
const page = await browser.newPage();
await page.goto(`${WEB}/login`);
await page.fill('input[name="name"]', name);
await page.fill('input[name="password"]', "load-password-day57-xyz");
await page.click('button:has-text("ログイン")');
await page.waitForURL(`${WEB}/`);
const c = await page.context().cookies();
await browser.close();
process.stdout.write(c.map((x) => `${x.name}=${x.value}`).join("; "));
