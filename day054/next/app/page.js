import { articles } from '@/lib/cms';
import List from '@/lib/List';

export default async function Top() {
  const [news, ir] = await Promise.all([articles('news'), articles('ir')]);
  return <><h1>Example Holdings</h1><h2>ニュース</h2><List items={news.slice(0, 5)} /><h2>IR</h2><List items={ir.slice(0, 3)} /></>;
}
