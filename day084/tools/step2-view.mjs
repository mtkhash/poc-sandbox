// 下書きのプレビューを、ログインしたブラウザで開き、太字になった文字と画面写真を取る（day84 ステップ2）
import { chromium } from 'playwright';
const [id, out] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage();
await page.goto('http://localhost:8084/wp-login.php');
await page.fill('#user_login', 'admin');
await page.fill('#user_pass', process.env.WP_ADMIN_PASSWORD);
await Promise.all([page.waitForLoadState('domcontentloaded'), page.click('#wp-submit')]);
await page.waitForTimeout(1000);
await page.goto(`http://localhost:8084/?p=${id}&preview=true`);
// <b> の中に入った文字を、出てくる順に拾う（閉じ忘れの <b> がどこまで広がるか）
const bold = await page.evaluate(() => {
  const out = [];
  const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  while (walker.nextNode()) {
    const t = walker.currentNode.textContent.trim();
    const el = walker.currentNode.parentElement;
    if (t && el.closest('b') && el.tagName !== 'SCRIPT') out.push(`${el.tagName}: ${t.slice(0, 40)}`);
  }
  return out;
});
console.log(bold.join('\n'));
await page.screenshot({ path: out, fullPage: true });
await browser.close();
