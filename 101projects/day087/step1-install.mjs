// day87 ステップ1: Chrome が SNS を「インストールできる」と見るか（CDP の Page.getInstallabilityErrors・getAppManifest）
import { chromium } from "playwright";
const browser = await chromium.launch();
const page = await browser.newPage();
await page.goto("http://localhost:8100/login");
await page.evaluate(() => navigator.serviceWorker.ready);
const cdp = await page.context().newCDPSession(page);
console.log("installabilityErrors:", JSON.stringify((await cdp.send("Page.getInstallabilityErrors")).installabilityErrors));
const m = await cdp.send("Page.getAppManifest");
console.log("manifest:", m.url, "errors:", JSON.stringify(m.errors));
await browser.close();
