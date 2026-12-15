// day88 ステップ5（実験用）: Expo Updates protocol v1 の小さな更新サーバー（コード署名なし）。
// expo の custom-expo-updates-server の例に倣い、`npx expo export -p ios` の書き出し（dist）を 1 つ置いて返すだけ。
// 使い方: node updates-server/server.mjs <dist のフォルダー|none> [runtimeVersion]   （127.0.0.1:8188）
//   GET /api/manifest … アプリの runtimeVersion と、置いた更新の runtimeVersion が合えば manifest、なければ 204（更新なし）
//   FORCE=1 … runtimeVersion が合わなくても manifest を返す（アプリ側が断るかを見る）
//   GET /assets?f=…   … dist の中のファイル（バンドル・画像）
// 要求は 1 行 1 件の JSON で標準出力に出す（時刻・道・ヘッダーの要点）
import http from 'node:http';
import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';

const dist = process.argv[2] === 'none' ? null : path.resolve(process.argv[2] ?? 'dist');
const rv = process.argv[3] ?? 'day88-1';
const PORT = 8188;
const base = `http://127.0.0.1:${PORT}`;

const b64url = (buf) => crypto.createHash('sha256').update(buf).digest('base64url');
const md5 = (buf) => crypto.createHash('md5').update(buf).digest('hex');

function manifest() {
  const meta = JSON.parse(fs.readFileSync(path.join(dist, 'metadata.json'), 'utf8'));
  const ios = meta.fileMetadata.ios;
  const bundle = fs.readFileSync(path.join(dist, ios.bundle));
  const assets = ios.assets.map((a) => {
    const buf = fs.readFileSync(path.join(dist, a.path));
    return { hash: b64url(buf), key: md5(buf), fileExtension: `.${a.ext}`, contentType: 'application/octet-stream', url: `${base}/assets?f=${encodeURIComponent(a.path)}` };
  });
  const stat = fs.statSync(path.join(dist, 'metadata.json'));
  // id は書き出しの中身から決める（同じ書き出しなら同じ id）
  const h = crypto.createHash('sha256').update(bundle).update(rv).digest('hex');
  const id = `${h.slice(0, 8)}-${h.slice(8, 12)}-4${h.slice(13, 16)}-8${h.slice(17, 20)}-${h.slice(20, 32)}`;
  return {
    id,
    createdAt: stat.mtime.toISOString(),
    runtimeVersion: rv,
    launchAsset: { hash: b64url(bundle), key: md5(bundle), fileExtension: '.bundle', contentType: 'application/javascript', url: `${base}/assets?f=${encodeURIComponent(ios.bundle)}` },
    assets,
    metadata: {},
    extra: {},
  };
}

http.createServer((req, res) => {
  const u = new URL(req.url, base);
  const log = { t: Date.now(), path: u.pathname, f: u.searchParams.get('f') ?? undefined, rv: req.headers['expo-runtime-version'], cur: req.headers['expo-current-update-id'], embedded: req.headers['expo-embedded-update-id'], proto: req.headers['expo-protocol-version'] };
  if (u.pathname === '/api/manifest') {
    if (!dist || (req.headers['expo-runtime-version'] !== rv && !process.env.FORCE)) {
      log.status = 204;
      res.writeHead(204, { 'expo-protocol-version': '1', 'cache-control': 'private, max-age=0' });
      res.end();
    } else {
      const m = manifest();
      log.status = 200; log.id = m.id;
      res.writeHead(200, { 'content-type': 'application/expo+json', 'expo-protocol-version': '1', 'expo-sfv-version': '0', 'cache-control': 'private, max-age=0' });
      res.end(JSON.stringify(m));
    }
  } else if (u.pathname === '/assets' && dist) {
    const p = path.join(dist, u.searchParams.get('f') ?? '');
    if (!p.startsWith(dist) || !fs.existsSync(p)) { log.status = 404; res.writeHead(404); res.end(); }
    else { const buf = fs.readFileSync(p); log.status = 200; log.bytes = buf.length; res.writeHead(200, { 'content-type': p.endsWith('.hbc') || p.endsWith('.js') ? 'application/javascript' : 'application/octet-stream' }); res.end(buf); }
  } else { log.status = 404; res.writeHead(404); res.end(); }
  console.log(JSON.stringify(log));
}).listen(PORT, '127.0.0.1', () => console.error(`updates-server ${base} dist=${dist} rv=${rv}`));
