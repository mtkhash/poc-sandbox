// format: pdf の文書を、HTML から Chromium で PDF に印刷する（day65 ステップ1）
// 正解のテキストとして、同じ HTML の innerText も残す
import { mkdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { marked } from 'marked'
import { chromium } from 'playwright'
import { DIR, loadDocs, label } from './docs.mjs'

const css = `
  @page { size: A4; margin: 22mm 18mm; }
  body { font-family: "Hiragino Mincho ProN", serif; font-size: 11pt; line-height: 1.8; }
  h1 { font-size: 18pt; } h2 { font-size: 13pt; margin-top: 1.2em; } h3 { font-size: 11pt; }
  table { border-collapse: collapse; margin: .6em 0; }
  th, td { border: 1px solid #444; padding: 2px 6px; font-size: 10pt; }
  .two-column main { column-count: 2; column-gap: 10mm; }
  .two-column h1 { column-span: all; }
`
const header = (doc) => `<div style="font-size:8pt;width:100%;padding:0 18mm;display:flex;justify-content:space-between">
  <span>Example Holdings 株式会社</span><span>${label(doc)}</span></div>`
const footer = (doc) => `<div style="font-size:8pt;width:100%;padding:0 18mm;display:flex;justify-content:space-between">
  <span>${doc.title}</span><span><span class="pageNumber"></span> / <span class="totalPages"></span></span></div>`

mkdirSync(join(DIR, 'out/pdf'), { recursive: true })
mkdirSync(join(DIR, 'out/truth'), { recursive: true })
const browser = await chromium.launch()
const page = await browser.newPage()
for (const doc of loadDocs().filter((d) => d.format === 'pdf')) {
  const html = `<!doctype html><html lang="ja"><head><meta charset="utf-8"><style>${css}</style></head>
    <body class="${doc.layout ?? ''}"><main>${marked.parse(doc.md)}</main></body></html>`
  await page.setContent(html)
  writeFileSync(join(DIR, 'out/truth', `${doc.id}.txt`), await page.evaluate(() => document.body.innerText))
  await page.pdf({
    path: join(DIR, 'out/pdf', `${doc.id}.pdf`),
    displayHeaderFooter: true,
    headerTemplate: header(doc),
    footerTemplate: footer(doc),
    printBackground: true,
  })
  console.log(doc.id)
}
await browser.close()
