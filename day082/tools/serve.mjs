// 静的ファイルのサーバー。node tools/serve.mjs <dist> <port> [--spa]
// --spa: ファイルがない URL にも index.html を 200 で返す（SPA の普通の設定）
import { createServer } from 'node:http';
import { readFile, stat } from 'node:fs/promises';
import { join, extname } from 'node:path';
const [dir, port, mode] = process.argv.slice(2);
const types = { '.html': 'text/html; charset=utf-8', '.js': 'text/javascript', '.css': 'text/css', '.xml': 'application/xml', '.txt': 'text/plain; charset=utf-8', '.png': 'image/png', '.svg': 'image/svg+xml', '.json': 'application/json' };
async function file(p) { try { const s = await stat(p); return s.isDirectory() ? file(join(p, 'index.html')) : p; } catch { return null; } }
createServer(async (req, res) => {
  const path = decodeURIComponent(new URL(req.url, 'http://x').pathname);
  let p = await file(join(dir, path));
  let status = 200;
  if (!p && mode === '--spa') p = join(dir, 'index.html');
  if (!p) { status = 404; p = await file(join(dir, '404.html')); }
  res.writeHead(status, { 'content-type': types[extname(p ?? '.txt')] ?? 'application/octet-stream' });
  res.end(p ? await readFile(p) : 'not found');
}).listen(Number(port), '127.0.0.1', () => console.log(`${dir} → http://127.0.0.1:${port} ${mode ?? ''}`));
