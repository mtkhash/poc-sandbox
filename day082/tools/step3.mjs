// ステップ3: JSON-LD を JS なし・ありで読み、Google の推奨の項目を検査する。
// その後、題が </script><script>…</script> の記事を一時的に足してビルドし直し、仕込んだスクリプトが動くかを見る
import { readdirSync, readFileSync, writeFileSync, rmSync } from 'node:fs';
import { execSync } from 'node:child_process';
import { chromium } from 'playwright';
const sites = { A: 'http://127.0.0.1:4321', B: 'http://127.0.0.1:4322' };
const slugs = () => readdirSync('content/posts').map((f) => f.replace('.md', ''));
const blocks = (html) => [...html.matchAll(/<script type="application\/ld\+json">([\s\S]*?)<\/script>/g)].map((m) => m[1]);
function valid(html) {
  const items = [];
  for (const b of blocks(html)) { try { items.push(JSON.parse(b)); } catch { return false; } }
  const post = items.find((x) => x['@type'] === 'BlogPosting');
  const crumb = items.find((x) => x['@type'] === 'BreadcrumbList');
  const iso = /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d[+-]\d\d:\d\d$/;
  return !!(post && crumb && post.headline && /^https:\/\//.test(post.image?.[0]) && iso.test(post.datePublished) && iso.test(post.dateModified)
    && post.author?.name && crumb.itemListElement.every((e, i) => e.position === i + 1 && e.name && e.item));
}
const browser = await chromium.launch();
const rows = [];
for (const [name, base] of Object.entries(sites)) {
  let raw = 0, js = 0, bytes = 0;
  for (const s of slugs()) {
    const html = await (await fetch(`${base}/posts/${s}/`)).text();
    if (valid(html)) raw++;
    if (name === 'A') bytes += blocks(html).join('').length;
    const page = await browser.newPage();
    await page.goto(`${base}/posts/${s}/`, { waitUntil: 'networkidle' });
    if (valid(await page.content())) js++;
    await page.close();
  }
  rows.push({ site: name, 'JS なし': raw, 'JS あり': js, ...(name === 'A' ? { 'JSON-LD の字数（1 本）': Math.round(bytes / slugs().length) } : {}) });
}
console.table(rows);

// 題に </script> を含む記事
const evil = '</script><script>window.__pwned=1</script>';
writeFileSync('content/posts/script-tag.md', `---\ntitle: ${evil}\ndescription: 題に script を含む記事。\ndate: 2026-12-10\n---\n\n本文の目印 script-tag-body。\n`);
try {
  execSync('npm run build', { cwd: 'astro', stdio: 'ignore' });
  execSync('npm run build', { cwd: 'spa', stdio: 'ignore' });
  const xs = [];
  for (const [name, base] of Object.entries(sites)) {
    const page = await browser.newPage();
    const errors = [];
    page.on('pageerror', (e) => errors.push(e.message));
    await page.goto(`${base}/posts/script-tag/`, { waitUntil: 'networkidle' });
    const r = await page.evaluate(() => {
      const ld = [...document.querySelectorAll('script[type="application/ld+json"]')];
      let parsed = 0; for (const s of ld) { try { JSON.parse(s.textContent); parsed++; } catch {} }
      return { pwned: window.__pwned === 1, ldScripts: ld.length, ldParsed: parsed, h1: document.querySelector('h1')?.textContent };
    });
    const raw = await (await fetch(`${base}/posts/script-tag/`)).text();
    xs.push({ site: name, '動いた': r.pwned, 'JSON-LD の数': r.ldScripts, 'JSON として読めた': r.ldParsed, h1: r.h1, 'HTML に </script><script>': raw.includes(evil.slice(9)), errors: errors.length });
    await page.close();
  }
  console.table(xs);
} finally {
  rmSync('content/posts/script-tag.md');
  execSync('npm run build', { cwd: 'astro', stdio: 'ignore' });
  execSync('npm run build', { cwd: 'spa', stdio: 'ignore' });
}
await browser.close();
