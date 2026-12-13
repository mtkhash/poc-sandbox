import { defineConfig } from 'astro/config';
import sitemap from '@astrojs/sitemap';
import { readdirSync, readFileSync } from 'node:fs';

// 既定では lastmod が入らない。記事の date から入れる（day82 ステップ4）
const dates = Object.fromEntries(readdirSync('../content/posts').map((f) => [
  `/posts/${f.replace('.md', '')}/`, readFileSync(`../content/posts/${f}`, 'utf8').match(/^date: (.*)$/m)[1],
]));
export default defineConfig({
  site: 'https://media.example.test',
  trailingSlash: 'always',
  integrations: [sitemap({
    serialize(item) {
      const d = dates[new URL(item.url).pathname];
      return d ? { ...item, lastmod: `${d}T09:00:00+09:00` } : item;
    },
  })],
});
