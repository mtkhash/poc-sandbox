// day94 ステップ1: 初めて開いた時の転送量を数える
// 使い方: node measure-transfer.mjs <ディレクトリ|URL> [...]
//   MOBILE=1 でスマホの幅（390px）にする。SHOW_ICON=1 は下の measure() を参照
//   ディレクトリを渡すと、gzip を返す小さな静的サーバーで配ってから開く（GitHub Pages と同じく gzip）
import { chromium } from "playwright";
import http from "node:http";
import fs from "node:fs";
import path from "node:path";
import zlib from "node:zlib";

const TYPES = { ".html": "text/html", ".css": "text/css", ".js": "text/javascript", ".svg": "image/svg+xml" };

function serve(dir) {
  return new Promise((resolve) => {
    const srv = http.createServer((req, res) => {
      let p = decodeURIComponent(new URL(req.url, "http://x").pathname);
      if (p.endsWith("/")) p += "index.html";
      const file = path.join(dir, p);
      if (!file.startsWith(dir) || !fs.existsSync(file)) return res.writeHead(404).end();
      const type = TYPES[path.extname(file)] ?? "application/octet-stream";
      const body = fs.readFileSync(file);
      if (type.startsWith("text/") || type.includes("svg")) {
        res.writeHead(200, { "content-type": type, "content-encoding": "gzip" });
        return res.end(zlib.gzipSync(body));
      }
      res.writeHead(200, { "content-type": type }).end(body);
    });
    srv.listen(0, "127.0.0.1", () => resolve(srv));
  });
}

async function measure(url) {
  const browser = await chromium.launch();
  const page = await (await browser.newContext({ viewport: process.env.MOBILE ? { width: 390, height: 844 } : { width: 1280, height: 800 } })).newPage();
  const cdp = await page.context().newCDPSession(page);
  await cdp.send("Network.enable");
  const reqs = new Map();
  cdp.on("Network.responseReceived", (e) => reqs.set(e.requestId, { url: e.response.url, type: e.type }));
  cdp.on("Network.loadingFinished", (e) => {
    const r = reqs.get(e.requestId);
    if (r) r.bytes = e.encodedDataLength;
  });
  await page.goto(url, { waitUntil: "networkidle" });
  // SHOW_ICON=1: 旧サイトのメニューのアイコン（作りかけで常に非表示）を表示させ、Material Symbols を取らせる
  if (process.env.SHOW_ICON) {
    await page.evaluate(() => document.querySelector(".menu")?.classList.remove("display-none"));
    await page.waitForLoadState("networkidle");
  }
  await page.waitForTimeout(500);
  await browser.close();
  const rows = [...reqs.values()].filter((r) => r.bytes !== undefined);
  return rows;
}

for (const arg of process.argv.slice(2)) {
  let url = arg;
  let srv;
  if (fs.existsSync(arg)) {
    srv = await serve(path.resolve(arg));
    url = `http://127.0.0.1:${srv.address().port}/`;
  }
  const rows = await measure(url);
  srv?.close();
  const total = rows.reduce((s, r) => s + r.bytes, 0);
  console.log(`\n## ${arg}  リクエスト ${rows.length} 件・合計 ${(total / 1024).toFixed(1)} KB`);
  for (const r of rows.sort((a, b) => b.bytes - a.bytes)) {
    const u = new URL(r.url);
    const name = u.host.startsWith("127.") ? u.pathname : u.host + u.pathname.slice(0, 50);
    console.log(`${(r.bytes / 1024).toFixed(1).padStart(9)} KB  ${r.type.padEnd(10)} ${name}`);
  }
}
