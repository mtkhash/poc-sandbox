// 復元したサイト(9090)を開き、最終 URL・画像が読めたか・スクショを取る（day84 ステップ5）
import { chromium } from 'playwright';
const [target, out] = process.argv.slice(2);
const b = await chromium.launch();
const p = await b.newPage();
// 下書きを見るためログイン（9090 側。ただしリダイレクトで 8084 に飛ぶ可能性あり）
await p.goto('http://localhost:9090/wp-login.php').catch(()=>{});
try { await p.fill('#user_login','admin'); await p.fill('#user_pass', process.env.WP_ADMIN_PASSWORD); await Promise.all([p.waitForLoadState('domcontentloaded'), p.click('#wp-submit')]); } catch(e){ console.log('login skip:', e.message.split('\n')[0]); }
const failed = [];
p.on('requestfailed', r => failed.push(r.url()));
await p.goto(target, { waitUntil:'domcontentloaded' }).catch(e=>console.log('goto:',e.message.split('\n')[0]));
await p.waitForTimeout(1500);
console.log('最終URL:', p.url());
const imgs = await p.evaluate(()=>[...document.images].map(i=>({src:i.src, w:i.naturalWidth})));
console.log('画像:', JSON.stringify(imgs));
console.log('取得失敗:', failed.filter(u=>u.includes('8084')||u.includes('9090')).slice(0,5));
await p.screenshot({ path: out, fullPage: true });
await b.close();
