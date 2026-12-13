// ステップ1: 3 つのブラウザで「メディアの広告を押す → すぐ買う」を通し、(a)(b)(c) の方式ごとに成果がメディアにつながったかを見る
import { chromium, webkit, firefox } from 'playwright';

const ledger = async (path = '/ledger') => (await fetch(`http://127.0.0.1:8081${path}`)).json();
// Playwright の Firefox は既定で cookie をサイトごとに分けない。本物の Firefox の既定（Total Cookie Protection、cookieBehavior=5）を付けた形も測る
export const FIREFOX_TCP = { 'network.cookie.cookieBehavior': 5 };
export const launch = (type, prefs) => type.launch({ proxy: { server: 'http://127.0.0.1:8080' }, firefoxUserPrefs: prefs });
export const BROWSERS = [['chromium', chromium], ['webkit', webkit], ['firefox（Playwright の既定）', firefox], ['firefox（cookieBehavior=5）', firefox, FIREFOX_TCP]];

export async function clickAndBuy(context) {
  const page = await context.newPage();
  await page.goto('https://media.test/');
  await Promise.all([page.waitForURL(/shop\.test\/lp/), page.click('#ad')]);
  await page.waitForLoadState('networkidle');
  await Promise.all([page.waitForURL(/thanks/), page.click('#buy')]);
  await page.waitForLoadState('networkidle');
  const order = new URL(page.url()).searchParams.get('order');
  await page.close();
  return order;
}

if (import.meta.url === `file://${process.argv[1]}`) {
  await ledger('/reset');
  const rows = [];
  for (const [name, type, prefs] of BROWSERS) {
    const browser = await launch(type, prefs);
    const context = await browser.newContext({ ignoreHTTPSErrors: true });
    const order = await clickAndBuy(context);
    const conv = (await ledger()).conversions.filter((c) => c.order === order);
    const by = (m) => conv.find((c) => c.method === m);
    const mark = (c) => (c?.media ? `付いた（${c.media}）` : 'なし');
    rows.push({ browser: `${name} ${browser.version()}`, '(a) ASP の cookie': mark(by('a')), '(a) cookie を送った': by('a')?.cookieHeader ?? false,
      '(b) お店の JS の cookie': mark(by('b')), '(c) サーバーの cookie＋S2S': mark(by('c')) });
    await browser.close();
  }
  console.table(rows);
}
