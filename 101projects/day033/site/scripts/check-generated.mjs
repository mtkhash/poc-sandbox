// npm run gen-api の後に、docs/api/ がコミット済みと同じ中身かを確かめる
// *.api.mdx の frontmatter の `api:` は、操作の定義を zlib で圧縮した base64。圧縮の出力は Node のバージョンで変わるので、
// 文字列のまま比べずに、展開した JSON で比べる（それ以外の行・ファイルは文字列で比べる）
import { execFileSync } from 'node:child_process';
import { inflateSync } from 'node:zlib';
import { readFileSync } from 'node:fs';

const git = (...args) => execFileSync('git', args, { encoding: 'utf8', maxBuffer: 64 * 1024 * 1024 });

// 'api: <base64>' の行だけ、展開した JSON に置き換える
const normalize = (text) =>
  text
    .split('\n')
    .map((line) =>
      line.startsWith('api: ')
        ? 'api: ' + inflateSync(Buffer.from(line.slice(5).trim(), 'base64')).toString('utf8')
        : line,
    )
    .join('\n');

const changed = git('status', '--porcelain', '--', 'docs/api')
  .split('\n')
  .filter(Boolean)
  .map((l) => ({ code: l.slice(0, 2), path: l.slice(3) }));

const prefix = git('rev-parse', '--show-prefix').trim();
const real = [];
for (const { code, path } of changed) {
  // 追加・削除・名前の変更は、そのまま差分
  if (code !== ' M' || !path.endsWith('.api.mdx')) {
    real.push(`${code} ${path}`);
    continue;
  }
  // git status のパスは root から。今いる場所（day033/site）からのパスに直す。前置きは決め打ちせず git に聞く（day93 で 101projects/ の下に移した）
  const rel = path.startsWith(prefix) ? path.slice(prefix.length) : path;
  const committed = git('show', `HEAD:./${rel}`);
  if (normalize(committed) !== normalize(readFileSync(rel, 'utf8'))) real.push(`${code} ${path}`);
}

if (real.length > 0) {
  console.error('::error::docs/api が v2.yaml から作り直したものと違います。npm run gen-api して、コミットしてください');
  console.error(real.join('\n'));
  process.exit(1);
}
console.log(`docs/api はコミット済みと同じ中身です（圧縮の違いだけの ${changed.length} 件は無視）`);
