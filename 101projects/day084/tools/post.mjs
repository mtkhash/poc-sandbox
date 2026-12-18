// 前付け（--- の間）付きの Markdown を読む・書き戻す（day84 ステップ1・2 で共通）
import { readFileSync, writeFileSync } from 'node:fs';

// 前付けの title・categories と、送り先が振った ID（hatena_id・wp_id）だけを読む素朴な読み方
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

// 送り先が振った ID を前付けの先頭に書き足す。次からはこの ID で PUT する
export function writeId(path, key, id) {
  writeFileSync(path, readFileSync(path, 'utf8').replace(/^---\n/, `---\n${key}: ${id}\n`));
}
