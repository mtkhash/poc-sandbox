// day77 ステップ2: 画面から day77load でログインして、BFF の Cookie（Cookie ヘッダーの値）を出す（day057/lab/cookie.mjs と同じ。名前とパスワードだけ違う）
// 利用者は先に Go に直に作る: POST http://127.0.0.1:8101/users {"name":"day77load","password":"day77-load-password-xyz","displayName":"day77 負荷"}
// node_modules は day056/lab のもの（playwright）: ln -s ../../day056/lab/node_modules node_modules
import { chromium } from "playwright";

const WEB = process.env.WEB || "http://localhost:8100";
const browser = await chromium.launch();
const page = await browser.newPage();
await page.goto(`${WEB}/login`);
await page.fill('input[name="name"]', "day77load");
await page.fill('input[name="password"]', "day77-load-password-xyz");
await page.click('button:has-text("ログイン")');
await page.waitForURL(`${WEB}/`);
const c = await page.context().cookies();
await browser.close();
process.stdout.write(c.map((x) => `${x.name}=${x.value}`).join("; "));
