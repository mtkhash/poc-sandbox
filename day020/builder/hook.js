// ビルドフック。POST /hook が来たら site/build.sh を走らせる（Netlify・Cloudflare Pages の Deploy Hook を手元で真似たもの）
import { spawn } from 'node:child_process';
import { createServer } from 'node:http';

const COALESCE = process.env.COALESCE !== '0';   // 0 にすると、来た数だけビルドする（比べる用）
let building = false;
let dirty = false;   // ビルドの最中に来た依頼。終わったら1回だけまとめてやり直す
let runs = 0;

function build() {
  building = true;
  dirty = false;
  const n = ++runs;
  const t0 = Date.now();
  const p = spawn('sh', ['build.sh'], { cwd: '/site', stdio: ['ignore', 'ignore', 'inherit'] });
  p.on('exit', (code) => {
    console.log(`build #${n} exit=${code} ${Date.now() - t0}ms`);
    building = false;
    if (dirty) build();
  });
}

createServer((req, res) => {
  if (req.method !== 'POST' || req.url !== '/hook') return res.writeHead(404).end();
  if (!COALESCE) build();
  else if (building) dirty = true;
  else build();
  res.writeHead(202).end();   // ビルドの終わりは待たない（投稿した人を待たせない）
}).listen(9000, () => console.log('hook on 9000'));
