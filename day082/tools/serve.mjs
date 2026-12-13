// 静的ファイルのサーバー。node tools/serve.mjs <dist> <port> [--spa|--spa-head]
// --spa: ファイルがない URL にも index.html を 200 で返す（SPA の普通の設定）
// --spa-head: 同じだが、/posts/<slug>/ なら index.html の <head> に記事の title・description・og:* を差し込む（day82 ステップ2 の B'。
//   本番ならエッジの関数や nginx の役。記事の一覧は content/posts を読む＝JS の中の一覧と二重に持つ）
import { createServer } from 'node:http';
import { readFile, stat } from 'node:fs/promises';
import { readdirSync, readFileSync } from 'node:fs';
import { join, extname } from 'node:path';
import { gzipSync } from 'node:zlib';
const [dir, port, mode] = process.argv.slice(2);
const types = { '.html': 'text/html; charset=utf-8', '.js': 'text/javascript', '.css': 'text/css', '.xml': 'application/xml', '.txt': 'text/plain; charset=utf-8', '.png': 'image/png', '.svg': 'image/svg+xml', '.json': 'application/json' };
const SITE = 'https://spa.example.test';
const meta = Object.fromEntries(readdirSync('content/posts').map((f) => {
  const raw = readFileSync(`content/posts/${f}`, 'utf8');
  return [f.replace('.md', ''), { title: raw.match(/^title: (.*)$/m)[1], description: raw.match(/^description: (.*)$/m)[1] }];
}));
const esc = (s) => s.replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]);
function injectHead(html, path) {
  const slug = path.match(/^\/posts\/([^/]+)\/$/)?.[1];
  const m = slug && meta[slug];
  if (!m) return html;
  const head = `<title>${esc(m.title)} | 手元メディア</title>
    <meta name="description" content="${esc(m.description)}" />
    <meta property="og:type" content="article" />
    <meta property="og:url" content="${SITE}/posts/${slug}/" />
    <meta property="og:title" content="${esc(m.title)}" />
    <meta property="og:description" content="${esc(m.description)}" />
    <meta property="og:image" content="${SITE}/og/${slug}.png" />
    <meta name="twitter:card" content="summary_large_image" />`;
  return html.replace(/<title>[^<]*<\/title>/, head);
}
async function file(p) { try { const s = await stat(p); return s.isDirectory() ? file(join(p, 'index.html')) : p; } catch { return null; } }
createServer(async (req, res) => {
  const path = decodeURIComponent(new URL(req.url, 'http://x').pathname);
  let p = await file(join(dir, path));
  let status = 200;
  if (!p && mode?.startsWith('--spa')) p = join(dir, 'index.html');
  if (!p) { status = 404; p = await file(join(dir, '404.html')); }
  let body = p ? await readFile(p) : Buffer.from('not found');
  if (p && mode === '--spa-head' && p.endsWith('index.html')) body = Buffer.from(injectHead(body.toString(), path));
  const headers = { 'content-type': types[extname(p ?? '.txt')] ?? 'application/octet-stream' };
  // 本番のホスティングと同じく、文字のものは gzip で送る（day82 ステップ5）
  if (/gzip/.test(req.headers['accept-encoding'] ?? '') && !/png/.test(headers['content-type'])) { body = gzipSync(body); headers['content-encoding'] = 'gzip'; }
  res.writeHead(status, headers);
  res.end(body);
}).listen(Number(port), '127.0.0.1', () => console.log(`${dir} → http://127.0.0.1:${port} ${mode ?? ''}`));
