// ステップ2: 押してすぐ買った後、ブラウザが保存した cookie の期限（日数）を読む。
// 使い捨ての newContext と、ディスクに残す launchPersistentContext の両方
import { mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { BROWSERS, clickAndBuy, launch } from './step1.mjs';

const days = (c) => (c ? (c.expires < 0 ? 'セッション' : ((c.expires - Date.now() / 1000) / 86400).toFixed(2)) : 'なし');
const rows = [];
for (const [name, type, prefs] of BROWSERS.filter(([n]) => !n.includes('Playwright の既定'))) {
  for (const kind of ['newContext', 'persistent']) {
    let browser, context, dir;
    if (kind === 'newContext') { browser = await launch(type, prefs); context = await browser.newContext({ ignoreHTTPSErrors: true }); }
    else {
      dir = mkdtempSync(join(tmpdir(), 'day83-'));
      context = await type.launchPersistentContext(dir, { proxy: { server: 'http://127.0.0.1:8080' }, firefoxUserPrefs: prefs, ignoreHTTPSErrors: true });
    }
    await clickAndBuy(context);
    const all = await context.cookies();
    const get = (n) => all.find((c) => c.name === n);
    rows.push({ browser: name, kind, '(a) asp_click（asp.test・サーバー）': days(get('asp_click')), '(b) asp_cid（shop.test・JS）': days(get('asp_cid')), '(c) shop_cid（shop.test・サーバー）': days(get('shop_cid')) });
    await (browser ?? context).close();
    if (dir) rmSync(dir, { recursive: true, force: true });
  }
}
console.table(rows);
