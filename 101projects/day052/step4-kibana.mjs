// Kibana の Discover で ES|QL を動かし、画面を撮る。Playwright は day50 のものを使う
import { chromium } from '../day050/node_modules/playwright/index.mjs'

const esql = 'FROM chunks | STATS chunks = COUNT(*) BY day | SORT chunks DESC | LIMIT 10'
const url = `http://localhost:5652/app/discover#/?_g=(time:(from:now-15y,to:now))&_a=(dataSource:(type:esql),query:(esql:'${esql.replace(/'/g, "!'")}'))`
const browser = await chromium.launch()
const page = await browser.newPage({ viewport: { width: 1280, height: 800 } })
await page.goto(url, { waitUntil: 'domcontentloaded', timeout: 120000 })
await page.waitForTimeout(25000)
for (const name of ['Dismiss', 'Dismiss']) await page.getByRole('button', { name }).first().click({ timeout: 2000 }).catch(() => {})
await page.waitForTimeout(1500)
await page.screenshot({ path: process.env.SHOT ?? 'img/step4-kibana.png' })
console.log(await page.title())
await browser.close()
