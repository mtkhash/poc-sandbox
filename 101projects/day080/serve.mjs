// dist/ を gzip で返すだけのサーバー（day50 の serve.mjs に gzip を足した形。転送量を本番に近づける）
import { createServer } from 'node:http';
import { readFile } from 'node:fs/promises';
import { extname, join, normalize } from 'node:path';
import { gzipSync } from 'node:zlib';

const root = new URL('./dist', import.meta.url).pathname;
const types = { '.html': 'text/html; charset=utf-8', '.js': 'text/javascript', '.css': 'text/css', '.woff2': 'font/woff2', '.svg': 'image/svg+xml' };
const port = Number(process.env.PORT ?? 8080);
const cache = new Map();

createServer(async (req, res) => {
  let path = normalize(decodeURIComponent(new URL(req.url, 'http://x').pathname));
  if (path.endsWith('/')) path += 'index.html';
  try {
    const type = types[extname(path)] ?? 'application/octet-stream';
    const zip = /text|svg/.test(type) || type.endsWith('javascript');
    let body = cache.get(path);
    if (!body) { body = await readFile(join(root, path)); if (zip) body = gzipSync(body, { level: 9 }); cache.set(path, body); }
    res.writeHead(200, { 'content-type': type, ...(zip && { 'content-encoding': 'gzip' }), 'cache-control': 'no-store' });
    res.end(body);
  } catch {
    res.writeHead(404).end();
  }
}).listen(port, () => console.log(`http://localhost:${port}/`));
