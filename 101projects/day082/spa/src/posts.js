// A と同じ ../content/posts/*.md を、ビルドで JS に埋め込む
import { marked } from 'marked';
const files = import.meta.glob('../../content/posts/*.md', { query: '?raw', import: 'default', eager: true });
export const posts = Object.entries(files).map(([path, raw]) => {
  const [, fm, body] = raw.match(/^---\n([\s\S]*?)\n---\n([\s\S]*)$/);
  const data = Object.fromEntries(fm.split('\n').map((l) => [l.slice(0, l.indexOf(':')), l.slice(l.indexOf(':') + 1).trim()]));
  return { slug: path.split('/').pop().replace('.md', ''), ...data, html: marked.parse(body) };
}).sort((a, b) => b.date.localeCompare(a.date));
