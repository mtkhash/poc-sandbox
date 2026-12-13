// はてなブログの AtomPub で、Markdown の記事を下書きとして送る（day84 ステップ1）
// 認証の値は環境変数で受ける（~/.config/day84/hatena.env を source する）。ファイルやログに出さない
// 使い方: node tools/hatena.mjs post posts/x.md | sync posts/x.md | list | get <id> | delete <id>
import { readFileSync, writeFileSync } from 'node:fs';

const { HATENA_ID, HATENA_BLOG_ID, HATENA_API_KEY } = process.env;
if (!HATENA_ID || !HATENA_BLOG_ID || !HATENA_API_KEY) throw new Error('HATENA_* が要る');
export const root = `https://blog.hatena.ne.jp/${HATENA_ID}/${HATENA_BLOG_ID}/atom`;
const auth = 'Basic ' + Buffer.from(`${HATENA_ID}:${HATENA_API_KEY}`).toString('base64');

export async function call(method, url, body) {
  const t0 = performance.now();
  const res = await fetch(url, { method, headers: { Authorization: auth, 'Content-Type': 'application/xml' }, body });
  const text = await res.text();
  return { status: res.status, location: res.headers.get('location'), text, ms: Math.round(performance.now() - t0) };
}

const esc = (s) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');

// 前付け（--- の間）の title と categories だけを読む素朴な読み方
export function readPost(path) {
  const src = readFileSync(path, 'utf8');
  const m = src.match(/^---\n([\s\S]*?)\n---\n([\s\S]*)$/);
  const meta = {};
  for (const line of m[1].split('\n')) {
    const [k, ...v] = line.split(':');
    meta[k.trim()] = v.join(':').trim();
  }
  const categories = (meta.categories || '').replace(/^\[|\]$/g, '').split(',').map((s) => s.trim()).filter(Boolean);
  return { title: meta.title, categories, body: m[2], meta };
}

export function entryXml({ title, categories, body }, draft = true) {
  return `<?xml version="1.0" encoding="utf-8"?>
<entry xmlns="http://www.w3.org/2005/Atom" xmlns:app="http://www.w3.org/2007/app">
  <title>${esc(title)}</title>
  <content type="text/x-markdown">${esc(body)}</content>
  ${categories.map((c) => `<category term="${esc(c)}" />`).join('\n  ')}
  <app:control><app:draft>${draft ? 'yes' : 'no'}</app:draft></app:control>
</entry>`;
}

// 一覧（1 ページ分）から id・題・下書きかを抜く
export function parseFeed(xml) {
  return [...xml.matchAll(/<entry>([\s\S]*?)<\/entry>/g)].map(([, e]) => ({
    id: e.match(/<id>tag:[^<]*-(\d+)<\/id>/)?.[1],
    title: e.match(/<title>([^<]*)<\/title>/)?.[1],
    draft: e.match(/<app:draft>([^<]*)<\/app:draft>/)?.[1],
    edited: e.match(/<app:edited>([^<]*)<\/app:edited>/)?.[1],
  }));
}

const [cmd, arg] = process.argv.slice(2);
if (import.meta.url === `file://${process.argv[1]}`) {
  if (cmd === 'post') {
    const r = await call('POST', `${root}/entry`, entryXml(readPost(arg)));
    console.log(r.status, r.location?.replace(/.*\/entry\//, 'entry/'), `${r.ms}ms`);
    if (r.status >= 300) console.log(r.text.slice(0, 300));
  } else if (cmd === 'sync') {
    // 前付けに hatena_id があれば PUT（同じ記事を直す）、なければ POST して、返った ID を前付けに書き戻す
    const post = readPost(arg);
    const id = post.meta.hatena_id;
    if (id) {
      const r = await call('PUT', `${root}/entry/${id}`, entryXml(post));
      console.log('PUT', r.status, `entry/${id}`, `${r.ms}ms`);
    } else {
      const r = await call('POST', `${root}/entry`, entryXml(post));
      const newId = r.location.replace(/.*\/entry\//, '');
      const src = readFileSync(arg, 'utf8').replace(/^---\n/, `---\nhatena_id: ${newId}\n`);
      writeFileSync(arg, src);
      console.log('POST', r.status, `entry/${newId}`, `${r.ms}ms`);
    }
  } else if (cmd === 'list') {
    const r = await call('GET', `${root}/entry`);
    console.log(r.status);
    // 自分のブログのほかの記事を出さないよう、題に day84 を含むものだけ
    console.table(parseFeed(r.text).filter((e) => e.title?.includes('day84')));
  } else if (cmd === 'get') {
    const r = await call('GET', `${root}/entry/${arg}`);
    console.log(r.status);
    console.log(r.text);
  } else if (cmd === 'delete') {
    const r = await call('DELETE', `${root}/entry/${arg}`);
    console.log(r.status);
  }
}
